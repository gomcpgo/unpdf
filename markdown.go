// Copyright 2026 The unpdf Authors
// SPDX-License-Identifier: Apache-2.0

package unpdf

import (
	"context"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gomcpgo/unpdf/internal/layout"
)

// MarkdownOptions adjusts Markdown output. The zero value gives every page,
// without running heads and page numbers, with a marker before each page.
type MarkdownOptions struct {
	// Pages selects the pages to convert, as a list of numbers and ranges
	// such as "1-5,8,12-". An open range runs to the last page. Empty
	// means every page.
	Pages string
	// IncludeFurniture keeps running heads, running feet and page numbers,
	// which are left out by default.
	IncludeFurniture bool
	// OmitPageMarkers leaves out the comment that precedes each page,
	// "<!-- page 3 -->". The markers let a reader of the output cite the
	// page a passage came from.
	OmitPageMarkers bool
	// OmitEmphasis leaves out bold and italic. By default a run of words
	// set in bold or italic where the rest of its paragraph or list item is
	// not is written as **bold** or *italic*.
	OmitEmphasis bool
	// MaxBytes stops the conversion once the output has reached about this
	// many bytes, so that a huge document cannot produce a huge result. The
	// output then ends with a comment that says where it stopped. Zero
	// means no limit.
	MaxBytes int
	// MinTableConfidence is the confidence, as in Table.Confidence, from
	// which a table is shown as a table. Tables found with less stay lines
	// of text. Zero means DefaultTableConfidence. A negative value shows
	// every table that is found, and a value above 1 shows none.
	MinTableConfidence float64
}

// DefaultTableConfidence is the confidence from which Markdown shows a table
// as a table when MarkdownOptions.MinTableConfidence is not set.
const DefaultTableConfidence = 0.5

// tableConfidence returns the confidence from which tables are shown.
func (o MarkdownOptions) tableConfidence() float64 {
	if o.MinTableConfidence == 0 {
		return DefaultTableConfidence
	}
	return o.MinTableConfidence
}

// Markdown converts the document to Markdown: headings, paragraphs with
// their lines joined, list items, tables, links, and bold and italic.
//
// Bold and italic come from the fonts of the words. A run of words is
// emphasised where it differs from the rest of its paragraph or list item;
// a paragraph set in bold or italic throughout gets no emphasis, and nor
// do headings and the cells of tables.
//
// A tagged page gives its own headings, lists and tables. Elsewhere the
// structure is inferred from the layout: a heading is a short block set
// larger or bolder than the body text, a line that starts with a section
// number such as "2.1", or one that matches an entry of the document
// outline, and its level follows its size or the depth of its number. A table is shown as a
// table when Page.Tables finds it with a confidence of at least
// MinTableConfidence, DefaultTableConfidence unless set, and as lines of
// text otherwise. Its header rows, or its first row where they are not
// known, become the header row: see Table.Markdown. A table that runs on
// over a page break is continued under the same header, and lines at the
// top of the next page that stand in one of its columns are the rest of a
// cell, a row of the table. With page markers off the parts are one table:
// the rest of a cell is joined to the cell it goes on from, and notes such
// as "Continued on next page" between the parts are left out.
//
// A figure that a tagged document describes in words, for readers who
// cannot see it, is written as Markdown writes a picture with alternative
// text and nothing to point to: ![A chart of sales by region](). It stands
// where the document's structure has the figure. The description is left
// out when the figure's own text says the same, as the word on an icon
// does, and when the figure is only images too small to be pictures.
func (d *Document) Markdown(ctx context.Context, opts MarkdownOptions) (string, error) {
	var b strings.Builder
	if err := d.WriteMarkdown(ctx, &b, opts); err != nil {
		return "", err
	}
	return b.String(), nil
}

