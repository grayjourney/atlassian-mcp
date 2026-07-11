// Package content converts between Markdown (what the LLM speaks) and the rich
// formats Atlassian Cloud requires: Jira ADF and Confluence storage XHTML.
//
// It handles the block constructs that show up in real tickets — headings,
// paragraphs, bullet/ordered/task lists, fenced code, blockquotes, GFM tables
// and horizontal rules — plus inline marks (bold, italic, inline code,
// strikethrough and links). It is a pragmatic converter, not a full CommonMark
// engine: to stay safe around identifiers like snake_case and
// host.docker.internal, underscores are NEVER treated as emphasis; only
// asterisks are.
package content

import (
	"regexp"
	"strings"
)

type blockKind int

const (
	kindParagraph blockKind = iota
	kindHeading
	kindBullet
	kindOrdered
	kindTask
	kindCode
	kindQuote
	kindTable
	kindRule
)

// block is one parsed Markdown block.
type block struct {
	kind    blockKind
	level   int        // heading level (1-6)
	text    string     // paragraph / heading / blockquote text (inline markdown)
	items   []string   // list items (inline markdown per item)
	checked []bool      // task-list states, parallel to items
	lang    string     // fenced-code language (may be empty)
	code    string     // fenced-code literal body (newlines preserved)
	rows    [][]string // table cells; rows[0] is the header row
}

var (
	reHeading = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	reBullet  = regexp.MustCompile(`^[-*]\s+(.*)$`)
	reOrdered = regexp.MustCompile(`^\d+\.\s+(.*)$`)
	reTask    = regexp.MustCompile(`^[-*]\s+\[([ xX])\]\s+(.*)$`)
	reQuote   = regexp.MustCompile(`^>\s?(.*)$`)
	reSepCell = regexp.MustCompile(`^:?-{1,}:?$`)
)

// parseBlocks splits Markdown into a flat sequence of blocks.
func parseBlocks(md string) []block {
	lines := strings.Split(md, "\n")
	var blocks []block
	var para, bullets, ordered, tasks []string
	var taskStates []bool

	flushPara := func() {
		if len(para) > 0 {
			blocks = append(blocks, block{kind: kindParagraph, text: strings.Join(para, " ")})
			para = nil
		}
	}
	flushBullets := func() {
		if len(bullets) > 0 {
			blocks = append(blocks, block{kind: kindBullet, items: bullets})
			bullets = nil
		}
	}
	flushOrdered := func() {
		if len(ordered) > 0 {
			blocks = append(blocks, block{kind: kindOrdered, items: ordered})
			ordered = nil
		}
	}
	flushTasks := func() {
		if len(tasks) > 0 {
			blocks = append(blocks, block{kind: kindTask, items: tasks, checked: taskStates})
			tasks, taskStates = nil, nil
		}
	}
	flushAll := func() { flushPara(); flushBullets(); flushOrdered(); flushTasks() }

	for i := 0; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		switch {
		case trimmed == "":
			flushAll()

		case isFence(trimmed):
			flushAll()
			lang := strings.TrimSpace(strings.TrimLeft(trimmed, "`"))
			var body []string
			i++
			for i < len(lines) && !isFence(strings.TrimSpace(lines[i])) {
				body = append(body, lines[i])
				i++
			}
			blocks = append(blocks, block{kind: kindCode, lang: lang, code: strings.Join(body, "\n")})

		case reHeading.MatchString(trimmed):
			flushAll()
			m := reHeading.FindStringSubmatch(trimmed)
			blocks = append(blocks, block{kind: kindHeading, level: len(m[1]), text: m[2]})

		case isTableStart(lines, i):
			flushAll()
			b := block{kind: kindTable, rows: [][]string{splitRow(lines[i])}}
			i += 2 // consume header + separator
			for i < len(lines) && isTableRow(strings.TrimSpace(lines[i])) {
				b.rows = append(b.rows, splitRow(lines[i]))
				i++
			}
			i-- // the for-loop will re-increment
			blocks = append(blocks, b)

		case reTask.MatchString(trimmed):
			flushPara()
			flushBullets()
			flushOrdered()
			m := reTask.FindStringSubmatch(trimmed)
			tasks = append(tasks, m[2])
			taskStates = append(taskStates, strings.EqualFold(m[1], "x"))

		case reBullet.MatchString(trimmed):
			flushPara()
			flushOrdered()
			flushTasks()
			bullets = append(bullets, reBullet.FindStringSubmatch(trimmed)[1])

		case reOrdered.MatchString(trimmed):
			flushPara()
			flushBullets()
			flushTasks()
			ordered = append(ordered, reOrdered.FindStringSubmatch(trimmed)[1])

		case reQuote.MatchString(trimmed):
			flushAll()
			var q []string
			for i < len(lines) && reQuote.MatchString(strings.TrimSpace(lines[i])) {
				q = append(q, reQuote.FindStringSubmatch(strings.TrimSpace(lines[i]))[1])
				i++
			}
			i--
			blocks = append(blocks, block{kind: kindQuote, text: strings.Join(q, " ")})

		case isRule(trimmed):
			flushAll()
			blocks = append(blocks, block{kind: kindRule})

		default:
			flushBullets()
			flushOrdered()
			flushTasks()
			para = append(para, trimmed)
		}
	}
	flushAll()
	return blocks
}

