package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Eigen vensters, zodat ze in Windows onder de naam en het logo van de app staan in plaats van
// onder Microsoft Edge. Elk venster draait in een eigen proces van dezelfde exe: de WebView2-
// bibliotheek stopt bij een fout het hele proces, en dat mag de telefoons niet raken.
//
// Afspraken tussen de twee processen: het venster meldt "ok" als het zichtbaar is, "show" haalt het
// naar voren, en als de app stopt sluit de verbinding en daarmee het venster.

type windowManager struct {
	dir  string // hier onthoudt elk venster zijn plaats
	mu   sync.Mutex
	open map[string]*liveWindow
}

type liveWindow struct {
	in  io.WriteCloser
	url string
}

func newWindows(configDir string) showFunc {
	return (&windowManager{dir: filepath.Join(configDir, "vensters"), open: map[string]*liveWindow{}}).show
}

func (w *windowManager) show(v windowSpec) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	allowForeground()
	if o := w.open[v.Key]; o != nil {
		if o.url == v.URL {
			if _, err := io.WriteString(o.in, "show\n"); err == nil {
				return nil
			}
		}
		o.in.Close() // het oude venster bewaart zijn plaats en sluit
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	c := exec.Command(self, "venster", "-title", v.Title, "-state", filepath.Join(w.dir, v.State+".json"), "-pane="+strconv.FormatBool(v.Pane),
		"-breed", strconv.Itoa(v.W), "-hoog", strconv.Itoa(v.H), v.URL)
	c.Stderr = log.Writer()
	in, err := c.StdinPipe()
	if err != nil {
		return err
	}
	out, err := c.StdoutPipe()
	if err != nil {
		return err
	}
	if err := c.Start(); err != nil {
		return err
	}
	giveUp := time.AfterFunc(20*time.Second, func() { c.Process.Kill() })
	line, _ := bufio.NewReader(out).ReadString('\n')
	giveUp.Stop()
	if strings.TrimSpace(line) != "ok" {
		c.Process.Kill()
		return fmt.Errorf("venster openen mislukt: %v", c.Wait())
	}
	o := &liveWindow{in, v.URL}
	w.open[v.Key] = o
	go func() {
		c.Wait()
		w.mu.Lock()
		defer w.mu.Unlock()
		if w.open[v.Key] == o {
			delete(w.open, v.Key)
		}
	}()
	return nil
}

var (
	user32  = windows.NewLazySystemDLL("user32.dll")
	gdi32   = windows.NewLazySystemDLL("gdi32.dll")
	dwmapi  = windows.NewLazySystemDLL("dwmapi.dll")
	kernel3 = windows.NewLazySystemDLL("kernel32.dll")

	pAllowSetForegroundWindow = user32.NewProc("AllowSetForegroundWindow")
	pCreateWindowEx           = user32.NewProc("CreateWindowExW")
	pDefWindowProc            = user32.NewProc("DefWindowProcW")
	pDestroyWindow            = user32.NewProc("DestroyWindow")
	pDispatchMessage          = user32.NewProc("DispatchMessageW")
	pFillRect                 = user32.NewProc("FillRect")
	pGetClientRect            = user32.NewProc("GetClientRect")
	pGetCursorPos             = user32.NewProc("GetCursorPos")
	pGetDpiForSystem          = user32.NewProc("GetDpiForSystem")
	pGetDpiForWindow          = user32.NewProc("GetDpiForWindow")
	pGetMessage               = user32.NewProc("GetMessageW")
	pGetWindowRect            = user32.NewProc("GetWindowRect")
	pInvalidateRect           = user32.NewProc("InvalidateRect")
	pIsIconic                 = user32.NewProc("IsIconic")
	pIsZoomed                 = user32.NewProc("IsZoomed")
	pLoadCursor               = user32.NewProc("LoadCursorW")
	pLoadImage                = user32.NewProc("LoadImageW")
	pMonitorFromRect          = user32.NewProc("MonitorFromRect")
	pPostMessage              = user32.NewProc("PostMessageW")
	pPostQuitMessage          = user32.NewProc("PostQuitMessage")
	pRegisterClassEx          = user32.NewProc("RegisterClassExW")
	pReleaseCapture           = user32.NewProc("ReleaseCapture")
	pSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	pSetDpiAwareness          = user32.NewProc("SetProcessDpiAwarenessContext")
	pSetWindowPos             = user32.NewProc("SetWindowPos")
	pSetWindowText            = user32.NewProc("SetWindowTextW")
	pShowWindow               = user32.NewProc("ShowWindow")
	pSystemParametersInfo     = user32.NewProc("SystemParametersInfoW")
	pTranslateMessage         = user32.NewProc("TranslateMessage")
	pCreateSolidBrush         = gdi32.NewProc("CreateSolidBrush")
	pDeleteObject             = gdi32.NewProc("DeleteObject")
	pDwmSetWindowAttribute    = dwmapi.NewProc("DwmSetWindowAttribute")
	pGetModuleHandle          = kernel3.NewProc("GetModuleHandleW")
)

