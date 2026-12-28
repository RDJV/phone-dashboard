package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ebitengine/purego/objc"
)

// allowForeground is only needed on Windows.
func allowForeground() {}

// nsPoint, nsSize and nsRect are in points; Y goes up from the bottom of the main screen.
type nsPoint struct{ X, Y float64 }
type nsSize struct{ W, H float64 }
type nsRect struct{ X, Y, W, H float64 }

const (
	paneMargin    = 24
	paneRound     = 10
	styleSettings = 1 | 2 | 4 | 8 // title bar, close, minimise, resize
	stylePane     = 8             // without a title bar, but resizable
	styleFull     = 1 << 14       // full screen
	levelFloating = 3             // above normal windows
)

// macPlace puts the settings window in the middle and a panel at the bottom right, within the work area.
func macPlace(work nsRect, w, h float64, pane bool) nsRect {
	w, h = min(w, work.W), min(h, work.H)
	if pane {
		return nsRect{max(work.X, work.X+work.W-w-paneMargin), work.Y + min(paneMargin, work.H-h), w, h}
	}
	return nsRect{work.X + (work.W-w)/2, work.Y + (work.H-h)/2, w, h}
}

// reachable tells whether enough of a remembered window is visible to grab it; a screen may be gone.
func reachable(r nsRect, screens []nsRect) bool {
	for _, s := range screens {
		if min(r.X+r.W, s.X+s.W)-max(r.X, s.X) >= 40 && min(r.Y+r.H, s.Y+s.H)-max(r.Y, s.Y) >= 40 {
			return true
		}
	}
	return false
}

type macWindow struct {
	win, web objc.ID
	pane     bool
	state    string
	place    place
	later    *time.Timer
}

// theWindow is the window of this process, or nil in the main program. Only on the main thread.
var theWindow *macWindow

// runWindow is the process of a window.
func runWindow(args []string) {
	a := parseWindowArgs(args)
	setLang(envLang())
	startCocoa()
	onMain(func() {
		theWindow = &macWindow{pane: a.pane, state: a.state}
		theWindow.create(a)
	})
	fmt.Println("ok")
	in := bufio.NewReader(os.Stdin)
	for {
		if _, err := in.ReadString('\n'); err != nil {
			if err != io.EOF {
				fmt.Fprintf(os.Stderr, "window: %v\n", err)
			}
			onMain(theWindow.remember) // the app has stopped
			return
		}
		onMain(theWindow.front)
	}
}

