package main

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

const maxSlug = 80

// The title is only a hint for readers. Never store a history of titles
// or look up a story by anything other than its numeric ID.
func storySlug(title string) string {
	ascii := strings.Map(func(r rune) rune {
		r = unicode.ToLower(r)
		switch r {
		case 'à', 'á':
			return 'a'
		case 'è', 'é':
			return 'e'
		case 'ì', 'í':
			return 'i'
		case 'ò', 'ó':
			return 'o'
		case 'ù', 'ú':
			return 'u'
		}
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			return r
		case unicode.Is(unicode.Mn, r): // A decomposed accent.
			return -1
		}
		return ' '
	}, title)
	s := strings.Join(strings.Fields(ascii), "_")
	if len(s) > maxSlug {
		// Prefer a whole word. Clip only if the first word alone is too long.
		end := strings.LastIndexByte(s[:maxSlug+1], '_')
		if end < 0 {
			end = maxSlug
		}
		s = s[:end]
	}
	if s == "rss" {
		return ""
	}
	return s
}

// Permalink adds the current public title to story links. Link stays
// numeric for RSS GUIDs, form returns and references without a title.
func (it *item) Permalink() string {
	path := it.Link()
	if it.Story() && (it.Status == "live" || it.Status == "") {
		if slug := storySlug(it.Title); slug != "" {
			return path + "/" + slug
		}
	}
	return path
}

func (p *page) Canonical() string {
	if p.View == "thread" && p.Mode == "" {
		return p.origin + p.Path
	}
	return ""
}

func (p *page) DiscussionLink(it *item) string {
	if p.View != "thread" {
		return it.Permalink()
	}
	if it.Story() {
		return p.Path
	}
	return p.CommentLink(it.ID)
}

// A bare fragment stays in the current document. From Newest or Since
// last visit, include the story path to leave the filtered view.
func (p *page) CommentLink(id int64) string {
	if p.Mode != "" {
		return p.Path + commentFragment(id)
	}
	return commentFragment(id)
}

func commentFragment(id int64) string { return "#c" + num(id) }

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(_[a-z0-9]+)*$`)

// Both the router and the moderator's pasted target accept the two HTML
// forms. The existing /item/ID/rss route belongs exclusively to feeds.
func parseStoryPath(path string) (int64, error) {
	rest, ok := strings.CutPrefix(path, "/item/")
	if !ok {
		return 0, missing()
	}
	id, slug, hasSlug := strings.Cut(rest, "/")
	if hasSlug && (slug == "rss" || len(slug) > maxSlug || !slugPattern.MatchString(slug)) {
		return 0, missing()
	}
	return parseID(id)
}

// Carry only thread navigation through redirects and form returns.
// The browser carries the original fragment when Location omits it.
func threadQuery(args url.Values) (string, error) {
	if len(args) == 0 {
		return "", nil
	}
	query := url.Values{}
	for _, key := range []string{"focus", "since", "page"} {
		if s := args.Get(key); s != "" {
			if _, err := parseID(s); err != nil && !(key == "since" && s == "0") {
				return "", err
			}
			query.Set(key, s)
		}
	}
	if args.Get("show") == "new" {
		query.Set("show", "new")
	}
	if len(query) == 0 {
		return "", nil
	}
	return "?" + query.Encode(), nil
}
