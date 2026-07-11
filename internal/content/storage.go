package content

import (
	"fmt"
	"html"
	"regexp"
	"strings"
)

// MarkdownToStorage converts Markdown into Confluence storage-format XHTML.
func MarkdownToStorage(md string) string {
	var sb strings.Builder
	for _, b := range parseBlocks(md) {
		switch b.kind {
		case kindHeading:
			fmt.Fprintf(&sb, "<h%d>%s</h%d>", b.level, inlineHTML(b.text), b.level)
		case kindParagraph:
			fmt.Fprintf(&sb, "<p>%s</p>", inlineHTML(b.text))
		case kindBullet:
			writeListHTML(&sb, "ul", b.items)
		case kindOrdered:
			writeListHTML(&sb, "ol", b.items)
		case kindTask:
			sb.WriteString("<ul>")
			for j, it := range b.items {
				box := "&#9744; " // ☐
				if j < len(b.checked) && b.checked[j] {
					box = "&#9745; " // ☑
				}
				fmt.Fprintf(&sb, "<li>%s%s</li>", box, inlineHTML(it))
			}
			sb.WriteString("</ul>")
		case kindCode:
			sb.WriteString(`<ac:structured-macro ac:name="code">`)
			if b.lang != "" {
				fmt.Fprintf(&sb, `<ac:parameter ac:name="language">%s</ac:parameter>`, html.EscapeString(b.lang))
			}
			fmt.Fprintf(&sb, `<ac:plain-text-body><![CDATA[%s]]></ac:plain-text-body></ac:structured-macro>`, b.code)
		case kindQuote:
			fmt.Fprintf(&sb, "<blockquote><p>%s</p></blockquote>", inlineHTML(b.text))
		case kindTable:
			writeTableHTML(&sb, b.rows)
		case kindRule:
			sb.WriteString("<hr/>")
		}
	}
	return sb.String()
}

func writeListHTML(sb *strings.Builder, tag string, items []string) {
	fmt.Fprintf(sb, "<%s>", tag)
	for _, it := range items {
		fmt.Fprintf(sb, "<li>%s</li>", inlineHTML(it))
	}
	fmt.Fprintf(sb, "</%s>", tag)
}

func writeTableHTML(sb *strings.Builder, rows [][]string) {
	sb.WriteString("<table><tbody>")
	for r, cells := range rows {
		sb.WriteString("<tr>")
		tag := "td"
		if r == 0 {
			tag = "th"
		}
		for _, c := range cells {
			fmt.Fprintf(sb, "<%s>%s</%s>", tag, inlineHTML(c), tag)
		}
		sb.WriteString("</tr>")
	}
	sb.WriteString("</tbody></table>")
}

// inlineHTML renders inline Markdown to escaped XHTML with the storage-format
// inline tags.
func inlineHTML(s string) string {
	var sb strings.Builder
	for _, sg := range parseInline(s) {
		type tag struct{ open, close string }
		var tags []tag
		if sg.href != "" {
			tags = append(tags, tag{`<a href="` + html.EscapeString(sg.href) + `">`, "</a>"})
		}
		if sg.code {
			tags = append(tags, tag{"<code>", "</code>"})
		}
		if sg.bold {
			tags = append(tags, tag{"<strong>", "</strong>"})
		}
		if sg.italic {
			tags = append(tags, tag{"<em>", "</em>"})
		}
		if sg.strike {
			tags = append(tags, tag{"<s>", "</s>"})
		}
		for _, t := range tags {
			sb.WriteString(t.open)
		}
		sb.WriteString(html.EscapeString(sg.text))
		for k := len(tags) - 1; k >= 0; k-- {
			sb.WriteString(tags[k].close)
		}
	}
	return sb.String()
}

var (
	reLiOpen     = regexp.MustCompile(`(?i)<li[^>]*>`)
	reBlockClose = regexp.MustCompile(`(?i)</(p|h[1-6])>`)
	reBr         = regexp.MustCompile(`(?i)<br\s*/?>`)
	reAnyTag     = regexp.MustCompile(`<[^>]+>`)
)

// StorageToText strips Confluence storage XHTML down to readable plain text,
// turning list items into "- " bullets and block boundaries into newlines.
func StorageToText(storage string) string {
	s := reLiOpen.ReplaceAllString(storage, "\n- ")
	s = reBlockClose.ReplaceAllString(s, "\n")
	s = reBr.ReplaceAllString(s, "\n")
	s = reAnyTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)

	var lines []string
	for ln := range strings.SplitSeq(s, "\n") {
		if ln = strings.TrimSpace(ln); ln != "" {
			lines = append(lines, ln)
		}
	}
	return strings.Join(lines, "\n")
}
