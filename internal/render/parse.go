package render

import (
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

type parser struct {
	base *url.URL
}

type context struct {
	attr attr
	link string
}

type container struct {
	blocks  []block
	pending []inline
}

func parseHTML(source, base string) []block {
	p := parser{}
	if parsed, err := url.Parse(base); err == nil {
		p.base = parsed
	}
	body := &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body}
	nodes, err := html.ParseFragment(strings.NewReader(source), body)
	if err != nil {
		return []block{paragraph{inlines: []inline{{text: sanitise(source)}}}}
	}
	var c container
	for _, n := range nodes {
		p.walk(n, &c, context{})
	}
	c.flush(alignLeft)
	return c.blocks
}

func (c *container) flush(align alignment) {
	inlines := collapse(c.pending)
	c.pending = nil
	if len(inlines) > 0 {
		c.blocks = append(c.blocks, paragraph{inlines: inlines, align: align})
	}
}

func (c *container) add(b block) {
	c.flush(alignLeft)
	c.blocks = append(c.blocks, b)
}

func sanitise(s string) string {
	clean := func(r rune) rune {
		switch {
		case r == '\n' || r == '\t':
			return r
		case r < 0x20 || (r >= 0x7f && r < 0xa0):
			return -1
		}
		return r
	}
	return strings.Map(clean, strings.ToValidUTF8(s, "�"))
}

func isSpace(r rune) bool {
	return r == ' ' || r == '\n' || r == '\t' || r == '\r' || r == '\f'
}

func collapse(inlines []inline) []inline {
	var result []inline
	atStart := true
	trim := func() {
		for len(result) > 0 {
			last := &result[len(result)-1]
			if last.brk || last.image != nil {
				return
			}
			last.text = strings.TrimRight(last.text, " ")
			if last.text != "" {
				return
			}
			result = result[:len(result)-1]
		}
	}
	for _, in := range inlines {
		if in.brk {
			trim()
			result = append(result, in)
			atStart = true
			continue
		}
		if in.image != nil {
			result = append(result, in)
			atStart = false
			continue
		}
		var text strings.Builder
		for _, r := range in.text {
			if isSpace(r) {
				if !atStart {
					text.WriteByte(' ')
					atStart = true
				}
				continue
			}
			text.WriteRune(r)
			atStart = false
		}
		if text.Len() > 0 {
			in.text = text.String()
			result = append(result, in)
		}
	}
	trim()
	for len(result) > 0 && result[len(result)-1].brk {
		result = result[:len(result)-1]
		trim()
	}
	for len(result) > 0 && result[0].brk {
		result = result[1:]
	}
	return result
}

func attribute(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

func value(n *html.Node, key string) string {
	v, _ := attribute(n, key)
	return v
}

func hasClass(n *html.Node, class string) bool {
	for _, c := range strings.Fields(value(n, "class")) {
		if c == class {
			return true
		}
	}
	return false
}

func classWithPrefix(n *html.Node, prefix string) (string, bool) {
	for _, c := range strings.Fields(value(n, "class")) {
		if rest, ok := strings.CutPrefix(c, prefix); ok {
			return rest, true
		}
	}
	return "", false
}

func isElement(n *html.Node, tags ...string) bool {
	if n.Type != html.ElementNode {
		return false
	}
	for _, tag := range tags {
		if n.Data == tag {
			return true
		}
	}
	return false
}

func find(n *html.Node, match func(*html.Node) bool) *html.Node {
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.ElementNode {
			continue
		}
		if match(child) {
			return child
		}
		if found := find(child, match); found != nil {
			return found
		}
	}
	return nil
}

func textContent(n *html.Node) string {
	var b strings.Builder
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(n)
	return sanitise(b.String())
}

