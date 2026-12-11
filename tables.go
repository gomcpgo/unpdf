// Copyright 2026 The unpdf Authors
// SPDX-License-Identifier: Apache-2.0

package unpdf

import (
	"context"
	"math"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/gomcpgo/unpdf/internal/layout"
	"github.com/gomcpgo/unpdf/internal/table"
)

// TableMethod says how a table was found.
type TableMethod string

// How a table was found.
const (
	// TableFromStructure: the document's own structure tree marks the
	// table, its rows and its cells.
	TableFromStructure TableMethod = "structure"
	// TableFromRules: ruling lines on the page form a grid.
	TableFromRules TableMethod = "rules"
	// TableFromAlignment: text lines up in columns over several rows, with
	// no lines drawn.
	TableFromAlignment TableMethod = "alignment"
)

// Table is a table on a page.
type Table struct {
	// Box is the table's extent on the page.
	Box Box
	// Rows and Cols are the size of the table's grid.
	Rows, Cols int
	// Cells holds the cells row by row. A cell merged over several rows or
	// columns appears once, at its top-left position.
	Cells []TableCell
	// HeaderRows is the number of rows at the top known to be headings: one
	// for each level of headings, a heading set over several lines being
	// one cell. It is 0 when nothing sets them apart.
	HeaderRows int
	// Confidence says how sure the detection is, from 0 to 1. A table the
	// document itself marks, or one drawn as a full grid, is near 1. One
	// inferred from text that lines up is lower, and lower still when it is
	// small or ragged. Markdown shows a table as a table only from 0.5,
	// unless MarkdownOptions.MinTableConfidence says otherwise.
	Confidence float64
	// Method says how the table was found: TableFromStructure,
	// TableFromRules or TableFromAlignment.
	Method TableMethod
}

// TableCell is one cell of a table.
type TableCell struct {
	// Row and Col are the cell's position, counting from 0.
	Row, Col int
	// RowSpan and ColSpan are the number of rows and columns the cell
	// covers: 1 unless it is merged.
	RowSpan, ColSpan int
	Box              Box
	// Text is the cell's text, with a line break between its lines.
	Text string
}

// Grid returns the text of the table as rows of cells. The text of a merged
// cell is in its top-left position, and the other positions it covers are
// empty.
func (t Table) Grid() [][]string {
	if t.Rows <= 0 || t.Cols <= 0 {
		return nil
	}
	grid := make([][]string, t.Rows)
	for r := range grid {
		grid[r] = make([]string, t.Cols)
	}
	for _, c := range t.Cells {
		if c.Row >= 0 && c.Row < t.Rows && c.Col >= 0 && c.Col < t.Cols {
			grid[c.Row][c.Col] = c.Text
		}
	}
	return grid
}

// Markdown returns the table as a Markdown pipe table. Markdown has one
// header row. Where the table's header rows are known, they are that row:
// each column's heading is what the header rows hold over it, from the top
// down, joined with " / ", and a heading merged across several columns is
// repeated over each. A line of units that the last header row has over
// every column but the first, "Billions of dollars", is said once, in the
// first column's heading. Where the header rows are not known, the first
// row is the header row. Rows and columns with no text are left out, and
// the lines of a cell are joined.
func (t Table) Markdown() string {
	header, body := t.headed()
	if header == nil {
		return ""
	}
	return pipeTable(header, body)
}