func isFence(s string) bool { return strings.HasPrefix(s, "```") }

// isRule reports whether a line is a horizontal rule (---, ***, ___, or spaced
// variants), which requires at least three of a single marker character.
func isRule(s string) bool {
	t := strings.ReplaceAll(s, " ", "")
	if len(t) < 3 {
		return false
	}
	c := t[0]
	if c != '-' && c != '*' && c != '_' {
		return false
	}
	for i := 0; i < len(t); i++ {
		if t[i] != c {
			return false
		}
	}
	return true
}

// isTableStart reports whether line i begins a GFM pipe table: a row containing
// a pipe immediately followed by a separator row (|---|---|).
func isTableStart(lines []string, i int) bool {
	if i+1 >= len(lines) {
		return false
	}
	return isTableRow(strings.TrimSpace(lines[i])) && isTableSeparator(strings.TrimSpace(lines[i+1]))
}

func isTableRow(s string) bool { return strings.Contains(s, "|") && s != "" }

func isTableSeparator(s string) bool {
	for _, cell := range splitCells(s) {
		if !reSepCell.MatchString(strings.TrimSpace(cell)) {
			return false
		}
	}
	return len(splitCells(s)) > 0
}

// splitRow splits a table row into trimmed cell strings.
func splitRow(line string) []string {
	cells := splitCells(strings.TrimSpace(line))
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	return cells
}

// splitCells splits on unescaped pipes, dropping the empty leading/trailing
// fields produced by border pipes.
func splitCells(s string) []string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "|")
	s = strings.TrimSuffix(s, "|")
	return strings.Split(s, "|")
}

// ---- inline markdown -----------------------------------------------------

// inlineSeg is a run of text carrying a set of active marks.
type inlineSeg struct {
	text   string
	bold   bool
	italic bool
	code   bool
	strike bool
	href   string // non-empty => wrapped in a link
}

type style struct {
	bold, italic, code, strike bool
	href                       string
}

// parseInline splits inline Markdown into styled segments. Asterisks drive
// bold/italic, backticks drive code, ~~ drives strikethrough and [t](u) drives
// links. Underscores are deliberately left literal.
func parseInline(s string) []inlineSeg {
	var out []inlineSeg
	parseInlineStyled(s, style{}, &out)
	return coalesceSegs(out)
}