// WriteMarkdown writes the document to w as Markdown, a page at a time. See
// Markdown.
func (d *Document) WriteMarkdown(ctx context.Context, w io.Writer, opts MarkdownOptions) error {
	selected, err := parsePages(opts.Pages)
	if err != nil {
		return err
	}
	written := 0
	first := true
	var carry *tableTail // the table the last page ended with
	last := 0            // the last page written
	emit := func(s string) error {
		n, err := io.WriteString(w, s)
		written += n
		return err
	}
	for page, err := range d.Pages(ctx) {
		if err != nil {
			return err
		}
		if !selected(page.Number) {
			continue
		}
		if page.Number != last+1 {
			if err := emit(carry.held()); err != nil {
				return err
			}
			carry = nil
		}
		last = page.Number
		text, joins, tail, err := page.markdown(ctx, opts, carry)
		if err != nil {
			return err
		}
		// What the page before held back, as this page has left it.
		if err := emit(carry.held()); err != nil {
			return err
		}
		carry = tail
		var out strings.Builder
		if !first && !joins {
			out.WriteString("\n")
		}
		if !opts.OmitPageMarkers {
			fmt.Fprintf(&out, "<!-- page %d -->\n\n", page.Number)
		}
		if text != "" {
			out.WriteString(text)
			out.WriteString("\n")
		}
		if out.Len() == 0 || (opts.OmitPageMarkers && text == "") {
			continue
		}
		if opts.MaxBytes > 0 && written > 0 && written+out.Len() > opts.MaxBytes {
			_, err := fmt.Fprintf(w, "\n<!-- output limit reached: stopped before page %d -->\n", page.Number)
			return err
		}
		if err := emit(out.String()); err != nil {
			return err
		}
		first = false
	}
	if err := emit(carry.held()); err != nil {
		return err
	}
	return ctx.Err()
}

// parsePages turns a page list such as "1-5,8,12-" into a test for page
// numbers.
func parsePages(spec string) (func(int) bool, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return func(int) bool { return true }, nil
	}
	type span struct{ lo, hi int }
	var spans []span
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		lo, hi, isRange := strings.Cut(part, "-")
		number := func(s string, empty int) (int, bool) {
			s = strings.TrimSpace(s)
			if s == "" {
				return empty, true
			}
			n, err := strconv.Atoi(s)
			return n, err == nil && n >= 1
		}
		a, ok1 := number(lo, 1)
		b := a
		ok2 := true
		if isRange {
			b, ok2 = number(hi, 1<<31-1)
		}
		if part == "" || part == "-" || !ok1 || !ok2 || b < a {
			return nil, fmt.Errorf("unpdf: invalid page list %q: %q is not a page number or range", spec, part)
		}
		spans = append(spans, span{a, b})
	}
	return func(n int) bool {
		for _, s := range spans {
			if n >= s.lo && n <= s.hi {
				return true
			}
		}
		return false
	}, nil
}

// token is a word on its way into Markdown, with the link it is part of.
type token struct {
	text string
	link int // index into the page's links, or -1
	// bold and italic say that the word is to be emphasised: it is set so
	// where the rest of its block is not.
	bold, italic bool
	// lead and trail are the bytes at the start and the end of text set in
	// another style, which stand outside the emphasis.
	lead, trail int
}

// tableTail describes the table a page ends with, for the page after it.
type tableTail struct {
	header  []string
	numeric []bool // which cells of its last row hold figures
	width   float64
	x0      float64 // its left edge
	// With page markers off, the table's last row is held back from the
	// page's text, with the notes after it that say the table goes on, so
	// that the page after can join the rest of a cell to the row and leave
	// the notes out. last is nil when nothing is held.
	last  []string
	notes []string
}

// held returns what the page holds back, as Markdown: the table's last row
// and the notes after it.
func (t *tableTail) held() string {
	if t == nil || t.last == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString(pipeTable(nil, [][]string{t.last}))
	b.WriteString("\n")
	for _, n := range t.notes {
		b.WriteString("\n")
		b.WriteString(n)
		b.WriteString("\n")
	}
	return b.String()
}

// restOfCell reports whether row, the first row of a table that goes on
// from the page before, is the rest of a cell of last, the row that page
// ended with: text in one cell only, not the first, under a cell of last
// that has text. Figures make a row of their own, as a second line of
// figures or a total under its label does.
func restOfCell(last, row []string) bool {
	if len(row) != len(last) || len(row) < 2 || row[0] != "" {
		return false
	}
	at := -1
	for c, cell := range row {
		if cell == "" {
			continue
		}
		if at >= 0 {
			return false
		}
		at = c
	}
	return at > 0 && last[at] != "" && !numericCell(row[at])
}

