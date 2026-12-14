package main

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/gomodule/redigo/redis"
)

func TestStoryLengths(t *testing.T) {
	for _, tc := range []struct{ n, want int }{
		{1, 4}, {5000, 4}, {5001, 6}, {20000, 6}, {20001, 8},
		{50000, 8}, {50001, 10}, {100000, 10}, {100001, 0},
	} {
		raw := strings.Repeat("🙂", tc.n)
		if got := storyPrice(raw); got != tc.want {
			t.Errorf("%d characters cost %d, want %d", tc.n, got, tc.want)
		}
		_, err := storyText(raw, "")
		if (err != nil) != (tc.n > 100000) {
			t.Errorf("text story of %d characters: %v", tc.n, err)
		}
		_, err = storyText(raw, "https://example.org")
		if (err != nil) != (tc.n > 5000) {
			t.Errorf("link with %d characters: %v", tc.n, err)
		}
	}
	text, err := storyText("  à\r\n"+strings.Repeat("x", 4998)+" \r\n", "")
	must(t, err)
	if storyPrice(text) != 4 || strings.Contains(text, "\r") {
		t.Fatal("billing should match the visible line breaks")
	}
	_, err = commentText(url.Values{"text": {strings.Repeat("x", 4001)}})
	refused(t, err)
}

func TestStoryPriceAndEdits(t *testing.T) {
	s := testStore(t)
	now := time.Now().Unix()
	key := founder(t, s, "writer")
	q := authorRequest(t, s, "writer", now)
	text := strings.Repeat("è", 6000)
	f := url.Values{"title": {"A story"}, "byline": {"named"}, "text": {text}, "price": {"4"}}
	// A mismatched price must preserve the draft without creating an item.
	must(t, q.post("/submit", f))
	balance(t, s, "writer", 4096)
	if !strings.Contains(q.w.(*httptest.ResponseRecorder).Body.String(), `name="price" value="6"`) {
		t.Fatal("missing updated quote")
	}
	q.w = httptest.NewRecorder()
	f.Set("price", "6")
	must(t, q.post("/submit", f))
	balance(t, s, "writer", 4090)
	read := func(version int64, want string) {
		t.Helper()
		it, err := s.get(1, "")
		must(t, err)
		if it.Text != want || it.Version != version {
			t.Fatalf("unexpected content or version %d", it.Version)
		}
	}
	read(0, text)
	rows, err := s.items([]int64{1}, "")
	must(t, err)
	if utf8.RuneCountInString(rows[0].Text) > 1001 || !strings.Contains(rssEntry(q.origin, rows[0], now).Description, "Read the full story") {
		t.Fatal("list or feed read an entire long story")
	}
	long := text + strings.Repeat("z", 94000)
	f.Set("id", "1")
	f.Set("version", "0")
	f.Set("text", long)
	f.Set("price", "2")
	q.w = httptest.NewRecorder()
	must(t, q.post("/edit", f))
	read(0, text)
	balance(t, s, "writer", 4090)
	if !strings.Contains(q.w.(*httptest.ResponseRecorder).Body.String(), `name="price" value="4"`) {
		t.Fatal("editing must quote only the difference")
	}
	f.Set("price", "4")
	// The user may spend their balance between opening and saving.
	_, err = s.do("HSET", s.prefix+"u:writer", "balance", 3)
	must(t, err)
	refused(t, q.post("/edit", f))
	read(0, text)
	balance(t, s, "writer", 3)
	_, err = s.do("HSET", s.prefix+"u:writer", "balance", 4090)
	must(t, err)
	must(t, q.post("/edit", f))
	refused(t, q.post("/edit", f))
	read(1, long)
	balance(t, s, "writer", 4086)
	// Keep the opening identical and change only the end.
	long = long[:len(long)-3] + "end"
	f.Set("version", "1")
	f.Set("text", long)
	must(t, q.post("/edit", f))
	read(2, long)
	q.w = httptest.NewRecorder()
	must(t, q.exportAccount(url.Values{"key": {key}}))
	if !strings.Contains(q.w.(*httptest.ResponseRecorder).Body.String(), long) {
		t.Fatal("export truncated the story")
	}
	f.Set("version", "2")
	f.Set("text", "short")
	must(t, q.post("/edit", f))
	read(3, "short")
	checkNoArticle(t, s, 1)
	f.Set("version", "3")
	f.Set("text", long)
	must(t, q.post("/edit", f))
	read(4, long)
	balance(t, s, "writer", 4086)
	u, err := s.lookup("writer")
	must(t, err)
	if u.Spent != 10 {
		t.Fatal("charged twice or missed the length fee")
	}
	p := &page{request: q}
	must(t, p.loadTransactions(3))
	if p.Transactions[0].Reason != "Extended" || p.Transactions[0].Amount != -4 {
		t.Fatal("missing extension receipt")
	}
	must(t, q.post("/delete", url.Values{"id": {"1"}, "version": {"4"}, "confirm": {"yes"}}))
	checkNoArticle(t, s, 1)
}

