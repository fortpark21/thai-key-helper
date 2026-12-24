package main

import (
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	winmm    = syscall.NewLazyDLL("winmm.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")

	pSetWindowsHookEx           = user32.NewProc("SetWindowsHookExW")
	pUnhookWindowsHookEx        = user32.NewProc("UnhookWindowsHookEx")
	pCallNextHookEx             = user32.NewProc("CallNextHookEx")
	pGetMessage                 = user32.NewProc("GetMessageW")
	pTranslateMessage           = user32.NewProc("TranslateMessage")
	pDispatchMessage            = user32.NewProc("DispatchMessageW")
	pDefWindowProc              = user32.NewProc("DefWindowProcW")
	pPostQuitMessage            = user32.NewProc("PostQuitMessage")
	pRegisterClassEx            = user32.NewProc("RegisterClassExW")
	pRegisterWindowMessage      = user32.NewProc("RegisterWindowMessageW")
	pCreateWindowEx             = user32.NewProc("CreateWindowExW")
	pDestroyWindow              = user32.NewProc("DestroyWindow")
	pSetTimer                   = user32.NewProc("SetTimer")
	pRegisterHotKey             = user32.NewProc("RegisterHotKey")
	pGetAsyncKeyState           = user32.NewProc("GetAsyncKeyState")
	pGetForegroundWindow        = user32.NewProc("GetForegroundWindow")
	pSetForegroundWindow        = user32.NewProc("SetForegroundWindow")
	pGetGUIThreadInfo           = user32.NewProc("GetGUIThreadInfo")
	pGetWindowThreadProcessId   = user32.NewProc("GetWindowThreadProcessId")
	pGetKeyboardLayout          = user32.NewProc("GetKeyboardLayout")
	pMapVirtualKey              = user32.NewProc("MapVirtualKeyW")
	pSendInput                  = user32.NewProc("SendInput")
	pCreateIconFromResourceEx   = user32.NewProc("CreateIconFromResourceEx")
	pCreatePopupMenu            = user32.NewProc("CreatePopupMenu")
	pAppendMenu                 = user32.NewProc("AppendMenuW")
	pTrackPopupMenu             = user32.NewProc("TrackPopupMenu")
	pDestroyMenu                = user32.NewProc("DestroyMenu")
	pGetCursorPos               = user32.NewProc("GetCursorPos")
	pMessageBox                 = user32.NewProc("MessageBoxW")
	pOpenClipboard              = user32.NewProc("OpenClipboard")
	pCloseClipboard             = user32.NewProc("CloseClipboard")
	pEmptyClipboard             = user32.NewProc("EmptyClipboard")
	pGetClipboardData           = user32.NewProc("GetClipboardData")
	pSetClipboardData           = user32.NewProc("SetClipboardData")
	pEnumClipboardFormats       = user32.NewProc("EnumClipboardFormats")
	pRegisterClipboardFormat    = user32.NewProc("RegisterClipboardFormatW")
	pGetClipboardOwner          = user32.NewProc("GetClipboardOwner")
	pIsClipboardFormatAvailable = user32.NewProc("IsClipboardFormatAvailable")

	pCreateMutex     = kernel32.NewProc("CreateMutexW")
	pGetModuleHandle = kernel32.NewProc("GetModuleHandleW")
	pGlobalAlloc     = kernel32.NewProc("GlobalAlloc")
	pGlobalFree      = kernel32.NewProc("GlobalFree")
	pGlobalLock      = kernel32.NewProc("GlobalLock")
	pGlobalUnlock    = kernel32.NewProc("GlobalUnlock")
	pGlobalSize      = kernel32.NewProc("GlobalSize")

	pShellNotifyIcon = shell32.NewProc("Shell_NotifyIconW")
	pPlaySound       = winmm.NewProc("PlaySoundW")

	pRegCreateKeyEx = advapi32.NewProc("RegCreateKeyExW")
	pRegSetValueEx  = advapi32.NewProc("RegSetValueExW")
	pRegDeleteValue = advapi32.NewProc("RegDeleteValueW")
	pRegCloseKey    = advapi32.NewProc("RegCloseKey")
)

// Struct layouts below are for 64-bit Windows.

type point struct{ x, y int32 }

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
	private uint32
}

type wndClassEx struct {
	size, style                        uint32
	wndProc                            uintptr
	clsExtra, wndExtra                 int32
	instance, icon, cursor, background uintptr
	menuName, className                *uint16
	iconSm                             uintptr
}

type kbdHook struct {
	vk, scan, flags, time uint32
	extra                 uintptr
}

type guiThreadInfo struct {
	size, flags                                          uint32
	active, focus, capture, menuOwner, moveSize, caretWn uintptr
	caret                                                [4]int32
}

type keyInput struct {
	typ, _      uint32
	vk, scan    uint16
	flags, time uint32
	extra       uintptr
	_           [8]byte // INPUT is a union sized for MOUSEINPUT
}

type notifyIconData struct {
	size             uint32
	hwnd             uintptr
	id               uint32
	flags            uint32
	callback         uint32
	icon             uintptr
	tip              [128]uint16
	state, stateMask uint32
	info             [256]uint16
	version          uint32
	infoTitle        [64]uint16
	infoFlags        uint32
	guid             [16]byte
	balloonIcon      uintptr
}

// Fail the build if a size ever drifts from the Windows ABI.
var (
	_ [40]byte  = [unsafe.Sizeof(keyInput{})]byte{}
	_ [72]byte  = [unsafe.Sizeof(guiThreadInfo{})]byte{}
	_ [80]byte  = [unsafe.Sizeof(wndClassEx{})]byte{}
	_ [976]byte = [unsafe.Sizeof(notifyIconData{})]byte{}
)

func utf16(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		p, _ = syscall.UTF16PtrFromString("")
	}
	return p
}

func copyUTF16(dst []uint16, s string) {
	u, _ := syscall.UTF16FromString(s)
	copy(dst[:len(dst)-1], u)
}

func moduleHandle() uintptr {
	h, _, _ := pGetModuleHandle.Call(0)
	return h
}

func loadIcon(png []byte) uintptr {
	h, _, _ := pCreateIconFromResourceEx.Call(uintptr(unsafe.Pointer(&png[0])), uintptr(len(png)), 1, 0x00030000, 0, 0, 0)
	return h
}

func messageBox(text string) {
	pMessageBox.Call(0, uintptr(unsafe.Pointer(utf16(text))), uintptr(unsafe.Pointer(utf16(appTitle))), 0x40)
}