// continuedNote reports whether text is a short note that says a table
// goes on: "Continued on next page" or "Footnotes continued on next page"
// under it, "Table 3 (continued)" or "Table 3—Continued" over the rest of
// it. The word starts or ends the note, or says where the table goes on,
// so that a sentence such as "The trend continued in 2024." is no note.
func continuedNote(text string) bool {
	if len(strings.Fields(text)) > 20 {
		return false
	}
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && r != '\'' && r != '’'
	})
	for i, w := range words {
		switch w {
		case "continued", "continues", "cont", "cont'd", "cont’d":
			if i == 0 || i == len(words)-1 || words[i+1] == "on" || words[i+1] == "from" {
				return true
			}
		}
	}
	return false
}

// continues reports whether the table a page starts with, given by its
// header and by all its rows, carries on the table the page before ended
// with: the same number of columns, about the same width, and either the
// same header again or a first row that holds figures where the row before
// the break held figures.
func (t *tableTail) continues(header []string, rows [][]string, width float64) (repeated, ok bool) {
	if t == nil || len(rows) == 0 || len(rows[0]) != len(t.header) || math.Abs(width-t.width) > 0.05*t.width {
		return false, false
	}
	if slices.Equal(header, t.header) {
		return true, true
	}
	same, figures := 0, 0
	for c, cell := range rows[0] {
		n := numericCell(cell)
		if n == t.numeric[c] {
			same++
		}
		if n {
			figures++
		}
	}
	return false, figures > 0 && same*5 >= len(t.header)*4
}

// restAtTop finds the rest of a cell at the top of a page that does not
// repeat the header of its table: lines that come before anything else on
// the page and stand under one column of the page's first table, set from
// the left of that column, when the table has the columns and the place of
// the table the page before ended with. It returns the table, by index, a
// row of it with the lines in their cell, and the lines, by block and line.
func restAtTop(blocks []Block, tables []Table, carry *tableTail, furniture bool) (int, []string, map[[2]int]bool) {
	if carry == nil || len(tables) == 0 {
		return -1, nil, nil
	}
	type at struct{ block, line int }
	var lines []at
	k := -1
find:
	for i, b := range blocks {
		if b.Furniture && !furniture {
			continue
		}
		for j, l := range b.Lines {
			for _, w := range l.Words {
				for n := range tables {
					if inside(w.Box, tables[n].Box) {
						k = n
						break find
					}
				}
			}
			if b.Angle != 0 {
				return -1, nil, nil
			}
			lines = append(lines, at{i, j})
		}
	}
	if k < 0 || len(lines) == 0 {
		return -1, nil, nil
	}
	t := &tables[k]
	header, _ := t.headed()
	rows := t.rows()
	width := t.Box.X1 - t.Box.X0
	if header == nil || len(rows) == 0 || len(header) != len(carry.header) || len(rows[0]) != len(carry.header) || slices.Equal(header, carry.header) ||
		math.Abs(width-carry.width) > 0.05*carry.width || math.Abs(t.Box.X0-carry.x0) > 0.05*carry.width {
		return -1, nil, nil
	}
	// The columns, and the left edge of the text in each, from the
	// table's words. A column is shown when a cell in it has text.
	x0, x1 := make([]float64, t.Cols), make([]float64, t.Cols)
	left, shown := make([]float64, t.Cols), make([]bool, t.Cols)
	for c := range x0 {
		x0[c], x1[c], left[c] = math.Inf(1), math.Inf(-1), math.Inf(1)
	}
	for _, cell := range t.Cells {
		if cell.Col < 0 || cell.Col >= t.Cols {
			continue
		}
		if strings.TrimSpace(cell.Text) != "" {
			shown[cell.Col] = true
		}
		if max(1, cell.ColSpan) == 1 {
			x0[cell.Col], x1[cell.Col] = math.Min(x0[cell.Col], cell.Box.X0), math.Max(x1[cell.Col], cell.Box.X1)
		}
	}
	for _, b := range blocks {
		for _, l := range b.Lines {
			for _, w := range l.Words {
				if !inside(w.Box, t.Box) {
					continue
				}
				mid := (w.Box.X0 + w.Box.X1) / 2
				for c := range x0 {
					if mid >= x0[c] && mid <= x1[c] {
						left[c] = math.Min(left[c], w.Box.X0)
						break
					}
				}
			}
		}
	}
	col := -1
	var texts []string
	for n, a := range lines {
		l := blocks[a.block].Lines[a.line]
		h := l.Box.Y1 - l.Box.Y0
		// The line starts where the text of a column does, and ends
		// before the next column, or for the last column about where the
		// table of the page before ends: that edge is only its longest
		// line, where the table is found by alignment.
		c := 0
		for c < t.Cols && math.Abs(l.Box.X0-left[c]) > h/2 {
			c++
		}
		if c == t.Cols || (col >= 0 && c != col) {
			return -1, nil, nil
		}
		end := carry.x0 + 1.1*carry.width
		for n := c + 1; n < t.Cols; n++ {
			if !math.IsInf(x0[n], 1) {
				end = math.Min(end, x0[n])
				break
			}
		}
		if l.Box.X1 > end {
			return -1, nil, nil
		}
		// The lines follow each other and the table, as the lines of a cell.
		next := t.Box.Y0
		if n+1 < len(lines) {
			next = blocks[lines[n+1].block].Lines[lines[n+1].line].Box.Y0
		}
		if gap := next - l.Box.Y1; gap < -1 || gap > 1.5*h {
			return -1, nil, nil
		}
		col = c
		texts = append(texts, l.Text())
	}
	// The cell's place among the columns shown, which is not the first.
	place := 0
	for c := range col {
		if shown[c] {
			place++
		}
	}
	text := cellLine(strings.Join(texts, "\n"))
	if place == 0 || !shown[col] || numericCell(text) {
		return -1, nil, nil
	}
	row := make([]string, len(rows[0]))
	row[place] = text
	taken := make(map[[2]int]bool, len(lines))
	for _, a := range lines {
		taken[[2]int{a.block, a.line}] = true
	}
	return k, row, taken
}

