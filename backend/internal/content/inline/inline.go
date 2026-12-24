// Package inline parses the inline markup of content: bold, italic, underline, code and links
// (ARCHITECTURE §6.11, D114). The reader parses the same way in frontend/src/lib/inline-markup.ts;
// documents/fixtures/inline-markup.cases.json holds the two equal.
package inline

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Kind says what a node is.
type Kind string

// The kinds of node.
const (
	Text      Kind = "text"
	Code      Kind = "code"
	Link      Kind = "link"
	BoldRun   Kind = "bold"
	Italic    Kind = "italic"
	Underline Kind = "underline"
)

// Node is a piece of parsed text. Text holds the words of a text or code node and the label of a
// link; Children hold what a bold, italic or underline node wraps.
type Node struct {
	Kind     Kind
	Text     string
	URL      string
	Children []Node
}

type item struct {
	node Node
	// The fields below are for a run of markers that has not been paired yet (length > 0).
	marker byte
	length int
	opens  bool
	closes bool
}

var codeSpan = regexp.MustCompile("^`([^`]+)`")

// Parse reads the inline markup of one line. A marker without a partner stays text.
func Parse(text string) []Node {
	var items []item
	for index := 0; index < len(text); {
		next, size := readItem(text, index)
		index += size
		if next.length > 0 {
			items = closeOrOpen(items, next)
		} else {
			items = append(items, next)
		}
	}
	return toNodes(items)
}

func readItem(text string, index int) (item, int) {
	rest := text[index:]
	switch marker := rest[0]; marker {
	case '`':
		if span := codeSpan.FindStringSubmatch(rest); span != nil {
			return item{node: Node{Kind: Code, Text: span[1]}}, len(span[0])
		}
	case '[':
		if link, size := readLink(rest); size > 0 {
			return item{node: link}, size
		}
	case '*', '+':
		size := len(rest) - len(strings.TrimLeft(rest, string(marker)))
		before, _ := utf8.DecodeLastRuneInString(text[:index])
		after, _ := utf8.DecodeRuneInString(rest[size:])
		if index == 0 {
			before = ' '
		}
		if size == len(rest) {
			after = ' '
		}
		return readDelimiter(marker, size, before, after), size
	default:
		size := strings.IndexAny(rest, "`[*+")
		if size < 0 {
			size = len(rest)
		}
		return textItem(rest[:size]), size
	}
	return textItem(rest[:1]), 1
}

// readLink reads `[label](url)` at the start of the text. Not a regular expression: Go's takes
// seconds on thousands of unclosed brackets.
func readLink(text string) (Node, int) {
	labelEnd := strings.IndexByte(text, ']')
	if labelEnd < 2 || !strings.HasPrefix(text[labelEnd+1:], "(") || strings.Contains(text[:labelEnd], "\n") {
		return Node{}, 0
	}
	address := text[labelEnd+2:]
	end := strings.IndexFunc(address, func(char rune) bool { return char == ')' || unicode.IsSpace(char) })
	if end < 0 || address[end] != ')' {
		return Node{}, 0
	}
	return Node{Kind: Link, Text: text[1:labelEnd], URL: address[:end]}, labelEnd + 2 + end + 1
}

func textItem(text string) item { return item{node: Node{Kind: Text, Text: text}} }

func isWord(char rune) bool {
	return unicode.IsLetter(char) || unicode.IsNumber(char) || unicode.IsMark(char)
}

func readDelimiter(marker byte, length int, before, after rune) item {
	isMarkup := (marker == '*' && length <= 3) || (marker == '+' && length == 2)
	const quotes = "\"'“”‘’"
	isQuoted := length == 1 && strings.ContainsRune(quotes, before) && strings.ContainsRune(quotes, after)
	if !isMarkup || isQuoted {
		return textItem(strings.Repeat(string(marker), length))
	}
	// `**` may touch a word (`**thread**s`). `*` and `++` also appear in code and maths, so they may not.
	strict := marker == '+' || length == 1
	return item{marker: marker, length: length,
		opens:  !unicode.IsSpace(after) && (!strict || !isWord(before) && !strings.ContainsRune("/.", before) && !strings.ContainsRune(",.;:)]}/=", after)),
		closes: !unicode.IsSpace(before) && (!strict || !isWord(after) && after != '/' && !strings.ContainsRune("([{/", before)),
	}
}

