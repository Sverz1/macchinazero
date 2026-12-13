package main

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

// Exercise the editor on partially typed input too. A small DOM stand-in
// serializes just the nodes the preview creates, with the same escaping as Go.
func TestPreviewMatchesPublishedComment(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is needed to exercise the editor")
	}
	var drafts []string
	for _, text := range []string{
		"*ciao* **un *po’* di più** 2 * 3 a*b \\* `a **b**` 🎈",
		"_ciao_ ***un _po’_ di più*** foo_bar_baz __init__ \\_ok\\_",
		"***a _b*** c_ _left* *right_ ***[go](https://a.org/a_b)***",
		"Prima\r\n* foo\n * bar\n  + ***tre***\n- _quattro_\n\n+ [<x>](https://a.org)\nDopo",
		"  * one\n   - two\n    - code\n> _quote_\n- `*literal*`\n\\- escaped\n+\tother",
		"* foo\n * bar\n",
		"*a **b* c**\n> **sì** <script>\n\n    a\r\n    b",
		"**[Go & C](https://example.org/a_(b)?x=y&z=w)** (https://a.org/).",
		"https://example.org/Go_(language) (https://example.org/a_(b(c))). https://example.org/a_(b!),",
		"https://example.org/a\u00a0e altro https://example.org/\u202f!",
		"[x](javascript:alert(1)) [<img>](https://x@y.org) [ ](https://a.org)",
		fence + "C\n#include <math.h>\nint x=42; /* hi */\nchar c='a'; // <\n" + fence + "\nend",
		fence + "Go\nfunc test() { return `// <b>\nfoo` }",
		fence + "c++\n#include <memory>\nusing namespace foo;",
		fence + "js\nconst x = `console.log(${value})`; // </script>",
		fence + "typescript\ninterface Item { name: string }",
		fence + "py\ndef f():\n    '''if #\nelse'''\n    return True # comment",
		fence + "bash\nif echo '#'; then exit 0; fi # done",
		fence + "java\npublic class Foo { /* note */ }",
		fence + "rust\nfn f<'a>(s: &'a str) { let c = '🎈'; }",
		fence + "SQL\nsElEcT 'it''s ok', 42 -- comment",
		fence + "json\n{\"ready\": true, \"id\": 43}",
		fence + "constructor\nreturn 42;\n" + fence,
		fence + "<b> & \" '\"" + fence,
	} {
		for i := range text {
			drafts = append(drafts, text[:i])
		}
		drafts = append(drafts, text)
	}
	drafts = append(drafts, strings.Repeat("https://a.org ", 17), fence+"c\n"+strings.Repeat("int ", 150))
	const test = `
const fs = require('node:fs');
function escape(s) {
  return s.replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;')
          .replaceAll('"','&#34;').replaceAll("'","&#39;");
}
class Node {
  constructor(tag) { this.tag = tag; this.children = []; }
  append(x) {
    if (typeof x !== 'string') x.parentNode = this;
    this.children.push(x);
  }
  set textContent(s) { this.children = [s]; }
  setAttribute(k,v) { if (k !== 'href') throw Error(k); this.href = v; }
  html() {
    const body = this.children.map(x => typeof x === 'string' ? escape(x) : x.html()).join('');
    if (!this.tag) return body;
    let attrs = '';
    if (this.href) attrs = ' rel="' + this.rel + '" href="' + escape(this.href) + '"';
    if (this.className) attrs = ' class="' + this.className + '"';
    return '<' + this.tag + attrs + '>' + body + '</' + this.tag + '>';
  }
}
const assert = require('node:assert/strict');
let input;
const field = {value: 'original', defaultValue: 'original', addEventListener(type, fn) { if (type === 'input') input = fn; }};
const save = {}, heading = {}, status = {};
const editor = {
  elements: {text: field}, hasAttribute: () => false, addEventListener() {},
  querySelector: name => name === 'button' ? save : status
};
const preview = {childNodes: ['original'], replaceChildren(...nodes) { this.childNodes = nodes; }};
const {drafts, languages} = JSON.parse(fs.readFileSync(0,'utf8'));
const elements = {'edit-comment': editor, 'comment-preview': preview, 'preview-title': heading,
  'code-languages': {textContent: JSON.stringify(languages)}};
const document = {getElementById: id => elements[id], createElement: tag => new Node(tag), createDocumentFragment: () => new Node()};
const window = {addEventListener() {}, removeEventListener() {}};
const ctx = {URL, TextEncoder, document, window};
require('node:vm').runInNewContext(fs.readFileSync('web/preview.js','utf8'), ctx);
function checkSaved(saved) {
  assert.equal(heading.textContent, saved ? 'Saved' : 'Live preview');
  assert.equal(save.textContent, saved ? 'Saved' : 'Save');
  assert.equal(save.disabled, saved);
}
checkSaved(true);
for (const value of ['*first*', '**second**']) {
  field.value = value;
  input();
  checkSaved(false);
  assert.equal(preview.childNodes[0].html(), ctx.previewBody(value).html());
}
field.value = field.defaultValue;
input();
checkSaved(true);
assert.deepEqual(preview.childNodes, ['original']);
process.stdout.write(JSON.stringify(drafts.map(s => ctx.previewBody(s).html())));
`
	cmd := exec.Command(node, "-e", test)
	input, err := json.Marshal(map[string]any{"drafts": drafts, "languages": codeLanguages})
	must(t, err)
	cmd.Stdin = bytes.NewReader(input)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("preview: %v: %s", err, out)
	}
	var results []string
	must(t, json.Unmarshal(out, &results))
	if len(results) != len(drafts) {
		t.Fatal("incomplete preview output")
	}
	for i, text := range drafts {
		if want := string(body(text)); results[i] != want {
			t.Fatalf("input %q\npreview: %s\nserver:  %s", text, results[i], want)
		}
	}
}
