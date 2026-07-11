package content

import (
	"fmt"
	"strings"
)

// MarkdownToADF converts Markdown into an Atlassian Document Format doc node
// (as map[string]any, ready to embed in a Jira request body).
func MarkdownToADF(md string) map[string]any {
	var nodes []any
	for i, b := range parseBlocks(md) {
		switch b.kind {
		case kindHeading:
			if inl := inlineNodes(b.text); len(inl) > 0 {
				nodes = append(nodes, map[string]any{
					"type":    "heading",
					"attrs":   map[string]any{"level": b.level},
					"content": inl,
				})
			}
		case kindParagraph:
			nodes = append(nodes, paragraph(b.text))
		case kindBullet:
			nodes = append(nodes, listNode("bulletList", b.items))
		case kindOrdered:
			nodes = append(nodes, listNode("orderedList", b.items))
		case kindTask:
			nodes = append(nodes, taskListNode(i, b.items, b.checked))
		case kindCode:
			nodes = append(nodes, codeBlockNode(b.lang, b.code))
		case kindQuote:
			nodes = append(nodes, map[string]any{
				"type": "blockquote", "content": []any{paragraph(b.text)},
			})
		case kindTable:
			nodes = append(nodes, tableNode(b.rows))
		case kindRule:
			nodes = append(nodes, map[string]any{"type": "rule"})
		}
	}
	if nodes == nil {
		// ADF requires at least one content node; an empty paragraph is valid.
		nodes = []any{map[string]any{"type": "paragraph"}}
	}
	return map[string]any{"type": "doc", "version": 1, "content": nodes}
}

// paragraph builds a paragraph node; empty text yields an empty (but valid) one.
func paragraph(text string) map[string]any {
	if inl := inlineNodes(text); len(inl) > 0 {
		return map[string]any{"type": "paragraph", "content": inl}
	}
	return map[string]any{"type": "paragraph"}
}

// inlineNodes converts inline Markdown into a slice of ADF text nodes with marks.
func inlineNodes(text string) []any {
	var nodes []any
	for _, sg := range parseInline(text) {
		if sg.text == "" {
			continue
		}
		node := map[string]any{"type": "text", "text": sg.text}
		if marks := segMarks(sg); len(marks) > 0 {
			node["marks"] = marks
		}
		nodes = append(nodes, node)
	}
	return nodes
}

func segMarks(sg inlineSeg) []any {
	var marks []any
	if sg.code {
		// ADF's code mark is mutually exclusive with strong/em/strike (only a
		// link may accompany it); combining them is rejected as INVALID_INPUT.
		marks = append(marks, map[string]any{"type": "code"})
		if sg.href != "" {
			marks = append(marks, linkMark(sg.href))
		}
		return marks
	}
	if sg.bold {
		marks = append(marks, map[string]any{"type": "strong"})
	}
	if sg.italic {
		marks = append(marks, map[string]any{"type": "em"})
	}
	if sg.strike {
		marks = append(marks, map[string]any{"type": "strike"})
	}
	if sg.href != "" {
		marks = append(marks, linkMark(sg.href))
	}
	return marks
}

func linkMark(href string) map[string]any {
	return map[string]any{"type": "link", "attrs": map[string]any{"href": href}}
}

// listNode builds a bulletList or orderedList node from item texts.
func listNode(kind string, items []string) map[string]any {
	var lis []any
	for _, it := range items {
		lis = append(lis, map[string]any{
			"type": "listItem", "content": []any{paragraph(it)},
		})
	}
	return map[string]any{"type": kind, "content": lis}
}

// taskListNode builds an ADF taskList. localIds are derived from the block and
// item indices so output is deterministic.
func taskListNode(blockIdx int, items []string, checked []bool) map[string]any {
	var tis []any
	for j, it := range items {
		state := "TODO"
		if j < len(checked) && checked[j] {
			state = "DONE"
		}
		content := inlineNodes(it)
		if content == nil {
			content = []any{}
		}
		tis = append(tis, map[string]any{
			"type": "taskItem",
			"attrs": map[string]any{
				"localId": fmt.Sprintf("task-%d-%d", blockIdx, j),
				"state":   state,
			},
			"content": content,
		})
	}
	return map[string]any{
		"type":    "taskList",
		"attrs":   map[string]any{"localId": fmt.Sprintf("tasklist-%d", blockIdx)},
		"content": tis,
	}
}

