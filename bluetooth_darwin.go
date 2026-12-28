package main

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

func systemRadio() *btRadio {
	startCocoa()
	// Without an explanation in Info.plist, macOS stops the whole program as soon as it uses Bluetooth. That
	// explanation is missing when the program runs on its own, outside the app.
	explained := false
	onMain(func() {
		explained = class("NSBundle").Send(sel("mainBundle")).Send(sel("objectForInfoDictionaryKey:"), nsString("NSBluetoothAlwaysUsageDescription")) != 0
	})
	if !explained {
		return nil
	}
	return &btRadio{paired: macPaired, dial: macDial, setup: "x-apple.systempreferences:com.apple.BluetoothSettings"}
}

var askAccess sync.Once

// macPaired reads the list of macOS. The first time, macOS asks the user for permission.
func macPaired() (out []btDevice, err error) {
	onMain(func() {
		if a := objc.Send[int](class("CBCentralManager"), sel("authorization")); a != 3 {
			if a == 0 { // not asked yet; creating this object asks the question
				askAccess.Do(func() {
					class("CBCentralManager").Send(sel("alloc")).Send(sel("initWithDelegate:queue:"), objc.ID(0), objc.ID(0))
				})
			}
			err = errNoAccess
			return
		}
		list := class("IOBluetoothDevice").Send(sel("pairedDevices"))
		for i := range objc.Send[uint](list, sel("count")) {
			d := list.Send(sel("objectAtIndex:"), i)
			// Only computers (tablets too) and phones; no headphones, mice and such.
			if major := objc.Send[uint32](d, sel("deviceClassMajor")); major != 1 && major != 2 {
				continue
			}
			addr := strings.ToUpper(strings.ReplaceAll(goString(d.Send(sel("addressString"))), "-", ":"))
			if _, e := parseBTAddr(addr); e == nil {
				out = append(out, btDevice{addr, goString(d.Send(sel("name")))})
			}
		}
	})
	return
}

// macPeer belongs to a device and stays around: macOS can still send messages about an attempt that
// was already given up.
type macPeer struct {
	mu       sync.Mutex // one attempt at a time
	delegate objc.ID
	device   objc.ID
	services chan int32
	link     atomic.Pointer[macLink]
}

var (
	macPeersMu sync.Mutex
	macPeers   = map[uint64]*macPeer{}
	macByID    sync.Map // delegate -> *macPeer
)

func macPeerFor(addr uint64) (*macPeer, error) {
	macPeersMu.Lock()
	defer macPeersMu.Unlock()
	if p := macPeers[addr]; p != nil {
		return p, nil
	}
	p := &macPeer{services: make(chan int32, 1)}
	onMain(func() {
		p.device = class("IOBluetoothDevice").Send(sel("deviceWithAddressString:"), nsString(strings.ReplaceAll(formatBTAddr(addr), ":", "-")))
		if p.device != 0 {
			p.device.Send(sel("retain"))
			p.delegate = newObject("PhoneDashboardBluetooth", "NSObject", macLinkMethods).Send(sel("init"))
		}
	})
	if p.device == 0 {
		return nil, errors.New("macOS does not know this device")
	}
	macByID.Store(p.delegate, p)
	macPeers[addr] = p
	return p, nil
}

// macLink is an open channel. Messages from macOS arrive on the main thread and must not wait.
type macLink struct {
	channel objc.ID // only on the main thread
	mtu     int
	opened  chan int32
	wrote   chan int32
	closed  chan struct{}
	once    sync.Once

	mu    sync.Mutex
	more  *sync.Cond
	in    []byte
	ended bool
}

const macMaxIn = 1 << 20 // the phone only sends short requests

func newMacLink() *macLink {
	l := &macLink{opened: make(chan int32, 1), wrote: make(chan int32, 1), closed: make(chan struct{})}
	l.more = sync.NewCond(&l.mu)
	return l
}

func (l *macLink) end() {
	l.once.Do(func() {
		close(l.closed)
		l.mu.Lock()
		l.ended = true
		l.mu.Unlock()
		l.more.Broadcast()
	})
}

func (l *macLink) feed(b []byte) {
	l.mu.Lock()
	full := len(l.in)+len(b) > macMaxIn
	if !full {
		l.in = append(l.in, b...)
	}
	l.mu.Unlock()
	if full {
		l.end()
	}
	l.more.Broadcast()
}

func (l *macLink) Read(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for len(l.in) == 0 && !l.ended && len(b) > 0 {
		l.more.Wait()
	}
	if len(l.in) == 0 && l.ended {
		return 0, io.EOF
	}
	n := copy(b, l.in)
	l.in = l.in[n:]
	return n, nil
}

func (l *macLink) Write(b []byte) (int, error) {
	done := 0
	for done < len(b) {
		part := b[done:min(len(b), done+l.mtu)]
		var st int32
		onMain(func() {
			select {
			case <-l.closed: // then the channel no longer exists
				st = -1
			default:
				st = objc.Send[int32](l.channel, sel("writeAsync:length:refcon:"), unsafe.Pointer(&part[0]), uint16(len(part)), unsafe.Pointer(nil))
			}
		})
		if st == 0 {
			select {
			case st = <-l.wrote:
			case <-l.closed:
				st = -1
			case <-time.After(10 * time.Second):
				st = -2
			}
		}
		runtime.KeepAlive(b) // macOS reads from it until it reports that it is done
		if st != 0 {
			return done, macError("versturen", st)
		}
		done += len(part)
	}
	return done, nil
}

