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

// Windows and Bluetooth talk to macOS directly here, without a C compiler. macOS wants that on the main
// thread of the program, so the rest of the program runs in a goroutine of its own.

var (
	cocoaOnce   sync.Once
	cocoaWanted = make(chan struct{})
	cocoaReady  = make(chan struct{})

	taskMu sync.Mutex
	tasks  []func()
	helper objc.ID // object that receives messages from macOS
)

// Go starts on the main thread; locking it here keeps main there.
func init() { runtime.LockOSThread() }

// onMainThread runs run and keeps the main thread free for macOS. Without windows and Bluetooth, as with
// -version, macOS is not even started.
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
			log.Fatalf("macOS framework %s: %v", f, err)
		}
	}
	helper = newObject("PhoneDashboardHelper", "NSObject", helperMethods).Send(sel("init"))
	app := sharedApp()
	app.Send(sel("setActivationPolicy:"), 1) // no icon in the Dock; a window turns that on itself
	app.Send(sel("setDelegate:"), helper)
	go func() {
		<-done
		os.Exit(0)
	}()
	// Without this, macOS slows down a program without a visible window, and then the phones stutter.
	class("NSProcessInfo").Send(sel("processInfo")).Send(sel("beginActivityWithOptions:reason:"), uint64(0x00EFFFFF), nsString("updating the screens")).Send(sel("retain"))
	close(cocoaReady)
	app.Send(sel("run"))
	os.Exit(0)
}

func startCocoa() {
	cocoaOnce.Do(func() { close(cocoaWanted) })
	<-cocoaReady
}

// onMain runs f on the main thread and waits for it. Do not call it from a message of macOS:
// that already runs on the main thread itself.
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

// withPool cleans up temporary objects of macOS.
func withPool(f func()) {
	pool := class("NSAutoreleasePool").Send(sel("alloc")).Send(sel("init"))
	defer pool.Send(sel("drain"))
	f()
}

var helperMethods = []objc.MethodDef{
	{Cmd: objc.RegisterName("runTasks"), Fn: func(objc.ID, objc.SEL) { runTasks() }},
	// Another double-click on the app: the same as a second start, and that opens the window.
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
	// Logging out, or Quit in the menu of a window.
	{Cmd: objc.RegisterName("applicationShouldTerminate:"), Fn: func(objc.ID, objc.SEL, objc.ID) uint {
		if theWindow != nil {
			theWindow.remember()
			return 1 // now
		}
		syscall.Kill(os.Getpid(), syscall.SIGTERM) // removes the port forwards first
		return 2                                   // later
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

// newObject makes a class of our own and an object of it, still without init.
func newObject(name, parent string, methods []objc.MethodDef) objc.ID {
	c := objc.GetClass(name)
	if c == 0 {
		var err error
		if c, err = objc.RegisterClass(name, objc.GetClass(parent), nil, nil, methods); err != nil {
			log.Fatalf("macOS class %s: %v", name, err)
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
