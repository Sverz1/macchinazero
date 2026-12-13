package main

import (
	"html/template"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Render published comments and story text. The live editor mirrors these
// rules in web/preview.js. Text always goes through literal(), including code
// and link labels. Only the renderer supplies tags, class names and attributes.
type formatter struct {
	out               strings.Builder
	links, highlights int
}

func (f *formatter) literal(s string) {
	f.out.WriteString(template.HTMLEscapeString(s))
}

const fence = "```"

func body(text string) template.HTML {
	// Bound validation work and extra markup across the entire body.
	f := formatter{links: 16, highlights: 128}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	plain := false
	for len(lines) > 0 {
		line := lines[0]
		lines = lines[1:]
		switch {
		case len(line) >= 2*len(fence) && strings.HasPrefix(line, fence) && strings.HasSuffix(line, fence):
			f.code(line[len(fence):len(line)-len(fence)], "")
		case strings.HasPrefix(line, fence):
			// A missing closing fence keeps the rest literal, including
			// unfinished code in a preview. Never echo the language as HTML.
			lang := strings.TrimSpace(line[len(fence):])
			n := 0
			for n < len(lines) && strings.TrimSpace(lines[n]) != fence {
				n++
			}
			f.code(strings.Join(lines[:n], "\n"), lang)
			lines = lines[min(n+1, len(lines)):]
		case strings.HasPrefix(line, "    "):
			code := []string{line[4:]}
			for len(lines) > 0 && strings.HasPrefix(lines[0], "    ") {
				code = append(code, lines[0][4:])
				lines = lines[1:]
			}
			f.code(strings.Join(code, "\n"), "")
		case strings.HasPrefix(line, ">"):
			f.out.WriteString("<q>")
			f.inline(strings.TrimSpace(line[1:]))
			f.out.WriteString("</q>")
		default:
			if plain {
				f.out.WriteByte('\n')
			}
			f.inline(line)
			plain = true
			continue
		}
		plain = false
	}
	return template.HTML(f.out.String())
}

// Consume a labelled link as one token, before looking for bare URLs or
// emphasis inside it. Allow a balanced pair of parentheses in a URL path.
const urlChar = "[^\\s\\p{Z}<>\"'`()]"

var inlineToken = regexp.MustCompile(
	"\\\\[\\\\*>`]|" +
		"`[^`]+`|" +
		`\[[^\[\]]+\]\(https?://(?:` + urlChar + `|\(` + urlChar + `*\))+\)|` +
		"https?://[^\\s\\p{Z}<>\"'`]+|" +
		`\*+`)

func word(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r)
}

// Match only complete, same-line pairs. In "a*b", "2 * 3" or "* item"
// neither star qualifies. A newer opener supersedes an unmatched one.
func emphasis(line string, tokens [][]int) []string {
	var open [3]int // Index plus one, by delimiter width.
	var tags []string
	for i, span := range tokens {
		start, end := span[0], span[1]
		width := end - start
		if line[start] != '*' || width > 2 {
			continue
		}
		before, _ := utf8.DecodeLastRuneInString(line[:start])
		after, _ := utf8.DecodeRuneInString(line[end:])
		if j := open[width]; j != 0 && !unicode.IsSpace(before) && !word(after) {
			if tags == nil {
				tags = make([]string, len(tokens))
			}
			if width == 1 {
				tags[j-1], tags[i] = "<em>", "</em>"
			} else {
				tags[j-1], tags[i] = "<strong>", "</strong>"
			}
			// Discard an unfinished inner pair to prevent crossing tags.
			if open[3-width] > j {
				open[3-width] = 0
			}
			open[width] = 0
		} else if end < len(line) && !word(before) && !unicode.IsSpace(after) {
			open[width] = i + 1
		}
	}
	return tags
}

// Leave sentence punctuation outside a bare link, but keep a closing
// parenthesis when its opener is part of the URL.
func bareURL(token string) string {
	depth, end := 0, 0
	for i := 0; i < len(token); i++ {
		switch token[i] {
		case '(':
			depth++
		case ')':
			if depth == 0 {
				continue
			}
			depth--
		case '.', ',', ';', '!':
			continue
		}
		end = i + 1
	}
	return token[:end]
}

func (f *formatter) inline(line string) {
	tokens := inlineToken.FindAllStringIndex(line, -1)
	tags := emphasis(line, tokens)
	last := 0
	for i, span := range tokens {
		start, end := span[0], span[1]
		token := line[start:end]
		f.literal(line[last:start])
		switch token[0] {
		case '\\':
			f.literal(token[1:])
		case '`':
			f.out.WriteString("<code>")
			f.literal(token[1 : len(token)-1])
			f.out.WriteString("</code>")
		case '*':
			if tags != nil && tags[i] != "" {
				f.out.WriteString(tags[i])
			} else {
				f.literal(token)
			}
		case '[':
			label, raw, _ := strings.Cut(token[1:len(token)-1], "](")
			if !f.link(raw, label) {
				f.literal(token)
			}
		default:
			raw := bareURL(token)
			if f.link(raw, raw) {
				token = token[len(raw):]
			}
			f.literal(token)
		}
		last = end
	}
	f.literal(line[last:])
}

// Both link styles share the same validation, escaping and per-body limit.
func (f *formatter) link(raw, label string) bool {
	if f.links == 0 {
		return false
	}
	f.links--
	if _, err := linkKey(raw); err != nil || strings.TrimSpace(label) == "" {
		return false
	}
	f.out.WriteString(`<a rel="ugc nofollow noreferrer" href="`)
	f.literal(raw)
	f.out.WriteString(`">`)
	f.literal(label)
	f.out.WriteString("</a>")
	return true
}
