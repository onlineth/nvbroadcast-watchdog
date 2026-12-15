package main

import (
	"log"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

const (
	nimAdd         = 0
	nimModify      = 1
	nimDelete      = 2
	nifMessage     = 0x1
	nifIcon        = 0x2
	nifTip         = 0x4
	nifInfo        = 0x10
	niifInfo       = 0x1
	niifWarning    = 0x2
	wmTray         = 0x8001 // WM_APP+1
	wmLButtonUp    = 0x202
	wmRButtonUp    = 0x205
	mfGrayed       = 0x1
	mfChecked      = 0x8
	mfSeparator    = 0x800
	tpmRightButton = 0x2
	tpmReturnCmd   = 0x100
	idiInformation = 32516
	imageIcon      = 1
	smCxSmIcon     = 49
	smCySmIcon     = 50
	tip            = "NVIDIA Broadcast Watchdog"
)

// Tray menu command IDs.
const (
	idExit = iota + 1
	idRestart
	idPause
	idAutostart
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pRegisterClassExW       = user32.NewProc("RegisterClassExW")
	pCreateWindowExW        = user32.NewProc("CreateWindowExW")
	pDefWindowProcW         = user32.NewProc("DefWindowProcW")
	pGetMessageW            = user32.NewProc("GetMessageW")
	pTranslateMessage       = user32.NewProc("TranslateMessage")
	pDispatchMessageW       = user32.NewProc("DispatchMessageW")
	pPostQuitMessage        = user32.NewProc("PostQuitMessage")
	pPostMessageW           = user32.NewProc("PostMessageW")
	pRegisterWindowMessageW = user32.NewProc("RegisterWindowMessageW")
	pLoadIconW              = user32.NewProc("LoadIconW")
	pLoadImageW             = user32.NewProc("LoadImageW")
	pGetSystemMetrics       = user32.NewProc("GetSystemMetrics")
	pCreatePopupMenu        = user32.NewProc("CreatePopupMenu")
	pAppendMenuW            = user32.NewProc("AppendMenuW")
	pTrackPopupMenu         = user32.NewProc("TrackPopupMenu")
	pDestroyMenu            = user32.NewProc("DestroyMenu")
	pSetForegroundWindow    = user32.NewProc("SetForegroundWindow")
	pGetCursorPos           = user32.NewProc("GetCursorPos")
	pShellNotifyIconW       = shell32.NewProc("Shell_NotifyIconW")
	pGetModuleHandleW       = kernel32.NewProc("GetModuleHandleW")
	pCreateMutexW           = kernel32.NewProc("CreateMutexW")

	nidMu          sync.Mutex
	nid            notifyIconData
	taskbarCreated uintptr
	iconActive     uintptr
	iconPaused     uintptr
	wd             *watchdog
)

type notifyIconData struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UTimeout         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         [16]byte
	HBalloonIcon     uintptr
}

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      [2]int32
	Private uint32
}

// Win32 windows and their message loop must stay on the main thread.
func init() { runtime.LockOSThread() }

func utf16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func setStr(dst []uint16, s string) {
	u, _ := syscall.UTF16FromString(s)
	if len(u) > len(dst) {
		u = u[:len(dst)]
		u[len(u)-1] = 0
	}
	copy(dst, u)
}

func singleInstance() bool {
	h, _, err := pCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(utf16(`Local\nvbroadcast-watchdog`))))
	return h == 0 || err != syscall.Errno(183) // ERROR_ALREADY_EXISTS
}

func shellNotify(op uintptr, d *notifyIconData) {
	if r, _, err := pShellNotifyIconW.Call(op, uintptr(unsafe.Pointer(d))); r == 0 {
		log.Printf("Shell_NotifyIcon(%d): %v", op, err)
	}
}

func addIcon() {
	nidMu.Lock()
	defer nidMu.Unlock()
	shellNotify(nimAdd, &nid)
}

func notify(title, body string, warn bool) {
	log.Printf("notify: %s: %s", title, body)
	nidMu.Lock()
	defer nidMu.Unlock()
	if nid.HWnd == 0 {
		return
	}
	n := nid
	n.UFlags = nifInfo
	n.DwInfoFlags = niifInfo
	if warn {
		n.DwInfoFlags = niifWarning
	}
	setStr(n.SzInfoTitle[:], title)
	setStr(n.SzInfo[:], body)
	shellNotify(nimModify, &n)
}

func appendItem(menu uintptr, flags, id uintptr, text string) {
	pAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(utf16(text))))
}