const (
	wmDestroy        = 0x0002
	wmMove           = 0x0003
	wmSize           = 0x0005
	wmSetFocus       = 0x0007
	wmClose          = 0x0010
	wmEraseBkgnd     = 0x0014
	wmGetMinMaxInfo  = 0x0024
	wmNCCalcSize     = 0x0083
	wmNCHitTest      = 0x0084
	wmNCActivate     = 0x0086
	wmNCLButtonDown  = 0x00A1
	wmExitSizeMove   = 0x0232
	wmDpiChanged     = 0x02E0
	wmShow           = 0x8001 // eigen bericht: haal het venster naar voren
	htCaption        = 2
	swNormal         = 1
	swMaximize       = 3
	swRestore        = 9
	swpNoSizeMove    = 0x0001 | 0x0002
	swpNoZOrder      = 0x0004
	swpNoActivate    = 0x0010
	swpFrameChanged  = 0x0020
	styleSettings    = 0x00CF0000                                        // gewoon venster met titelbalk
	stylePane        = 0x80000000 | 0x00080000 | 0x00040000 | 0x00020000 // zonder titelbalk, wel schaalbaar
	paneMargin       = 24                                                // afstand tot de rand van het bureaublad
	paneEdge         = 5                                                 // rand waaraan je het venster groter of kleiner maakt
	attrDarkTitle    = 20
	attrRoundCorners = 33
)

// allowForeground laat het volgende venster naar voren komen; anders knippert het alleen in de taakbalk.
func allowForeground() { pAllowSetForegroundWindow.Call(0xFFFFFFFF) }

type rect struct{ Left, Top, Right, Bottom int32 }
type point struct{ X, Y int32 }
type message struct {
	Hwnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Pt             point
	_              uint32
}
type windowClass struct {
	Size, Style                        uint32
	WndProc                            uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
	IconSm                             uintptr
}

// place is wat een venster onthoudt, in echte pixels.
type place struct {
	X, Y, W, H int32
	Max        bool `json:",omitempty"`
	Loose      bool `json:",omitempty"` // paneel niet altijd bovenop
}

func loadPlace(path string) (p place, ok bool) {
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &p) != nil || p.W < 50 || p.H < 50 {
		return place{}, false
	}
	return p, true
}

func (p place) save(path string) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

// defaultPlace zet het instellingenscherm in het midden en een paneel rechtsonder, binnen het werkvlak.
func defaultPlace(work rect, dpi, w, h int32, pane bool) place {
	px := func(n int32) int32 { return n * dpi / 96 }
	ww, wh := work.Right-work.Left, work.Bottom-work.Top
	p := place{W: min(px(w), ww), H: min(px(h), wh)}
	if pane {
		p.X, p.Y = max(work.Left, work.Right-p.W-px(paneMargin)), max(work.Top, work.Bottom-p.H-px(paneMargin))
		return p
	}
	p.X, p.Y = work.Left+(ww-p.W)/2, work.Top+(wh-p.H)/2
	return p
}

// edgeHit geeft aan welke rand of hoek van een paneel onder de muis ligt (HTLEFT en verder), of HTCLIENT.
func edgeHit(x, y int32, r rect, edge int32) uintptr {
	col, row := 1, 1
	switch {
	case x < r.Left+edge:
		col = 0
	case x >= r.Right-edge:
		col = 2
	}
	switch {
	case y < r.Top+edge:
		row = 0
	case y >= r.Bottom-edge:
		row = 2
	}
	return [3][3]uintptr{{13, 12, 14}, {10, 1, 11}, {16, 15, 17}}[row][col]
}

