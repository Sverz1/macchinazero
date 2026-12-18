package main

import (
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSubmitPrefill(t *testing.T) {
	got := prefillContent(url.Values{
		"title": {"  A title\nwith line\t "},
		"url":   {" https://example.test/a "},
	})
	if got == nil || got.Title != "A title with line" || got.URL != "https://example.test/a" {
		t.Fatalf("unexpected prefill: %#v", got)
	}
	if got := prefillContent(url.Values{}); got != nil {
		t.Fatalf("empty query should not prefill: %#v", got)
	}
	long := strings.Repeat("x", 200)
	got = prefillContent(url.Values{"title": {long}})
	if got == nil || utf8.RuneCountInString(got.Title) != 140 {
		t.Fatalf("title should be capped at 140 runes: %#v", got)
	}
	got = prefillContent(url.Values{"url": {"https://example.test/" + strings.Repeat("a", 3000)}})
	if got == nil || len(got.URL) != 2048 {
		t.Fatalf("url should be capped at 2048 bytes: %d", len(got.URL))
	}
}