func showMenu(hwnd uintptr) {
	menu, _, _ := pCreatePopupMenu.Call()
	appendItem(menu, mfGrayed, 0, tip+" "+versionString())
	appendItem(menu, mfGrayed, 0, getStatus())
	pAppendMenuW.Call(menu, mfSeparator, 0, 0)
	appendItem(menu, 0, idRestart, "Restart Broadcast now")
	if wd.paused.Load() {
		appendItem(menu, 0, idPause, "Resume watching")
	} else {
		appendItem(menu, 0, idPause, "Pause watching")
	}
	var auto uintptr
	if autostartEnabled() {
		auto = mfChecked
	}
	appendItem(menu, auto, idAutostart, "Start with Windows")
	pAppendMenuW.Call(menu, mfSeparator, 0, 0)
	appendItem(menu, 0, idExit, "Exit")
	var pt [2]int32
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	pSetForegroundWindow.Call(hwnd)
	cmd, _, _ := pTrackPopupMenu.Call(menu, tpmReturnCmd|tpmRightButton, uintptr(pt[0]), uintptr(pt[1]), 0, hwnd, 0)
	pPostMessageW.Call(hwnd, 0, 0, 0)
	pDestroyMenu.Call(menu)
	switch cmd {
	case idRestart:
		wd.send(cmdRestart)
	case idPause:
		if wd.paused.Load() {
			wd.send(cmdResume)
		} else {
			wd.send(cmdPause)
		}
	case idAutostart:
		if err := setAutostart(auto == 0); err != nil {
			log.Printf("autostart: %v", err)
		}
	case idExit:
		nidMu.Lock()
		shellNotify(nimDelete, &nid)
		nidMu.Unlock()
		pPostQuitMessage.Call(0)
	}
}

// setTrayPaused swaps the tray icon and tooltip to reflect the paused state.
func setTrayPaused(p bool) {
	nidMu.Lock()
	defer nidMu.Unlock()
	if nid.HWnd == 0 {
		return
	}
	nid.HIcon, nid.SzTip = iconActive, [128]uint16{}
	t := tip
	if p {
		nid.HIcon, t = iconPaused, tip+" (paused)"
	}
	setStr(nid.SzTip[:], t)
	n := nid
	n.UFlags = nifIcon | nifTip
	shellNotify(nimModify, &n)
}

// loadIcon loads a small icon resource embedded by go-winres, falling back to a stock icon.
func loadIcon(hinst uintptr, name string) uintptr {
	cx, _, _ := pGetSystemMetrics.Call(smCxSmIcon)
	cy, _, _ := pGetSystemMetrics.Call(smCySmIcon)
	if h, _, _ := pLoadImageW.Call(hinst, uintptr(unsafe.Pointer(utf16(name))), imageIcon, cx, cy, 0); h != 0 {
		return h
	}
	h, _, _ := pLoadIconW.Call(0, idiInformation)
	return h
}

func wndProc(hwnd, m, w, l uintptr) uintptr {
	switch {
	case m == wmTray && (l == wmRButtonUp || l == wmLButtonUp):
		showMenu(hwnd)
		return 0
	case taskbarCreated != 0 && m == taskbarCreated:
		addIcon() // explorer restarted
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, m, w, l)
	return r
}

func initTray(w *watchdog) error {
	wd = w
	hinst, _, _ := pGetModuleHandleW.Call(0)
	wc := wndClassEx{WndProc: syscall.NewCallback(wndProc), Instance: hinst, ClassName: utf16("NvBroadcastWatchdog")}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if r, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return err
	}
	hwnd, _, err := pCreateWindowExW.Call(0, uintptr(unsafe.Pointer(wc.ClassName)), uintptr(unsafe.Pointer(utf16(tip))), 0, 0, 0, 0, 0, 0, 0, hinst, 0)
	if hwnd == 0 {
		return err
	}
	taskbarCreated, _, _ = pRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(utf16("TaskbarCreated"))))
	iconActive, iconPaused = loadIcon(hinst, "APP"), loadIcon(hinst, "PAUSED")
	nidMu.Lock()
	nid = notifyIconData{HWnd: hwnd, UID: 1, UFlags: nifMessage | nifIcon | nifTip, UCallbackMessage: wmTray, HIcon: iconActive}
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	setStr(nid.SzTip[:], tip)
	nidMu.Unlock()
	addIcon()
	return nil
}

func runMessageLoop() {
	var m msg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}
