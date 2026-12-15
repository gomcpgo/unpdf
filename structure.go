// Copyright 2026 The unpdf Authors
// SPDX-License-Identifier: Apache-2.0

package unpdf

import (
	"context"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// BlockKind says what part a block plays in the document.
type BlockKind int

const (
	// Paragraph is body text, and anything not recognised as something
	// else.
	Paragraph BlockKind = iota
	// Heading is a title or section heading. Block.Level is its rank, from
	// 1 for the largest.
	Heading
	// ListItem is one item of a bulleted or numbered list. Block.Marker is
	// its bullet or number as printed, and Block.Level its depth, from 0.
	ListItem
)

func (k BlockKind) String() string {
	switch k {
	case Heading:
		return "heading"
	case ListItem:
		return "list item"
	}
	return "paragraph"
}

// styleModel is what a document's pages have in common typographically: the
// size of its body text, and the larger sizes it sets headings in.
type styleModel struct {
	body     float64
	headings []float64 // sizes above the body size, largest first
	boldBody bool      // most body text is bold, so bold marks nothing
	text     []float64 // other sizes that running text is set in
	// tagsHeadings reports that the document's structure tree marks
	// headings, so that its word on what is a heading can be taken.
	tagsHeadings bool
	// sections holds the section numbers, "2.1", that start lines read as
	// numbered headings on the pages sampled, at body size or larger.
	sections map[string]bool
}

// styleSample is how many pages are read to learn a document's styles.
const styleSample = 24

// roundSize puts font sizes that differ by rounding into one bucket.
func roundSize(size float64) float64 { return math.Round(size*2) / 2 }

// style returns the document's style model, reading a sample of its pages
// on first use.
func (d *Document) style(ctx context.Context) (*styleModel, error) {
	if d.styles != nil {
		return d.styles, nil
	}
	n := d.NumPages()
	var sample []int
	if n <= styleSample {
		for i := 1; i <= n; i++ {
			sample = append(sample, i)
		}
	} else {
		for i := 0; i < styleSample; i++ {
			sample = append(sample, 1+i*(n-1)/(styleSample-1))
		}
	}
	chars := map[float64]int{}
	bold := map[float64]int{}
	long := map[float64]int{} // characters in blocks too long to be headings
	type numbered struct {
		key  string
		size float64
	}
	var sections []numbered
	tagged := false
	for _, num := range sample {
		page, err := d.Page(ctx, num)
		if err != nil {
			if cerr := ctx.Err(); cerr != nil {
				return nil, cerr
			}
			continue
		}
		blocks, err := page.layout(ctx, false)
		if err != nil {
			return nil, err
		}
		for _, b := range blocks {
			// A heading that the tree names and the page has no text for, one
			// drawn as a picture, tells nothing about the headings in the text.
			if page.tags != nil && b.Group > 0 && b.Group <= len(page.tags.groups) {
				tagged = tagged || page.tags.groups[b.Group-1].kind == Heading
			}
			if b.Furniture || b.Angle != 0 {
				continue
			}
			if len(b.Lines) == 1 && len(b.Lines[0].Words) > 1 && sectionNumber(b.Lines[0].Words[0].Text) != nil {
				words := make([]Word, len(b.Lines[0].Words))
				for i, w := range b.Lines[0].Words {
					words[i] = Word{Text: w.Text, Box: Box(w.Box), Size: w.Size}
				}
				if nums := numberedLine(words); nums != nil {
					sections = append(sections, numbered{sectionKey(nums), roundSize(words[1].Size)})
				}
			}
			for _, l := range b.Lines {
				for _, w := range l.Words {
					size := roundSize(w.Size)
					chars[size] += len(w.Text)
					if len(b.Lines) > maxHeadingLines {
						long[size] += len(w.Text)
					}
					if w.Bold {
						bold[size] += len(w.Text)
					}
				}
			}
		}
	}
	m := &styleModel{tagsHeadings: tagged}
	most := 0
	for size, c := range chars {
		if c > most || (c == most && size < m.body) {
			m.body, most = size, c
		}
	}
	m.boldBody = bold[m.body]*2 > most
	m.sections = map[string]bool{}
	for _, s := range sections {
		if s.size >= m.body*0.95 {
			m.sections[s.key] = true
		}
	}
	for size, c := range chars {
		if size < m.body*headingRatio || c < 3 {
			continue
		}
		// A larger size that is used for whole paragraphs is a second body
		// size, for a letter before the accounts or the main column beside
		// the notes. Headings are short.
		if c >= 200 && long[size]*100 >= c*30 {
			m.text = append(m.text, size)
			continue
		}
		m.headings = append(m.headings, size)
	}
	sort.Sort(sort.Reverse(sort.Float64Slice(m.headings)))
	// Sizes within a few percent of each other are one level, not two: a
	// title in 24 point and a subtitle in 23 do not make a hierarchy.
	merged := m.headings[:0]
	for _, size := range m.headings {
		if n := len(merged); n > 0 && merged[n-1] <= size*1.08 {
			continue
		}
		merged = append(merged, size)
	}
	m.headings = merged
	d.styles = m
	return m, nil
}

const (
	// headingRatio is how much larger than body text a heading must be to
	// be one on size alone.
	headingRatio = 1.12
	// maxHeadingChars and maxHeadingLines bound what can be a heading: it
	// is short.
	maxHeadingChars = 200
	maxHeadingLines = 3
)

// headingLevel returns the heading level of a block, or 0 when it is not a
// heading. A block is a heading when it is short and either set larger than
// the body text or set in bold where the body is not.
func (m *styleModel) headingLevel(b *Block) int {
	if len(b.Lines) == 0 || len(b.Lines) > maxHeadingLines {
		return 0
	}
	chars, letters, boldChars := 0, 0, 0
	size := 0.0
	var last rune
	for _, l := range b.Lines {
		for _, w := range l.Words {
			chars += len(w.Text) + 1
			if w.Bold {
				boldChars += len(w.Text) + 1
			}
			size = math.Max(size, roundSize(w.Size))
			for _, r := range w.Text {
				if unicode.IsLetter(r) {
					letters++
				}
				last = r
			}
		}
	}
	if chars > maxHeadingChars || letters < 2 {
		return 0
	}
	// A line of a table of contents: a title, dot leaders, a page number.
	if text := b.Text(); strings.Contains(text, "...") || strings.Contains(text, ". . .") {
		return 0
	}
	// Words spread across the line are the cells of a table row, however
	// bold: a header row is not a heading.
	for _, l := range b.Lines {
		for i := 1; i < len(l.Words); i++ {
			gap := l.Words[i].Box.X0 - l.Words[i-1].Box.X1
			if l.RTL {
				gap = l.Words[i-1].Box.X0 - l.Words[i].Box.X1
			}
			if gap > 2*l.Words[i].Size {
				return 0
			}
		}
	}
	// A bullet starts a list item, whatever its size.
	if first := []rune(b.Lines[0].Words[0].Text); len(first) == 1 && strings.ContainsRune(bullets, first[0]) {
		return 0
	}
	textSize := false
	for _, t := range m.text {
		textSize = textSize || size == t
	}
	if m.body > 0 && size >= m.body*headingRatio && !textSize {
		// Rank by size among the sizes the document uses for headings.
		for i, h := range m.headings {
			// The smallest size of a merged group stands for the group.
			if size >= h || i+1 == len(m.headings) || size > m.headings[i+1]*1.08 {
				return min(i+1, 6)
			}
		}
		return min(len(m.headings)+1, 6)
	}
	// Bold at body size: a run-in or minor heading. It ends without the full
	// stop a bold sentence would have, and it is one line or two.
	if !m.boldBody && boldChars == chars && size >= m.body*0.95 && len(b.Lines) <= 2 && chars <= 120 &&
		last != '.' && last != ',' && last != ';' && last != ':' {
		return min(len(m.headings)+1, 6)
	}
	return 0
}

// bullets are the characters that start an item of a bulleted list.
const bullets = "•◦▪▫●○■□‣⁃∙·➢➤►▶✓✔–—-*"

// listMarker reports whether word, the first word of a line, is a list
// marker. certain is false for markers that are also common at the start of
// ordinary sentences, such as "A." or "I.": those count only next to other
// list items.
func listMarker(word string) (ordered, certain, ok bool) {
	r := []rune(word)
	if len(r) == 1 && strings.ContainsRune(bullets, r[0]) {
		return false, true, true
	}
	// Ordered: "1." "1)" "(1)" "a." "a)" "(a)" "iv." and the like.
	s := word
	open := strings.HasPrefix(s, "(")
	s = strings.TrimPrefix(s, "(")
	if len(s) < 2 {
		return false, false, false
	}
	closer := s[len(s)-1]
	if closer != '.' && closer != ')' || (open && closer != ')') {
		return false, false, false
	}
	body := s[:len(s)-1]
	digits, letters := 0, 0
	for _, c := range body {
		switch {
		case c >= '0' && c <= '9':
			digits++
		case unicode.IsLetter(c) && c < 0x80:
			letters++
		default:
			return false, false, false
		}
	}
	switch {
	case digits > 0 && letters == 0 && digits <= 3:
		return true, true, true
	case letters == 1 && digits == 0:
		// A single letter with a closing bracket is a marker; with a full
		// stop it may be an initial.
		return true, closer == ')', true
	case letters > 1 && letters <= 6 && digits == 0 && strings.Trim(strings.ToLower(body), "ivxlcdm") == "":
		return true, false, true // roman numerals, or a short word such as "mix."
	}
	return false, false, false
}

// markerShape reduces a list marker to its style: "(a)" and "(b)" have the
// same shape, "a." and "1." do not.
func markerShape(marker string) string {
	var b strings.Builder
	for _, r := range marker {
		switch {
		case r >= '0' && r <= '9':
			r = '1'
		case unicode.IsUpper(r):
			r = 'A'
		case unicode.IsLower(r):
			r = 'a'
		}
		if n := b.Len(); n == 0 || rune(b.String()[n-1]) != r || (r != '1' && r != 'A' && r != 'a') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// classify sorts a page's blocks into headings, list items and paragraphs.
// A block that holds several list items, or a paragraph followed by list
// items, is split so that each item is a block of its own.
func classify(blocks []Block, m *styleModel, titles []outlineTitle, drawn []Box) []Block {
	sections := m.numberedHeadings(blocks)
	dotted := drawnBullets(blocks, drawn)
	out := make([]Block, 0, len(blocks))
	for i, b := range blocks {
		if b.Furniture || b.Angle != 0 || b.fixed {
			out = append(out, b)
			continue
		}
		// The document's own outline is the best evidence there is: a
		// short block with the text of an outline entry for this page is
		// that entry's heading, at the entry's depth.
		if level := outlineLevel(&b, titles); level > 0 {
			b.Kind, b.Level = Heading, level
			out = append(out, b)
			continue
		}
		// A numbered heading, "2. Results", starts like a list item. Size
		// and weight decide.
		// Where the document tags its headings, a block it tags as
		// something else is not one, however it is set.
		if level := m.headingLevel(&b); level > 0 && !(b.tagged && m.tagsHeadings) {
			b.Kind, b.Level = Heading, level
			b.looks = true
			out = append(out, b)
			continue
		}
		if sections[i] > 0 {
			b.Kind, b.Level = Heading, sections[i]
			out = append(out, b)
			continue
		}
		out = append(out, splitList(b, dotted, i)...)
	}

	// Markers that could also be ordinary words, "A." or "I.", count only
	// beside an item numbered in the same style.
	for i := range out {
		if out[i].Kind != ListItem || out[i].Level >= 0 || out[i].fixed {
			continue
		}
		shape := markerShape(out[i].Marker)
		near := (i > 0 && out[i-1].Kind == ListItem && markerShape(out[i-1].Marker) == shape) ||
			(i+1 < len(out) && out[i+1].Kind == ListItem && markerShape(out[i+1].Marker) == shape)
		if near {
			out[i].Level = 0
		} else {
			out[i].Kind, out[i].Marker, out[i].Level = Paragraph, "", 0
		}
	}

	// List depth: an item set further right than the one before it is one
	// level down; back to an earlier indent is back to that level.
	var indents []float64
	for i := range out {
		b := &out[i]
		if b.fixed && b.Kind == ListItem {
			continue // the document gives its depth
		}
		if b.Kind != ListItem {
			if !b.Furniture {
				indents = indents[:0]
			}
			continue
		}
		x, slack := b.Box.X0, 0.5*b.Lines[0].Words[0].Size
		for len(indents) > 0 && x < indents[len(indents)-1]-slack {
			indents = indents[:len(indents)-1]
		}
		if len(indents) == 0 || x > indents[len(indents)-1]+slack {
			indents = append(indents, x)
		}
		b.Level = len(indents) - 1
	}

	return out
}

// splitList splits a block at the lines that start with a list marker, or
// that have a bullet drawn before them, those of block i in dotted. An item whose marker
// is uncertain gets Level -1, for classify to settle; one whose bullet is
// drawn has no marker.
func splitList(b Block, dotted map[[2]int]bool, i int) []Block {
	type cut struct {
		line    int
		marker  string
		certain bool
	}
	var cuts []cut
	for n, l := range b.Lines {
		if dotted[[2]int{i, n}] {
			cuts = append(cuts, cut{n, "", true})
			continue
		}
		if len(l.Words) < 2 || l.RTL {
			continue
		}
		// A row of asterisks or dashes is a separator, not a list.
		if second := []rune(l.Words[1].Text); len(second) == 1 && strings.ContainsRune(bullets, second[0]) {
			continue
		}
		if _, certain, ok := listMarker(l.Words[0].Text); ok {
			cuts = append(cuts, cut{n, l.Words[0].Text, certain})
		} else if letterBullet(l) {
			cuts = append(cuts, cut{n, l.Words[0].Text, true})
		}
	}
	if len(cuts) == 0 {
		return []Block{b}
	}
	// Several uncertain markers in one block vouch for each other.
	if len(cuts) > 1 {
		for i := range cuts {
			cuts[i].certain = true
		}
	}
	var out []Block
	part := func(from, to int) Block {
		p := Block{Lines: b.Lines[from:to:to], Angle: b.Angle, Box: b.Lines[from].Box}
		for _, l := range p.Lines[1:] {
			p.Box.X0, p.Box.Y0 = math.Min(p.Box.X0, l.Box.X0), math.Min(p.Box.Y0, l.Box.Y0)
			p.Box.X1, p.Box.Y1 = math.Max(p.Box.X1, l.Box.X1), math.Max(p.Box.Y1, l.Box.Y1)
		}
		return p
	}
	if cuts[0].line > 0 {
		out = append(out, part(0, cuts[0].line))
	}
	for i, c := range cuts {
		end := len(b.Lines)
		if i+1 < len(cuts) {
			end = cuts[i+1].line
		}
		item := part(c.line, end)
		item.Kind, item.Marker = ListItem, c.marker
		if !c.certain {
			item.Level = -1
		}
		out = append(out, item)
	}
	return out
}

// outlineTitle is an outline entry reduced to what a heading on the page is
// compared with.
type outlineTitle struct {
	text  string // letters and digits only, lower case
	depth int    // 0 for a top-level entry
}

// plainKey reduces text to its letters and digits, in lower case, so that
// spacing, punctuation and case do not matter in a comparison.
func plainKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// outlineLevel returns the heading level that the outline gives a block, or
// 0 when no outline entry for the page matches it. Section numbers may be
// printed on the page and missing from the outline, or the other way round.
func outlineLevel(b *Block, titles []outlineTitle) int {
	if len(titles) == 0 || len(b.Lines) > maxHeadingLines {
		return 0
	}
	key := plainKey(b.Text())
	if key == "" || len(key) > maxHeadingChars {
		return 0
	}
	bare := strings.TrimLeft(key, "0123456789")
	for _, t := range titles {
		if t.text == "" {
			continue
		}
		if t.text == key || (bare != "" && (t.text == bare || strings.TrimLeft(t.text, "0123456789") == bare)) {
			return min(t.depth+1, 6)
		}
	}
	return 0
}

// outlineTitles returns the outline entries that lead to page n. The
// outline is read once per document.
func (d *Document) outlineTitles(ctx context.Context, n int) ([]outlineTitle, error) {
	if d.titles == nil {
		items, err := d.Outline(ctx)
		if err != nil {
			return nil, err
		}
		index := map[int][]outlineTitle{}
		var walk func(items []OutlineItem, depth int)
		walk = func(items []OutlineItem, depth int) {
			for _, it := range items {
				if it.Page > 0 {
					index[it.Page] = append(index[it.Page], outlineTitle{plainKey(it.Title), depth})
				}
				walk(it.Children, depth+1)
			}
		}
		walk(items, 0)
		d.titles = index
	}
	return d.titles[n], nil
}

// sectionNumber returns the numbers of a section number such as "2", "2.1"
// or "4.2.3.", the first word of a numbered heading, or nil when word is
// not one. Each part has one or two digits and the first is not 0.
func sectionNumber(word string) []int {
	word = strings.TrimSuffix(word, ".")
	parts := strings.Split(word, ".")
	if len(parts) > 4 {
		return nil
	}
	nums := make([]int, len(parts))
	for i, p := range parts {
		if len(p) == 0 || len(p) > 2 || !isDigits(p) {
			return nil
		}
		nums[i] = int(p[0] - '0')
		if len(p) == 2 {
			nums[i] = nums[i]*10 + int(p[1]-'0')
		}
	}
	if nums[0] == 0 {
		return nil
	}
	return nums
}

// sectionKey writes section numbers as a key, "2.1".
func sectionKey(nums []int) string {
	var b strings.Builder
	for i, n := range nums {
		if i > 0 {
			b.WriteByte('.')
		}
		b.WriteString(strconv.Itoa(n))
	}
	return b.String()
}

// numberedLine returns the section number of a line that reads like a
// numbered heading: a section number, then a few words that start with a
// capital letter and do not end as a sentence or a clause does, with no
// gap in the line wide enough to part the cells of a table.
func numberedLine(words []Word) []int {
	if len(words) < 2 || len(words) > 14 {
		return nil
	}
	nums := sectionNumber(words[0].Text)
	if nums == nil {
		return nil
	}
	if first, _ := utf8.DecodeRuneInString(words[1].Text); !unicode.IsUpper(first) {
		return nil
	}
	// A line of a table of contents ends with its page number.
	last := words[len(words)-1].Text
	if strings.ContainsAny(last[len(last)-1:], ".,;:") || isDigits(last) {
		return nil
	}
	chars := 0
	for i, w := range words {
		// A label and a colon, "1. Case: …", start a paragraph.
		if i < len(words)-1 && strings.HasSuffix(w.Text, ":") {
			return nil
		}
		chars += len(w.Text) + 1
		if i > 0 && w.Box.X0-words[i-1].Box.X1 > 2*w.Size {
			return nil
		}
	}
	if chars > 100 {
		return nil
	}
	return nums
}

// sectionNeighbour reports whether a section number in the document has
// a neighbour, a section number that comes just before or after it, or
// its parent or its first child: "2.1" has "2", "2.2" or "2.1.1".
func sectionNeighbour(nums []int, sections map[string]bool) bool {
	n := len(nums)
	near := [][]int{append(slices.Clone(nums), 1)}
	if n > 1 {
		near = append(near, nums[:n-1])
	}
	if nums[n-1] > 1 {
		near = append(near, append(slices.Clone(nums[:n-1]), nums[n-1]-1))
	}
	near = append(near, append(slices.Clone(nums[:n-1]), nums[n-1]+1))
	for _, k := range near {
		if sections[sectionKey(k)] {
			return true
		}
	}
	return false
}

// sibling reports whether two section numbers are next to each other at
// the same depth, as the numbers of a list's items are: "2" and "3", "2.1"
// and "2.2".
func sibling(a, b []int) bool {
	n := len(a)
	if n != len(b) || !slices.Equal(a[:n-1], b[:n-1]) {
		return false
	}
	d := a[n-1] - b[n-1]
	return d == 1 || d == -1
}

// numberedHeadings finds the numbered headings among a page's blocks that
// are set at body size and weight, which their looks do not tell from a
// paragraph: "2.1 Results" on a line of its own. It returns the level of
// each, by block, 0 for a block that is not one.
//
// The line reads like a heading, and the document has a section number
// next to its number, on this page or on the pages sampled for its styles,
// so that a lone line that happens to start with a number is not taken.
// A number next to its own neighbour, "2" right after "1" with nothing
// between, is an item of a list. The level is the depth of the number,
// one lower where the document has headings set larger, its title.
func (m *styleModel) numberedHeadings(blocks []Block) []int {
	levels := make([]int, len(blocks))
	nums := make([][]int, len(blocks))
	var page map[string]bool
	for i := range blocks {
		b := &blocks[i]
		if b.Furniture || b.Angle != 0 || b.fixed || len(b.Lines) != 1 || (b.tagged && m.tagsHeadings) {
			continue
		}
		words := b.Lines[0].Words
		n := numberedLine(words)
		if n == nil {
			continue
		}
		if size := roundSize(words[1].Size); size < m.body*0.95 || size >= m.body*headingRatio {
			continue
		}
		nums[i] = n
		if page == nil {
			page = map[string]bool{}
		}
		page[sectionKey(n)] = true
	}
	if page == nil {
		return levels
	}
	for k := range m.sections {
		page[k] = true
	}
	// The number that the block next to a block starts with.
	first := func(j int) []int {
		if j < 0 || j >= len(blocks) || len(blocks[j].Lines) == 0 || len(blocks[j].Lines[0].Words) == 0 {
			return nil
		}
		return sectionNumber(blocks[j].Lines[0].Words[0].Text)
	}
	offset := 0
	if len(m.headings) > 0 {
		offset = 1
	}
	for i, n := range nums {
		if n == nil || !sectionNeighbour(n, page) {
			continue
		}
		prev, next := i-1, i+1
		for prev >= 0 && blocks[prev].Furniture {
			prev--
		}
		for next < len(blocks) && blocks[next].Furniture {
			next++
		}
		if p := first(prev); p != nil && sibling(p, n) {
			continue
		}
		if q := first(next); q != nil && sibling(q, n) {
			continue
		}
		levels[i] = min(len(n)+offset, 6)
	}
	return levels
}

// titlePage takes back the headings of a title page that are not headings:
// the names of the authors, their affiliations, a date, set large or bold
// and centred, each over nothing but more of the same. On the first page,
// a heading found by its looks alone, other than the largest, is a
// paragraph when it is centred and no body text follows it before the next
// heading or the end of the page. A heading of lower rank right under it is
// part of its section, and the text under that counts. Body text is a paragraph or a list item
// that is not centred. A heading such as "Abstract" keeps its text under
// it, and stays.
func titlePage(blocks []Block) {
	left, right := math.Inf(1), math.Inf(-1)
	top, title := 7, -1
	for i := range blocks {
		b := &blocks[i]
		if b.Furniture || b.Angle != 0 {
			continue
		}
		left, right = math.Min(left, b.Box.X0), math.Max(right, b.Box.X1)
		if b.Kind == Heading && b.Level < top {
			top, title = b.Level, i
		}
	}
	width := right - left
	if title < 0 || width <= 0 {
		return
	}
	centred := func(b *Block) bool {
		size := 10.0
		if len(b.Lines) > 0 && len(b.Lines[0].Words) > 0 {
			size = b.Lines[0].Words[0].Size
		}
		mid := (b.Box.X0 + b.Box.X1) / 2
		return math.Abs(mid-(left+right)/2) <= 0.03*width && b.Box.X0 > left+2*size
	}
	for i := range blocks {
		b := &blocks[i]
		if i == title || !b.looks || b.Kind != Heading || !centred(b) {
			continue
		}
		body, between := false, false
		for j := i + 1; j < len(blocks) && !body; j++ {
			n := &blocks[j]
			if n.Furniture || n.Angle != 0 {
				continue
			}
			if n.Kind == Heading {
				if n.Level <= b.Level || between {
					break
				}
				continue // a heading right under it: its text is in the section too
			}
			body, between = !centred(n), true
		}
		if !body {
			b.Kind, b.Level, b.looks = Paragraph, 0, false
		}
	}
}

// drawnBullets finds the lines of a page's blocks that have a bullet drawn
// before them, by block and line. A bullet is a small mark, about the
// height of a lower-case letter, that stands level with the middle of the
// line's text a little to the left of its first word, with no other mark on
// the line, as the keys of a chart's legend set in a row have. The marks
// of a list repeat down the page: a line counts only where another line
// has a mark of the same size at the same distance from its text.
func drawnBullets(blocks []Block, drawn []Box) map[[2]int]bool {
	if len(drawn) == 0 {
		return nil
	}
	type found struct {
		at        [2]int
		gap, side float64
	}
	var lines []found
	for i := range blocks {
		b := &blocks[i]
		if b.Furniture || b.Angle != 0 || b.fixed {
			continue
		}
		for j, l := range b.Lines {
			if len(l.Words) == 0 || l.RTL {
				continue
			}
			letters := 0
			for _, w := range l.Words {
				for _, r := range w.Text {
					if unicode.IsLetter(r) {
						letters++
					}
				}
			}
			if letters < 2 {
				continue
			}
			first := l.Words[0]
			size, h := first.Size, first.Box.Y1-first.Box.Y0
			var mark *Box
			others := false
			for k := range drawn {
				m := &drawn[k]
				mid := (m.Y0 + m.Y1) / 2
				if mid < l.Box.Y0 || mid > l.Box.Y1 || m.X0 > l.Box.X1 || m.X1 < first.Box.X0-1.5*size {
					continue // not on the line
				}
				w, mh, gap := m.X1-m.X0, m.Y1-m.Y0, first.Box.X0-m.X1
				if mark == nil && gap >= 0 && w >= 0.15*size && mh >= 0.15*size && w <= 0.6*size && mh <= 0.6*size &&
					mid >= first.Box.Y0+0.3*h && mid <= first.Box.Y1-0.1*h {
					mark = m
					continue
				}
				others = true
			}
			if mark != nil && !others {
				lines = append(lines, found{[2]int{i, j}, first.Box.X0 - mark.X1, mark.X1 - mark.X0})
			}
		}
	}
	out := map[[2]int]bool{}
	for a := range lines {
		for b := range lines {
			if a != b && math.Abs(lines[a].gap-lines[b].gap) <= 1 && math.Abs(lines[a].side-lines[b].side) <= 0.5 {
				out[lines[a].at] = true
				break
			}
		}
	}
	return out
}

// bullets returns the small marks drawn on the page, in display space: the
// bullets of lists drawn as discs or squares among them.
func (p *Page) bullets() []Box {
	if p.content == nil || len(p.content.marks) == 0 {
		return nil
	}
	out := make([]Box, len(p.content.marks))
	for i, m := range p.content.marks {
		out[i] = p.displayBox(Rect{m.X0, m.Y0, m.X1, m.Y1})
	}
	return out
}

// letterBullet reports whether a line starts with a bullet that is also a
// letter or a sign of the text, the "o" that word processors set before
// the items of a second level, or "§". It is one when a tab or a change of
// font sets it apart from the word after it; "o" with a plain space after
// it is a word, "or" in Spanish or Italian.
func letterBullet(l Line) bool {
	if len(l.Words) < 2 || l.RTL {
		return false
	}
	first, next := l.Words[0], l.Words[1]
	if first.Text != "o" && first.Text != "§" {
		return false
	}
	return next.Box.X0-first.Box.X1 >= 0.5*next.Size || first.Font != next.Font
}
