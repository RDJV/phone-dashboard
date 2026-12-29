package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Over Bluetooth the Android app (see android/) waits until this computer connects. Over that one
// connection the app then asks with plain HTTP for the same screen as the browser does over USB.

// btService is also in Link.java.
const btService = "7d1f4c52-8c0e-4b6a-9a53-2f6e0c8b71d4"

// btDevice is a device that the system has already paired with this computer.
type btDevice struct {
	Addr string `json:"addr"`
	Name string `json:"name"`
}

// btRadio is the part that differs per system.
type btRadio struct {
	paired func() ([]btDevice, error)
	dial   func(addr uint64) (io.ReadWriteCloser, error) // encrypted; may take long
	self   func() (uint64, error)                        // address of this computer; nil = no QR codes
	setup  string                                        // address of the system's Bluetooth settings
}

type Bluetooth struct {
	cfg    *Config
	radio  *btRadio // nil if this system cannot do it (yet)
	routes http.Handler
	usb    func(id string) bool // is the device usable over the cable?
	kick   chan struct{}
	retry  time.Duration // first wait after a failed attempt; grows to ten times as long

	mu   sync.Mutex
	open map[string]bool
	apps map[string]string // id -> version of the Android app
	errs map[string]string
	code pairCode // the QR code that is on the screen now
}

func newBluetooth(cfg *Config, radio *btRadio, routes http.Handler, usb func(string) bool) *Bluetooth {
	return &Bluetooth{cfg: cfg, radio: radio, routes: routes, usb: usb, kick: make(chan struct{}, 1), retry: 3 * time.Second, open: map[string]bool{}, apps: map[string]string{}, errs: map[string]string{}}
}

var reBTAddr = regexp.MustCompile(`^([0-9A-F]{2}:){5}[0-9A-F]{2}$`)

func parseBTAddr(s string) (uint64, error) {
	if !reBTAddr.MatchString(s) {
		return 0, fmt.Errorf("invalid Bluetooth address %q", s)
	}
	return strconv.ParseUint(strings.ReplaceAll(s, ":", ""), 16, 48)
}

func formatBTAddr(a uint64) string {
	var p [6]string
	for i := range p {
		p[i] = fmt.Sprintf("%02X", byte(a>>(8*(5-i))))
	}
	return strings.Join(p[:], ":")
}

func (b *Bluetooth) paired() ([]btDevice, error) {
	if b.radio == nil {
		return []btDevice{}, nil
	}
	ds, err := b.radio.paired()
	if ds == nil {
		ds = []btDevice{}
	}
	return ds, err
}

func (b *Bluetooth) refresh() {
	select {
	case b.kick <- struct{}{}:
	default:
	}
}

func (b *Bluetooth) status(id string) (open bool, err string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.open[id], b.errs[id]
}

func (b *Bluetooth) set(id string, open bool, err string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.open, id)
	delete(b.errs, id)
	if open {
		b.open[id] = true
	}
	if err != "" {
		b.errs[id] = err
	}
}

// run keeps a connection open for every enabled device. The cable goes first.
func (b *Bluetooth) run(ctx context.Context) {
	if b.radio == nil {
		return
	}
	type worker struct {
		addr string
		stop context.CancelFunc
		done chan struct{}
	}
	workers := map[string]worker{}
	t := time.NewTicker(4 * time.Second)
	defer t.Stop()
	for {
		want := map[string]string{}
		if ctx.Err() == nil {
			for id, c := range b.cfg.all() {
				if c.Enabled && c.Bluetooth != "" && !b.usb(id) {
					want[id] = c.Bluetooth
				}
			}
			if b.pairing() != "" {
				maps.Copy(want, b.strangers(want))
			}
		}
		for id, w := range workers {
			if want[id] != w.addr {
				w.stop()
				<-w.done
				delete(workers, id)
			}
		}
		if ctx.Err() != nil {
			return
		}
		for id, addr := range want {
			if _, ok := workers[id]; ok {
				continue
			}
			wctx, stop := context.WithCancel(ctx)
			w := worker{addr, stop, make(chan struct{})}
			workers[id] = w
			go func() {
				defer close(w.done)
				b.keep(wctx, id, addr)
				b.set(id, false, "")
			}()
		}
		select {
		case <-ctx.Done():
		case <-t.C:
		case <-b.kick:
		}
	}
}

