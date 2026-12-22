//go:build windows

package app

// Bring a freshly launched DOSBox window to the foreground on Windows.
//
// Games are normally started from the browser UI, so doscapsule is a
// background process at that moment. Windows only lets a process take the
// foreground when it was started by the foreground process (or received the
// last input event), and those rights are not inherited across two hops:
// browser -> doscapsule -> dosbox. DOSBox's own SetForegroundWindow (via SDL)
// is therefore refused and the game window stays in the taskbar — it looks
// minimised and must be clicked once.
//
// This file works around that with the standard AttachThreadInput technique
// (the one Windows' own Alt+Tab uses, and the one SDL itself ships for
// SDL_HINT_FORCE_RAISEWINDOW): attach to the current foreground thread, make
// the game window topmost, then SetForegroundWindow.

import (
	"os/exec"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	swRestore = 9 // ShowWindow: restore an iconic window

	gwlExStyle     = ^uintptr(19) // GWL_EXSTYLE (-20); negatives overflow uintptr
	wsExToolWindow = 0x00000080   // floating toolbars, not main windows
	swpNomove      = 0x0002
	swpNosize      = 0x0001
	hwndTopmost    = ^uintptr(0) // HWND_TOPMOST (-1)
	hwndNotopmost  = ^uintptr(1) // HWND_NOTOPMOST (-2)
)

var (
	modUser32                 = syscall.NewLazyDLL("user32.dll")
	procEnumWindows           = modUser32.NewProc("EnumWindows")
	procIsWindowVisible       = modUser32.NewProc("IsWindowVisible")
	procIsIconic              = modUser32.NewProc("IsIconic")
	procGetWindowLongW        = modUser32.NewProc("GetWindowLongW")
	procGetWindowThreadProcID = modUser32.NewProc("GetWindowThreadProcessId")
	procGetForegroundWindow   = modUser32.NewProc("GetForegroundWindow")
	procShowWindow            = modUser32.NewProc("ShowWindow")
	procSetForegroundWindow   = modUser32.NewProc("SetForegroundWindow")
	procSetWindowPos          = modUser32.NewProc("SetWindowPos")
	procAttachThreadInput     = modUser32.NewProc("AttachThreadInput")
	procSetFocus              = modUser32.NewProc("SetFocus")
	procSetActiveWindow       = modUser32.NewProc("SetActiveWindow")
	modKernel32               = syscall.NewLazyDLL("kernel32.dll")
	procGetCurrentThreadID    = modKernel32.NewProc("GetCurrentThreadId")
)

// NewCallback handles are a limited resource, so one enumeration callback is
// created for the process lifetime and the search target is swapped in under
// a lock (games can be launched concurrently).
var (
	enumMu     sync.Mutex
	enumPid    uint32
	enumResult uintptr
)

var enumWindowsCB = syscall.NewCallback(enumProc)

// enumProc is the EnumWindows callback; it stops at the first visible,
// non-tool window owned by enumPid.
func enumProc(hwnd, lparam uintptr) uintptr {
	if enumResult != 0 {
		return 0
	}
	var pid uint32
	procGetWindowThreadProcID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid != enumPid {
		return 1
	}
	if v, _, _ := procIsWindowVisible.Call(hwnd); v == 0 {
		return 1
	}
	if st, _, _ := procGetWindowLongW.Call(hwnd, gwlExStyle); st&wsExToolWindow != 0 {
		return 1
	}
	enumResult = hwnd
	return 0
}

// findMainWindow returns the emulator's main top-level window, or 0.
func findMainWindow(pid uint32) uintptr {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumPid = pid
	enumResult = 0
	procEnumWindows.Call(enumWindowsCB, 0)
	return enumResult
}

// processAlive reports whether the pid is still running. It opens its own
// handle (waiting on the emulator's handle would race with the Wait() in
// Track/CLI) and asks for SYNCHRONIZE only, so it also works for processes we
// cannot query.
func processAlive(pid uint32) bool {
	h, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, pid)
	if err != nil {
		return false // gone
	}
	defer syscall.CloseHandle(h)
	event, err := syscall.WaitForSingleObject(h, 0)
	if err != nil {
		return true // cannot tell; assume alive
	}
	return event != syscall.WAIT_OBJECT_0 // WAIT_OBJECT_0 means it exited
}

// raiseGameWindow waits briefly for the emulator's window to appear and then
// brings it to the foreground. Fire-and-forget: it gives up after a few
// seconds (e.g. when DOSBox exits early over a bad config).
func raiseGameWindow(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	pid := uint32(cmd.Process.Pid)
	// ~8 s: cold starts (Defender scanning dosbox.exe) can take a while; the
	// poll itself is cheap and runs in its own goroutine.
	for i := 0; i < 80; i++ {
		if hwnd := findMainWindow(pid); hwnd != 0 {
			bringToFront(hwnd)
			return
		}
		if !processAlive(pid) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func bringToFront(hwnd uintptr) {
	if fg, _, _ := procGetForegroundWindow.Call(); fg == hwnd {
		return // already in front
	}
	// An iconic window refuses activation until it is restored.
	if ic, _, _ := procIsIconic.Call(hwnd); ic != 0 {
		procShowWindow.Call(hwnd, swRestore)
	}
	// The plain call already succeeds when this process happens to be allowed
	// to set the foreground window (e.g. `doscapsule run` from a terminal).
	if ok, _, _ := procSetForegroundWindow.Call(hwnd); ok != 0 {
		return
	}
	// Borrow the foreground thread's input queue: while attached,
	// SetForegroundWindow behaves as if the user had Alt+Tabbed.
	fg, _, _ := procGetForegroundWindow.Call()
	fgThread, _, _ := procGetWindowThreadProcID.Call(fg, 0)
	myThread, _, _ := procGetCurrentThreadID.Call()
	attached := false
	if fg != 0 && fgThread != 0 && fgThread != myThread {
		if r, _, _ := procAttachThreadInput.Call(fgThread, myThread, 1); r != 0 {
			attached = true
		}
	}
	procSetWindowPos.Call(hwnd, hwndTopmost, 0, 0, 0, 0, swpNomove|swpNosize)
	procSetWindowPos.Call(hwnd, hwndNotopmost, 0, 0, 0, 0, swpNomove|swpNosize)
	procSetForegroundWindow.Call(hwnd)
	if attached {
		procAttachThreadInput.Call(fgThread, myThread, 0)
	}
	procSetFocus.Call(hwnd)
	procSetActiveWindow.Call(hwnd)
}