func closeOrOpen(items []item, closer item) []item {
	left := closer.length
	for closer.closes && left > 0 {
		from := len(items) - 1
		for from >= 0 && (items[from].length == 0 || items[from].marker != closer.marker || pairLength(items[from].length, left) == 0) {
			from--
		}
		if from < 0 {
			break
		}
		opener := items[from]
		paired := pairLength(opener.length, left)
		node := wrap(closer.marker, paired, toNodes(items[from+1:]))
		items = items[:from]
		if opener.length > paired {
			opener.length -= paired
			items = append(items, opener)
		}
		items = append(items, item{node: node})
		left -= paired
	}
	if left == 0 {
		return items
	}
	if closer.opens {
		closer.length = left
		return append(items, closer)
	}
	return append(items, textItem(strings.Repeat(string(closer.marker), left)))
}

// pairLength is how many markers two runs share: equal runs pair whole, and a run of three also
// pairs with one or two.
func pairLength(opener, closer int) int {
	switch {
	case opener == closer, closer == 3:
		return opener
	case opener == 3:
		return closer
	}
	return 0
}

func wrap(marker byte, length int, children []Node) Node {
	switch {
	case marker == '+':
		return Node{Kind: Underline, Children: children}
	case length == 1:
		return Node{Kind: Italic, Children: children}
	case length == 2:
		return Node{Kind: BoldRun, Children: children}
	}
	return Node{Kind: BoldRun, Children: []Node{{Kind: Italic, Children: children}}}
}

// toNodes turns an unmatched marker into text and joins neighbouring texts.
func toNodes(items []item) []Node {
	var nodes []Node
	for _, next := range items {
		node := next.node
		if next.length > 0 {
			node = Node{Kind: Text, Text: strings.Repeat(string(next.marker), next.length)}
		}
		if last := len(nodes) - 1; node.Kind == Text && last >= 0 && nodes[last].Kind == Text {
			nodes[last].Text += node.Text
			continue
		}
		nodes = append(nodes, node)
	}
	return nodes
}

// Plain is the text without its markup, as a reader hears it.
func Plain(text string) string { return plain(Parse(text)) }

func plain(nodes []Node) string {
	var out strings.Builder
	for _, node := range nodes {
		out.WriteString(node.Text)
		out.WriteString(plain(node.Children))
	}
	return out.String()
}

// Bold lists the bold runs of a text as plain text, in order.
func Bold(text string) []string { return bold(Parse(text)) }

func bold(nodes []Node) []string {
	var runs []string
	for _, node := range nodes {
		if node.Kind == BoldRun {
			runs = append(runs, plain(node.Children))
			continue
		}
		runs = append(runs, bold(node.Children)...)
	}
	return runs
}

var tags = map[Kind]string{Code: "code", BoldRun: "b", Italic: "i", Underline: "u"}

// Rendered writes parsed text with a tag around each piece, for reports and tests. It is not HTML:
// nothing is escaped.
func Rendered(nodes []Node) string {
	var out strings.Builder
	for _, node := range nodes {
		switch {
		case node.Kind == Link && isHTTPS(node.URL):
			out.WriteString(`<a href="` + node.URL + `">` + node.Text + `</a>`)
		case tags[node.Kind] == "":
			out.WriteString(node.Text)
		default:
			out.WriteString("<" + tags[node.Kind] + ">" + node.Text + Rendered(node.Children) + "</" + tags[node.Kind] + ">")
		}
	}
	return out.String()
}

func isHTTPS(address string) bool {
	parsed, err := url.Parse(address)
	return err == nil && strings.HasPrefix(address, "https://") && parsed.Hostname() != ""
}

var (
	paragraphBreak = regexp.MustCompile(`\n{2,}`)
	numbered       = regexp.MustCompile(`^\d{1,3}[.)]\s+`)
)

// Lines splits prose into the pieces the reader parses one by one: a paragraph, or each item of a list.
func Lines(text string) []string {
	var out []string
	for _, chunk := range paragraphBreak.Split(strings.ReplaceAll(text, "\r\n", "\n"), -1) {
		if chunk = strings.TrimSpace(chunk); chunk == "" {
			continue
		}
		lines := strings.Split(chunk, "\n")
		bullets, numbers := true, true
		for index := range lines {
			lines[index] = strings.TrimSpace(lines[index])
			bullets = bullets && strings.HasPrefix(lines[index], "- ")
			numbers = numbers && numbered.MatchString(lines[index])
		}
		if !bullets && !numbers {
			out = append(out, strings.Join(lines, " "))
			continue
		}
		for _, line := range lines {
			if bullets {
				out = append(out, strings.TrimSpace(line[2:]))
			} else {
				out = append(out, strings.TrimSpace(numbered.ReplaceAllString(line, "")))
			}
		}
	}
	return out
}
