package main

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gomodule/redigo/redis"
)

func TestDomainSearch(t *testing.T) {
	s := testStore(t)
	now := time.Now().Unix()
	founder(t, s, "writer")
	_, err := s.do("ZADD", s.prefix+"subs", now, "music")
	must(t, err)
	for _, it := range []*item{
		{content: content{Title: "Older", URL: "https://WWW.Example.org.:8443/a"}},
		{Sub: "music", content: content{Title: "Newer", URL: "http://example.org/b"}},
		{content: content{Title: "From example.org", Text: "Read https://example.org/"}},
		{Root: 3, Parent: 3, content: content{Text: "https://example.org/comment"}},
		{content: content{Title: "Elsewhere", URL: "https://notexample.org/example.org?q=https://example.org/"}},
		{content: content{Title: "Suffix", URL: "https://example.org.other.test/"}},
		{content: content{Title: "Blog", URL: "https://blog.example.org/"}},
	} {
		_, err := s.insert(it, "writer", "", "", now)
		must(t, err)
	}
	a, err := newApp(s, "https://example.test")
	must(t, err)
	search := func(query string, status int) string {
		t.Helper()
		return getPage(t, a, "/search?q="+url.QueryEscape(query), status, nil).Body.String()
	}
	for _, query := range []string{"from:example.org", " FROM:WWW.Example.ORG. "} {
		html := search(query, 200)
		first, second := strings.Index(html, ">Newer</a>"), strings.Index(html, ">Older</a>")
		if first < 0 || second < first || strings.Count(html, `class="headline"`) != 2 {
			t.Fatalf("%q should return only the two matching URL hosts in publication order", query)
		}
	}
	if !strings.Contains(search("from:blog.example.org", 200), ">Blog</a>") ||
		!strings.Contains(search("from:missing.test", 200), "No recent stories") ||
		!strings.Contains(search("from", 200), ">From example.org</a>") {
		t.Fatal("subdomain, empty result or ordinary title search failed")
	}
	for _, q := range []string{"from:", "from:example.org/path", "from:example.org extra", "from:https://example.org", "from:a..org"} {
		search(q, 400)
	}
}

func TestDomainSearchPagination(t *testing.T) {
	s := testStore(t)
	now := time.Now().Unix()
	founder(t, s, "writer")
	for i := 1; i <= feedSize+1; i++ {
		n := num(int64(i))
		_, err := s.insert(&item{content: content{Title: "Story " + n, URL: "https://example.org/" + n}}, "writer", "", "", now)
		must(t, err)
	}
	a, err := newApp(s, "https://example.test")
	must(t, err)
	first := getPage(t, a, "/search?q=from:example.org", 200, nil).Body.String()
	second := getPage(t, a, "/search?page=2&q=from%3Aexample.org", 200, nil).Body.String()
	if !strings.Contains(first, `href="/search?page=2&amp;q=from%3Aexample.org"`) ||
		strings.Contains(first, ">Story 1</a>") || !strings.Contains(second, ">Story 1</a>") {
		t.Fatal("the domain filter should carry over to the next page")
	}
}

func TestDomainUpgrade(t *testing.T) {
	s, err := openStore("range:", testRedis(t), "2="+testRedis(t))
	must(t, err)
	t.Cleanup(s.close)
	now := time.Now().Unix()
	founder(t, s, "writer")
	founder(t, s, "editor")
	key := s.prefix + "domain:example.org"
	// Simulate older posts on two shards, with a gap in allocated IDs.
	for _, id := range []int64{1, 260} {
		_, err = s.do("SET", s.prefix+"seq", id-1)
		must(t, err)
		it := &item{content: content{Title: "Old", URL: "https://www.example.org/" + num(id)}}
		_, err = s.insert(it, "writer", "", "", now)
		must(t, err)
		_, err = s.do("HDEL", s.prefix+"i:"+num(id), "domain")
		must(t, err)
	}
	_, err = s.do("DEL", key)
	must(t, err)
	must(t, s.upgradeDomains())
	must(t, s.upgradeDomains())
	ids, err := redis.Int64s(s.do("ZREVRANGE", key, 0, -1))
	must(t, err)
	if len(ids) != 2 || ids[0] != 260 || ids[1] != 1 {
		t.Fatalf("unexpected domain index after upgrade: %v", ids)
	}
	_, err = s.run(moderate, "remove", now, "editor", 260, "old")
	must(t, err)
	count, err := redis.Int(s.do("ZCARD", key))
	must(t, err)
	if count != 1 {
		t.Fatal("moderator removal should also unlist an upgraded story")
	}
}