func (p *parser) resolve(raw string, schemes ...string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw != sanitise(raw) || strings.ContainsAny(raw, "\n\t") {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if p.base != nil {
		parsed = p.base.ResolveReference(parsed)
	}
	for _, scheme := range schemes {
		if parsed.Scheme == scheme {
			return parsed.String()
		}
	}
	return ""
}

func hidden(n *html.Node) bool {
	switch n.Data {
	case "script", "style", "svg", "template", "clipboard-copy", "head", "title", "input", "button", "select", "textarea", "iframe", "object", "audio", "canvas":
		return true
	}
	for _, class := range []string{"sr-only", "zeroclipboard-container", "js-render-enrichment-loader", "data-footnote-backref"} {
		if hasClass(n, class) {
			return true
		}
	}
	return false
}

func paragraphAlign(n *html.Node) alignment {
	return parseAlign(value(n, "align"), value(n, "style"))
}

func parseAlign(align, style string) alignment {
	align = strings.ToLower(strings.TrimSpace(align))
	style = strings.ToLower(strings.ReplaceAll(style, " ", ""))
	switch {
	case align == "center" || strings.Contains(style, "text-align:center"):
		return alignCentre
	case align == "right" || strings.Contains(style, "text-align:right"):
		return alignRight
	}
	return alignLeft
}

func (p *parser) children(n *html.Node, c *container, ctx context) {
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		p.walk(child, c, ctx)
	}
}

func (p *parser) nested(n *html.Node, ctx context) []block {
	var c container
	p.children(n, &c, ctx)
	c.flush(alignLeft)
	return c.blocks
}

func (p *parser) inlines(n *html.Node, ctx context) []inline {
	return collapse(flatten(p.nested(n, ctx)))
}

func (p *parser) walk(n *html.Node, c *container, ctx context) {
	switch n.Type {
	case html.TextNode:
		if text := sanitise(n.Data); text != "" {
			c.pending = append(c.pending, inline{text: text, attr: ctx.attr, link: ctx.link})
		}
	case html.ElementNode:
		if !hidden(n) {
			p.element(n, c, ctx)
		}
	}
}

func (p *parser) element(n *html.Node, c *container, ctx context) {
	styled := func(a attr) {
		ctx.attr |= a
		p.children(n, c, ctx)
	}
	switch n.Data {
	case "br":
		c.pending = append(c.pending, inline{brk: true})
	case "strong", "b":
		styled(attrBold)
	case "em", "i", "cite", "var", "dfn":
		styled(attrItalic)
	case "del", "s", "strike":
		styled(attrStrike)
	case "ins", "u":
		styled(attrUnderline)
	case "code", "tt", "samp":
		styled(attrCode)
	case "kbd":
		styled(attrKbd)
	case "mark":
		styled(attrMark)
	case "sub", "sup":
		p.script(n, c, ctx)
	case "a":
		if link := p.resolve(value(n, "href"), "http", "https", "mailto"); link != "" {
			ctx.link = link
		}
		p.children(n, c, ctx)
	case "img":
		p.image(n, c, ctx)
	case "math-renderer":
		p.maths(n, c, ctx)
	case "p":
		c.flush(alignLeft)
		p.children(n, c, ctx)
		c.flush(paragraphAlign(n))
	case "h1", "h2", "h3", "h4", "h5", "h6":
		if inlines := p.inlines(n, ctx); len(inlines) > 0 {
			c.add(heading{level: int(n.Data[1] - '0'), inlines: inlines})
		}
	case "ul", "ol":
		c.add(p.list(n, ctx))
	case "blockquote":
		c.add(quote{blocks: p.nested(n, ctx)})
	case "pre":
		c.add(p.code(n, value(n, "lang")))
	case "table":
		if t := p.table(n, ctx); len(t.rows) > 0 {
			c.add(t)
		}
	case "hr":
		c.add(rule{})
	case "details":
		p.details(n, c, ctx)
	case "video":
		p.video(n, c, "")
	case "dt":
		c.flush(alignLeft)
		styled(attrBold)
		c.flush(alignLeft)
	case "dd":
		c.add(indented{blocks: p.nested(n, ctx)})
	case "div", "section":
		p.division(n, c, ctx)
	case "dl", "figure", "figcaption", "header", "footer", "article", "nav", "main", "aside", "center", "address", "fieldset", "form", "li", "tr", "td", "th", "summary", "caption":
		c.flush(alignLeft)
		p.children(n, c, ctx)
		c.flush(alignLeft)
	default:
		p.children(n, c, ctx)
	}
}

