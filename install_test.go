package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"strings"
	"testing"
)

func TestInstallAssets(t *testing.T) {
	a, err := newApp(testStore(t), "https://example.test")
	must(t, err)
	home := getPage(t, a, "/", 200, nil)
	if !strings.Contains(home.Header().Get("Content-Security-Policy"), "manifest-src 'self'") ||
		!strings.Contains(home.Body.String(), `rel="manifest" href="/static/site.webmanifest"`) {
		t.Fatal("missing or blocked manifest")
	}
	w := getPage(t, a, "/static/site.webmanifest", 200, nil)
	if w.Header().Get("Content-Type") != "application/manifest+json" {
		t.Fatal("manifest MIME type")
	}
	var m struct {
		ID, Scope, Display string
		Start              string `json:"start_url"`
		Icons              []struct{ Src, Sizes, Purpose string }
		Shortcuts          []struct{ URL string }
	}
	must(t, json.Unmarshal(w.Body.Bytes(), &m))
	if m.ID != "/" || m.Scope != "/" || m.Start != "/" || m.Display != "standalone" || len(m.Shortcuts) != 4 {
		t.Fatal("unexpected manifest")
	}
	if !strings.Contains(home.Body.String(), `rel="apple-touch-icon" sizes="180x180" href="/apple-touch-icon.png"`) {
		t.Fatal("missing root Apple touch icon")
	}
	sizes := map[string]int{"/apple-touch-icon.png": 180, "/static/apple-touch-icon.png": 180, "/static/rss.png": 96}
	for _, icon := range m.Icons {
		n := 512
		if icon.Src == "/static/icon-192.png" {
			n = 192
		}
		if icon.Sizes != fmt.Sprintf("%dx%d", n, n) {
			t.Fatal(icon)
		}
		sizes[icon.Src] = n
	}
	if len(sizes) != 7 {
		t.Fatal("missing icons")
	}
	for path, size := range sizes {
		res := getPage(t, a, path, 200, nil)
		cfg, err := png.DecodeConfig(bytes.NewReader(res.Body.Bytes()))
		must(t, err)
		if cfg.Width != size || cfg.Height != size || res.Header().Get("Content-Type") != "image/png" {
			t.Fatal(path)
		}
	}
	getPage(t, a, "/favicon.ico", 200, nil)
	getPage(t, a, "/static/favicon.svg", 200, nil)
}
