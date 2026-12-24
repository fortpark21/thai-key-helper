package main

import (
	"errors"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

const (
	vkControl = 0x11
	vkMenu    = 0x12
	vkShift   = 0x10
	vkLWin    = 0x5B
	vkRWin    = 0x5C

	cfUnicodeText = 13

	// ownInput marks the keystrokes we generate, so the hook stays silent for them.
	ownInput = 0x544B4831
)

// job is one hotkey press; vk is the hotkey's main key.
type job struct {
	id int
	vk uint32
}

// runJobs replaces the selected text, one hotkey press at a time.
func runJobs() {
	runtime.LockOSThread() // an open clipboard belongs to one thread
	for j := range jobs {
		var err error
		if j.id == idSwap {
			err = replaceSelection(j.vk, func(s string) (string, error) { return swapLayout(s), nil })
		} else {
			err = replaceSelection(j.vk, translate)
		}
		if err != nil {
			notify(err.Error())
		}
	}
}

func replaceSelection(hotkey uint32, convert func(string) (string, error)) error {
	// While Alt is still down, tap an unassigned key so its release does not open the app's menu.
	sendKeys(0xE8)
	if !waitForRelease(hotkey, 3*time.Second) {
		return errors.New("กรุณาปล่อยปุ่มลัด แล้วลองใหม่")
	}
	target, _, _ := pGetForegroundWindow.Call()

	saved, err := snapshotClipboard()
	if err != nil {
		return err
	}
	// Empty it first, so whatever text shows up next can only be the selection, never old content.
	if err := writeClipboard(nil); err != nil {
		return err
	}
	text := copySelection()
	if text == "" {
		writeClipboard(saved)
		return errors.New("ไม่พบข้อความที่เลือก กรุณาครอบข้อความก่อน")
	}

	out, err := convert(text)
	if err != nil {
		writeClipboard(saved)
		return err
	}
	if now, _, _ := pGetForegroundWindow.Call(); now != target {
		if err := writeClipboard(textItems(out)); err != nil {
			return err
		}
		return errors.New("หน้าต่างเปลี่ยนไปแล้ว จึงเก็บผลไว้ในคลิปบอร์ด กด Ctrl+V เพื่อวางเอง")
	}
	if err := writeClipboard(textItems(out)); err != nil {
		writeClipboard(saved)
		return err
	}
	if !waitForRelease(hotkey, 3*time.Second) {
		return errors.New("ผลอยู่ในคลิปบอร์ดแล้ว กด Ctrl+V เพื่อวางเอง")
	}
	sendKeys(vkControl, 'V')
	time.Sleep(700 * time.Millisecond)                              // slow apps read the clipboard late
	if owner, _, _ := pGetClipboardOwner.Call(); owner == mainWnd { // else someone copied something new
		writeClipboard(saved)
	}
	return nil
}

// copySelection presses Ctrl+C and waits for text to arrive. It tries twice, because
// a copy fails silently if another program has the clipboard open at that moment.
func copySelection() string {
	for try := 0; try < 2; try++ {
		sendKeys(vkControl, 'C')
		for deadline := time.Now().Add(600 * time.Millisecond); time.Now().Before(deadline); time.Sleep(15 * time.Millisecond) {
			if r, _, _ := pIsClipboardFormatAvailable.Call(cfUnicodeText); r != 0 {
				time.Sleep(30 * time.Millisecond) // let the app finish adding its formats
				if text, err := readClipboardText(); err == nil && text != "" {
					return text
				}
			}
		}
	}
	return ""
}

// waitForRelease waits until the hotkey and all modifiers are up, so they do not mix with our keys.
func waitForRelease(hotkey uint32, limit time.Duration) bool {
	for deadline := time.Now().Add(limit); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if !shortcutHeld() && !keyHeld(vkShift) && !keyHeld(uintptr(hotkey)) {
			return true
		}
	}
	return false
}