func (p *parser) suggestion(n *html.Node) codeBlock {
	block := codeBlock{lang: "suggestion"}
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type != html.ElementNode {
			return
		}
		marker, kind := "", tokenNone
		switch {
		case hasClass(n, "blob-code-deletion"):
			marker, kind = "- ", tokenDeleted
		case hasClass(n, "blob-code-addition"):
			marker, kind = "+ ", tokenInserted
		case hasClass(n, "blob-code"), hasClass(n, "blob-code-inner"):
			marker = "  "
		}
		if marker == "" {
			for child := n.FirstChild; child != nil; child = child.NextSibling {
				visit(child)
			}
			return
		}
		text := strings.TrimRight(sanitise(textContent(n)), "\n")
		for _, line := range strings.Split(text, "\n") {
			block.lines = append(block.lines, []inline{{text: marker + line, token: kind}})
		}
	}
	visit(n)
	return block
}

func (p *parser) division(n *html.Node, c *container, ctx context) {
	if hasClass(n, "js-suggested-changes-blob") {
		if block := p.suggestion(n); len(block.lines) > 0 {
			c.add(block)
			return
		}
	}
	if kind, ok := classWithPrefix(n, "markdown-alert-"); ok && hasClass(n, "markdown-alert") {
		q := quote{alert: kind, title: strings.ToUpper(kind[:1]) + kind[1:]}
		var inner container
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if child.Type == html.ElementNode && hasClass(child, "markdown-alert-title") {
				if title := strings.TrimSpace(textContent(child)); title != "" {
					q.title = title
				}
				continue
			}
			p.walk(child, &inner, ctx)
		}
		inner.flush(alignLeft)
		q.blocks = inner.blocks
		c.add(q)
		return
	}
	isPre := func(n *html.Node) bool { return n.Data == "pre" }
	if value(n, "data-type") == "mermaid" || hasClass(n, "highlight") || hasClass(n, "snippet-clipboard-content") {
		if pre := find(n, isPre); pre != nil {
			lang := value(pre, "lang")
			if lang == "" {
				lang = value(n, "data-type")
			}
			if lang == "" {
				lang = highlightLanguage(n)
			}
			c.add(p.code(pre, lang))
			return
		}
	}
	c.flush(alignLeft)
	if hasClass(n, "footnotes") {
		c.add(rule{})
	}
	p.children(n, c, ctx)
	c.flush(paragraphAlign(n))
}

func highlightLanguage(n *html.Node) string {
	lang, ok := classWithPrefix(n, "highlight-")
	if !ok {
		return ""
	}
	for _, prefix := range []string{"source-", "text-"} {
		lang = strings.TrimPrefix(lang, prefix)
	}
	return lang
}

var superscripts = map[rune]rune{
	'0': '⁰', '1': '¹', '2': '²', '3': '³', '4': '⁴', '5': '⁵', '6': '⁶', '7': '⁷', '8': '⁸', '9': '⁹',
	'+': '⁺', '-': '⁻', '=': '⁼', '(': '⁽', ')': '⁾', 'n': 'ⁿ', 'i': 'ⁱ',
}

var subscripts = map[rune]rune{
	'0': '₀', '1': '₁', '2': '₂', '3': '₃', '4': '₄', '5': '₅', '6': '₆', '7': '₇', '8': '₈', '9': '₉',
	'+': '₊', '-': '₋', '=': '₌', '(': '₍', ')': '₎',
}

func (p *parser) script(n *html.Node, c *container, ctx context) {
	isFootnote := func(n *html.Node) bool {
		_, ok := attribute(n, "data-footnote-ref")
		return ok
	}
	text := strings.TrimSpace(textContent(n))
	if find(n, isFootnote) != nil {
		c.pending = append(c.pending, inline{text: "[" + text + "]", attr: ctx.attr, link: ctx.link})
		return
	}
	table, marker := superscripts, "^"
	if n.Data == "sub" {
		table, marker = subscripts, "_"
	}
	var mapped strings.Builder
	for _, r := range text {
		replacement, ok := table[r]
		if !ok {
			c.pending = append(c.pending, inline{text: marker, attr: ctx.attr, link: ctx.link})
			p.children(n, c, ctx)
			return
		}
		mapped.WriteRune(replacement)
	}
	if mapped.Len() > 0 {
		c.pending = append(c.pending, inline{text: mapped.String(), attr: ctx.attr, link: ctx.link})
	}
}