func (w *macWindow) create(a windowArgs) {
	app := sharedApp()
	app.Send(sel("setActivationPolicy:"), 0) // an icon of its own in the Dock and with Cmd-Tab
	app.Send(sel("setMainMenu:"), mainMenu())

	list := class("NSScreen").Send(sel("screens"))
	var screens []nsRect
	for i := range objc.Send[uint](list, sel("count")) {
		screens = append(screens, objc.Send[nsRect](list.Send(sel("objectAtIndex:"), i), sel("visibleFrame")))
	}
	p, ok := loadPlace(a.state)
	w.place = p
	frame := nsRect{float64(p.X), float64(p.Y), float64(p.W), float64(p.H)}
	if !ok || !reachable(frame, screens) {
		work := nsRect{0, 0, 1280, 800}
		if len(screens) > 0 {
			work = screens[0]
		}
		frame = macPlace(work, float64(a.w), float64(a.h), a.pane)
	}

	kind, style := "NSWindow", uint(styleSettings)
	if w.pane {
		kind, style = "PhoneDashboardPane", stylePane
	}
	var alloc objc.ID
	if w.pane {
		alloc = newObject(kind, "NSWindow", paneMethods)
	} else {
		alloc = class(kind).Send(sel("alloc"))
	}
	w.win = alloc.Send(sel("initWithContentRect:styleMask:backing:defer:"), frame, style, uint(2), false)
	w.win.Send(sel("setReleasedWhenClosed:"), false)
	w.win.Send(sel("setTitle:"), nsString(a.title))
	w.win.Send(sel("setDelegate:"), helper)

	conf := class("WKWebViewConfiguration").Send(sel("alloc")).Send(sel("init"))
	scripts := conf.Send(sel("userContentController"))
	scripts.Send(sel("addScriptMessageHandler:name:"), helper, nsString("dashboard"))
	// The pages talk to the window in the same way as with WebView2 on Windows.
	js := "window.chrome={webview:{postMessage:m=>webkit.messageHandlers.dashboard.postMessage(m)}};window.pinned=" + strconv.FormatBool(!w.place.Loose)
	scripts.Send(sel("addUserScript:"), class("WKUserScript").Send(sel("alloc")).Send(sel("initWithSource:injectionTime:forMainFrameOnly:"), nsString(js), 0, true))
	w.web = newObject("PhoneDashboardWebView", "WKWebView", webMethods).Send(sel("initWithFrame:configuration:"), nsRect{0, 0, frame.W, frame.H}, conf)
	w.web.Send(sel("setNavigationDelegate:"), helper)
	w.web.Send(sel("setAutoresizingMask:"), uint(2|16)) // grows along

	box := w.win.Send(sel("contentView"))
	box.Send(sel("setWantsLayer:"), true)
	box.Send(sel("addSubview:"), w.web)
	if w.pane {
		w.win.Send(sel("setMinSize:"), nsSize{200, 120})
		w.win.Send(sel("setOpaque:"), false) // for the round corners
		w.win.Send(sel("setBackgroundColor:"), class("NSColor").Send(sel("clearColor")))
		w.win.Send(sel("setHasShadow:"), true)
		layer := box.Send(sel("layer"))
		layer.Send(sel("setCornerRadius:"), float64(paneRound))
		layer.Send(sel("setMasksToBounds:"), true)
		w.color(0, 0, 0)
		w.stick()
	}
	w.win.Send(sel("setFrame:display:"), frame, false)
	w.win.Send(sel("makeFirstResponder:"), w.web)
	url := class("NSURL").Send(sel("URLWithString:"), nsString(a.url))
	w.web.Send(sel("loadRequest:"), class("NSURLRequest").Send(sel("requestWithURL:"), url))
	w.front()
}

// stick keeps a panel above other windows and on every desktop, or not.
func (w *macWindow) stick() {
	level, spaces := levelFloating, uint(1|1<<8) // also next to full-screen apps
	if w.place.Loose {
		level, spaces = 0, 0
	}
	w.win.Send(sel("setLevel:"), level)
	w.win.Send(sel("setCollectionBehavior:"), spaces)
}

func (w *macWindow) front() {
	if objc.Send[bool](w.win, sel("isMiniaturized")) {
		w.win.Send(sel("deminiaturize:"), objc.ID(0))
	}
	w.win.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
	w.win.Send(sel("orderFrontRegardless"))
	sharedApp().Send(sel("activateIgnoringOtherApps:"), true)
}

func (w *macWindow) remember() {
	if objc.Send[uint](w.win, sel("styleMask"))&styleFull != 0 || objc.Send[bool](w.win, sel("isMiniaturized")) {
		return
	}
	r := objc.Send[nsRect](w.win, sel("frame"))
	w.place.X, w.place.Y, w.place.W, w.place.H = int32(r.X), int32(r.Y), int32(r.W), int32(r.H)
	if err := w.place.save(w.state); err != nil {
		fmt.Fprintf(os.Stderr, "window: saving the place: %v\n", err)
	}
}

// moved saves the place once the window stands still for a moment.
func (w *macWindow) moved() {
	if w.later == nil {
		w.later = time.AfterFunc(time.Second, func() { onMain(w.remember) })
		return
	}
	w.later.Reset(time.Second)
}