// keep connects to a device again and again until ctx stops.
func (b *Bluetooth) keep(ctx context.Context, id, addr string) {
	wait, last, most := b.retry, "", 10*b.retry
	if strings.HasPrefix(id, strange) {
		most = 2 * b.retry // someone is standing there with the phone
	}
	for ctx.Err() == nil {
		conn, err := b.connect(ctx, addr)
		if err == nil {
			log.Printf("Bluetooth: connected to %s", addr)
			b.set(id, true, "")
			b.serve(ctx, conn, id, addr)
			b.set(id, false, "")
			log.Printf("Bluetooth: connection to %s lost", addr)
			wait, last = b.retry, ""
		} else if ctx.Err() == nil {
			b.set(id, false, btAdvice(err))
			if err.Error() != last { // a device that is off should not fill the log
				last = err.Error()
				log.Printf("Bluetooth: %s: %v", addr, err)
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
		// Every attempt keeps the radio busy, and headphones may be using it too.
		wait = min(wait*2, most)
	}
}

var (
	errNotPaired = errors.New("not paired")
	errNoAccess  = errors.New("no permission for Bluetooth")
	errRadioOff  = errors.New("Bluetooth is off")
)

// btAdvice tells what the user can do about an error, or nothing.
func btAdvice(err error) string {
	switch {
	case errors.Is(err, errNotPaired):
		return tr("First pair this device in the Bluetooth settings of the computer.")
	case errors.Is(err, errNoAccess):
		return tr("Allow Phone Dashboard to use Bluetooth. You can also do this in System Settings, Privacy & Security, Bluetooth.")
	}
	return ""
}

// connect only calls devices that are already paired. Otherwise Windows would ask to pair on both
// devices at every attempt.
func (b *Bluetooth) connect(ctx context.Context, addr string) (io.ReadWriteCloser, error) {
	a, err := parseBTAddr(addr)
	if err != nil {
		return nil, err
	}
	ds, err := b.radio.paired()
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(ds, func(d btDevice) bool { return d.Addr == addr }) {
		return nil, errNotPaired
	}
	type result struct {
		c   io.ReadWriteCloser
		err error
	}
	got := make(chan result, 1)
	go func() {
		c, err := b.radio.dial(a)
		got <- result{c, err}
	}()
	select {
	case r := <-got:
		return r.c, r.err
	case <-ctx.Done(): // calling cannot be interrupted; clean up the result once it is there
		go func() {
			if r := <-got; r.err == nil {
				r.c.Close()
			}
		}()
		return nil, ctx.Err()
	}
}

// serve answers the requests of a device until the connection drops. net.Pipe is in between because
// the web server needs timeouts and a Bluetooth connection has none.
func (b *Bluetooth) serve(ctx context.Context, conn io.ReadWriteCloser, id, addr string) {
	defer context.AfterFunc(ctx, func() { conn.Close() })()
	near, far := net.Pipe()
	one := &oneConn{conn: make(chan net.Conn, 1), done: make(chan struct{})}
	one.conn <- near
	srv := newServer(b.noteApp(id, b.claim(id, addr, onlyDevice(id, b.routes))))
	srv.IdleTimeout = 15 * time.Second // the app asks for something every 1.5 seconds
	go srv.Serve(one)
	sent := make(chan struct{})
	go func() {
		defer close(sent)
		io.Copy(conn, far)
		conn.Close()
		far.Close()
	}()
	io.Copy(far, conn)
	far.Close()
	conn.Close()
	<-sent
	close(one.done)
	srv.Close()
}

var reVersion = regexp.MustCompile(`^\d{1,4}\.\d{1,4}\.\d{1,4}$`)

// noteApp remembers the version that the app sends along. Up to and including 0.16.0 it sent nothing.
func (b *Bluetooth) noteApp(id string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v := r.Header.Get("X-App-Version")
		if !reVersion.MatchString(v) {
			v = "0.0.0"
		}
		b.mu.Lock()
		b.apps[id] = v
		b.mu.Unlock()
		h.ServeHTTP(w, r)
	})
}

func (b *Bluetooth) app(id string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.apps[id]
}

// onlyDevice always gives a device its own screen, whatever id it asks for.
func onlyDevice(id string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, p := range []string{"/d/", "/stats/"} {
			if strings.HasPrefix(r.URL.Path, p) {
				r.URL.Path, r.URL.RawPath = p+id, ""
			}
		}
		h.ServeHTTP(w, r)
	})
}

// oneConn gives the web server exactly one connection. So no port is opened.
type oneConn struct {
	conn chan net.Conn
	done chan struct{}
}

func (o *oneConn) Accept() (net.Conn, error) {
	select {
	case c := <-o.conn:
		return c, nil
	case <-o.done:
		return nil, net.ErrClosed
	}
}
func (o *oneConn) Close() error   { return nil }
func (o *oneConn) Addr() net.Addr { return &net.IPAddr{} }
