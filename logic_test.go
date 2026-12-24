package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestSwapLayout(t *testing.T) {
	for _, c := range [][2]string{
		{"l;ylfu", "สวัสดี"}, {"สวัสดี", "l;ylfu"},
		{"้ำสสน ไนพสก", "hello world"}, {"hello world", "้ำสสน ไนพสก"},
		{"ghk", "เ้า"}, {"้ำสสน\r\nไนพสก", "hello\r\nworld"}, {"", ""},
		{"็ำสสน 😀", "Hello 😀"},
	} {
		if got := swapLayout(c[0]); got != c[1] {
			t.Errorf("swap(%q)=%q want %q", c[0], got, c[1])
		}
	}
}

func TestLayoutIsOneToOne(t *testing.T) {
	if len(enToTh) != 94 || len(thToEn) != 94 {
		t.Fatalf("got %d/%d keys, want 94", len(enToTh), len(thToEn))
	}
	for e, th := range enToTh {
		if thToEn[th] != e {
			t.Errorf("%q does not round-trip", e)
		}
	}
}

func TestParseHotkey(t *testing.T) {
	for s, want := range map[string][2]uint32{"Alt+L": {1, 'L'}, "ctrl + shift + f9": {6, 0x78}, "F8": {0, 0x77}} {
		m, v, err := parseHotkey(s)
		if err != nil || m != want[0] || v != want[1] {
			t.Errorf("%s => %d %d %v", s, m, v, err)
		}
	}
	for _, s := range []string{"", "L", "Shift+L", "Alt", "Alt+L+P", "Alt+F99", "Alt+ก"} {
		if _, _, err := parseHotkey(s); err == nil {
			t.Errorf("%q accepted", s)
		}
	}
}

func TestConfigRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x", "c.json")
	if c, err := loadConfig(p); err != nil || c != defaultConfig() {
		t.Fatal(c, err)
	}
	want := defaultConfig()
	want.Sound, want.SwapHotkey = false, "Ctrl+Alt+K"
	if err := saveConfig(p, want); err != nil {
		t.Fatal(err)
	}
	if c, err := loadConfig(p); err != nil || c != want {
		t.Fatal(c, err)
	}
}

func TestTranslateRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("tl") != "en" || r.FormValue("q") != "ก\nข" {
			t.Errorf("bad form %v", r.Form)
		}
		w.Write([]byte(`[[["A\n","ก\n"],["B","ข"]],null,"th"]`))
	}))
	defer srv.Close()
	old := translateURL
	translateURL = srv.URL
	defer func() { translateURL = old }()
	if got, err := translate("  ก\r\nข\r\n"); err != nil || got != "  A\r\nB\r\n" {
		t.Errorf("%q %v", got, err)
	}
}