func (p *parser) image(n *html.Node, c *container, ctx context) {
	alt := strings.TrimSpace(sanitise(value(n, "alt")))
	if hasClass(n, "emoji") {
		c.pending = append(c.pending, inline{text: alt, attr: ctx.attr, link: ctx.link})
		return
	}
	source := p.resolve(value(n, "src"), "http", "https")
	if source == "" {
		if alt != "" {
			c.pending = append(c.pending, inline{text: alt, attr: ctx.attr, link: ctx.link})
		}
		return
	}
	c.pending = append(c.pending, inline{
		attr:  ctx.attr,
		link:  ctx.link,
		image: &imageRef{url: source, alt: alt, link: ctx.link, width: pixels(value(n, "width")), height: pixels(value(n, "height"))},
	})
}

func pixels(attribute string) int {
	n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(attribute), "px"))
	if err != nil || n < 1 || n > 1<<15 {
		return 0
	}
	return n
}

func (p *parser) maths(n *html.Node, c *container, ctx context) {
	text := strings.TrimSpace(textContent(n))
	if !hasClass(n, "js-display-math") {
		c.pending = append(c.pending, inline{text: text, attr: ctx.attr | attrCode, link: ctx.link})
		return
	}
	text = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(text, "$$"), "$$"))
	block := codeBlock{lang: "math"}
	for _, line := range strings.Split(text, "\n") {
		block.lines = append(block.lines, []inline{{text: line}})
	}
	c.add(block)
}

func (p *parser) video(n *html.Node, c *container, name string) {
	source := p.resolve(value(n, "src"), "http", "https")
	if source == "" {
		if child := find(n, func(n *html.Node) bool { return n.Data == "source" }); child != nil {
			source = p.resolve(value(child, "src"), "http", "https")
		}
	}
	if name == "" {
		name = "video"
	}
	c.add(paragraph{inlines: []inline{{text: "▶ " + name, link: source}}})
}

func (p *parser) details(n *html.Node, c *container, ctx context) {
	var summary *html.Node
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		if isElement(child, "summary") {
			summary = child
			break
		}
	}
	if video := find(n, func(n *html.Node) bool { return n.Data == "video" }); video != nil && hasClass(n, "details-reset") {
		name := ""
		if summary != nil {
			name = strings.Join(strings.Fields(textContent(summary)), " ")
		}
		p.video(video, c, name)
		return
	}
	_, open := attribute(n, "open")
	d := details{open: open}
	if summary != nil {
		d.summary = p.inlines(summary, ctx)
	}
	if len(d.summary) == 0 {
		d.summary = []inline{{text: "Details"}}
	}
	var inner container
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		if child != summary {
			p.walk(child, &inner, ctx)
		}
	}
	inner.flush(alignLeft)
	d.blocks = inner.blocks
	c.add(d)
}

func (p *parser) list(n *html.Node, ctx context) list {
	result := list{ordered: n.Data == "ol", start: 1}
	if start, err := strconv.Atoi(value(n, "start")); err == nil {
		result.start = start
	}
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		if !isElement(child, "li") {
			continue
		}
		item := listItem{blocks: p.nested(child, ctx)}
		isCheckbox := func(n *html.Node) bool { return n.Data == "input" && value(n, "type") == "checkbox" }
		if hasClass(child, "task-list-item") {
			if box := find(child, isCheckbox); box != nil {
				item.task = taskOpen
				if _, checked := attribute(box, "checked"); checked {
					item.task = taskDone
				}
			}
		}
		for grandchild := child.FirstChild; grandchild != nil; grandchild = grandchild.NextSibling {
			if isElement(grandchild, "p") {
				result.loose = true
			}
		}
		result.items = append(result.items, item)
	}
	return result
}

