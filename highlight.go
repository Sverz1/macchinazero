package main

import (
	"regexp"
	"strings"
)

// These fixed rules also go to the live editor as JSON. Use the common
// subset of Go and JavaScript regexps. Only a fence name is user input,
// and it selects a language by exact lookup, never by building a pattern.
type codeLanguage struct {
	Names, Keywords string
	Tokens          *regexp.Regexp
	Directives      bool
	words           map[string]bool
}

func language(names, syntax, keywords string) *codeLanguage {
	// Consume ordinary identifiers too, so "return" inside "returnValue"
	// is never mistaken for a keyword.
	tokens := regexp.MustCompile(syntax + `|[A-Za-z_]\w*|[0-9][\w.]*`)
	words := make(map[string]bool)
	for _, word := range strings.Fields(keywords) {
		words[word] = true
	}
	return &codeLanguage{Names: names, Keywords: keywords, Tokens: tokens, Directives: syntax == directives, words: words}
}

// Quote alternatives are disjoint so a half-typed string, even one ending
// in a long run of backslashes, takes linear work in the browser.
const (
	doubleQuote = `"(?:\\[^\n]|[^"\\\n])*"?`
	quotes      = doubleQuote + `|'(?:\\[^\n]|[^'\\\n])*'?`
	block       = `/\*[\s\S]*?(?:\*/|$)`
	slashes     = `//[^\n]*|` + block
	directives  = slashes + `|#[ \t]*[A-Za-z_]+|` + quotes
	jsTokens    = slashes + "|" + quotes + `|\x60(?:\\[\s\S]|[^\x60\\])*\x60?`
	hash        = `#[^\n]*|`
	cWords      = "auto break case char const continue default do double else enum extern float for goto if inline int long " +
		"register restrict return short signed sizeof static struct switch typedef union unsigned void volatile while _Bool bool true false NULL"
	jsWords = "async await break case catch class const continue debugger default delete do else export extends false finally for from " +
		"function if import in instanceof let new null of return static super switch this throw true try typeof undefined var void while with yield"
)

var codeLanguages = []*codeLanguage{
	language("c h", directives, cWords),
	language("cpp c++ cxx hpp", directives, cWords+
		" alignas alignof constexpr class decltype delete explicit friend namespace new noexcept nullptr operator override private protected public template this throw try catch typename using virtual"),
	language("go golang", slashes+"|"+quotes+`|\x60[^\x60]*\x60?`,
		"break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var "+
			"bool byte complex64 complex128 error float32 float64 int int8 int16 int32 int64 rune string uint uint8 uint16 uint32 uint64 uintptr true false nil any"),
	language("js javascript jsx", jsTokens, jsWords),
	language("ts typescript tsx", jsTokens, jsWords+
		" abstract any as boolean declare enum implements infer interface is keyof never number private protected public readonly satisfies string type unknown"),
	language("python py python3", hash+`"""[\s\S]*?(?:"""|$)|'''[\s\S]*?(?:'''|$)|`+quotes,
		"False None True and as assert async await break case class continue def del elif else except finally for from global if import in is lambda match nonlocal not or pass raise return try while with yield"),
	language("java", slashes+"|"+quotes,
		"abstract boolean break byte case catch char class const continue default do double else enum extends false final finally float for if implements import instanceof int interface long "+
			"native new null package private protected public record return short static super switch synchronized this throw throws true try var void volatile while"),
	language("rust rs", slashes+"|"+doubleQuote+`|'(?:\\[^\n]|[^'\\\n])'`,
		"as async await break const continue crate dyn else enum extern false fn for if impl in let loop match mod move mut pub ref return self Self static struct super trait true type unsafe use where while"),
	language("sh bash shell zsh", hash+quotes,
		"if then else elif fi for in do done case esac while until function select time echo exit export local read return set source unset"),
	language("sql", `--[^\n]*|`+block+`|'(?:''|[^'])*'?|"(?:""|[^"])*"?`,
		"all alter and as asc begin between by case commit constraint create cross default delete desc distinct drop else end exists false foreign from full group having in index inner insert into is "+
			"join key left like limit not null offset on or order outer primary references returning right rollback select set table then true union unique update values view when where with"),
	language("json", doubleQuote, "true false null"),
}

var codeByName = func() map[string]*codeLanguage {
	names := make(map[string]*codeLanguage)
	for _, lang := range codeLanguages {
		for _, name := range strings.Fields(lang.Names) {
			names[name] = lang
		}
	}
	return names
}()

func (lang *codeLanguage) style(token string) string {
	switch token[0] {
	case '/', '-':
		return "comment"
	case '#':
		if lang.Directives {
			return "keyword"
		}
		return "comment"
	case '\'', '"', '`':
		return "string"
	}
	if token[0] >= '0' && token[0] <= '9' {
		return "number"
	}
	if lang.Names == "sql" {
		token = strings.ToLower(token)
	}
	if lang.words[token] {
		return "keyword"
	}
	return ""
}

func (f *formatter) code(src, name string) {
	f.out.WriteString("<pre><code>")
	lang := codeByName[strings.ToLower(name)]
	if lang != nil && f.highlights > 0 {
		last := 0
		for _, span := range lang.Tokens.FindAllStringIndex(src, -1) {
			token := src[span[0]:span[1]]
			class := lang.style(token)
			if class == "" {
				continue
			}
			f.literal(src[last:span[0]])
			f.out.WriteString(`<span class="c-` + class + `">`)
			f.literal(token)
			f.out.WriteString("</span>")
			last = span[1]
			f.highlights--
			if f.highlights == 0 {
				break
			}
		}
		src = src[last:]
	}
	f.literal(src)
	f.out.WriteString("</code></pre>")
}
