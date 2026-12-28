package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Via Bluetooth wacht de Android-app (zie android/) tot deze computer verbindt. Over die ene
// verbinding vraagt de app daarna met gewoon HTTP hetzelfde scherm op als de browser via USB.

// btService staat ook in Link.java.
const btService = "7d1f4c52-8c0e-4b6a-9a53-2f6e0c8b71d4"

// btDevice is een apparaat dat in het systeem al met deze computer gekoppeld is.
type btDevice struct {
	Addr string `json:"addr"`
	Name string `json:"name"`
}

// btRadio is het deel dat per systeem verschilt.
type btRadio struct {
	paired func() ([]btDevice, error)
	dial   func(addr uint64) (io.ReadWriteCloser, error) // versleuteld; mag lang duren
	setup  string                                        // adres van de Bluetooth-instellingen van het systeem
}

type Bluetooth struct {
	cfg    *Config
	radio  *btRadio // nil als dit systeem het (nog) niet kan
	routes http.Handler
	usb    func(id string) bool // hangt het toestel bruikbaar aan de kabel?
	kick   chan struct{}
	retry  time.Duration // eerste wachttijd na een mislukte poging; loopt op tot tien keer zo lang

	mu   sync.Mutex
	open map[string]bool
	apps map[string]string // id -> versie van de Android-app
	errs map[string]string
}

func newBluetooth(cfg *Config, radio *btRadio, routes http.Handler, usb func(string) bool) *Bluetooth {
	return &Bluetooth{cfg: cfg, radio: radio, routes: routes, usb: usb, kick: make(chan struct{}, 1), retry: 3 * time.Second, open: map[string]bool{}, apps: map[string]string{}, errs: map[string]string{}}
}

var reBTAddr = regexp.MustCompile(`^([0-9A-F]{2}:){5}[0-9A-F]{2}$`)

func parseBTAddr(s string) (uint64, error) {
	if !reBTAddr.MatchString(s) {
		return 0, fmt.Errorf("ongeldig Bluetooth-adres %q", s)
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

// run houdt per ingeschakeld toestel een verbinding open. De kabel gaat voor.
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

// keep verbindt steeds opnieuw met een toestel tot ctx stopt.
func (b *Bluetooth) keep(ctx context.Context, id, addr string) {
	wait, last := b.retry, ""
	for ctx.Err() == nil {
		conn, err := b.connect(ctx, addr)
		if err == nil {
			log.Printf("Bluetooth: verbonden met %s", addr)
			b.set(id, true, "")
			b.serve(ctx, conn, id)
			b.set(id, false, "")
			log.Printf("Bluetooth: verbinding met %s weg", addr)
			wait, last = b.retry, ""
		} else if ctx.Err() == nil {
			b.set(id, false, btAdvice(err))
			if err.Error() != last { // een toestel dat uit staat, hoort het logboek niet te vullen
				last = err.Error()
				log.Printf("Bluetooth: %s: %v", addr, err)
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
		// Elke poging houdt de radio bezig, en daar kan ook een koptelefoon op zitten.
		wait = min(wait*2, 10*b.retry)
	}
}

var (
	errNotPaired = errors.New("niet gekoppeld")
	errNoAccess  = errors.New("geen toestemming voor Bluetooth")
)

// btAdvice zegt wat de gebruiker zelf aan een fout kan doen, of niets.
func btAdvice(err error) string {
	switch {
	case errors.Is(err, errNotPaired):
		return tr("Koppel dit toestel eerst in de Bluetooth-instellingen van de computer.", "First pair this device in the Bluetooth settings of the computer.")
	case errors.Is(err, errNoAccess):
		return tr("Geef Phone Dashboard toegang tot Bluetooth. Dat kan ook in Systeeminstellingen, Privacy en beveiliging, Bluetooth.", "Allow Phone Dashboard to use Bluetooth. You can also do this in System Settings, Privacy & Security, Bluetooth.")
	}
	return ""
}

// connect belt alleen toestellen die al gekoppeld zijn. Anders zou Windows bij elke poging op beide
// apparaten om een koppeling vragen.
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
	case <-ctx.Done(): // bellen is niet af te breken; ruim het resultaat op als het er is
		go func() {
			if r := <-got; r.err == nil {
				r.c.Close()
			}
		}()
		return nil, ctx.Err()
	}
}

// serve beantwoordt de verzoeken van een toestel tot de verbinding wegvalt. net.Pipe zit ertussen
// omdat de webserver time-outs nodig heeft en een Bluetooth-verbinding die niet kent.
func (b *Bluetooth) serve(ctx context.Context, conn io.ReadWriteCloser, id string) {
	defer context.AfterFunc(ctx, func() { conn.Close() })()
	near, far := net.Pipe()
	one := &oneConn{conn: make(chan net.Conn, 1), done: make(chan struct{})}
	one.conn <- near
	srv := newServer(b.noteApp(id, onlyDevice(id, b.routes)))
	srv.IdleTimeout = 15 * time.Second // de app vraagt elke 1,5 seconde iets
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

// noteApp onthoudt de versie die de app meestuurt. Tot en met 0.16.0 stuurde hij niets.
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

// onlyDevice geeft een toestel altijd zijn eigen scherm, welk id het ook vraagt.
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

// oneConn geeft de webserver precies een verbinding. Er gaat dus geen poort open.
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
