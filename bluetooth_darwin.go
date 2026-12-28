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
	// Zonder uitleg in Info.plist stopt macOS het hele programma zodra het Bluetooth gebruikt. Die
	// uitleg ontbreekt als het programma los draait, buiten de app.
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

// macPaired leest de lijst van macOS. De eerste keer vraagt macOS de gebruiker om toestemming.
func macPaired() (out []btDevice, err error) {
	onMain(func() {
		if a := objc.Send[int](class("CBCentralManager"), sel("authorization")); a != 3 {
			if a == 0 { // nog niet gevraagd; dit object maken stelt de vraag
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
			// Alleen computers (ook tablets) en telefoons; geen koptelefoons, muizen en dergelijke.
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

// macPeer hoort bij een toestel en blijft bestaan: macOS kan nog berichten sturen over een poging die
// al is opgegeven.
type macPeer struct {
	mu       sync.Mutex // een poging tegelijk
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
		return nil, errors.New("macOS kent dit toestel niet")
	}
	macByID.Store(p.delegate, p)
	macPeers[addr] = p
	return p, nil
}

// macLink is een open kanaal. Berichten van macOS komen op de hoofdthread en mogen niet wachten.
type macLink struct {
	channel objc.ID // alleen op de hoofdthread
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

const macMaxIn = 1 << 20 // de telefoon stuurt alleen korte verzoeken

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
			case <-l.closed: // dan bestaat het kanaal niet meer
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
		runtime.KeepAlive(b) // macOS leest eruit tot het klaar meldt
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

func macError(what string, st int32) error { return fmt.Errorf("%s: macOS-code %#x", what, uint32(st)) }

func tell(c chan int32, st int32) {
	select {
	case c <- st:
	default:
	}
}

// current geeft de verbinding waar een bericht over gaat, of nil als die al is opgegeven.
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
		// Het kanaal komt terug via de verwijzing; de telefoon eist koppeling en versleuteling.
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
			// Of macOS dit betrouwbaar meldt is nog niet bekend, dus het staat alleen in het logboek.
			log.Printf("Bluetooth: verbonden; blokgrootte %d, versleuteling volgens macOS %d", l.mtu, objc.Send[uint8](p.device, sel("getEncryptionMode")))
		})
	}
	if st != 0 || l.mtu < 1 {
		l.Close()
		return nil, macError("kanaal openen", st)
	}
	return l, nil
}

// findApp vraagt het toestel op welk kanaal de app wacht. Dat nummer kan elke keer anders zijn.
func (p *macPeer) findApp() (id byte, err error) {
	select {
	case <-p.services: // van een eerdere poging
	default:
	}
	var st int32
	onMain(func() { st = objc.Send[int32](p.device, sel("performSDPQuery:"), p.delegate) })
	if st == 0 {
		select {
		case st = <-p.services:
		case <-time.After(15 * time.Second): // macOS meldt zich soms niet; het antwoord kan er wel zijn
		}
	}
	if st != 0 {
		return 0, macError("toestel niet bereikbaar", st)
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
		return 0, errors.New("de app staat niet open op het toestel")
	}
	return *out, nil
}
