package main

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sync/atomic"
	"syscall"
	"unsafe"
)

const (
	appTitle = "Thai Key Helper"

	wmDestroy    = 0x0002
	wmTimer      = 0x0113
	wmHotkey     = 0x0312
	wmTray       = 0x8001
	wmKeydown    = 0x0100
	wmSyskeydown = 0x0104

	idSwap      = 1
	idTranslate = 2

	menuSound     = 10
	menuVolume    = 20 // 20..22
	menuAutostart = 30
	menuConfig    = 31
	menuExit      = 32
)

//go:embed assets/th.png
var pngThai []byte

//go:embed assets/en.png
var pngEnglish []byte

var (
	mainWnd            uintptr
	iconThai, iconEng  uintptr
	taskbarCreated     uint32
	trayAdded          bool
	shownThai          bool
	cfg                config
	cfgPath            = configPath()
	soundOn            atomic.Bool
	soundVolume        atomic.Int32
	playQueue          = make(chan struct{}, 1)
	jobs               = make(chan job)
	keyIsDown          [256]bool // touched only by the hook, on the main thread
	hotkeySwapOK       bool
	hotkeyTranslatorOK bool
)

func main() {
	// Hooks, hotkeys and the window all belong to the thread that made them.
	runtime.LockOSThread()

	name := utf16("Local\\ThaiKeyHelper")
	if _, _, e := pCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(name))); e == syscall.Errno(183) { // ERROR_ALREADY_EXISTS
		messageBox("โปรแกรมทำงานอยู่แล้ว ดูไอคอนที่มุมขวาล่างของจอ (ข้างนาฬิกา)")
		return
	}

	var cfgErr error
	cfg, cfgErr = loadConfig(cfgPath)
	if cfgErr == nil {
		saveConfig(cfgPath, cfg)
	}
	soundOn.Store(cfg.Sound)
	soundVolume.Store(int32(cfg.Volume))
	setAutostart(cfg.Autostart)

	iconThai, iconEng = loadIcon(pngThai), loadIcon(pngEnglish)
	mainWnd = createWindow()
	hook, _, _ := pSetWindowsHookEx.Call(13, syscall.NewCallback(keyboardHook), moduleHandle(), 0) // WH_KEYBOARD_LL
	if mainWnd == 0 || hook == 0 {
		messageBox("เริ่มโปรแกรมไม่สำเร็จ: ดักการกดแป้นพิมพ์ไม่ได้")
		return
	}
	go playSounds()
	go runJobs()

	shownThai = foregroundIsThai()
	addTrayIcon()
	hotkeySwapOK = registerHotkey(idSwap, cfg.SwapHotkey)
	hotkeyTranslatorOK = registerHotkey(idTranslate, cfg.TranslateHotkey)
	switch {
	case cfgErr != nil:
		notify("ไฟล์ตั้งค่าอ่านไม่ได้ จึงใช้ค่าเริ่มต้นไปก่อน")
	case !hotkeySwapOK || !hotkeyTranslatorOK:
		bad := cfg.SwapHotkey
		if hotkeySwapOK {
			bad = cfg.TranslateHotkey
		}
		notify("ใช้ปุ่มลัด " + bad + " ไม่ได้ (โปรแกรมอื่นใช้อยู่ หรือเขียนไม่ถูกต้อง) คลิกขวาที่ไอคอนเพื่อเปลี่ยน")
	}
	pSetTimer.Call(mainWnd, 1, 200, 0)

	var m msg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
	pUnhookWindowsHookEx.Call(hook)
}

func registerHotkey(id uintptr, s string) bool {
	mods, vk, err := parseHotkey(s)
	if err != nil {
		return false
	}
	r, _, _ := pRegisterHotKey.Call(mainWnd, id, uintptr(mods|0x4000), uintptr(vk)) // MOD_NOREPEAT
	return r != 0
}

func createWindow() uintptr {
	class := utf16("ThaiKeyHelperWindow")
	wc := wndClassEx{wndProc: syscall.NewCallback(windowProc), instance: moduleHandle(), className: class}
	wc.size = uint32(unsafe.Sizeof(wc))
	pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	r, _, _ := pRegisterWindowMessage.Call(uintptr(unsafe.Pointer(utf16("TaskbarCreated"))))
	taskbarCreated = uint32(r)
	h, _, _ := pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(utf16(appTitle))), 0, 0, 0, 0, 0, 0, 0, moduleHandle(), 0)
	return h
}