func numericCell(s string) bool {
	digits, letters := 0, 0
	for _, r := range s {
		switch {
		case unicode.IsDigit(r):
			digits++
		case unicode.IsLetter(r):
			letters++
		}
	}
	return digits > 0 && digits >= letters
}

// markdown renders one page. carry describes the table the page before
// ended with. It returns the page's text, whether that text continues the
// last table of the page before with no break, and the table this page
// ends with.
func (p *Page) markdown(ctx context.Context, opts MarkdownOptions, carry *tableTail) (string, bool, *tableTail, error) {
	blocks, err := p.Blocks(ctx)
	if err != nil {
		return "", false, nil, err
	}
	links, err := p.Links(ctx)
	if err != nil {
		return "", false, nil, err
	}
	// Only links that lead somewhere a reader of Markdown can follow.
	var web []Link
	for _, l := range links {
		if l.URI != "" {
			web = append(web, l)
		}
	}
	all, err := p.Tables(ctx)
	if err != nil {
		return "", false, nil, err
	}
	var tables []Table
	least := opts.tableConfidence()
	for _, t := range all {
		if t.Confidence >= least {
			tables = append(tables, t)
		}
	}
	tableAt := func(w Box) int {
		for k := range tables {
			if inside(w, tables[k].Box) {
				return k
			}
		}
		return -1
	}

	var out strings.Builder
	prevList, wrote, joins := false, false, false
	var tail *tableTail
	// With page markers off, the parts of a table on pages that follow
	// each other are joined, and what the page ends with is held back.
	hold := opts.OmitPageMarkers
	// Notes at the top of the page that say a table goes on, kept back
	// while the table the page before ended with may go on here.
	var pending []string
	emit := func(text string, list bool) {
		if out.Len() > 0 {
			// List items sit together; everything else is set apart.
			if list && prevList {
				out.WriteString("\n")
			} else {
				out.WriteString("\n\n")
			}
		}
		out.WriteString(text)
		wrote, prevList = true, list
	}
	// put writes text after what is kept back, which then stands.
	put := func(text string, list bool) {
		for _, n := range pending {
			emit(n, false)
		}
		pending = nil
		if tail != nil && tail.last != nil {
			if out.Len() > 0 {
				out.WriteString("\n")
			}
			out.WriteString(pipeTable(nil, [][]string{tail.last}))
			wrote, prevList = true, false
			for _, n := range tail.notes {
				emit(n, false)
			}
		}
		if text != "" {
			emit(text, list)
		}
		tail = nil
	}
	write := func(text string, list bool) {
		if strings.TrimSpace(text) == "" {
			return
		}
		if !list && continuedNote(text) {
			switch {
			case tail != nil && tail.last != nil:
				tail.notes = append(tail.notes, text)
				return
			case hold && carry != nil && !wrote:
				pending = append(pending, text)
				return
			}
		}
		put(text, list)
	}
	writeTable := func(t *Table, lead []string) {
		header, body := t.headed()
		if header == nil {
			return
		}
		// Every row as it stands, for a part of a table that goes on from
		// the page before and has no header of its own.
		rows := t.rows()
		width := t.Box.X1 - t.Box.X0
		repeated, ok := carry.continues(header, rows, width)
		if lead != nil {
			repeated, ok = false, true
		}
		joined := false
		if ok && !wrote {
			// The table the page before ended with goes on here.
			header = carry.header
			if !repeated {
				body = rows
			}
			if lead != nil {
				body = append([][]string{lead}, body...)
			}
			if hold {
				// Nothing stands between the two parts but notes that say
				// the table goes on: they are left out, and the rows
				// added, the rest of a cell to the cell it goes on from.
				joined, joins, pending, wrote = true, true, nil, true
				if carry.last != nil {
					carry.notes = nil
					if len(body) > 0 && restOfCell(carry.last, body[0]) {
						for c, cell := range body[0] {
							if cell != "" {
								carry.last[c] = joinCell(carry.last[c], cell)
							}
						}
						body = body[1:]
					}
				}
			}
		}
		var last []string
		switch {
		case !hold:
		case len(body) > 0:
			last, body = body[len(body)-1], body[:len(body)-1]
		case joined:
			// Every row went into the row of the page before, which this
			// page now holds instead: the cell may go on over the next
			// page too.
			last, carry.last = carry.last, nil
		}
		if joined {
			if len(body) > 0 {
				put(pipeTable(nil, body), false)
			}
		} else {
			put(pipeTable(header, body), false)
		}
		tail = &tableTail{header: header, width: width, x0: t.Box.X0, numeric: make([]bool, len(header)), last: last}
		for c, cell := range rows[len(rows)-1] {
			tail.numeric[c] = numericCell(cell)
		}
	}
	// The rest of a cell at the top of a page that does not repeat the
	// header, which goes into the table as its first row.
	at, lead, taken := restAtTop(blocks, tables, carry, opts.IncludeFurniture)
	shown := make([]bool, len(tables))
	// The figures that the document describes in words, each written where
	// the tree has it: before the first block that comes after it there.
	var figures []tagFigure
	if p.tags != nil {
		figures = p.tags.figures
	}
	for i := range blocks {
		b := &blocks[i]
		if b.Furniture && !opts.IncludeFurniture {
			continue
		}
		for len(figures) > 0 && b.path != nil && slices.Compare(figures[0].path, b.path) <= 0 {
			if !figures[0].silent(blocks[i:]) {
				put(figureLine(figures[0].alt), false)
			}
			figures = figures[1:]
		}
		if len(tables) == 0 {
			write(renderBlock(b, web, !opts.OmitEmphasis), b.Kind == ListItem)
			continue
		}
		// The words that are part of a table are left out here; the table
		// takes their place, where the first of them stood.
		rest := Block{Angle: b.Angle, Kind: b.Kind, Level: b.Level, Marker: b.Marker}
		whole := true
		flush := func() {
			if len(rest.Lines) == 0 {
				return
			}
			if whole && len(rest.Lines) == len(b.Lines) {
				write(renderBlock(b, web, !opts.OmitEmphasis), b.Kind == ListItem)
			} else {
				rest.Box = rest.Lines[0].Box
				for _, l := range rest.Lines[1:] {
					rest.Box.X0, rest.Box.Y0 = math.Min(rest.Box.X0, l.Box.X0), math.Min(rest.Box.Y0, l.Box.Y0)
					rest.Box.X1, rest.Box.Y1 = math.Max(rest.Box.X1, l.Box.X1), math.Max(rest.Box.Y1, l.Box.Y1)
				}
				write(renderBlock(&rest, web, !opts.OmitEmphasis), rest.Kind == ListItem)
			}
			rest.Lines, rest.Kind, rest.Level, rest.Marker = nil, Paragraph, 0, ""
		}
		for j, l := range b.Lines {
			if taken[[2]int{i, j}] {
				whole = false
				continue
			}
			kept := l.Words[:0:0]
			for _, w := range l.Words {
				k := tableAt(w.Box)
				// Text at an angle inside a table found on the page is not
				// in its cells; a cell that the tags name is, whichever way
				// its text runs.
				if k < 0 || (b.Angle != 0 && !(b.cell && tables[k].Method == TableFromStructure)) {
					kept = append(kept, w)
					continue
				}
				whole = false
				if !shown[k] {
					flush()
					if k == at {
						writeTable(&tables[k], lead)
					} else {
						writeTable(&tables[k], nil)
					}
					shown[k] = true
				}
			}
			switch {
			case len(kept) == len(l.Words):
				rest.Lines = append(rest.Lines, l)
			case len(kept) > 0:
				part := Line{Words: kept, RTL: l.RTL, Box: kept[0].Box}
				part.compound = l.compound && kept[len(kept)-1].Box == l.Words[len(l.Words)-1].Box
				for _, w := range kept[1:] {
					part.Box.X0, part.Box.Y0 = math.Min(part.Box.X0, w.Box.X0), math.Min(part.Box.Y0, w.Box.Y0)
					part.Box.X1, part.Box.Y1 = math.Max(part.Box.X1, w.Box.X1), math.Max(part.Box.Y1, w.Box.Y1)
				}
				rest.Lines = append(rest.Lines, part)
				rest.Kind, rest.Level, rest.Marker = Paragraph, 0, ""
			}
		}
		flush()
	}
	for _, fig := range figures {
		if !fig.silent(nil) {
			put(figureLine(fig.alt), false)
		}
	}
	for _, n := range pending {
		emit(n, false)
	}
	if !wrote {
		if scanned, err := p.Scanned(ctx); err != nil {
			return "", false, nil, err
		} else if scanned {
			return "<!-- this page is a scanned image with no text layer -->", false, nil, nil
		}
	}
	return out.String(), joins, tail, nil
}