// codeBlockNode builds a codeBlock; language is omitted when unknown and the
// text child is omitted when the body is empty (both valid ADF).
func codeBlockNode(lang, code string) map[string]any {
	attrs := map[string]any{}
	if lang != "" {
		attrs["language"] = lang
	}
	n := map[string]any{"type": "codeBlock", "attrs": attrs}
	if code != "" {
		n["content"] = []any{map[string]any{"type": "text", "text": code}}
	}
	return n
}

// tableNode builds an ADF table; the first row is rendered as header cells.
func tableNode(rows [][]string) map[string]any {
	var trows []any
	for r, cells := range rows {
		cellType := "tableCell"
		if r == 0 {
			cellType = "tableHeader"
		}
		var tcells []any
		for _, c := range cells {
			tcells = append(tcells, map[string]any{
				"type":    cellType,
				"attrs":   map[string]any{},
				"content": []any{paragraph(c)},
			})
		}
		trows = append(trows, map[string]any{"type": "tableRow", "content": tcells})
	}
	return map[string]any{
		"type":    "table",
		"attrs":   map[string]any{"isNumberColumnEnabled": false, "layout": "default"},
		"content": trows,
	}
}

// ADFToText renders an ADF doc (map[string]any) down to plain text, with block
// nodes separated by newlines. Accepts the decoded-JSON shape returned by the
// Jira API as well.
func ADFToText(adf any) string {
	m, ok := adf.(map[string]any)
	if !ok {
		return ""
	}
	var blocks []string
	for _, c := range childContent(m) {
		if s := renderBlock(c); s != "" {
			blocks = append(blocks, s)
		}
	}
	return strings.Join(blocks, "\n")
}

func renderBlock(n any) string {
	m, _ := n.(map[string]any)
	switch m["type"] {
	case "bulletList", "orderedList":
		var items []string
		for _, it := range childContent(m) {
			items = append(items, "- "+inlineText(it))
		}
		return strings.Join(items, "\n")
	default:
		return inlineText(m)
	}
}

// inlineText concatenates the visible text of n's inline descendants. It also
// surfaces nodes that carry their content in attrs rather than a text child:
// smart links (inlineCard/blockCard → URL), mentions, and emoji. Without this,
// smart-link URLs (e.g. a PR link pasted into a description) render as nothing.
func inlineText(n any) string {
	m, ok := n.(map[string]any)
	if !ok {
		return ""
	}
	switch m["type"] {
	case "text":
		return textWithLink(m)
	case "inlineCard", "blockCard", "embedCard":
		return cardURL(m)
	case "mention":
		return attrString(m, "text")
	case "emoji":
		if s := attrString(m, "text"); s != "" {
			return s
		}
		return attrString(m, "shortName")
	case "hardBreak":
		return "\n"
	}
	var sb strings.Builder
	for _, c := range childContent(m) {
		sb.WriteString(inlineText(c))
	}
	return sb.String()
}

// textWithLink returns a text node's content, appending the link target when the
// node carries a link mark whose href isn't already the visible text.
func textWithLink(m map[string]any) string {
	t, _ := m["text"].(string)
	href := linkHref(m)
	if href != "" && href != t {
		return t + " (" + href + ")"
	}
	return t
}

func linkHref(m map[string]any) string {
	marks, _ := m["marks"].([]any)
	for _, mk := range marks {
		mm, _ := mk.(map[string]any)
		if mm["type"] == "link" {
			if a, ok := mm["attrs"].(map[string]any); ok {
				if h, ok := a["href"].(string); ok {
					return h
				}
			}
		}
	}
	return ""
}

// cardURL pulls the URL out of a smart-link card node (attrs.url, or attrs.data.url).
func cardURL(m map[string]any) string {
	if u := attrString(m, "url"); u != "" {
		return u
	}
	if a, ok := m["attrs"].(map[string]any); ok {
		if d, ok := a["data"].(map[string]any); ok {
			if u, ok := d["url"].(string); ok {
				return u
			}
		}
	}
	return ""
}

func attrString(m map[string]any, key string) string {
	if a, ok := m["attrs"].(map[string]any); ok {
		if s, ok := a[key].(string); ok {
			return s
		}
	}
	return ""
}

func childContent(m map[string]any) []any {
	c, _ := m["content"].([]any)
	return c
}