func windowProc(hwnd, message, wParam, lParam uintptr) uintptr {
	switch uint32(message) {
	case wmHotkey:
		select {
		case jobs <- job{int(wParam), uint32(lParam >> 16 & 0xffff)}:
		default: // still busy with the previous one
		}
		return 0
	case wmTimer:
		if thai := foregroundIsThai(); thai != shownThai || !trayAdded {
			shownThai = thai
			if trayAdded {
				updateTrayIcon()
			} else {
				addTrayIcon()
			}
		}
		return 0
	case wmTray:
		if e := uint32(lParam) & 0xffff; e == 0x0205 || e == 0x0202 { // right or left button up
			showMenu()
		}
		return 0
	case wmDestroy:
		removeTrayIcon()
		pPostQuitMessage.Call(0)
		return 0
	case taskbarCreated:
		addTrayIcon() // Explorer restarted, or finished starting after us
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, message, wParam, lParam)
	return r
}

// keyboardHook only decides whether to click. Keys are never stored or sent anywhere.
func keyboardHook(code, wParam, lParam uintptr) uintptr {
	if int32(code) >= 0 {
		k := *(**kbdHook)(unsafe.Pointer(&lParam))
		if k.extra != ownInput && k.vk < 256 {
			down := wParam == wmKeydown || wParam == wmSyskeydown
			first := down && !keyIsDown[k.vk]
			keyIsDown[k.vk] = down
			if first && soundOn.Load() && isCharacterKey(k.vk) && !shortcutHeld() && foregroundIsThai() {
				queueSound()
			}
		}
	}
	r, _, _ := pCallNextHookEx.Call(0, code, wParam, lParam)
	return r
}

func isCharacterKey(vk uint32) bool {
	return vk >= '0' && vk <= '9' || vk >= 'A' && vk <= 'Z' ||
		// Punctuation keys, minus 0xC0 (grave accent): most Thai setups use it to switch language.
		vk >= 0xBA && vk <= 0xBF || vk >= 0xDB && vk <= 0xDE || vk == 0xE2
}

func shortcutHeld() bool {
	return keyHeld(vkControl) || keyHeld(vkMenu) || keyHeld(vkLWin) || keyHeld(vkRWin)
}

func keyHeld(vk uintptr) bool {
	r, _, _ := pGetAsyncKeyState.Call(vk)
	return r&0x8000 != 0
}

// foregroundIsThai looks at the thread of the focused control, because in
// Store apps the outer window belongs to a different process.
func foregroundIsThai() bool {
	gi := guiThreadInfo{}
	gi.size = uint32(unsafe.Sizeof(gi))
	pGetGUIThreadInfo.Call(0, uintptr(unsafe.Pointer(&gi)))
	hwnd := gi.focus
	if hwnd == 0 {
		hwnd, _, _ = pGetForegroundWindow.Call()
	}
	if hwnd == 0 {
		return false
	}
	tid, _, _ := pGetWindowThreadProcessId.Call(hwnd, 0)
	hkl, _, _ := pGetKeyboardLayout.Call(tid)
	return hkl&0x3ff == 0x1e // LANG_THAI
}

func queueSound() {
	select {
	case playQueue <- struct{}{}:
	default:
	}
}

func playSounds() {
	for range playQueue {
		wav := clicks[soundVolume.Load()]
		pPlaySound.Call(uintptr(unsafe.Pointer(&wav[0])), 0, 0x1|0x2|0x4) // ASYNC | NODEFAULT | MEMORY
	}
}

// --- tray ---

func trayData() notifyIconData {
	d := notifyIconData{hwnd: mainWnd, id: 1, flags: 1 | 2 | 4, callback: wmTray, icon: iconEng}
	d.size = uint32(unsafe.Sizeof(d))
	tip := "กำลังใช้แป้นพิมพ์: อังกฤษ/อื่นๆ"
	if shownThai {
		d.icon, tip = iconThai, "กำลังใช้แป้นพิมพ์: ไทย"
	}
	copyUTF16(d.tip[:], tip)
	return d
}

func addTrayIcon() {
	d := trayData()
	r, _, _ := pShellNotifyIcon.Call(0, uintptr(unsafe.Pointer(&d)))
	trayAdded = r != 0
}

func updateTrayIcon() {
	d := trayData()
	if r, _, _ := pShellNotifyIcon.Call(1, uintptr(unsafe.Pointer(&d))); r == 0 {
		trayAdded = false
	}
}

func removeTrayIcon() {
	d := notifyIconData{hwnd: mainWnd, id: 1}
	d.size = uint32(unsafe.Sizeof(d))
	pShellNotifyIcon.Call(2, uintptr(unsafe.Pointer(&d)))
}