// headed returns the table's text ready for Markdown, as a header row and
// the rows under it: each cell on one line, with empty rows and columns
// removed. The header is nil when the table has no text.
func (t Table) headed() (header []string, body [][]string) {
	if t.HeaderRows < 2 || t.Rows < 2 {
		rows := t.rows()
		if len(rows) == 0 {
			return nil, nil
		}
		return rows[0], rows[1:]
	}
	levels := min(t.HeaderRows, t.Rows-1)
	grid := t.Grid()
	// Rows and columns are kept as rows does it: a column stays when a cell
	// that stands in it has text.
	keepCol := make([]bool, t.Cols)
	for r, row := range grid {
		empty := true
		for c, text := range row {
			row[c] = cellLine(text)
			if row[c] != "" {
				keepCol[c], empty = true, false
			}
		}
		if r >= levels && !empty {
			body = append(body, row)
		}
	}
	// The headings over each column, from the top level down, and apart
	// from them what the last level has over it.
	over := make([][]string, t.Cols)
	last := make([]string, t.Cols)
	for r := 0; r < levels; r++ {
		for _, c := range t.Cells {
			text := cellLine(c.Text)
			if c.Row != r || text == "" || c.Col < 0 || c.Col >= t.Cols {
				continue
			}
			span := max(1, c.ColSpan)
			if span >= t.Cols {
				span = 1 // a line across the whole table heads no one column
			}
			for col := c.Col; col < min(c.Col+span, t.Cols); col++ {
				if r == levels-1 {
					last[col] = text
				} else if n := len(over[col]); n == 0 || over[col][n-1] != text {
					over[col] = append(over[col], text)
				}
			}
		}
	}
	// A line of units under the headings, "Billions of dollars" across the
	// columns of figures or "(1,000 acres)" in each of them, is the same
	// over every column but the first, which has nothing on that level. It
	// is said once, in the first column's heading, and not over each.
	units, columns := "", 0
	for c := 1; c < t.Cols && last[0] == ""; c++ {
		if !keepCol[c] {
			continue
		}
		if columns++; columns == 1 {
			units = last[c]
		} else if last[c] != units {
			units = ""
			break
		}
	}
	if columns < 2 || strings.IndexFunc(units, unicode.IsLetter) < 0 {
		units = "" // a year under every heading is no unit
	}
	for c := range over {
		text := last[c]
		if units != "" {
			if text = ""; c == 0 {
				text = units
			}
		}
		if n := len(over[c]); text != "" && (n == 0 || over[c][n-1] != text) {
			over[c] = append(over[c], text)
		}
		if keepCol[c] {
			header = append(header, strings.Join(over[c], " / "))
		}
	}
	if len(header) == 0 {
		return nil, nil
	}
	for r, row := range body {
		out := row[:0]
		for c, text := range row {
			if keepCol[c] {
				out = append(out, text)
			}
		}
		body[r] = out
	}
	return header, body
}

// rows returns the table's text ready for Markdown: each cell on one line,
// with empty rows and columns removed.
func (t Table) rows() [][]string {
	grid := t.Grid()
	keepCol := make([]bool, t.Cols)
	var rows [][]string
	for _, row := range grid {
		empty := true
		for c, text := range row {
			row[c] = cellLine(text)
			if row[c] != "" {
				keepCol[c], empty = true, false
			}
		}
		if !empty {
			rows = append(rows, row)
		}
	}
	for r, row := range rows {
		out := row[:0]
		for c, text := range row {
			if keepCol[c] {
				out = append(out, text)
			}
		}
		rows[r] = out
	}
	return rows
}

// cellLine puts the text of a cell on one line.
func cellLine(text string) string {
	out := ""
	for _, l := range strings.Split(text, "\n") {
		out = joinCell(out, strings.TrimSpace(l))
	}
	return strings.ReplaceAll(out, "|", "\\|")
}

// joinCell joins the text of a cell to more of it, from its next line or
// from the next page, with a space, or with none where a word is
// hyphenated across the two.
func joinCell(out, l string) string {
	switch {
	case l == "":
		return out
	case out == "":
		return l
	}
	last := out[strings.LastIndexByte(out, ' ')+1:]
	first, rest, _ := strings.Cut(l, " ")
	if stem, ok := layout.Hyphenated(last, first); ok {
		out = out[:len(out)-len(last)] + stem + first
		if rest != "" {
			out += " " + rest
		}
		return out
	}
	return out + " " + l
}

