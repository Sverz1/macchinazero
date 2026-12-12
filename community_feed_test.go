package main

import (
	"strings"
	"testing"

	"github.com/gomodule/redigo/redis"
)

func TestCommunityComments(t *testing.T) {
	s, now, _ := moderatorFixture(t)
	q := authorRequest(t, s, "operator", now)
	add := func(it *item) {
		t.Helper()
		_, err := s.insert(it, "operator", "", "", now)
		must(t, err)
	}
	story := &item{Sub: "music", content: content{Title: "Original"}}
	target := &item{Sub: "home", content: content{Title: "Duplicate"}}
	add(story)
	add(target)
	add(&item{Root: target.ID, Parent: target.ID, content: content{Text: "Other discussion"}})
	var reply *item
	for range 129 {
		reply = &item{Root: story.ID, Parent: story.ID, content: content{Text: "In the community"}}
		add(reply)
	}
	check := func(sub string, count int) {
		t.Helper()
		n, err := redis.Int(s.do("ZCARD", s.prefix+"comments:"+sub))
		must(t, err)
		if n != count {
			t.Fatalf("%s comments = %d, want %d", sub, n, count)
		}
	}
	check("music", 129)
	// Simulate an existing site, including a restart during the backfill.
	_, err := s.do("DEL", s.prefix+"comments:music", s.prefix+"comments:home")
	must(t, err)
	_, err = s.run(commentUpgrade)
	must(t, err)
	check("music", 128)
	must(t, s.upgrade(commentUpgrade))
	check("music", 129)
	check("home", 1)
	body := getPage(t, q.app, "/s/music?show=comments", 200, nil).Body.String()
	if strings.Contains(body, "Other discussion") || strings.Count(body, "In the community") != feedSize ||
		!strings.Contains(body, `href="/s/music?page=2&amp;show=comments"`) ||
		!strings.Contains(body, `href="/s/music?show=comments" aria-current="page"`) {
		t.Fatal("community comments escaped their scope or lost pagination")
	}
	readRSS(t, q.app, "/s/music/comments/rss", rssLimit)
	_, err = s.run(moderate, "remove", now, "operator", reply.ID, "")
	must(t, err)
	check("music", 128)
	_, err = s.run(moderate, "merge", now, "operator", story.ID, "", target.ID)
	must(t, err)
	// Each pass processes at most 128 thread positions, including tombstones.
	must(t, s.finishModeration())
	must(t, s.finishModeration())
	check("music", 0)
	check("home", 129)
	_, err = s.run(moderate, "remove", now, "operator", target.ID, "")
	must(t, err)
	must(t, s.finishModeration())
	must(t, s.finishModeration())
	check("home", 0)
}
