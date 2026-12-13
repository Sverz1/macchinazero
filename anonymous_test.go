package main

import (
	"maps"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gomodule/redigo/redis"
)

func TestAnonymousReplyWithSession(t *testing.T) {
	s, now, key := moderatorFixture(t)
	story := &item{Sub: "music", content: content{Title: "The story"}}
	_, err := s.insert(story, "alice", "", "", now)
	must(t, err)
	parent := &item{Root: story.ID, Parent: story.ID, content: content{Text: "Parent comment"}}
	_, err = s.insert(parent, "bruno", "", "", now)
	must(t, err)

	q := authorRequest(t, s, "elena", now)
	before := q.User.Balance
	must(t, q.login("elena", key))
	session := q.w.(*httptest.ResponseRecorder).Result().Cookies()[0]
	q.w = httptest.NewRecorder()
	must(t, q.post("/pass", nil))
	_, secret, _ := strings.Cut(q.w.(*httptest.ResponseRecorder).Body.String(), `aria-label="Secret" value="`)
	pass, _, _ := strings.Cut(secret, `"`)
	refused(t, q.post("/pass", nil))
	purchased, err := redis.StringMap(s.do("HGETALL", s.prefix+"u:elena"))
	must(t, err)

	// Even with the buyer's session cookie present, this form must use
	// the guest nonce and must not load account data.
	path := "/anonymous/comment"
	page := getPage(t, q.app, path+"?parent="+num(parent.ID), 200, session)
	guest := page.Result().Cookies()[0]
	form := url.Values{
		"root": {num(story.ID)}, "parent": {num(parent.ID)}, "text": {"A quiet reply"},
		"pass": {pass}, "csrf": {s.sign("form", guest.Value, "")},
	}
	body := page.Body.String()
	if guest.Name != q.cookieName("guest") || !strings.Contains(body, form.Get("csrf")) ||
		strings.Contains(body, "elena") || !strings.Contains(body, "Replying to bruno") ||
		!strings.Contains(body, `action="/anonymous/comment"`) {
		t.Fatal("wrong session or reply context on anonymous form")
	}
	post := func(want int) string {
		t.Helper()
		r := httptest.NewRequest("POST", q.origin+path, strings.NewReader(form.Encode()))
		r.Header.Set("Origin", q.origin)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.AddCookie(session)
		r.AddCookie(guest)
		w := httptest.NewRecorder()
		q.ServeHTTP(w, r)
		if w.Code != want || strings.Contains(w.Body.String(), pass) {
			t.Fatalf("unexpected anonymous response (%d)", w.Code)
		}
		if want == 400 && !strings.Contains(w.Body.String(), form.Get("text")+"</textarea>") {
			t.Fatal("invalid pass discarded the draft")
		}
		return w.Header().Get("Location")
	}
	refused(t, q.post("/comment", form))
	for _, invalid := range []string{"", pass + "x", s.issue("pass", "", now-31*86400)} {
		form.Set("pass", invalid)
		post(400)
	}
	form.Set("pass", pass)
	location := post(303)
	post(400)
	_, id, _ := strings.Cut(location, "#c")
	reply, err := s.get(number(id), "bruno")
	must(t, err)
	if !reply.Anonymous() || reply.Parent != parent.ID || reply.Sub != story.Sub ||
		!reply.Unread || reply.Link() != location || reply.Text != form.Get("text") {
		t.Fatal("anonymous reply lost its byline, destination or alert")
	}
	balance(t, s, "elena", before-12)
	checkSpent(t, s, "elena", 12, false)
	redeemed, err := redis.StringMap(s.do("HGETALL", s.prefix+"u:elena"))
	must(t, err)
	if !maps.Equal(purchased, redeemed) {
		t.Fatal("redeeming a pass changed the buyer's account")
	}
	fields, err := redis.Strings(s.do("HGETALL", s.prefix+"i:"+id))
	must(t, err)
	for _, secret := range []string{"elena", pass, digest(pass), session.Value} {
		if strings.Contains(strings.Join(fields, " "), secret) {
			t.Fatal("anonymous comment stored buyer or pass data")
		}
	}
	if got := history(t, q); got[0].Amount != -12 || got[0].Link != "" {
		t.Fatal("redemption linked to purchase")
	}
	if strings.Contains(getPage(t, q.app, "/u/elena", 200, session).Body.String(), reply.Text) {
		t.Fatal("anonymous reply leaked into buyer's profile")
	}
	// A real member can respond to or vote for the alias, but neither
	// operation may create a ghost account or a ghost inbox.
	_, err = s.insert(&item{Root: story.ID, Parent: reply.ID, content: content{Text: "Thanks"}}, "operator", "", "", now)
	must(t, err)
	_, err = s.run(votes, "up", now, "bruno", reply.ID)
	must(t, err)
	_, err = s.run(votes, "settle", now+61)
	must(t, err)
	for _, prefix := range []string{"u:", "by:", "alerts:", "replies:", "direct:"} {
		exists, err := redis.Bool(s.do("EXISTS", s.prefix+prefix+reply.Author))
		must(t, err)
		if exists {
			t.Fatalf("created ghost data for %s", prefix)
		}
	}
	_, err = s.run(moderate, "remove", now+62, "operator", reply.ID, "music")
	must(t, err)
	getPage(t, q.app, path+"?parent="+id, 404, nil)
}

func TestAnonymousPassScope(t *testing.T) {
	s := testStore(t)
	now := time.Now().Unix()
	founder(t, s, "author")
	q := authorRequest(t, s, "author", now)
	story := &item{content: content{Title: "Story"}}
	_, err := s.insert(story, "author", "", "", now-14*86400)
	must(t, err)
	getPage(t, q.app, "/anonymous/comment?parent="+num(story.ID), 400, nil)
	comment := func(pass string, parent int64) error {
		_, err := s.insert(&item{Root: story.ID, Parent: parent, Author: "ghost-abc",
			content: content{Text: "A comment"}}, "", "", pass, now)
		return err
	}
	pass := digest(token())
	refused(t, comment(pass, story.ID))
	_, err = s.do("HSET", s.prefix+"pins", "top", story.ID)
	must(t, err)
	getPage(t, q.app, "/anonymous/comment?parent="+num(story.ID), 200, nil)
	refused(t, comment(pass, 999))
	must(t, comment(pass, story.ID))
	publishStory := func(pass string) error {
		_, err := s.insert(&item{Author: "ghost-def", content: content{Title: "Other story"}}, "", "", pass, now)
		return err
	}
	refused(t, publishStory(pass))
	other := digest(token())
	must(t, publishStory(other))
	refused(t, comment(other, story.ID))
}