func parseInlineStyled(s string, st style, out *[]inlineSeg) {
	for len(s) > 0 {
		idx, kind, mlen := nextDelim(s)
		if idx < 0 {
			emitSeg(out, s, st)
			return
		}
		if idx > 0 {
			emitSeg(out, s[:idx], st)
		}
		rest := s[idx:]
		switch kind {
		case "code":
			inner, after, ok := matchCode(rest, mlen)
			if !ok {
				emitSeg(out, rest[:mlen], st)
				s = rest[mlen:]
				continue
			}
			cst := st
			cst.code = true
			emitSeg(out, inner, cst)
			s = after
		case "link":
			label, url, after, ok := matchLink(rest)
			if !ok {
				emitSeg(out, rest[:1], st)
				s = rest[1:]
				continue
			}
			lst := st
			lst.href = url
			parseInlineStyled(label, lst, out)
			s = after
		case "strong":
			inner, after, ok := matchEmph(rest, 2)
			if !ok {
				emitSeg(out, rest[:mlen], st)
				s = rest[mlen:]
				continue
			}
			bst := st
			bst.bold = true
			parseInlineStyled(inner, bst, out)
			s = after
		case "strike":
			inner, after, ok := matchEmph(rest, 2)
			if !ok {
				emitSeg(out, rest[:mlen], st)
				s = rest[mlen:]
				continue
			}
			sst := st
			sst.strike = true
			parseInlineStyled(inner, sst, out)
			s = after
		case "em":
			inner, after, ok := matchEmph(rest, 1)
			if !ok {
				emitSeg(out, rest[:1], st)
				s = rest[1:]
				continue
			}
			ist := st
			ist.italic = true
			parseInlineStyled(inner, ist, out)
			s = after
		}
	}
}

// nextDelim finds the next inline delimiter, returning its index, kind and
// marker length. Returns -1 when the string has no more delimiters.
func nextDelim(s string) (int, string, int) {
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '`':
			n := 1
			for i+n < len(s) && s[i+n] == '`' {
				n++
			}
			return i, "code", n
		case s[i] == '[':
			return i, "link", 1
		case strings.HasPrefix(s[i:], "**"):
			return i, "strong", 2
		case strings.HasPrefix(s[i:], "~~"):
			return i, "strike", 2
		case s[i] == '*':
			return i, "em", 1
		}
	}
	return -1, "", 0
}

// matchCode matches a code span opened by n backticks, returning its literal
// content and the remainder after the closing run.
func matchCode(rest string, n int) (inner, after string, ok bool) {
	closeSeq := strings.Repeat("`", n)
	body := rest[n:]
	idx := strings.Index(body, closeSeq)
	if idx < 0 {
		return "", "", false
	}
	return body[:idx], body[idx+n:], true
}

// matchLink matches [label](url) at the start of rest.
func matchLink(rest string) (label, url, after string, ok bool) {
	end := strings.IndexByte(rest, ']')
	if end < 0 || end+1 >= len(rest) || rest[end+1] != '(' {
		return "", "", "", false
	}
	close := strings.IndexByte(rest[end+2:], ')')
	if close < 0 {
		return "", "", "", false
	}
	return rest[1:end], rest[end+2 : end+2+close], rest[end+2+close+1:], true
}

// matchEmph matches an emphasis span whose opening delimiter is n markers long,
// applying simple flanking rules: the marker must hug non-space text on both
// sides. Returns false (treat as literal) when no valid close exists.
func matchEmph(rest string, n int) (inner, after string, ok bool) {
	delim := rest[:n]
	body := rest[n:]
	if len(body) == 0 || body[0] == ' ' {
		return "", "", false
	}
	for search := 0; ; {
		idx := strings.Index(body[search:], delim)
		if idx < 0 {
			return "", "", false
		}
		pos := search + idx
		if pos == 0 || body[pos-1] == ' ' {
			search = pos + n
			continue
		}
		return body[:pos], body[pos+n:], true
	}
}

func emitSeg(out *[]inlineSeg, text string, st style) {
	if text == "" {
		return
	}
	*out = append(*out, inlineSeg{
		text: text, bold: st.bold, italic: st.italic,
		code: st.code, strike: st.strike, href: st.href,
	})
}

// coalesceSegs merges adjacent segments that carry identical marks.
func coalesceSegs(segs []inlineSeg) []inlineSeg {
	var out []inlineSeg
	for _, s := range segs {
		if n := len(out); n > 0 && sameStyle(out[n-1], s) {
			out[n-1].text += s.text
			continue
		}
		out = append(out, s)
	}
	return out
}

func sameStyle(a, b inlineSeg) bool {
	return a.bold == b.bold && a.italic == b.italic &&
		a.code == b.code && a.strike == b.strike && a.href == b.href
}
