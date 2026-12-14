package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestServerInfo(t *testing.T) {
	s, now, key := moderatorFixture(t)
	adminKey := founder(t, s, "secondadmin")
	a, err := newApp(s, "https://example.test")
	must(t, err)
	login := func(name, key string) *http.Cookie {
		q := authorRequest(t, s, name, now)
		must(t, q.login(name, key))
		return q.w.(*httptest.ResponseRecorder).Result().Cookies()[0]
	}
	check := func(cookie *http.Cookie, allowed bool) {
		t.Helper()
		html := getPage(t, a, "/", 200, cookie).Body.String()
		if strings.Contains(html, `href="/server">Server info`) != allowed {
			t.Fatal("footer link disagrees with permission")
		}
		if !allowed {
			getPage(t, a, "/server", 404, cookie)
			return
		}
		before := a.cache.report().Total
		w := getPage(t, a, "/server", 200, cookie)
		if a.cache.report().Total != before || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal("server page touched the public cache")
		}
		for _, text := range []string{"<h1>Server info</h1>", `content="noindex"`, "<dt>Users</dt><dd>7</dd>", "<dt>Communities</dt><dd>2</dd>", before.Rate(), "Load average", "Primary Redis"} {
			if !strings.Contains(w.Body.String(), text) {
				t.Errorf("server info missing %q", text)
			}
		}
	}
	check(nil, false)
	admin := login("secondadmin", adminKey)
	check(admin, true)
	member := login("david", key)
	check(member, false)
	// Moderation of the community named /home gives no access to Home.
	_, err = s.adminDecision("nominate", now, "alice", "home", "david", 0)
	must(t, err)
	_, err = s.adminDecision("approve", now, "bruno", "home", "david", 1)
	must(t, err)
	check(member, false)
	_, err = s.adminDecision("nominate", now, "operator", "", "david", 0)
	must(t, err)
	check(member, false)
	_, err = s.adminDecision("approve", now, "secondadmin", "", "david", 1)
	must(t, err)
	check(member, true)
	_, err = s.adminDecision("remove", now, "operator", "", "david", 2)
	must(t, err)
	check(member, true)
	_, err = s.adminDecision("approve", now, "secondadmin", "", "david", 3)
	must(t, err)
	check(member, false)
	check(nil, false)
}

func TestServerInfoMemory(t *testing.T) {
	s := testStore(t)
	var info serverInfo
	must(t, s.serverCounts(&info))
	// The same suite runs under restricted ACLs without MEMORY STATS.
	_, err := s.do("MEMORY", "STATS")
	if (info.Memory != nil) != (err == nil) {
		t.Fatal("incorrect memory availability")
	}
	if info.Memory != nil && (info.Memory.Used == "" || info.Memory.Peak == "" || info.Memory.Dataset == "") {
		t.Fatal("incomplete memory statistics")
	}
	if readMemory([]any{"total.allocated", int64(100)}) != nil {
		t.Fatal("partial result presented as a full snapshot")
	}
}

func TestServerInfoHitRate(t *testing.T) {
	pc := pageCache{
		listings:    cacheStats{Hits: 9, Cold: 1},
		discussions: cacheStats{Expired: 3, Changed: 5},
	}
	r := pc.report()
	if r.Rows[0].Rate() != "90.0%" || r.Rows[1].Rate() != "0.0%" || r.Rows[2].Rate() != "—" ||
		r.Total.Rate() != "50.0%" || r.Total.Requests() != 18 {
		t.Fatal("wrong weighted hit rate", r)
	}
}