type window struct {
	hwnd   uintptr
	pane   bool
	state  string
	place  place
	brush  uintptr
	web    *edge.Chromium
	loaded bool
}

func utf16(s string) uintptr {
	p, err := windows.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	if err != nil {
		return 0
	}
	return uintptr(unsafe.Pointer(p))
}

// runWindow is het proces van een venster. De bibliotheek heeft de hoofdthread al vastgezet voor COM.
func runWindow(args []string) {
	fs := flag.NewFlagSet("venster", flag.ExitOnError)
	title := fs.String("title", "", "titel")
	state := fs.String("state", "", "bestand met de plaats van het venster")
	pane := fs.Bool("pane", false, "paneel zonder titelbalk")
	width := fs.Int("breed", 480, "breedte voor de eerste keer")
	height := fs.Int("hoog", 300, "hoogte voor de eerste keer")
	fs.Parse(args)
	url := fs.Arg(0)
	if *state == "" || !strings.HasPrefix(url, "http://localhost:") {
		os.Exit(2)
	}
	log.SetOutput(io.Discard) // de bibliotheek logt ook als alles goed gaat
	fail := func(err error) {
		fmt.Fprintf(os.Stderr, "venster: %v\n", err)
		os.Exit(1)
	}
	pSetDpiAwareness.Call(^uintptr(3)) // per monitor, versie 2: scherp op elk scherm

	w := &window{pane: *pane, state: *state}
	if err := w.create(*title, int32(*width), int32(*height)); err != nil {
		fail(err)
	}
	w.web = edge.NewChromium()
	w.web.SetErrorCallback(fail)
	w.web.DataPath = filepath.Join(os.Getenv("LOCALAPPDATA"), "telefoon-dashboard", "webview2")
	w.web.MessageCallback = func(m string, _ *edge.ICoreWebView2, _ *edge.ICoreWebView2WebMessageReceivedEventArgs) { w.message(m) }
	w.web.ProcessFailedCallback = func(_ *edge.ICoreWebView2, a *edge.ICoreWebView2ProcessFailedEventArgs) {
		if k, err := a.GetProcessFailedKind(); err == nil && k <= edge.COREWEBVIEW2_PROCESS_FAILED_KIND_RENDER_PROCESS_EXITED {
			fmt.Fprintln(os.Stderr, "venster: de weergave is gestopt")
			pPostMessage.Call(w.hwnd, wmClose, 0, 0)
		}
	}
	w.web.Embed(w.hwnd)
	w.loaded = true
	if s, err := w.web.GetSettings(); err == nil {
		s.PutAreDevToolsEnabled(false)
		s.PutIsStatusBarEnabled(false)
		s.PutAreDefaultContextMenusEnabled(false)
	}
	w.web.PutIsPasswordAutosaveEnabled(false)
	if w.pane {
		w.web.SetBackgroundColour(0, 0, 0, 255)
		w.web.Init("window.vastgezet=" + strconv.FormatBool(!w.place.Loose))
	}
	// De bibliotheek zet dit uit en geeft een eigen schaal verkeerd door; zo volgt WebView2 het scherm.
	if c := w.web.GetController().GetICoreWebView2Controller3(); c != nil {
		c.PutShouldDetectMonitorScaleChanges(true)
	}
	w.layout()
	w.web.Navigate(url)
	show := uintptr(swNormal)
	if w.place.Max {
		show = swMaximize
	}
	pShowWindow.Call(w.hwnd, show)
	w.web.Show()
	pSetForegroundWindow.Call(w.hwnd)
	fmt.Println("ok")

	go func() {
		in := bufio.NewScanner(os.Stdin)
		for in.Scan() {
			pPostMessage.Call(w.hwnd, wmShow, 0, 0)
		}
		pPostMessage.Call(w.hwnd, wmClose, 0, 0) // de app is gestopt
	}()
	var m message
	for {
		if r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			return
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (w *window) create(title string, width, height int32) error {
	inst, _, _ := pGetModuleHandle.Call(0)
	icon := func(size uintptr) uintptr {
		h, _, _ := pLoadImage.Call(inst, utf16("APP"), 1, size, size, 0)
		return h
	}
	sysDPI, _, _ := pGetDpiForSystem.Call()
	cursor, _, _ := pLoadCursor.Call(0, 32512)
	class := windowClass{
		WndProc: windows.NewCallback(w.proc), Instance: inst, Cursor: cursor,
		Icon: icon(32 * sysDPI / 96), IconSm: icon(16 * sysDPI / 96),
	}
	class.Size = uint32(unsafe.Sizeof(class))
	class.ClassName, _ = windows.UTF16PtrFromString("telefoon-dashboard")
	if r, _, err := pRegisterClassEx.Call(uintptr(unsafe.Pointer(&class))); r == 0 {
		return err
	}
	dark := w.pane || darkMode()
	switch {
	case w.pane:
		w.color(0)
	case dark:
		w.color(0x161812)
	default:
		w.color(0xf4f5f3)
	}

	// Een onthouden plaats telt alleen als dat scherm er nog is.
	p, ok := loadPlace(w.state)
	r := rect{p.X, p.Y, p.X + p.W, p.Y + p.H}
	if mon, _, _ := pMonitorFromRect.Call(uintptr(unsafe.Pointer(&r)), 0); !ok || mon == 0 {
		var work rect
		pSystemParametersInfo.Call(0x30, 0, uintptr(unsafe.Pointer(&work)), 0)
		d := defaultPlace(work, int32(sysDPI), width, height, w.pane)
		d.Loose = p.Loose
		p = d
	}
	w.place = p
	style, ex := uintptr(styleSettings), uintptr(0)
	if w.pane {
		style = stylePane
		if !p.Loose {
			ex = 8 // WS_EX_TOPMOST
		}
	}
	h, _, err := pCreateWindowEx.Call(ex, uintptr(unsafe.Pointer(class.ClassName)), utf16(title), style,
		uintptr(p.X), uintptr(p.Y), uintptr(p.W), uintptr(p.H), 0, 0, inst, 0)
	if h == 0 {
		return errors.Join(errors.New("CreateWindowEx"), err)
	}
	w.hwnd = h
	w.darkTitle(dark)
	if w.pane {
		round := int32(2)
		pDwmSetWindowAttribute.Call(h, attrRoundCorners, uintptr(unsafe.Pointer(&round)), 4)
		pSetWindowPos.Call(h, 0, 0, 0, 0, 0, swpNoSizeMove|swpNoZOrder|swpNoActivate|swpFrameChanged)
	}
	return nil
}

func darkMode() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err == nil && v == 0
}

func (w *window) darkTitle(dark bool) {
	on := int32(0)
	if dark {
		on = 1
	}
	pDwmSetWindowAttribute.Call(w.hwnd, attrDarkTitle, uintptr(unsafe.Pointer(&on)), 4)
}

func (w *window) dpi() int32 {
	d, _, _ := pGetDpiForWindow.Call(w.hwnd)
	if d == 0 {
		return 96
	}
	return int32(d)
}

// color bepaalt het vlak achter de pagina; het neemt de achtergrond van de pagina over.
func (w *window) color(bgr uint32) {
	old := w.brush
	w.brush, _, _ = pCreateSolidBrush.Call(uintptr(bgr))
	if old != 0 {
		pDeleteObject.Call(old)
		pInvalidateRect.Call(w.hwnd, 0, 1)
	}
}

func (w *window) layout() {
	var r rect
	if ok, _, _ := pGetClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r))); ok == 0 || r.Right == 0 {
		return
	}
	e := int32(0)
	if w.pane {
		e = paneEdge * w.dpi() / 96
	}
	w.web.GetController().PutBounds(edge.Rect{Left: e, Top: e, Right: r.Right - e, Bottom: r.Bottom - e})
}