// color sets the area behind the page; it takes over the background of the page.
func (w *macWindow) color(r, g, b float64) {
	c := class("NSColor").Send(sel("colorWithSRGBRed:green:blue:alpha:"), r, g, b, 1.0)
	if w.pane {
		w.win.Send(sel("contentView")).Send(sel("layer")).Send(sel("setBackgroundColor:"), c.Send(sel("CGColor")))
		return
	}
	w.win.Send(sel("setBackgroundColor:"), c)
	look := "NSAppearanceNameAqua" // the title bar adapts
	if r*.299+g*.587+b*.114 < .5 {
		look = "NSAppearanceNameDarkAqua"
	}
	w.win.Send(sel("setAppearance:"), class("NSAppearance").Send(sel("appearanceNamed:"), nsString(look)))
}

// message handles a message from the page (web/settings.html and web/display.html).
func (w *macWindow) message(m string) {
	cmd, arg, _ := strings.Cut(m, ":")
	switch cmd {
	case "link":
		if strings.HasPrefix(arg, "https://") {
			go openURL(arg)
		}
	case "close":
		w.win.Send(sel("close"))
	case "drag":
		if w.pane {
			w.drag()
		}
	case "pin":
		if w.pane {
			w.place.Loose = arg != "1"
			w.stick()
			w.remember()
		}
	case "color":
		if n, err := strconv.ParseUint(strings.TrimPrefix(arg, "#"), 16, 24); err == nil {
			w.color(float64(n>>16)/255, float64(n>>8&0xff)/255, float64(n&0xff)/255)
		}
	}
}

// drag lets macOS move the window along with the mouse, as if there is a title bar under it.
func (w *macWindow) drag() {
	if objc.Send[uint](class("NSEvent"), sel("pressedMouseButtons"))&1 == 0 {
		return // already released
	}
	at := objc.Send[nsPoint](w.win, sel("mouseLocationOutsideOfEventStream"))
	now := objc.Send[float64](class("NSProcessInfo").Send(sel("processInfo")), sel("systemUptime"))
	down := class("NSEvent").Send(sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
		uint(1), at, uint(0), now, objc.Send[int](w.win, sel("windowNumber")), objc.ID(0), 0, 1, float32(1))
	w.win.Send(sel("performWindowDragWithEvent:"), down)
}

// Otherwise a window without a title bar gets no keys, and the first click would only activate it.
var (
	paneMethods = []objc.MethodDef{
		{Cmd: objc.RegisterName("canBecomeKeyWindow"), Fn: func(objc.ID, objc.SEL) bool { return true }},
		{Cmd: objc.RegisterName("canBecomeMainWindow"), Fn: func(objc.ID, objc.SEL) bool { return true }},
	}
	webMethods = []objc.MethodDef{
		{Cmd: objc.RegisterName("acceptsFirstMouse:"), Fn: func(objc.ID, objc.SEL, objc.ID) bool { return true }},
	}
)

// mainMenu is needed for the shortcuts; without a menu, copy and paste do not work.
func mainMenu() objc.ID {
	type item struct{ text, action, key string }
	bar := class("NSMenu").Send(sel("alloc")).Send(sel("init"))
	add := func(title string, items ...item) {
		menu := class("NSMenu").Send(sel("alloc")).Send(sel("initWithTitle:"), nsString(title))
		for _, i := range items {
			m := menu.Send(sel("addItemWithTitle:action:keyEquivalent:"), nsString(i.text), sel(i.action), nsString(i.key))
			if i.action == "closeWindow:" {
				m.Send(sel("setTarget:"), helper)
			}
		}
		bar.Send(sel("addItemWithTitle:action:keyEquivalent:"), nsString(title), objc.SEL(0), nsString("")).Send(sel("setSubmenu:"), menu)
	}
	add(programName, item{tr("Hide"), "hide:", "h"}, item{tr("Close"), "closeWindow:", "w"}, item{tr("Quit window"), "terminate:", "q"})
	add(tr("Edit"), item{tr("Undo"), "undo:", "z"}, item{tr("Cut"), "cut:", "x"}, item{tr("Copy"), "copy:", "c"},
		item{tr("Paste"), "paste:", "v"}, item{tr("Select all"), "selectAll:", "a"})
	return bar
}
