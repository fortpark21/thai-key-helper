package main

import "strings"

// US QWERTY <-> Thai Kedmanee, aligned key by key (unshifted rows, then shifted rows).
const (
	enKeys = "`1234567890-=" + `qwertyuiop[]\` + "asdfghjkl;'" + "zxcvbnm,./" +
		"~!@#$%^&*()_+" + "QWERTYUIOP{}|" + `ASDFGHJKL:"` + "ZXCVBNM<>?"
	thKeys = "_ๅ/-ภถ\u0e38\u0e36คตจขช" + "ๆไ\u0e33พะ\u0e31\u0e35รนยบลฃ" + "ฟหกดเ\u0e49\u0e48าสวง" + "ผปแอ\u0e34\u0e37ทมใฝ" +
		"%+๑๒๓๔\u0e39฿๕๖๗๘๙" + "๐\"ฎฑธ\u0e4d\u0e4aณฯญฐ,ฅ" + "ฤฆฏโฌ\u0e47\u0e4bษศซ." + "()ฉฮ\u0e3a\u0e4c?ฒฬฦ"
)

var enToTh, thToEn = buildMaps()

func buildMaps() (a, b map[rune]rune) {
	en, th := []rune(enKeys), []rune(thKeys)
	if len(en) != len(th) {
		panic("layout tables differ in length")
	}
	a, b = map[rune]rune{}, map[rune]rune{}
	for i := range en {
		a[en[i]], b[th[i]] = th[i], en[i]
	}
	return
}

// mostlyThai reports whether text has more Thai characters than Latin letters.
func mostlyThai(s string) bool {
	th, en := 0, 0
	for _, r := range s {
		switch {
		case r >= 0x0E00 && r <= 0x0E7F:
			th++
		case r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z':
			en++
		}
	}
	return th > en
}

// swapLayout re-types s as if the other keyboard layout had been active.
func swapLayout(s string) string {
	m := enToTh
	if mostlyThai(s) {
		m = thToEn
	}
	return strings.Map(func(r rune) rune {
		if x, ok := m[r]; ok {
			return x
		}
		return r
	}, s)
}