func (w *window) remember() {
	if min, _, _ := pIsIconic.Call(w.hwnd); min != 0 {
		return
	}
	max, _, _ := pIsZoomed.Call(w.hwnd)
	if w.place.Max = max != 0; !w.place.Max {
		var r rect
		pGetWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r)))
		w.place.X, w.place.Y, w.place.W, w.place.H = r.Left, r.Top, r.Right-r.Left, r.Bottom-r.Top
	}
	if err := w.place.save(w.state); err != nil {
		fmt.Fprintf(os.Stderr, "venster: plaats bewaren: %v\n", err)
	}
}

// message verwerkt een bericht van de pagina (web/settings.html en web/display.html).
func (w *window) message(m string) {
	cmd, arg, _ := strings.Cut(m, ":")
	switch cmd {
	case "titel":
		pSetWindowText.Call(w.hwnd, utf16(arg))
	case "link":
		if strings.HasPrefix(arg, "https://") {
			openURL(arg)
		}
	case "sluit":
		pPostMessage.Call(w.hwnd, wmClose, 0, 0)
	case "sleep":
		if w.pane { // Windows doet alsof er een titelbalk onder de muis zit
			var p point
			pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
			pReleaseCapture.Call()
			pPostMessage.Call(w.hwnd, wmNCLButtonDown, htCaption, uintptr(uint32(uint16(p.X))|uint32(uint16(p.Y))<<16))
		}
	case "vast":
		if w.pane {
			w.place.Loose = arg != "1"
			after := ^uintptr(0) // HWND_TOPMOST
			if w.place.Loose {
				after = ^uintptr(1) // HWND_NOTOPMOST
			}
			pSetWindowPos.Call(w.hwnd, after, 0, 0, 0, 0, swpNoSizeMove|swpNoActivate)
			w.remember()
		}
	case "kleur":
		if n, err := strconv.ParseUint(strings.TrimPrefix(arg, "#"), 16, 24); err == nil {
			w.color(uint32(n>>16 | n&0xff00 | n&0xff<<16))
			w.darkTitle(w.pane || (n>>16)*299+(n>>8&0xff)*587+(n&0xff)*114 < 128000)
		}
	}
}

