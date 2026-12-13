package main

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gomodule/redigo/redis"
)

func TestCommunityDescription(t *testing.T) {
	s, now, key := moderatorFixture(t)
	_, err := s.do("HSET", s.prefix+"u:david", "mod:music", 1)
	must(t, err)
	q := authorRequest(t, s, "david", now)
	must(t, q.login("david", key))
	session := q.w.(*httptest.ResponseRecorder).Result().Cookies()[0]
	const path = "/community/description"
	const text = "Jazz & <blues>"
	form := url.Values{"sub": {"music"}, "show": {"comments"}, "description": {"  " + text + "  "}, "previous": {""}}
	refused(t, authorRequest(t, s, "alice", now).post(path, form)) // Founding alone grants no edit rights.
	must(t, q.post(path, form))
	if q.w.Header().Get("Location") != "/s/music?show=comments" {
		t.Fatal("save lost the selected tab")
	}
	must(t, q.post(path, form)) // An identical retry is harmless.
	log := getPage(t, q.app, "/modlog?sub=music", 200, nil).Body.String()
	if strings.Count(log, "updated the community description") != 1 || !strings.Contains(log, "/u/david") || strings.Contains(log, "Jazz") {
		t.Fatal("expected a single logged change without the description")
	}
	for _, tab := range []string{"", "?show=new", "?show=comments"} {
		body := getPage(t, q.app, "/s/music"+tab, 200, nil).Body.String()
		if !strings.Contains(body, "Jazz &amp; &lt;blues&gt;") || !strings.Contains(body, "[info]") ||
			strings.Contains(body, path) || strings.Index(body, "Jazz") > strings.Index(body, `class="tabs"`) {
			t.Fatal("guest banner missing, misplaced or editable")
		}
	}
	if !strings.Contains(getPage(t, q.app, "/s/music", 200, session).Body.String(), path) {
		t.Fatal("moderator cannot edit the description")
	}
	form.Set("description", "A different description")
	refused(t, q.post(path, form)) // Stale form.
	form.Set("sub", "home")
	refused(t, q.post(path, form))
	form.Set("sub", "music")
	form.Set("previous", text)
	for _, invalid := range []string{"two\nlines", "rtl\u202e", strings.Repeat("à", 81)} {
		form.Set("description", invalid)
		refused(t, q.post(path, form))
	}
	form.Del("description")
	refused(t, q.post(path, form))
	form.Set("description", "")
	must(t, q.post(path, form))
	if !strings.Contains(getPage(t, q.app, "/s/music", 200, nil).Body.String(), "[info]") {
		t.Fatal("clearing the description lost the disclosure")
	}
	// A demotion between the request's account lookup and the write wins.
	_, err = s.do("HDEL", s.prefix+"u:david", "mod:music")
	must(t, err)
	form.Set("previous", "")
	form.Set("description", "Too late")
	refused(t, q.post(path, form))
}

func TestPostingCommunity(t *testing.T) {
	s, now, key := moderatorFixture(t)
	q := authorRequest(t, s, "elena", now)
	must(t, q.login("elena", key))
	session := q.w.(*httptest.ResponseRecorder).Result().Cookies()[0]
	for suffix, destination := range map[string]string{"": "Home", "?sub=home": "/home", "?sub=music": "/music"} {
		body := getPage(t, q.app, "/submit"+suffix, 200, session).Body.String()
		if strings.Contains(body, `name="sub"`) || !strings.Contains(body, "Submit to "+destination+"</h1>") ||
			!strings.Contains(body, `action="/submit`+suffix+`"`) || !strings.Contains(body, `action="/pass`+suffix+`"`) ||
			!strings.Contains(body, `href="/anonymous`+suffix+`"`) {
			t.Fatalf("incorrect posting form for %s", destination)
		}
		guest := getPage(t, q.app, "/submit"+suffix, 200, nil).Body.String()
		if !strings.Contains(guest, `name="next" value="/submit`+suffix+`"`) || !strings.Contains(guest, `href="/anonymous`+suffix+`"`) {
			t.Fatal("login or pass redemption lost destination")
		}
		anon := getPage(t, q.app, "/anonymous"+suffix, 200, session).Body.String()
		if strings.Contains(anon, `name="sub"`) || !strings.Contains(anon, `action="/anonymous`+suffix+`"`) {
			t.Fatal("incorrect anonymous destination")
		}
	}
	getPage(t, q.app, "/submit?sub=admin", 404, session)
	getPage(t, q.app, "/anonymous?sub=unknown", 404, nil)
	getPage(t, q.app, "/submit?sub=music&sub=home", 400, session)

	form := url.Values{"title": {"New music"}, "text": {"Hello"}}
	q.r = httptest.NewRequest("POST", "/submit?sub=missing", nil)
	refused(t, q.submit(form, false))
	q.r = httptest.NewRequest("POST", "/submit?sub=music", nil)
	form.Set("sub", "home")
	refused(t, q.submit(form, false))
	form.Del("sub")
	must(t, q.submit(form, false))
	balance(t, s, "elena", q.User.Balance-4)
	thread := getPage(t, q.app, q.w.Header().Get("Location"), 200, nil).Body.String()
	if !strings.Contains(thread, `href="/submit?sub=music"`) || !strings.Contains(thread, `href="/s/music?show=comments"`) {
		t.Fatal("discussion links lost community")
	}
	readRSS(t, q.app, "/s/music/rss", 1)
	readRSS(t, q.app, "/rss", 0)
}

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

func TestAnonymousPostingCommunity(t *testing.T) {
	s, now, _ := moderatorFixture(t)
	q := authorRequest(t, s, "elena", now)
	q.r = httptest.NewRequest("POST", "/pass?sub=unknown", nil)
	refused(t, q.post("/pass", nil))
	balance(t, s, "elena", q.User.Balance)
	q.r = httptest.NewRequest("POST", "/pass?sub=music", nil)
	must(t, q.post("/pass", nil))
	body := q.w.(*httptest.ResponseRecorder).Body.String()
	if !strings.Contains(body, `href="/anonymous?sub=music"`) {
		t.Fatal("pass purchase lost the community")
	}
	_, after, _ := strings.Cut(body, `aria-label="Secret" value="`)
	pass, _, _ := strings.Cut(after, `"`)
	guest := &request{app: q.app, Now: now, w: httptest.NewRecorder(),
		r: httptest.NewRequest("POST", "/anonymous?sub=music", nil)}
	must(t, guest.submit(url.Values{"pass": {pass}, "title": {"Notes"}, "text": {"Hello"}}, true))
	readRSS(t, q.app, "/rss", 0)
	feed := getPage(t, q.app, "/s/music/rss", 200, nil).Body.String()
	if !strings.Contains(feed, "<dc:creator>ghost-") || strings.Contains(feed, "elena") {
		t.Fatal("expected only an anonymous byline in the community feed")
	}
}