// sendKeys presses the keys in order and releases them in reverse.
func sendKeys(vks ...uint16) {
	var in []keyInput
	key := func(vk uint16, flags uint32) {
		scan, _, _ := pMapVirtualKey.Call(uintptr(vk), 0)
		in = append(in, keyInput{typ: 1, vk: vk, scan: uint16(scan), flags: flags, extra: ownInput})
	}
	for _, vk := range vks {
		key(vk, 0)
	}
	for i := len(vks) - 1; i >= 0; i-- {
		key(vks[i], 2) // KEYEVENTF_KEYUP
	}
	pSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
}

// --- clipboard ---

type clipItem struct {
	format uintptr
	data   []byte
}

func openClipboard() error {
	for i := 0; i < 40; i++ {
		if r, _, _ := pOpenClipboard.Call(mainWnd); r != 0 {
			return nil
		}
		time.Sleep(15 * time.Millisecond)
	}
	return errors.New("คลิปบอร์ดถูกโปรแกรมอื่นใช้อยู่ ลองใหม่อีกครั้ง")
}

// snapshotClipboard copies every memory-backed format, so images and rich text survive too.
func snapshotClipboard() ([]clipItem, error) {
	if err := openClipboard(); err != nil {
		return nil, err
	}
	defer pCloseClipboard.Call()
	var items []clipItem
	for f, _, _ := pEnumClipboardFormats.Call(0); f != 0; f, _, _ = pEnumClipboardFormats.Call(f) {
		switch {
		case f == 2, f == 3, f == 9, f == 14, f >= 0x80 && f <= 0x8E, f >= 0x200 && f <= 0x3FF:
			continue // GDI handles and private formats; Windows rebuilds bitmaps from CF_DIB
		}
		if h, _, _ := pGetClipboardData.Call(f); h != 0 {
			if b := readGlobal(h); b != nil {
				items = append(items, clipItem{f, b})
			}
		}
	}
	return items, nil
}

func readClipboardText() (string, error) {
	if err := openClipboard(); err != nil {
		return "", err
	}
	defer pCloseClipboard.Call()
	h, _, _ := pGetClipboardData.Call(cfUnicodeText)
	b := readGlobal(h)
	if len(b) < 2 {
		return "", nil
	}
	return syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&b[0])), len(b)/2)), nil
}

// textItems is text plus the marker that keeps it out of the Win+V history.
func textItems(s string) []clipItem {
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return nil
	}
	b := append([]byte(nil), unsafe.Slice((*byte)(unsafe.Pointer(&u[0])), len(u)*2)...)
	items := []clipItem{{cfUnicodeText, b}}
	if f, _, _ := pRegisterClipboardFormat.Call(uintptr(unsafe.Pointer(utf16("ExcludeClipboardContentFromMonitorProcessing")))); f != 0 {
		items = append(items, clipItem{f, []byte{0}})
	}
	return items
}

func writeClipboard(items []clipItem) error {
	if err := openClipboard(); err != nil {
		return err
	}
	defer pCloseClipboard.Call()
	pEmptyClipboard.Call()
	for i, it := range items {
		h, _, _ := pGlobalAlloc.Call(0x2, uintptr(len(it.data))) // GMEM_MOVEABLE
		if h == 0 {
			return errors.New("หน่วยความจำไม่พอ")
		}
		p, _, _ := pGlobalLock.Call(h)
		if p == 0 {
			pGlobalFree.Call(h)
			return errors.New("เขียนคลิปบอร์ดไม่ได้")
		}
		copy(unsafe.Slice(*(**byte)(unsafe.Pointer(&p)), len(it.data)), it.data)
		pGlobalUnlock.Call(h)
		if r, _, _ := pSetClipboardData.Call(it.format, h); r == 0 {
			pGlobalFree.Call(h) // on success the system owns it
			if i == 0 {
				return errors.New("เขียนคลิปบอร์ดไม่ได้")
			}
		}
	}
	return nil
}

func readGlobal(h uintptr) []byte {
	if h == 0 {
		return nil
	}
	n, _, _ := pGlobalSize.Call(h)
	if n == 0 {
		return nil
	}
	p, _, _ := pGlobalLock.Call(h)
	if p == 0 {
		return nil
	}
	defer pGlobalUnlock.Call(h)
	return append([]byte(nil), unsafe.Slice(*(**byte)(unsafe.Pointer(&p)), n)...)
}