func (w *window) proc(hwnd, msg, wp, lp uintptr) uintptr {
	def := func() uintptr {
		r, _, _ := pDefWindowProc.Call(hwnd, msg, wp, lp)
		return r
	}
	if w.hwnd == 0 { // nog in CreateWindowEx
		if msg == wmNCCalcSize && w.pane && wp != 0 {
			return 0
		}
		return def()
	}
	switch msg {
	case wmNCCalcSize:
		if w.pane && wp != 0 {
			return 0 // geen titelbalk en geen rand van Windows
		}
	case wmNCActivate:
		if w.pane {
			lp = ^uintptr(0) // geen rand tekenen bij het wisselen van venster
		}
	case wmNCHitTest:
		if w.pane {
			var r rect
			pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
			return edgeHit(int32(int16(lp)), int32(int16(lp>>16)), r, paneEdge*w.dpi()/96)
		}
	case wmEraseBkgnd:
		var r rect
		pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
		pFillRect.Call(wp, uintptr(unsafe.Pointer(&r)), w.brush)
		return 1
	case wmGetMinMaxInfo:
		if w.pane {
			min := *(**[5]point)(unsafe.Pointer(&lp)) // MINMAXINFO; het vierde punt is de kleinste maat
			min[3] = point{200 * w.dpi() / 96, 120 * w.dpi() / 96}
			return 0
		}
	case wmSize:
		if w.loaded && wp != 1 { // 1 = geminimaliseerd
			w.layout()
		}
	case wmMove:
		if w.loaded {
			w.web.NotifyParentWindowPositionChanged()
		}
	case wmSetFocus:
		if w.loaded {
			w.web.GetController().MoveFocus(edge.COREWEBVIEW2_MOVE_FOCUS_REASON_PROGRAMMATIC)
		}
	case wmDpiChanged:
		r := *(**rect)(unsafe.Pointer(&lp))
		pSetWindowPos.Call(hwnd, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), swpNoZOrder|swpNoActivate)
		if w.loaded {
			w.layout()
		}
		return 0
	case wmShow:
		if min, _, _ := pIsIconic.Call(hwnd); min != 0 {
			pShowWindow.Call(hwnd, swRestore)
		}
		pSetForegroundWindow.Call(hwnd)
		return 0
	case wmExitSizeMove:
		w.remember()
	case wmClose:
		w.remember()
		pDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		pPostQuitMessage.Call(0)
		return 0
	}
	return def()
}
