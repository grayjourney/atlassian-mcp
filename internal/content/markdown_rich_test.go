package content

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// ---- helpers -------------------------------------------------------------

// nodeAt returns the i-th top-level content node of an ADF doc.
func nodeAt(t *testing.T, adf map[string]any, i int) map[string]any {
	t.Helper()
	c := docContent(t, adf)
	if i >= len(c) {
		t.Fatalf("node %d out of range (have %d)", i, len(c))
	}
	m, _ := c[i].(map[string]any)
	return m
}

// inlineNodesOf returns the inline content slice of a block node (paragraph,
// heading, tableCell paragraph, etc.).
func inlineNodesOf(m map[string]any) []any {
	c, _ := m["content"].([]any)
	return c
}

// markTypes returns the mark type names on a text node, in order.
func markTypes(node any) []string {
	m, _ := node.(map[string]any)
	marks, _ := m["marks"].([]any)
	var out []string
	for _, mk := range marks {
		mm, _ := mk.(map[string]any)
		if s, ok := mm["type"].(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func textOf(node any) string {
	m, _ := node.(map[string]any)
	s, _ := m["text"].(string)
	return s
}

func hasMark(node any, want string) bool {
	return slices.Contains(markTypes(node), want)
}

// mustMarshal ensures every produced ADF doc is JSON-serialisable (no non-JSON
// types leaked into the tree).
func mustMarshal(t *testing.T, adf map[string]any) {
	t.Helper()
	if _, err := json.Marshal(adf); err != nil {
		t.Fatalf("ADF not JSON-serialisable: %v", err)
	}
}

// ---- inline marks --------------------------------------------------------

func TestInlineBold(t *testing.T) {
	adf := MarkdownToADF("**bold** text")
	mustMarshal(t, adf)
	p := nodeAt(t, adf, 0)
	nodes := inlineNodesOf(p)
	if len(nodes) != 2 {
		t.Fatalf("got %d inline nodes, want 2: %+v", len(nodes), nodes)
	}
	if textOf(nodes[0]) != "bold" || !hasMark(nodes[0], "strong") {
		t.Errorf("node0 = %q marks=%v, want bold/strong", textOf(nodes[0]), markTypes(nodes[0]))
	}
	if textOf(nodes[1]) != " text" || len(markTypes(nodes[1])) != 0 {
		t.Errorf("node1 = %q marks=%v, want ' text' no marks", textOf(nodes[1]), markTypes(nodes[1]))
	}
}

func TestInlineItalicCodeStrike(t *testing.T) {
	cases := []struct {
		md   string
		text string
		mark string
	}{
		{"*em* x", "em", "em"},
		{"`code` x", "code", "code"},
		{"~~gone~~ x", "gone", "strike"},
	}
	for _, tc := range cases {
		t.Run(tc.mark, func(t *testing.T) {
			p := nodeAt(t, MarkdownToADF(tc.md), 0)
			n := inlineNodesOf(p)[0]
			if textOf(n) != tc.text || !hasMark(n, tc.mark) {
				t.Errorf("%q -> %q marks=%v, want %q/%s", tc.md, textOf(n), markTypes(n), tc.text, tc.mark)
			}
		})
	}
}

func TestInlineLink(t *testing.T) {
	p := nodeAt(t, MarkdownToADF("see [the docs](https://example.com/x) now"), 0)
	nodes := inlineNodesOf(p)
	var linkNode any
	for _, n := range nodes {
		if hasMark(n, "link") {
			linkNode = n
		}
	}
	if linkNode == nil {
		t.Fatalf("no link mark found in %+v", nodes)
	}
	if textOf(linkNode) != "the docs" {
		t.Errorf("link text = %q, want 'the docs'", textOf(linkNode))
	}
	m, _ := linkNode.(map[string]any)
	marks, _ := m["marks"].([]any)
	var href string
	for _, mk := range marks {
		mm, _ := mk.(map[string]any)
		if mm["type"] == "link" {
			a, _ := mm["attrs"].(map[string]any)
			href, _ = a["href"].(string)
		}
	}
	if href != "https://example.com/x" {
		t.Errorf("href = %q", href)
	}
}

// Underscores inside identifiers must NOT be treated as emphasis — real tickets
// are full of snake_case and host.docker.internal.
func TestInlineUnderscoresAreLiteral(t *testing.T) {
	for _, md := range []string{"CGO_ENABLED and last_scored_at", "host.docker.internal:8080"} {
		p := nodeAt(t, MarkdownToADF(md), 0)
		nodes := inlineNodesOf(p)
		if len(nodes) != 1 {
			t.Fatalf("%q split into %d nodes, want 1 literal: %+v", md, len(nodes), nodes)
		}
		if textOf(nodes[0]) != md || len(markTypes(nodes[0])) != 0 {
			t.Errorf("%q -> %q marks=%v, want literal", md, textOf(nodes[0]), markTypes(nodes[0]))
		}
	}
}

func TestInlineBoldInHeading(t *testing.T) {
	// Bold markers inside a heading should become a mark, not literal text.
	h := nodeAt(t, MarkdownToADF("## **Version:** 1.2"), 0)
	if h["type"] != "heading" {
		t.Fatalf("type = %v, want heading", h["type"])
	}
	nodes := inlineNodesOf(h)
	if !hasMark(nodes[0], "strong") || textOf(nodes[0]) != "Version:" {
		t.Errorf("heading inline0 = %q marks=%v", textOf(nodes[0]), markTypes(nodes[0]))
	}
}

// ADF forbids combining the code mark with strong/em/strike. Markdown like
// **`Dockerfile`** must yield code only — not code+strong — or Jira rejects the
// whole document with INVALID_INPUT.
func TestInlineCodeExcludesConflictingMarks(t *testing.T) {
	p := nodeAt(t, MarkdownToADF("**`Dockerfile` build**"), 0)
	nodes := inlineNodesOf(p)
	var code any
	for _, n := range nodes {
		if hasMark(n, "code") {
			code = n
		}
	}
	if code == nil {
		t.Fatalf("no code node: %+v", nodes)
	}
	if textOf(code) != "Dockerfile" {
		t.Errorf("code text = %q", textOf(code))
	}
	if hasMark(code, "strong") || hasMark(code, "em") || hasMark(code, "strike") {
		t.Errorf("code node kept a conflicting mark: %v", markTypes(code))
	}
	// The non-code word inside the bold span keeps strong.
	var boldWord any
	for _, n := range nodes {
		if textOf(n) == " build" {
			boldWord = n
		}
	}
	if boldWord == nil || !hasMark(boldWord, "strong") {
		t.Errorf("bold text outside code lost strong: %+v", nodes)
	}
}

// A link mark may legitimately combine with code in ADF, so it is preserved.
func TestInlineCodeKeepsLink(t *testing.T) {
	p := nodeAt(t, MarkdownToADF("[`code`](https://e.com)"), 0)
	n := inlineNodesOf(p)[0]
	if !hasMark(n, "code") || !hasMark(n, "link") {
		t.Errorf("want code+link, got %v", markTypes(n))
	}
}

// ---- block constructs ----------------------------------------------------

func TestFencedCodeBlock(t *testing.T) {
	md := "```go\nx := 1\ny := 2\n```"
	n := nodeAt(t, MarkdownToADF(md), 0)
	if n["type"] != "codeBlock" {
		t.Fatalf("type = %v, want codeBlock", n["type"])
	}
	if a, _ := n["attrs"].(map[string]any); a["language"] != "go" {
		t.Errorf("language = %v, want go", a["language"])
	}
	if got := textOf(inlineNodesOf(n)[0]); got != "x := 1\ny := 2" {
		t.Errorf("code text = %q", got)
	}
}

func TestBlockquote(t *testing.T) {
	n := nodeAt(t, MarkdownToADF("> a quoted note\n> second line"), 0)
	if n["type"] != "blockquote" {
		t.Fatalf("type = %v, want blockquote", n["type"])
	}
	inner, _ := n["content"].([]any)
	if len(inner) == 0 {
		t.Fatalf("blockquote empty")
	}
	pm, _ := inner[0].(map[string]any)
	if pm["type"] != "paragraph" {
		t.Errorf("inner type = %v, want paragraph", pm["type"])
	}
	if !strings.Contains(textOf(inlineNodesOf(pm)[0]), "quoted note") {
		t.Errorf("quote text = %q", textOf(inlineNodesOf(pm)[0]))
	}
}

func TestGFMTable(t *testing.T) {
	md := "| Phase | Status |\n|-------|--------|\n| One | **done** |\n| Two | wip |"
	n := nodeAt(t, MarkdownToADF(md), 0)
	if n["type"] != "table" {
		t.Fatalf("type = %v, want table", n["type"])
	}
	rows, _ := n["content"].([]any)
	if len(rows) != 3 {
		t.Fatalf("got %d rows, want 3 (header+2)", len(rows))
	}
	// header row cells are tableHeader
	hr, _ := rows[0].(map[string]any)
	hcells, _ := hr["content"].([]any)
	if len(hcells) != 2 {
		t.Fatalf("header has %d cells, want 2", len(hcells))
	}
	hc0, _ := hcells[0].(map[string]any)
	if hc0["type"] != "tableHeader" {
		t.Errorf("header cell type = %v, want tableHeader", hc0["type"])
	}
	// body cell keeps inline formatting (bold "done")
	br, _ := rows[1].(map[string]any)
	bcells, _ := br["content"].([]any)
	bc1, _ := bcells[1].(map[string]any)
	if bc1["type"] != "tableCell" {
		t.Errorf("body cell type = %v, want tableCell", bc1["type"])
	}
	cellPara, _ := bc1["content"].([]any)
	pm, _ := cellPara[0].(map[string]any)
	if !hasMark(inlineNodesOf(pm)[0], "strong") {
		t.Errorf("cell lost bold: %+v", inlineNodesOf(pm))
	}
}

func TestOrderedList(t *testing.T) {
	n := nodeAt(t, MarkdownToADF("1. first\n2. second"), 0)
	if n["type"] != "orderedList" {
		t.Fatalf("type = %v, want orderedList", n["type"])
	}
	items, _ := n["content"].([]any)
	if len(items) != 2 {
		t.Fatalf("got %d items, want 2", len(items))
	}
}

func TestTaskList(t *testing.T) {
	n := nodeAt(t, MarkdownToADF("- [ ] not done\n- [x] finished"), 0)
	if n["type"] != "taskList" {
		t.Fatalf("type = %v, want taskList", n["type"])
	}
	items, _ := n["content"].([]any)
	if len(items) != 2 {
		t.Fatalf("got %d task items, want 2", len(items))
	}
	i0, _ := items[0].(map[string]any)
	a0, _ := i0["attrs"].(map[string]any)
	if a0["state"] != "TODO" {
		t.Errorf("item0 state = %v, want TODO", a0["state"])
	}
	if a0["localId"] == nil || a0["localId"] == "" {
		t.Errorf("item0 missing localId")
	}
	i1, _ := items[1].(map[string]any)
	a1, _ := i1["attrs"].(map[string]any)
	if a1["state"] != "DONE" {
		t.Errorf("item1 state = %v, want DONE", a1["state"])
	}
}

func TestHorizontalRule(t *testing.T) {
	adf := MarkdownToADF("before\n\n---\n\nafter")
	var sawRule bool
	for _, c := range docContent(t, adf) {
		m, _ := c.(map[string]any)
		if m["type"] == "rule" {
			sawRule = true
		}
	}
	if !sawRule {
		t.Errorf("no rule node produced: %+v", docContent(t, adf))
	}
}

// A dashed line that is really a table separator must not become a rule.
func TestTableSeparatorNotRule(t *testing.T) {
	adf := MarkdownToADF("| a | b |\n|---|---|\n| 1 | 2 |")
	for _, c := range docContent(t, adf) {
		m, _ := c.(map[string]any)
		if m["type"] == "rule" {
			t.Fatalf("table separator leaked as rule: %+v", docContent(t, adf))
		}
	}
}

// ---- Confluence storage path (shares parseBlocks) ------------------------

func TestStorageRichInline(t *testing.T) {
	got := MarkdownToStorage("**bold** and `code` and [x](https://e.com)")
	for _, want := range []string{"<strong>bold</strong>", "<code>code</code>", `href="https://e.com"`} {
		if !strings.Contains(got, want) {
			t.Errorf("storage missing %q in: %s", want, got)
		}
	}
}

func TestStorageTableAndCode(t *testing.T) {
	if got := MarkdownToStorage("| a | b |\n|---|---|\n| 1 | 2 |"); !strings.Contains(got, "<table") {
		t.Errorf("no table in storage: %s", got)
	}
	if got := MarkdownToStorage("```\nfoo\n```"); !strings.Contains(got, "foo") || !strings.Contains(got, "code") {
		t.Errorf("no code block in storage: %s", got)
	}
}