var tokens = map[string]token{
	"pl-c": tokenComment, "pl-k": tokenKeyword, "pl-s": tokenString, "pl-pds": tokenString,
	"pl-sr": tokenString, "pl-c1": tokenConstant, "pl-cce": tokenConstant, "pl-en": tokenEntity,
	"pl-e": tokenEntity, "pl-ent": tokenTag, "pl-v": tokenVariable, "pl-smi": tokenVariable,
	"pl-mi1": tokenInserted, "pl-md": tokenDeleted, "pl-mc": tokenChanged, "pl-mdr": tokenHunk,
	"pl-mh": tokenHunk, "pl-ms": tokenHunk,
}

func (p *parser) code(n *html.Node, lang string) codeBlock {
	var pieces []inline
	var visit func(*html.Node, token)
	visit = func(n *html.Node, current token) {
		switch n.Type {
		case html.TextNode:
			pieces = append(pieces, inline{text: sanitise(n.Data), token: current})
		case html.ElementNode:
			if n.Data == "br" {
				pieces = append(pieces, inline{text: "\n"})
				return
			}
			if lang == "" && n.Data == "code" {
				lang, _ = classWithPrefix(n, "language-")
			}
			for _, class := range strings.Fields(value(n, "class")) {
				if t, ok := tokens[class]; ok {
					current = t
				}
			}
			for child := n.FirstChild; child != nil; child = child.NextSibling {
				visit(child, current)
			}
		}
	}
	visit(n, tokenNone)

	block := codeBlock{lang: lang, lines: [][]inline{nil}}
	for _, piece := range pieces {
		for i, part := range strings.Split(piece.text, "\n") {
			if i > 0 {
				block.lines = append(block.lines, nil)
			}
			if part != "" {
				last := len(block.lines) - 1
				block.lines[last] = append(block.lines[last], inline{text: part, token: piece.token})
			}
		}
	}
	for len(block.lines) > 1 && len(block.lines[len(block.lines)-1]) == 0 {
		block.lines = block.lines[:len(block.lines)-1]
	}
	for len(block.lines) > 1 && len(block.lines[0]) == 0 {
		block.lines = block.lines[1:]
	}
	return block
}

func (p *parser) table(n *html.Node, ctx context) table {
	var result table
	var rows func(*html.Node, bool)
	rows = func(n *html.Node, inHead bool) {
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			switch {
			case isElement(child, "thead"):
				rows(child, true)
			case isElement(child, "tbody", "tfoot"):
				rows(child, false)
			case isElement(child, "tr"):
				var row []tableCell
				for cell := child.FirstChild; cell != nil; cell = cell.NextSibling {
					if !isElement(cell, "td", "th") {
						continue
					}
					row = append(row, tableCell{
						inlines: p.inlines(cell, ctx),
						header:  cell.Data == "th",
						align:   paragraphAlign(cell),
					})
				}
				if len(row) == 0 {
					continue
				}
				if inHead && result.headRows == len(result.rows) {
					result.headRows++
				}
				result.rows = append(result.rows, row)
			}
		}
	}
	rows(n, false)
	return result
}

func flatten(blocks []block) []inline {
	var result []inline
	join := func(inlines []inline) {
		if len(inlines) == 0 {
			return
		}
		if len(result) > 0 {
			result = append(result, inline{brk: true})
		}
		result = append(result, inlines...)
	}
	for _, b := range blocks {
		switch b := b.(type) {
		case paragraph:
			join(b.inlines)
		case heading:
			join(b.inlines)
		case list:
			for _, item := range b.items {
				join(append([]inline{{text: "• "}}, flatten(item.blocks)...))
			}
		case quote:
			join(flatten(b.blocks))
		case details:
			join(b.summary)
			join(flatten(b.blocks))
		case indented:
			join(flatten(b.blocks))
		case codeBlock:
			for _, line := range b.lines {
				styled := make([]inline, len(line))
				for i, piece := range line {
					piece.attr |= attrCode
					styled[i] = piece
				}
				if len(styled) > 0 {
					join(styled)
				}
			}
		case table:
			for _, row := range b.rows {
				for _, cell := range row {
					join(cell.inlines)
				}
			}
		}
	}
	return result
}
