package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maxTranslateRunes = 5000

var (
	translateURL = "https://translate.googleapis.com/translate_a/single"
	httpClient   = &http.Client{Timeout: 12 * time.Second}
)

// translate converts Thai to English, or anything else to Thai.
func translate(s string) (string, error) {
	if len([]rune(s)) > maxTranslateRunes {
		return "", fmt.Errorf("ข้อความยาวเกิน %d ตัวอักษร", maxTranslateRunes)
	}
	crlf := strings.Contains(s, "\r\n")
	core := strings.TrimSpace(s)
	if core == "" {
		return s, nil
	}
	// The service drops outer whitespace, so keep it aside.
	start := strings.Index(s, core)
	lead, trail := s[:start], s[start+len(core):]

	from, to := "auto", "th"
	if mostlyThai(core) {
		from, to = "th", "en"
	}
	form := url.Values{"client": {"gtx"}, "sl": {from}, "tl": {to}, "dt": {"t"},
		"q": {strings.ReplaceAll(core, "\r\n", "\n")}}
	resp, err := httpClient.PostForm(translateURL, form)
	if err != nil {
		return "", errors.New("เชื่อมต่อบริการแปลไม่ได้ กรุณาตรวจสอบอินเทอร์เน็ต")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("บริการแปลตอบกลับผิดพลาด (%d) ลองใหม่อีกครั้งภายหลัง", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", errors.New("รับผลการแปลไม่สำเร็จ")
	}
	out, err := parseTranslation(body)
	if err != nil {
		return "", err
	}
	if crlf {
		out = strings.ReplaceAll(strings.ReplaceAll(out, "\r\n", "\n"), "\n", "\r\n")
	}
	return lead + out + trail, nil
}

// parseTranslation joins the sentence segments in [[["translated","source",...],...],...].
func parseTranslation(body []byte) (string, error) {
	bad := errors.New("อ่านผลการแปลไม่ได้")
	var root []any
	if json.Unmarshal(body, &root) != nil || len(root) == 0 {
		return "", bad
	}
	segs, _ := root[0].([]any)
	var b strings.Builder
	for _, x := range segs {
		if seg, ok := x.([]any); ok && len(seg) > 0 {
			if t, ok := seg[0].(string); ok {
				b.WriteString(t)
			}
		}
	}
	if b.Len() == 0 {
		return "", bad
	}
	return b.String(), nil
}