func (l *macLink) Close() error {
	l.end()
	onMain(func() {
		if l.channel != 0 {
			l.channel.Send(sel("setDelegate:"), objc.ID(0))
			l.channel.Send(sel("closeChannel"))
			l.channel.Send(sel("release"))
			l.channel = 0
		}
	})
	return nil
}

func macError(what string, st int32) error { return fmt.Errorf("%s: macOS code %#x", what, uint32(st)) }

func tell(c chan int32, st int32) {
	select {
	case c <- st:
	default:
	}
}

// current returns the connection that a message is about, or nil if it was already given up.
func current(self, channel objc.ID) *macLink {
	if p, ok := macByID.Load(self); ok {
		if l := p.(*macPeer).link.Load(); l != nil && l.channel == channel {
			return l
		}
	}
	return nil
}

var macLinkMethods = []objc.MethodDef{
	{Cmd: objc.RegisterName("sdpQueryComplete:status:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID, st int32) {
		if p, ok := macByID.Load(self); ok {
			tell(p.(*macPeer).services, st)
		}
	}},
	{Cmd: objc.RegisterName("rfcommChannelOpenComplete:status:"), Fn: func(self objc.ID, _ objc.SEL, c objc.ID, st int32) {
		if l := current(self, c); l != nil {
			tell(l.opened, st)
		}
	}},
	{Cmd: objc.RegisterName("rfcommChannelWriteComplete:refcon:status:"), Fn: func(self objc.ID, _ objc.SEL, c objc.ID, _ unsafe.Pointer, st int32) {
		if l := current(self, c); l != nil {
			tell(l.wrote, st)
		}
	}},
	{Cmd: objc.RegisterName("rfcommChannelData:data:length:"), Fn: func(self objc.ID, _ objc.SEL, c objc.ID, p unsafe.Pointer, n uintptr) {
		if l := current(self, c); l != nil && n > 0 {
			l.feed(unsafe.Slice((*byte)(p), n))
		}
	}},
	{Cmd: objc.RegisterName("rfcommChannelClosed:"), Fn: func(self objc.ID, _ objc.SEL, c objc.ID) {
		if l := current(self, c); l != nil {
			l.end()
		}
	}},
}

func macDial(addr uint64) (io.ReadWriteCloser, error) {
	p, err := macPeerFor(addr)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	id, err := p.findApp()
	if err != nil {
		return nil, err
	}
	l := newMacLink()
	p.link.Store(l)
	var st int32
	onMain(func() {
		// The channel comes back through the reference; the phone requires pairing and encryption.
		c := new(objc.ID)
		if st = objc.Send[int32](p.device, sel("openRFCOMMChannelAsync:withChannelID:delegate:"), unsafe.Pointer(c), id, p.delegate); *c != 0 {
			l.channel = (*c).Send(sel("retain"))
		}
	})
	if st == 0 {
		select {
		case st = <-l.opened:
		case <-l.closed:
			st = -1
		case <-time.After(30 * time.Second):
			st = -2
		}
	}
	if st == 0 {
		onMain(func() {
			l.mtu = int(objc.Send[uint16](l.channel, sel("getMTU")))
			// It is not known yet whether macOS reports this reliably, so it is only in the log.
			log.Printf("Bluetooth: connected; block size %d, encryption according to macOS %d", l.mtu, objc.Send[uint8](p.device, sel("getEncryptionMode")))
		})
	}
	if st != 0 || l.mtu < 1 {
		l.Close()
		return nil, macError("opening the channel", st)
	}
	return l, nil
}

// findApp asks the device on which channel the app is waiting. That number can differ every time.
func (p *macPeer) findApp() (id byte, err error) {
	select {
	case <-p.services: // of an earlier attempt
	default:
	}
	var st int32
	onMain(func() { st = objc.Send[int32](p.device, sel("performSDPQuery:"), p.delegate) })
	if st == 0 {
		select {
		case st = <-p.services:
		case <-time.After(15 * time.Second): // macOS sometimes does not report back; the answer may be there anyway
		}
	}
	if st != 0 {
		return 0, macError("cannot reach the device", st)
	}
	uuid, _ := hex.DecodeString(strings.ReplaceAll(btService, "-", ""))
	out := new(byte)
	st = -1
	onMain(func() {
		u := class("IOBluetoothSDPUUID").Send(sel("uuidWithBytes:length:"), unsafe.Pointer(&uuid[0]), uint(len(uuid)))
		if r := p.device.Send(sel("getServiceRecordForUUID:"), u); r != 0 {
			st = objc.Send[int32](r, sel("getRFCOMMChannelID:"), unsafe.Pointer(out))
		}
	})
	if st != 0 {
		return 0, errors.New("the app is not open on the device")
	}
	return *out, nil
}
