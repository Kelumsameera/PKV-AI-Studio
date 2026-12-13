//go:build windows

// Command pkv-studio is the desktop application: it runs the editing API inside
// its own process and shows the interface in a native WebView2 window.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/gofrs/flock"
	"github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"

	"pkv-ai-studio/internal/api"
	"pkv-ai-studio/internal/assistant"
	"pkv-ai-studio/internal/proxy"
	"pkv-ai-studio/internal/render"
	"pkv-ai-studio/internal/workspace"
)

const (
	title   = "PKV AI Studio"
	iconID  = 1
	maximum = 3 // SW_MAXIMIZE
)

func main() {
	// Windows delivers a window's messages to the thread that made it.
	runtime.LockOSThread()
	if err := run(); err != nil {
		message(err.Error())
		os.Exit(1)
	}
}

func run() error {
	data := filepath.Join(os.Getenv("LOCALAPPDATA"), "PKV-AI-Studio")
	dir := flag.String("workspace", filepath.Join(data, "Projects"), "directory containing project files")
	debug := flag.Bool("debug", false, "allow the browser developer tools")
	flag.Parse()

	if err := os.MkdirAll(*dir, 0o700); err != nil {
		return err
	}
	lock := flock.New(filepath.Join(data, "studio.lock"))
	if ok, err := lock.TryLock(); err != nil {
		return err
	} else if !ok {
		return errors.New("PKV AI Studio is already open.")
	}
	defer lock.Unlock()

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	ui := filepath.Join(filepath.Dir(exe), "ui")
	if _, err := os.Stat(filepath.Join(ui, "index.html")); err != nil {
		return fmt.Errorf("The interface files are missing from %s. Install PKV AI Studio again.", ui)
	}
	paths, err := workspace.New(*dir, nil)
	if err != nil {
		return err
	}
	// The browser keeps preferences per address, so use the same one every time if it is free.
	l, err := net.Listen("tcp", "127.0.0.1:47823")
	if err != nil {
		if l, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			return err
		}
	}
	address := "http://" + l.Addr().String()
	key := rand.Text()
	renders := render.NewQueue(paths)
	proxies := proxy.New(filepath.Join(data, "Proxies"))
	ctx, stop := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() {
		served <- api.Serve(ctx, l, api.New(api.Options{Paths: paths, Renders: renders, Assistant: assistant.New(data), Proxies: proxies,
			Token: rand.Text(), Origins: []string{address}, UI: os.DirFS(ui), LaunchKey: key}))
	}()
	// Closing the window ends exports and the API with it.
	defer func() {
		renders.Close()
		proxies.Close()
		stop()
		<-served
	}()

	w := webview2.NewWithOptions(webview2.WebViewOptions{Debug: *debug, AutoFocus: true, DataPath: filepath.Join(data, "WebView"),
		WindowOptions: webview2.WindowOptions{Title: title, Width: 1440, Height: 900, IconId: iconID, Center: true}})
	if w == nil {
		return errors.New("The window could not be opened. Install the Microsoft Edge WebView2 Runtime and try again.")
	}
	defer w.Destroy()
	w.SetSize(960, 600, webview2.HintMin)
	guardClose(uintptr(w.Window()), func() bool {
		busy := slices.ContainsFunc(renders.Jobs(), func(j render.Job) bool { return j.State == "queued" || j.State == "running" || j.State == "verifying" })
		return !busy || confirm("An export is still running. Closing PKV AI Studio cancels it. Close anyway?")
	})
	showWindow.Call(uintptr(w.Window()), maximum)
	w.Navigate(address + "/launch?key=" + key)
	w.Run()
	return nil
}

var (
	user32         = windows.NewLazySystemDLL("user32.dll")
	showWindow     = user32.NewProc("ShowWindow")
	setWindowLong  = user32.NewProc("SetWindowLongPtrW")
	callWindowProc = user32.NewProc("CallWindowProcW")
)

// guardClose asks before the window closes; the window stays open if allowed says no.
func guardClose(window uintptr, allowed func() bool) {
	const (
		wmClose = 0x0010
		wndProc = ^uintptr(3) // GWLP_WNDPROC, -4
	)
	var previous uintptr
	previous, _, _ = setWindowLong.Call(window, wndProc, windows.NewCallback(func(h, msg, wparam, lparam uintptr) uintptr {
		if msg == wmClose && !allowed() {
			return 0
		}
		result, _, _ := callWindowProc.Call(previous, h, msg, wparam, lparam)
		return result
	}))
}

func message(text string) { box(text, windows.MB_ICONWARNING) }

func confirm(text string) bool {
	return box(text, windows.MB_ICONWARNING|windows.MB_YESNO|windows.MB_DEFBUTTON2) == idYes
}

const idYes = 6

func box(text string, style uint32) int32 {
	body, _ := windows.UTF16PtrFromString(text)
	caption, _ := windows.UTF16PtrFromString(title)
	answer, _ := windows.MessageBox(0, body, caption, style)
	return answer
}