// pipeTable writes a header row and data rows as a Markdown table. With a
// nil header it writes the data rows alone, to continue a table.
func pipeTable(header []string, rows [][]string) string {
	var b strings.Builder
	line := func(cells []string) {
		b.WriteString("|")
		for _, c := range cells {
			b.WriteString(" ")
			b.WriteString(c)
			b.WriteString(" |")
		}
		b.WriteString("\n")
	}
	if header != nil {
		line(header)
		b.WriteString("|")
		for range header {
			b.WriteString(" --- |")
		}
		b.WriteString("\n")
	}
	for _, r := range rows {
		line(r)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// Tables returns the tables on the page, from the top down.
//
// A tagged document marks its tables itself. Otherwise a table is found
// from ruling lines that form a grid or, where there are none, from text
// that lines up in columns over three or more rows. Neither of those is
// certain, so each table carries a confidence. The text of every table
// is also part of Blocks and Text, as lines read row by row, which is what
// to use when the confidence is low.
// onlyFurniture reports whether every word of a table is on a running head
// or foot: a box drawn round the head, which repeats from page to page.
func onlyFurniture(t table.Table, furniture []bool) bool {
	for _, c := range t.Cells {
		for _, i := range c.Words {
			if !furniture[i] {
				return false
			}
		}
	}
	return true
}

// Tables returns the tables on the page from top to bottom, and left to
// right where two start level. A table comes from the structure
// tree of a tagged page, from ruling lines that form a grid, or from text
// that lines up in columns over three or more rows; Method says which and
// Confidence how sure the detection is. Text that only looks like a table,
// such as a form, a table of contents or the labels of a chart, scores low:
// check Confidence before using a table. The text of a table is in Blocks
// and Text all the same.
func (p *Page) Tables(ctx context.Context) ([]Table, error) {
	if p.tabled {
		return p.tables, nil
	}
	laid, err := p.layout(ctx, true)
	if err != nil {
		return nil, err
	}
	// The tables the document marks itself come first; the search by rules
	// and alignment is for the rest of the page.
	out := slices.Clone(p.structTables)
	marked := func(x, y float64) bool {
		for _, t := range out {
			if x >= t.Box.X0 && x <= t.Box.X1 && y >= t.Box.Y0 && y <= t.Box.Y1 {
				return true
			}
		}
		return false
	}
	var words []table.Word
	var lines []table.Line
	var furniture []bool // for each word, whether it is on a running head or foot
	rtl := 0
	for _, b := range laid {
		if b.Angle != 0 {
			continue
		}
		if p.tags != nil && b.Group > 0 && b.Group <= len(p.tags.groups) && p.tags.groups[b.Group-1].table != 0 {
			continue
		}
		for _, l := range b.Lines {
			if b.Furniture {
				// A line that repeats in the same place on the pages
				// around is a running head, unless a table's rules are
				// drawn round it: tables of one layout on pages that
				// follow each other repeat their headings too. Its words
				// are there for the grid of rules to take; the search by
				// alignment, which goes by lines, leaves it out.
				for _, w := range l.Words {
					words = append(words, table.Word{Text: w.Text, X0: w.Box.X0, Y0: w.Box.Y0, X1: w.Box.X1, Y1: w.Box.Y1, Size: w.Size, Bold: w.Bold})
					furniture = append(furniture, true)
				}
				continue
			}
			tl := table.Line{X0: l.Box.X0, Y0: l.Box.Y0, X1: l.Box.X1, Y1: l.Box.Y1, Words: make([]int, len(l.Words))}
			for k, w := range l.Words {
				tl.Words[k] = len(words)
				words = append(words, table.Word{Text: w.Text, X0: w.Box.X0, Y0: w.Box.Y0, X1: w.Box.X1, Y1: w.Box.Y1, Size: w.Size, Bold: w.Bold})
				furniture = append(furniture, false)
			}
			if l.RTL {
				// A right-to-left line has its words in reading order; the
				// search for columns wants them left to right.
				rtl++
				sort.SliceStable(tl.Words, func(i, j int) bool { return words[tl.Words[i]].X0 < words[tl.Words[j]].X0 })
			}
			lines = append(lines, tl)
		}
	}

	var found []table.Table
	var rules []table.Rule
	if p.content != nil && len(words) > 0 {
		rules = make([]table.Rule, 0, len(p.content.rules))
		for _, r := range p.content.rules {
			b := p.displayBox(Rect{r.X0, r.Y0, r.X1, r.Y1})
			// Rotation keeps a rule horizontal or vertical; make the pair
			// of coordinates that should be equal exactly so.
			if b.X1-b.X0 >= b.Y1-b.Y0 {
				b.Y0, b.Y1 = (b.Y0+b.Y1)/2, (b.Y0+b.Y1)/2
			} else {
				b.X0, b.X1 = (b.X0+b.X1)/2, (b.X0+b.X1)/2
			}
			rules = append(rules, table.Rule(b))
		}
		for _, t := range table.Ruled(words, rules) {
			// A grid of one column is a list in a box. If its text lines up
			// in columns, the search below finds them. A grid around a
			// table already known from the document's tags adds nothing.
			// Nor does a box round a running head.
			if t.Cols > 1 && !marked((t.X0+t.X1)/2, (t.Y0+t.Y1)/2) && !onlyFurniture(t, furniture) {
				found = append(found, t)
			}
		}
	}
	rest := lines[:0:0]
	for _, l := range lines {
		mx, my := (l.X0+l.X1)/2, (l.Y0+l.Y1)/2
		in := false
		for _, t := range found {
			in = in || (mx >= t.X0 && mx <= t.X1 && my >= t.Y0 && my <= t.Y1)
		}
		if !in {
			rest = append(rest, l)
		}
	}
	aligned, _ := table.Aligned(words, rest, rules)
	if len(aligned) > 0 {
		// Text that lines up among the arcs of a diagram, or on a picture,
		// or along the edge of either, is the labels of a figure.
		shapes, pictures := p.figures()
		for i := range aligned {
			if table.Figure(&aligned[i], shapes, pictures) || table.Beside(&aligned[i], shapes, pictures) {
				aligned[i].Confidence = math.Min(aligned[i].Confidence, figureConfidence)
			}
		}
	}
	found = append(found, aligned...)
	for _, t := range found {
		if rtl*2 > len(lines) {
			mirror(&t)
		}
		made := Table{Box: Box{t.X0, t.Y0, t.X1, t.Y1}, Rows: t.Rows, Cols: t.Cols, HeaderRows: t.HeaderRows,
			Confidence: math.Round(t.Confidence*100) / 100, Method: TableMethod(t.Method), Cells: make([]TableCell, len(t.Cells))}
		for k, c := range t.Cells {
			text, err := p.cellCompounds(ctx, cleanCell(c.Text))
			if err != nil {
				return nil, err
			}
			made.Cells[k] = TableCell{Row: c.Row, Col: c.Col, RowSpan: c.RowSpan, ColSpan: c.ColSpan, Box: Box{c.X0, c.Y0, c.X1, c.Y1}, Text: text}
		}
		trimRows(&made)
		if made.Rows > 0 {
			out = append(out, made)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if math.Abs(out[i].Box.Y0-out[j].Box.Y0) > 1 {
			return out[i].Box.Y0 < out[j].Box.Y0
		}
		return out[i].Box.X0 < out[j].Box.X0
	})
	p.tables, p.tabled = out, true
	return out, nil
}

// figureConfidence is the most confidence a table can have when what is
// drawn around its text says it is a figure.
const figureConfidence = 0.3

// figures returns what is drawn on the page that tells a figure from a
// table, in display space: the curves and slanting lines, and the pictures.
// A picture that takes up half the page or more is its background, not a
// figure on it, and where most of the text is hidden, as on a scan with a
// text layer, the pictures are the page itself: neither is returned.
func (p *Page) figures() (shapes, pictures []table.Box) {
	pc := p.content
	if pc == nil {
		return nil, nil
	}
	shapes = make([]table.Box, len(pc.shapes))
	for i, s := range pc.shapes {
		shapes[i] = table.Box(p.displayBox(Rect{s.X0, s.Y0, s.X1, s.Y1}))
	}
	if pc.hidden > pc.shown {
		return shapes, nil
	}
	w, h := p.Size()
	for i := range pc.images {
		img := &pc.images[i]
		if img.Hidden {
			continue
		}
		b := p.displayBox(Rect{img.VX0, img.VY0, img.VX1, img.VY1})
		if (b.X1-b.X0)*(b.Y1-b.Y0) < 0.5*w*h {
			pictures = append(pictures, table.Box(b))
		}
	}
	return shapes, pictures
}

// cleanCell takes out of a cell's text what leads the eye and says nothing:
// the row of dots that runs from a label to its figures, or stands in a
// cell that has no figure.
func cleanCell(text string) string {
	lines := strings.Split(text, "\n")
	out := lines[:0]
	for _, l := range lines {
		if l = strings.TrimSpace(trimLeaders(l)); l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// trimLeaders removes a run of three or more dots, with or without spaces
// between them, from the end of a line and from its start.
func trimLeaders(s string) string {
	isDot := func(r byte) bool { return r == '.' || r == ' ' }
	end, dots := len(s), 0
	for end > 0 && isDot(s[end-1]) {
		if s[end-1] == '.' {
			dots++
		}
		end--
	}
	if dots >= 3 {
		s = s[:end]
	}
	start, dots := 0, 0
	for start < len(s) && isDot(s[start]) {
		if s[start] == '.' {
			dots++
		}
		start++
	}
	if dots >= 3 {
		s = s[start:]
	}
	return s
}

// trimRows takes off the top and the bottom of a table the rows that are
// not rows of it: a title above the header and notes below the last row,
// which some documents draw inside the table's outer box or tag as rows.
// Such a row has text in its first cell only, and that cell runs the width
// of the table or is the only one the row has. The table's box shrinks to
// the rows that are left, so that the text taken off reads as text around
// the table. It returns the cells taken off.
func trimRows(t *Table) []TableCell {
	return trim(t, false)
}

// trimTitle takes off the top of a table a title whose cell is known to
// run the width of the table, and nothing else. It returns the cells taken
// off.
func trimTitle(t *Table) []TableCell {
	return trim(t, true)
}

// trim does the work of trimRows, and with titleOnly that of trimTitle.
func trim(t *Table, titleOnly bool) []TableCell {
	if t.Cols < 2 {
		return nil
	}
	type rowInfo struct {
		cells, filled int
		first         *TableCell // the cell with text, when there is one
	}
	info := make([]rowInfo, t.Rows)
	for i := range t.Cells {
		c := &t.Cells[i]
		if c.Row < 0 || c.Row >= t.Rows {
			continue
		}
		info[c.Row].cells++
		if c.Text != "" {
			info[c.Row].filled++
			info[c.Row].first = c
		}
	}
	apart := func(r int) bool {
		in := info[r]
		if titleOnly {
			return in.filled == 1 && in.first.Col == 0 && in.first.ColSpan >= t.Cols
		}
		return in.filled == 1 && in.first.Col == 0 && (in.first.ColSpan >= t.Cols || in.cells == 1)
	}
	empty := func(r int) bool { return info[r].filled == 0 }
	// At least two rows must be left for there to be a table. Empty rows
	// go with a title or a note beside them, and are no reason on their
	// own to cut anything.
	top, bottom := 0, t.Rows
	title, note := false, false
	for top < bottom-2 && (apart(top) || empty(top)) {
		title = title || apart(top)
		top++
	}
	if !title {
		top = 0
	}
	for !titleOnly && bottom > top+2 && (apart(bottom-1) || empty(bottom-1)) {
		note = note || apart(bottom-1)
		bottom--
	}
	if !note {
		bottom = t.Rows
	}
	if top == 0 && bottom == t.Rows {
		return nil
	}
	var kept, cut []TableCell
	box := Box{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	for _, c := range t.Cells {
		if c.Row < top || c.Row >= bottom {
			cut = append(cut, c)
			continue
		}
		c.Row -= top
		c.RowSpan = min(c.RowSpan, bottom-top-c.Row)
		kept = append(kept, c)
		box.X0, box.Y0 = math.Min(box.X0, c.Box.X0), math.Min(box.Y0, c.Box.Y0)
		box.X1, box.Y1 = math.Max(box.X1, c.Box.X1), math.Max(box.Y1, c.Box.Y1)
	}
	if len(kept) == 0 {
		return nil
	}
	t.Cells, t.Rows, t.Box = kept, bottom-top, box
	t.HeaderRows = max(0, min(t.HeaderRows-top, t.Rows-1))
	return cut
}

// textHeader returns the number of header rows that the text of a table's
// cells shows, for a table whose tags name none.
func textHeader(t *Table) int {
	const top = 16 // more rows than a header and the look under it take
	g := table.Table{Rows: t.Rows, Cols: t.Cols}
	for _, c := range t.Cells {
		if c.Row < top {
			g.Cells = append(g.Cells, table.Cell{Row: c.Row, Col: c.Col, RowSpan: c.RowSpan, ColSpan: c.ColSpan, Text: c.Text})
		}
	}
	return table.TextHeader(&g)
}

// mirror renumbers the columns of a table on a right-to-left page, where
// the first column is the rightmost.
func mirror(t *table.Table) {
	for i := range t.Cells {
		c := &t.Cells[i]
		c.Col = t.Cols - c.Col - c.ColSpan
	}
	sort.SliceStable(t.Cells, func(i, j int) bool {
		if t.Cells[i].Row != t.Cells[j].Row {
			return t.Cells[i].Row < t.Cells[j].Row
		}
		return t.Cells[i].Col < t.Cells[j].Col
	})
}