func notify(text string) {
	d := notifyIconData{hwnd: mainWnd, id: 1, flags: 0x10, infoFlags: 1 | 0x10} // NIIF_INFO | NIIF_NOSOUND
	d.size = uint32(unsafe.Sizeof(d))
	copyUTF16(d.infoTitle[:], appTitle)
	copyUTF16(d.info[:], text)
	pShellNotifyIcon.Call(1, uintptr(unsafe.Pointer(&d)))
}

func showMenu() {
	const (
		grayed, checked, popup, separator = 0x1, 0x8, 0x10, 0x800
	)
	check := func(b bool) uintptr {
		if b {
			return checked
		}
		return 0
	}
	hotkeyLabel := func(what, key string, ok bool) string {
		if !ok {
			key += " (ใช้ไม่ได้)"
		}
		return what + ": " + key
	}
	menu, _, _ := pCreatePopupMenu.Call()
	vol, _, _ := pCreatePopupMenu.Call()
	add := func(m, flags, id uintptr, text string) {
		pAppendMenu.Call(m, flags, id, uintptr(unsafe.Pointer(utf16(text))))
	}
	for i, s := range []string{"เบามาก", "เบา", "ปานกลาง"} {
		add(vol, check(cfg.Volume == i), uintptr(menuVolume+i), s)
	}
	add(menu, grayed, 0, hotkeyLabel("กลับคำผิดแป้น", cfg.SwapHotkey, hotkeySwapOK))
	add(menu, grayed, 0, hotkeyLabel("แปลภาษา", cfg.TranslateHotkey, hotkeyTranslatorOK))
	add(menu, separator, 0, "")
	add(menu, check(cfg.Sound), menuSound, "เสียงเมื่อพิมพ์ภาษาไทย")
	add(menu, popup, vol, "ความดัง")
	add(menu, check(cfg.Autostart), menuAutostart, "เปิดพร้อม Windows")
	add(menu, 0, menuConfig, "เปลี่ยนปุ่มลัด...")
	add(menu, separator, 0, "")
	add(menu, 0, menuExit, "ออกจากโปรแกรม")

	var p point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	pSetForegroundWindow.Call(mainWnd) // otherwise the menu does not close on an outside click
	id, _, _ := pTrackPopupMenu.Call(menu, 0x0100|0x0002, uintptr(p.x), uintptr(p.y), 0, mainWnd, 0)
	pDestroyMenu.Call(menu)

	switch {
	case id == menuSound:
		cfg.Sound = !cfg.Sound
		soundOn.Store(cfg.Sound)
	case id >= menuVolume && id <= menuVolume+2:
		cfg.Volume = int(id - menuVolume)
		soundVolume.Store(int32(cfg.Volume))
		queueSound()
	case id == menuAutostart:
		cfg.Autostart = !cfg.Autostart
		setAutostart(cfg.Autostart)
	case id == menuConfig:
		if err := exec.Command("notepad.exe", cfgPath).Start(); err == nil {
			notify("แก้ค่า swap_hotkey / translate_hotkey แล้วบันทึก จากนั้นปิดและเปิดโปรแกรมใหม่")
		}
		return
	case id == menuExit:
		pDestroyWindow.Call(mainWnd)
		return
	default:
		return
	}
	// Keep hotkeys that were edited in the file while we were running.
	out := cfg
	disk, err := loadConfig(cfgPath)
	if err == nil {
		out.SwapHotkey, out.TranslateHotkey = disk.SwapHotkey, disk.TranslateHotkey
	}
	if err := saveConfig(cfgPath, out); err != nil {
		notify("บันทึกการตั้งค่าไม่สำเร็จ")
	}
}

// setAutostart writes the per-user Run entry; it also follows the exe if it was moved.
func setAutostart(on bool) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	var key uintptr
	const hkcu, setValue = 0x80000001, 0x2
	if r, _, _ := pRegCreateKeyEx.Call(hkcu, uintptr(unsafe.Pointer(utf16(`Software\Microsoft\Windows\CurrentVersion\Run`))),
		0, 0, 0, setValue, 0, uintptr(unsafe.Pointer(&key)), 0); r != 0 {
		return
	}
	defer pRegCloseKey.Call(key)
	name := utf16("ThaiKeyHelper")
	if !on {
		pRegDeleteValue.Call(key, uintptr(unsafe.Pointer(name)))
		return
	}
	v, _ := syscall.UTF16FromString(fmt.Sprintf(`"%s"`, exe))
	pRegSetValueEx.Call(key, uintptr(unsafe.Pointer(name)), 0, 1, uintptr(unsafe.Pointer(&v[0])), uintptr(len(v)*2)) // REG_SZ
}