func checkNoArticle(t *testing.T, s *store, id int64) {
	t.Helper()
	ok, err := redis.Bool(s.do("EXISTS", s.prefix+"i:"+num(id)+":article"))
	must(t, err)
	if ok {
		t.Fatal("stale article text")
	}
}

func TestAnonymousArticleAndRemoval(t *testing.T) {
	s := testStore(t)
	now := time.Now().Unix()
	founder(t, s, "writer")
	q := authorRequest(t, s, "writer", now)
	text := strings.Repeat("x", 100000)
	must(t, q.post("/submit", url.Values{"byline": {"anonymous"}, "title": {"Anonymous article"}, "text": {text}, "price": {"4"}}))
	balance(t, s, "writer", 4084)
	it, err := s.get(1, "")
	must(t, err)
	u, err := s.lookup("writer")
	must(t, err)
	if !it.Anonymous() || it.Text != text || u.Spent != 0 || it.storyPaid != 0 {
		t.Fatal("wrong anonymous article or public spending")
	}
	_, err = s.run(moderate, "remove", now, "writer", 1, "anonymous article")
	must(t, err)
	checkNoArticle(t, s, 1)
	founder(t, s, "author")
	it = &item{content: content{Title: "Remove me", Text: text}}
	_, err = s.insert(it, "author", "", "", now)
	must(t, err)
	u, err = s.lookup("author")
	must(t, err)
	must(t, s.retireAccount(u, now, ""))
	drainDeletion(t, s, now)
	checkNoArticle(t, s, it.ID)
}

func TestWritingModeReceipt(t *testing.T) {
	s := testStore(t)
	key := founder(t, s, "writer")
	q := authorRequest(t, s, "writer", time.Now().Unix())
	must(t, q.login("writer", key))
	cookie := q.w.(*httptest.ResponseRecorder).Result().Cookies()[0]
	p := &page{request: q}
	slot := p.DraftKey()
	p.Sub = "ai"
	if slot == p.DraftKey() {
		t.Fatal("draft key shared between communities")
	}
	for _, path := range []string{"/submit", "/anonymous", "/new"} {
		doc := getPage(t, q.app, path, 200, cookie).Body.String()
		if strings.Contains(doc, `data-draft-key="`+slot+`"`) != (path == "/submit") {
			t.Fatalf("incorrect draft access on %s", path)
		}
	}
	f := url.Values{"title": {"New text story"}, "text": {strings.Repeat("x", 5001)}, "byline": {"named"}, "price": {"4"}}
	path := "/submit"
	send := func(code int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest("POST", q.origin+path, strings.NewReader(f.Encode()))
		r.AddCookie(cookie)
		r.Header.Set("Origin", q.origin)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("X-Fragment", "story")
		w := httptest.NewRecorder()
		q.app.ServeHTTP(w, r)
		if w.Code != code || (code >= 400 && w.Header().Get("Location") != "") {
			t.Fatalf("got %d, want %d", w.Code, code)
		}
		return w
	}
	send(403)
	f.Set("csrf", q.sign("form", cookie.Value, ""))
	if w := send(400); !strings.Contains(w.Body.String(), "6 streetcred") || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") {
		t.Fatal("client needs a readable error, without a successful publication receipt")
	}
	balance(t, s, "writer", 4096)
	f.Set("price", "6")
	w := send(201)
	if w.Header().Get("Location") != "/item/1/new_text_story" || w.Body.Len() != 0 {
		t.Fatal("acknowledge a successful insert with only its permalink")
	}
	balance(t, s, "writer", 4090)

	path = "/edit"
	p.Sub, p.View, p.Target = "", "edit", &item{ID: 1}
	editSlot := p.DraftKey()
	p.Target.ID++
	if editSlot == slot || editSlot == p.DraftKey() {
		t.Fatal("an edit must have its own draft per story")
	}
	doc := getPage(t, q.app, "/edit?id=1", 200, cookie).Body.String()
	if !strings.Contains(doc, `data-draft-key="`+editSlot+`"`) || !strings.Contains(doc, "Review changes") ||
		!strings.Contains(doc, "Expand editor") || strings.Contains(doc, `name="byline"`) {
		t.Fatal("edits need the full editor and must preserve the byline")
	}
	f = url.Values{"csrf": {f.Get("csrf")}, "id": {"1"}, "version": {"0"}, "title": {"Updated story"},
		"text": {strings.Repeat("x", 20001)}, "price": {"0"}}
	if w := send(400); !strings.Contains(w.Body.String(), "2 extra streetcred") {
		t.Fatal("confirm the extra charge before saving")
	}
	f.Set("price", "2")
	if w := send(204); w.Header().Get("Location") != "/item/1/updated_story" || w.Body.Len() != 0 {
		t.Fatal("acknowledge a successful edit with only its permalink")
	}
	f.Set("title", "An older draft")
	send(400)
	balance(t, s, "writer", 4088)
}
