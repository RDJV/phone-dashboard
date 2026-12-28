package main

import (
	"log"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"syscall"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// Vensters en Bluetooth praten hier rechtstreeks met macOS, zonder C-compiler. macOS wil dat op de
// hoofdthread van het programma, dus de rest van het programma draait in een eigen goroutine.

var (
	cocoaOnce   sync.Once
	cocoaWanted = make(chan struct{})
	cocoaReady  = make(chan struct{})

	taskMu sync.Mutex
	tasks  []func()
	helper objc.ID // object dat berichten van macOS ontvangt
)

// Go start op de hoofdthread; door hem hier vast te zetten blijft main daar.
func init() { runtime.LockOSThread() }

// onMainThread voert run uit en houdt de hoofdthread vrij voor macOS. Zonder vensters en Bluetooth,
// zoals bij -version, start macOS niet eens mee.
func onMainThread(run func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		run()
	}()
	select {
	case <-done:
		return
	case <-cocoaWanted:
	}
	for _, f := range []string{"Cocoa", "WebKit", "CoreBluetooth", "IOBluetooth"} {
		if _, err := purego.Dlopen("/System/Library/Frameworks/"+f+".framework/"+f, purego.RTLD_GLOBAL|purego.RTLD_NOW); err != nil {
			log.Fatalf("macOS-onderdeel %s: %v", f, err)
		}
	}
	helper = newObject("PhoneDashboardHelper", "NSObject", helperMethods).Send(sel("init"))
	app := sharedApp()
	app.Send(sel("setActivationPolicy:"), 1) // geen pictogram in het Dock; een venster zet dat zelf aan
	app.Send(sel("setDelegate:"), helper)
	go func() {
		<-done
		os.Exit(0)
	}()
	// Zonder dit remt macOS een programma zonder zichtbaar venster af, en dan haperen de telefoons.
	class("NSProcessInfo").Send(sel("processInfo")).Send(sel("beginActivityWithOptions:reason:"), uint64(0x00EFFFFF), nsString("schermen bijwerken")).Send(sel("retain"))
	close(cocoaReady)
	app.Send(sel("run"))
	os.Exit(0)
}

func startCocoa() {
	cocoaOnce.Do(func() { close(cocoaWanted) })
	<-cocoaReady
}

// onMain voert f uit op de hoofdthread en wacht erop. Niet aanroepen vanuit een bericht van macOS:
// dat loopt zelf al op de hoofdthread.
func onMain(f func()) {
	startCocoa()
	done := make(chan struct{})
	taskMu.Lock()
	tasks = append(tasks, func() { defer close(done); f() })
	taskMu.Unlock()
	runtime.LockOSThread()
	withPool(func() {
		helper.Send(sel("performSelectorOnMainThread:withObject:waitUntilDone:"), sel("runTasks"), objc.ID(0), false)
	})
	runtime.UnlockOSThread()
	<-done
}

func runTasks() {
	for {
		taskMu.Lock()
		if len(tasks) == 0 {
			taskMu.Unlock()
			return
		}
		f := tasks[0]
		tasks = tasks[1:]
		taskMu.Unlock()
		withPool(f)
	}
}

// withPool ruimt tijdelijke objecten van macOS op.
func withPool(f func()) {
	pool := class("NSAutoreleasePool").Send(sel("alloc")).Send(sel("init"))
	defer pool.Send(sel("drain"))
	f()
}

var helperMethods = []objc.MethodDef{
	{Cmd: objc.RegisterName("runTasks"), Fn: func(objc.ID, objc.SEL) { runTasks() }},
	// Nog eens dubbelklikken op de app: hetzelfde als een tweede start, en die opent het venster.
	{Cmd: objc.RegisterName("applicationShouldHandleReopen:hasVisibleWindows:"), Fn: func(objc.ID, objc.SEL, objc.ID, bool) bool {
		if theWindow != nil && !theWindow.pane {
			theWindow.front()
			return false
		}
		if self, err := os.Executable(); err == nil {
			if c := exec.Command(self); c.Start() == nil {
				go c.Wait()
			}
		}
		return false
	}},
	// Uitloggen, of Stop in het menu van een venster.
	{Cmd: objc.RegisterName("applicationShouldTerminate:"), Fn: func(objc.ID, objc.SEL, objc.ID) uint {
		if theWindow != nil {
			theWindow.remember()
			return 1 // nu
		}
		syscall.Kill(os.Getpid(), syscall.SIGTERM) // ruimt eerst de koppelingen op
		return 2                                   // straks
	}},
	{Cmd: objc.RegisterName("windowWillClose:"), Fn: func(objc.ID, objc.SEL, objc.ID) {
		theWindow.remember()
		os.Exit(0)
	}},
	{Cmd: objc.RegisterName("windowDidMove:"), Fn: func(objc.ID, objc.SEL, objc.ID) { theWindow.moved() }},
	{Cmd: objc.RegisterName("windowDidResize:"), Fn: func(objc.ID, objc.SEL, objc.ID) { theWindow.moved() }},
	{Cmd: objc.RegisterName("closeWindow:"), Fn: func(objc.ID, objc.SEL, objc.ID) { theWindow.win.Send(sel("close")) }},
	{Cmd: objc.RegisterName("webViewWebContentProcessDidTerminate:"), Fn: func(_ objc.ID, _ objc.SEL, web objc.ID) { web.Send(sel("reload")) }},
	{Cmd: objc.RegisterName("userContentController:didReceiveScriptMessage:"), Fn: func(_ objc.ID, _ objc.SEL, _, m objc.ID) {
		theWindow.message(goString(m.Send(sel("body"))))
	}},
}

func sel(name string) objc.SEL { return objc.RegisterName(name) }

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

// newObject maakt een eigen klasse en daarvan een object, nog zonder init.
func newObject(name, parent string, methods []objc.MethodDef) objc.ID {
	c := objc.GetClass(name)
	if c == 0 {
		var err error
		if c, err = objc.RegisterClass(name, objc.GetClass(parent), nil, nil, methods); err != nil {
			log.Fatalf("macOS-klasse %s: %v", name, err)
		}
	}
	return objc.ID(c).Send(sel("alloc"))
}

func sharedApp() objc.ID { return class("NSApplication").Send(sel("sharedApplication")) }

func nsString(s string) objc.ID { return class("NSString").Send(sel("stringWithUTF8String:"), s) }

func goString(id objc.ID) string {
	if id == 0 {
		return ""
	}
	return objc.Send[string](id, sel("UTF8String"))
}