// silent reports whether a figure's description is better left unsaid. It
// is when the figure's own text, at the start of blocks, says the same,
// as the word on an icon does; and when the figure has no text and is made
// of images that are all too small to be pictures.
func (f *tagFigure) silent(blocks []Block) bool {
	var text strings.Builder
	for i := range blocks {
		b := &blocks[i]
		if len(b.path) < len(f.path) || !slices.Equal(b.path[:len(f.path)], f.path) {
			break
		}
		text.WriteString(b.Text())
	}
	if text.Len() == 0 {
		return f.images && !f.picture
	}
	return strings.Contains(plainKey(text.String()), plainKey(f.alt))
}

// figureLine writes the description of a figure as Markdown writes a
// picture with alternative text. There is no file to point to.
func figureLine(alt string) string {
	return "![" + strings.NewReplacer(`\`, `\\`, "[", `\[`, "]", `\]`).Replace(alt) + "]()"
}

// renderBlock writes one block as Markdown. With emphasis set, words set in
// bold or italic where most of the block is not are emphasised; a heading
// gets none.
func renderBlock(b *Block, web []Link, emphasis bool) string {
	bold, italic := emphasis && b.Kind != Heading, emphasis && b.Kind != Heading
	if bold {
		// The block's own style is the one most of its text is set in.
		chars, boldChars, italicChars := 0, 0, 0
		for _, l := range b.Lines {
			for _, w := range l.Words {
				n := len(w.Text)
				chars += n
				if w.Bold {
					boldChars += n
				}
				if w.Italic {
					italicChars += n
				}
			}
		}
		bold, italic = boldChars*2 < chars, italicChars*2 < chars
	}
	lines := make([][]token, len(b.Lines))
	for j, l := range b.Lines {
		for _, w := range l.Words {
			t := token{text: w.Text, link: -1, bold: bold && w.Bold, italic: italic && w.Italic, lead: w.lead, trail: w.trail}
			for k := range web {
				if inside(w.Box, web[k].Box) {
					t.link = k
					break
				}
			}
			lines[j] = append(lines[j], t)
		}
	}
	// Join words hyphenated across line ends.
	for j := 0; j+1 < len(lines); j++ {
		cur, next := lines[j], lines[j+1]
		if len(cur) == 0 || len(next) == 0 || b.Lines[j].RTL {
			continue
		}
		if word, ok := layout.Join(cur[len(cur)-1].text, next[0].text, b.Lines[j].compound); ok {
			cur[len(cur)-1].text = word
			cur[len(cur)-1].trail = next[0].trail
			lines[j+1] = next[1:]
		}
	}
	for _, l := range lines {
		if len(l) > 0 {
			l[len(l)-1].text = layout.SoftHyphen(l[len(l)-1].text)
		}
	}

	switch {
	case b.Kind == Heading:
		return strings.Repeat("#", max(1, min(b.Level, 6))) + " " + inline(flatten(lines), web)
	case b.Kind == ListItem:
		toks := flatten(lines)
		marker := "- "
		if len(toks) > 0 && b.Marker != "" {
			first := toks[0].text
			toks = toks[1:]
			if n := strings.Trim(first, "()."); isDigits(n) {
				marker = n + ". "
			} else if ordered, _, _ := listMarker(first); ordered {
				// Markdown numbers its lists with digits only: keep a
				// letter or roman numeral as part of the text.
				marker = "- " + first + " "
			}
		}
		return strings.Repeat("    ", max(0, b.Level)) + marker + inline(toks, web)
	case isProse(b):
		return escapeStart(inline(flatten(lines), web))
	}
	// Lines that do not run on: an address, a row of figures.
	var rows []string
	for _, l := range lines {
		if len(l) > 0 {
			rows = append(rows, escapeStart(inline(l, web)))
		}
	}
	return strings.Join(rows, "\n")
}

func flatten(lines [][]token) []token {
	var out []token
	for _, l := range lines {
		out = append(out, l...)
	}
	return out
}

func isDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}

// inline joins tokens with spaces, wrapping each run of tokens that share a
// link in Markdown link syntax, and each run of emphasised tokens in
// asterisks: **bold**, *italic*, ***both***.
func inline(toks []token, links []Link) string {
	var b strings.Builder
	for i := 0; i < len(toks); {
		if i > 0 {
			b.WriteByte(' ')
		}
		j := i + 1
		for j < len(toks) && toks[j].link == toks[i].link {
			j++
		}
		text := emphasise(toks[i:j])
		if k := toks[i].link; k >= 0 {
			text = strings.NewReplacer("[", "\\[", "]", "\\]").Replace(text)
			uri := links[k].URI
			if strings.ContainsAny(uri, " ()<>") {
				uri = "<" + strings.NewReplacer("<", "%3C", ">", "%3E").Replace(uri) + ">"
			}
			text = "[" + text + "](" + uri + ")"
		}
		b.WriteString(text)
		i = j
	}
	return b.String()
}

// emphasise joins tokens with spaces, escaping the characters Markdown
// takes for emphasis and wrapping runs of bold tokens in ** and, inside
// those, runs of italic tokens in *. The part of a word at the start or the
// end of a run that is set in another style, such as the comma after a word
// in italic, stands outside the asterisks, and so does punctuation next to
// it, which Markdown needs for the asterisks to count: *interest*—Cases.
func emphasise(toks []token) string {
	var b strings.Builder
	for n, t := range toks {
		if n > 0 {
			b.WriteByte(' ')
		}
		startsBold := t.bold && (n == 0 || !toks[n-1].bold)
		endsBold := t.bold && (n+1 == len(toks) || !toks[n+1].bold)
		// Italic runs are cut where bold starts or stops.
		startsItalic := t.italic && (n == 0 || !toks[n-1].italic || toks[n-1].bold != t.bold)
		endsItalic := t.italic && (n+1 == len(toks) || !toks[n+1].italic || toks[n+1].bold != t.bold)
		var open, close string
		if startsBold {
			open = "**"
		}
		if startsItalic {
			open += "*"
		}
		if endsItalic {
			close = "*"
		}
		if endsBold {
			close += "**"
		}
		pre, core, post := "", t.text, ""
		if open != "" || close != "" {
			pre, core, post = splitStyled(t)
			if open == "" {
				pre, core = "", pre+core
			}
			if close == "" {
				core, post = core+post, ""
			}
		}
		b.WriteString(escapeEmphasis(pre))
		b.WriteString(open)
		b.WriteString(escapeEmphasis(core))
		b.WriteString(close)
		b.WriteString(escapeEmphasis(post))
	}
	return b.String()
}

// splitStyled cuts a token into the part set in another style at its start,
// the part in its own style, and the part in another style at its end. The
// punctuation of the middle part next to either of the others goes with
// them, so that asterisks round the middle part stand next to a letter.
func splitStyled(t token) (pre, core, post string) {
	if t.lead < 0 || t.trail < 0 || t.lead+t.trail >= len(t.text) {
		return "", t.text, ""
	}
	pre, core, post = t.text[:t.lead], t.text[t.lead:len(t.text)-t.trail], t.text[len(t.text)-t.trail:]
	if pre != "" {
		i := strings.IndexFunc(core, func(r rune) bool { return !unicode.IsPunct(r) })
		if i > 0 {
			pre, core = pre+core[:i], core[i:]
		}
	}
	if post != "" {
		i := strings.LastIndexFunc(core, func(r rune) bool { return !unicode.IsPunct(r) })
		if i >= 0 {
			_, size := utf8.DecodeRuneInString(core[i:])
			core, post = core[:i+size], core[i+size:]+post
		}
	}
	return pre, core, post
}

// escapeEmphasis escapes the characters of a word that Markdown could take
// for emphasis: every asterisk, and underscores at the start or end of the
// word, where they could open or close it. An underscore inside a word, as
// in snake_case, and a row of underscores on its own, a line to write on,
// are left as they are.
func escapeEmphasis(word string) string {
	if !strings.ContainsAny(word, "*_") {
		return word
	}
	lead := len(word) - len(strings.TrimLeft(word, "_"))
	trail := len(word) - len(strings.TrimRight(word, "_"))
	if lead == len(word) {
		lead, trail = 0, 0 // nothing but underscores
	}
	var b strings.Builder
	for i := 0; i < len(word); i++ {
		c := word[i]
		if c == '*' || (c == '_' && (i < lead || i >= len(word)-trail)) {
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	return b.String()
}

// isProse reports whether a block's lines run on from one to the next, as
// the lines of a paragraph do, so that they can be joined. They do when
// most lines but the last reach the full width of the block, the lines hold
// several words each, and few are spaced out like the rows of a table. An
// address, whose lines happen to be of a length, fails on the second count.
// The lines of a table of contents reach the full width by their dot
// leaders, and each is an entry of its own; one line with a leader is the
// end of a sentence that leads to a box or a figure.
func isProse(b *Block) bool {
	if len(b.Lines) < 2 {
		return true
	}
	led := 0
	for _, l := range b.Lines {
		if leaderLine(l) {
			led++
		}
	}
	if led >= 2 && led*3 >= len(b.Lines) {
		return false
	}
	width := b.Box.X1 - b.Box.X0
	if b.Angle == 90 || b.Angle == 270 {
		width = b.Box.Y1 - b.Box.Y0
	}
	full, spaced, words := 0, 0, 0
	for i, l := range b.Lines {
		if i < len(b.Lines)-1 {
			words += len(l.Words)
		}
		lw := l.Box.X1 - l.Box.X0
		if b.Angle == 90 || b.Angle == 270 {
			lw = l.Box.Y1 - l.Box.Y0
		}
		if i < len(b.Lines)-1 && lw >= 0.8*width {
			full++
		}
		for j := 1; j < len(l.Words) && b.Angle == 0; j++ {
			prev, cur := l.Words[j-1], l.Words[j]
			gap := cur.Box.X0 - prev.Box.X1
			if l.RTL {
				gap = prev.Box.X0 - cur.Box.X1
			}
			if gap > 3*cur.Size {
				spaced++
				break
			}
		}
	}
	return full*10 >= (len(b.Lines)-1)*6 && spaced*10 < len(b.Lines)*3 && words*2 >= (len(b.Lines)-1)*9
}

// leaderLine reports a line with a row of dots in it that leads the eye
// across, as from a title to its page number: four dots or more, in one
// word or set apart. An ellipsis has three.
func leaderLine(l Line) bool {
	dots := 0
	for _, w := range l.Words {
		if strings.Trim(w.Text, ".") != "" {
			dots = 0
			continue
		}
		if dots += len(w.Text); dots >= 4 {
			return true
		}
	}
	return false
}

// escapeStart keeps a paragraph that happens to start like a heading, a
// list item or a quotation from being read as one.
func escapeStart(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	switch {
	case r[0] == '#' || r[0] == '>':
		return "\\" + s
	case (r[0] == '-' || r[0] == '+' || r[0] == '*') && len(r) > 1 && unicode.IsSpace(r[1]):
		return "\\" + s
	}
	// "12. text" would become a numbered list.
	i := 0
	for i < len(r) && r[i] >= '0' && r[i] <= '9' {
		i++
	}
	if i > 0 && i+1 < len(r) && (r[i] == '.' || r[i] == ')') && unicode.IsSpace(r[i+1]) {
		return string(r[:i]) + "\\" + string(r[i:])
	}
	return s
}
