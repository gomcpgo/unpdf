// Copyright 2026 The unpdf Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"math"
	"strings"
	"testing"
)

// run returns the glyphs of a line of text that starts at x, y, with every
// character half an em wide. Spaces become space glyphs.
func run(x, y, size float64, s string) []Glyph {
	var out []Glyph
	for _, r := range s {
		out = append(out, Glyph{Text: string(r), X: x, Y: y, UX: 1, Advance: size / 2, Size: size, Font: "Body"})
		x += size / 2
	}
	return out
}

// paragraph lays out lines of text one below the other.
func paragraph(x, y, size, leading float64, lines ...string) []Glyph {
	var out []Glyph
	for i, l := range lines {
		out = append(out, run(x, y+float64(i)*leading, size, l)...)
	}
	return out
}

func texts(blocks []Block) []string {
	out := make([]string, len(blocks))
	for i, b := range blocks {
		out[i] = b.Text()
	}
	return out
}

func equal(a, b []string) bool {
	return strings.Join(a, "\x00") == strings.Join(b, "\x00")
}

func TestWords(t *testing.T) {
	// Words separated by space glyphs, by gaps, and not by kerning.
	var g []Glyph
	g = append(g, run(100, 100, 10, "two words")...)
	g = append(g, run(200, 100, 10, "gap")...)    // a gap with no space glyph
	g = append(g, run(215.5, 100, 10, "kern")...) // half a point: kerning, same word
	blocks := Analyze(g)
	if len(blocks) != 1 || len(blocks[0].Lines) != 1 {
		t.Fatalf("got %d blocks", len(blocks))
	}
	line := blocks[0].Lines[0]
	if line.Text() != "two words gapkern" {
		t.Errorf("line = %q", line.Text())
	}
	w := line.Words[0]
	if w.Text != "two" || w.Font != "Body" || w.Size != 10 {
		t.Errorf("word = %+v", w)
	}
	// The box runs from the first glyph to the end of the last, and from
	// the ascender line to the descender line.
	want := Box{100, 100 - 8, 115, 100 + 2}
	if math.Abs(w.Box.X0-want.X0)+math.Abs(w.Box.Y0-want.Y0)+math.Abs(w.Box.X1-want.X1)+math.Abs(w.Box.Y1-want.Y1) > 1e-9 {
		t.Errorf("box = %+v, want %+v", w.Box, want)
	}

	// Glyphs drawn out of order still form one word, and a narrow space
	// glyph between two pieces keeps them apart.
	var scrambled []Glyph
	word := run(100, 100, 10, "order")
	for _, i := range []int{3, 0, 4, 1, 2} {
		scrambled = append(scrambled, word[i])
	}
	if got := texts(Analyze(scrambled)); !equal(got, []string{"order"}) {
		t.Errorf("scrambled = %q", got)
	}
	tight := append(run(100, 100, 10, "ab"), Glyph{Text: " ", X: 110, Y: 100, UX: 1, Advance: 0.5, Size: 10})
	tight = append(tight, run(110.5, 100, 10, "cd")...)
	if got := texts(Analyze(tight)); !equal(got, []string{"ab cd"}) {
		t.Errorf("narrow space = %q", got)
	}
}

func TestLinesAndBlocks(t *testing.T) {
	var g []Glyph
	g = append(g, run(72, 80, 20, "A Heading")...)
	g = append(g, paragraph(72, 110, 10, 12, "first line of the paragraph", "second line of it")...)
	g = append(g, paragraph(72, 160, 10, 12, "another paragraph")...)
	g = append(g, run(72, 122.0+4, 7, "x")...) // a subscript-sized stray on the second line
	got := texts(Analyze(g))
	want := []string{"A Heading", "first line of the paragraph\nsecond line of it", "another paragraph"}
	if len(got) != 3 || got[0] != want[0] || got[2] != want[2] || !strings.HasPrefix(got[1], "first line of the paragraph\n") {
		t.Errorf("blocks = %q, want about %q", got, want)
	}

	// Lines drawn bottom to top are still read top to bottom.
	var reversed []Glyph
	reversed = append(reversed, run(72, 124, 10, "below")...)
	reversed = append(reversed, run(72, 112, 10, "above")...)
	if got := texts(Analyze(reversed)); !equal(got, []string{"above\nbelow"}) {
		t.Errorf("reversed = %q", got)
	}
	if blocks := Analyze(nil); blocks != nil {
		t.Errorf("no glyphs gave %v", blocks)
	}
}

func prose(x, y float64, tag string, lines int) []Glyph {
	var text []string
	for i := 0; i < lines; i++ {
		text = append(text, tag+" words that fill the line "+string(rune('a'+i)))
	}
	return paragraph(x, y, 10, 12, text...)
}

func TestColumns(t *testing.T) {
	// A full-width title over two columns, with a footer below. The columns
	// share a paragraph break at the same height, which must not make the
	// reader hop between them.
	var g []Glyph
	g = append(g, run(72, 60, 16, "A title that spans both columns of the page")...)
	g = append(g, prose(72, 100, "left one", 6)...)
	g = append(g, prose(72, 190, "left two", 6)...)
	g = append(g, prose(330, 100, "right one", 6)...)
	g = append(g, prose(330, 190, "right two", 6)...)
	g = append(g, run(72, 300, 10, "a footnote that runs across the full width of the page again")...)
	got := texts(Analyze(g))
	order := ""
	for _, s := range got {
		switch {
		case strings.HasPrefix(s, "A title"):
			order += "T"
		case strings.HasPrefix(s, "left one"):
			order += "a"
		case strings.HasPrefix(s, "left two"):
			order += "b"
		case strings.HasPrefix(s, "right one"):
			order += "c"
		case strings.HasPrefix(s, "right two"):
			order += "d"
		case strings.HasPrefix(s, "a footnote"):
			order += "F"
		}
	}
	if order != "TabcdF" {
		t.Errorf("reading order %q, want TabcdF; blocks %q", order, got)
	}
	for _, s := range got {
		if strings.Contains(s, "left") && strings.Contains(s, "right") {
			t.Errorf("a line runs across both columns: %q", s)
		}
	}

	// A table has gaps between its columns too, but is read row by row.
	var table []Glyph
	for i, row := range [][3]string{{"Region", "Units", "Share"}, {"North", "1200", "40%"}, {"South", "900", "30%"},
		{"East", "600", "20%"}, {"West", "300", "10%"}, {"Total", "3000", "100%"}} {
		y := 100 + float64(i)*12
		table = append(table, run(72, y, 10, row[0])...)
		table = append(table, run(200, y, 10, row[1])...)
		table = append(table, run(300, y, 10, row[2])...)
	}
	if got := texts(Analyze(table)); len(got) != 1 || !strings.HasPrefix(got[0], "Region Units Share\nNorth 1200 40%\n") {
		t.Errorf("table = %q", got)
	}
}

func TestHyphenation(t *testing.T) {
	tests := []struct {
		lines []string
		want  string
	}{
		{[]string{"an exam-", "ple of it"}, "an example\nof it"},
		{[]string{"word-", "break"}, "wordbreak"},
		{[]string{"soft\u00ad", "ware"}, "software"},
		{[]string{"SOFT\u00ad", "WARE"}, "SOFTWARE"},
		// A soft hyphen with no word going on after it: the next line in
		// reading order is another, and the hyphen is printed.
		{[]string{"Recom\u00ad", "All returns"}, "Recom-\nAll returns"},
		{[]string{"Per\u00ad", "24 3-8"}, "Per-\n24 3-8"},
		{[]string{"the X-", "ray"}, "the X-\nray"},         // a capital before the hyphen
		{[]string{"in 2020-", "2021"}, "in 2020-\n2021"},   // a range
		{[]string{"pre-", "Columbian"}, "pre-\nColumbian"}, // a capital after it
		{[]string{"a dash -", "here"}, "a dash -\nhere"},   // a hyphen standing alone
		{[]string{"multi-", "line-", "word here"}, "multilineword\nhere"},
		{[]string{"no hyphen", "at all"}, "no hyphen\nat all"},
	}
	for _, tt := range tests {
		lines := make([][]string, len(tt.lines))
		for i, l := range tt.lines {
			lines[i] = strings.Fields(l)
		}
		if got := JoinLines(lines, make([]bool, len(lines)), nil); got != tt.want {
			t.Errorf("%q: got %q, want %q", tt.lines, got, tt.want)
		}
	}
	// A line marked as ending in the hyphen of a compound keeps the hyphen.
	// The mark is the line's: the next break of the same word, on the line
	// that was used up, goes by that line's mark. A soft hyphen goes
	// whatever the mark says, and a hyphen that joins nothing stays where
	// it is.
	for _, tt := range []struct {
		lines    []string
		compound []bool
		want     string
	}{
		{[]string{"a long-", "term plan"}, []bool{true, false}, "a long-term\nplan"},
		{[]string{"a long-", "term plan"}, []bool{false, false}, "a longterm\nplan"},
		{[]string{"an out-", "of-", "band channel"}, []bool{true, true, false}, "an out-of-band\nchannel"},
		{[]string{"an out-", "of-", "band channel"}, []bool{true, false, false}, "an out-ofband\nchannel"},
		{[]string{"soft­", "hyphen"}, []bool{true, false}, "softhyphen"},
		{[]string{"the X-", "ray"}, []bool{true, false}, "the X-\nray"},
	} {
		lines := make([][]string, len(tt.lines))
		for i, l := range tt.lines {
			lines[i] = strings.Fields(l)
		}
		if got := JoinLines(lines, make([]bool, len(lines)), tt.compound); got != tt.want {
			t.Errorf("%q with %v: got %q, want %q", tt.lines, tt.compound, got, tt.want)
		}
	}
	// Right-to-left lines are left alone.
	if got := JoinLines([][]string{{"ab-"}, {"cd"}}, []bool{true, false}, nil); got != "ab-\ncd" {
		t.Errorf("rtl: got %q", got)
	}
}

// visual returns glyphs for s laid out left to right as given: for
// right-to-left text, that is the reverse of reading order, as on a page.
func visual(x, y float64, s string) []Glyph { return run(x, y, 10, s) }

func reverse(s string) string {
	r := []rune(s)
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	return string(r)
}

func TestRightToLeft(t *testing.T) {
	const (
		shalom = "שלום" // Hebrew: shin lamed vav final-mem
		olam   = "עולם" // ayin vav lamed final-mem
	)
	// "shalom olam" as it appears on the page: the second word on the left,
	// each word's letters right to left.
	g := visual(100, 100, reverse(shalom+" "+olam))
	blocks := Analyze(g)
	if len(blocks) != 1 || !blocks[0].Lines[0].RTL || blocks[0].Text() != shalom+" "+olam {
		t.Errorf("hebrew: %q, rtl %v", blocks[0].Text(), blocks[0].Lines[0].RTL)
	}

	// A Latin phrase inside the sentence keeps its own order, and the
	// comma after it, which the page shows at its left end, follows it.
	logical := shalom + " UN Charter, " + olam
	page := reverse(olam) + " ,UN Charter " + reverse(shalom)
	if got := Analyze(visual(100, 100, page))[0].Text(); got != logical {
		t.Errorf("latin phrase: got %q, want %q", got, logical)
	}
	// So does a number.
	logical = shalom + " 1948 " + olam
	page = reverse(olam) + " 1948 " + reverse(shalom)
	if got := Analyze(visual(100, 100, page))[0].Text(); got != logical {
		t.Errorf("number: got %q, want %q", got, logical)
	}
	// A number next to a Latin phrase is ambiguous on the page: "1948 UN"
	// and "UN 1948" are displayed the same way. The page order is kept.

	// The same text drawn in logical order, each glyph placed further left.
	var drawn []Glyph
	x := 300.0
	for _, r := range shalom + " " + olam {
		x -= 5
		drawn = append(drawn, Glyph{Text: string(r), X: x, Y: 100, UX: 1, Advance: 5, Size: 10})
	}
	if got := Analyze(drawn)[0].Text(); got != shalom+" "+olam {
		t.Errorf("logical drawing order: got %q", got)
	}

	// A vowel point drawn after its letter stays with it.
	withPoint := visual(100, 100, reverse(shalom))
	withPoint = append(withPoint, Glyph{Text: "ָ", X: 116, Y: 100, UX: 1, Size: 10})
	if got := Analyze(withPoint)[0].Text(); !strings.Contains(got, "ָ") || []rune(got)[0] != 0x05e9 {
		t.Errorf("vowel point: got %+q", got)
	}

	// A Latin word set tight against a Hebrew one is two words, and is not
	// reversed.
	tight := visual(100, 100, "abc"+reverse(shalom))
	if got := Analyze(tight)[0].Text(); got != shalom+" abc" {
		t.Errorf("mixed word: got %q", got)
	}

	// A left-to-right line with one Hebrew word stays left-to-right.
	ltr := visual(100, 100, "the word "+reverse(shalom)+" means peace")
	if b := Analyze(ltr)[0]; b.Lines[0].RTL || b.Text() != "the word "+shalom+" means peace" {
		t.Errorf("ltr with hebrew: %q", b.Text())
	}
}

func TestClustersAndDuplicates(t *testing.T) {
	// One glyph carries the text of a cluster; the next has none but takes
	// up room. The word must not break there.
	g := []Glyph{
		{Text: "ab", X: 100, Y: 100, UX: 1, Advance: 0, Size: 10},
		{Text: "", X: 100, Y: 100, UX: 1, Advance: 10, Size: 10},
		{Text: "c", X: 110, Y: 100, UX: 1, Advance: 5, Size: 10},
	}
	if got := texts(Analyze(g)); !equal(got, []string{"abc"}) {
		t.Errorf("cluster = %q", got)
	}

	// The same word drawn twice, slightly offset, is one word; the same
	// word elsewhere, or at another size in the same place, is not.
	var d []Glyph
	d = append(d, run(100, 100, 10, "Bold text")...)
	d = append(d, run(100.4, 100.2, 10, "Bold text")...)
	d = append(d, run(100, 130, 10, "Bold")...)
	d = append(d, run(300, 100, 30, "Bold")...)
	got := strings.Join(texts(Analyze(d)), " | ")
	if strings.Count(got, "Bold") != 3 || strings.Count(got, "text") != 1 {
		t.Errorf("duplicates = %q", got)
	}

	// Two different words in the same place are kept apart, not shuffled
	// together letter by letter.
	var o []Glyph
	o = append(o, run(100, 100, 10, "first")...)
	o = append(o, run(101, 100, 10, "other")...)
	for _, s := range texts(Analyze(o)) {
		if !strings.Contains(s, "first") || !strings.Contains(s, "other") {
			t.Errorf("overlapping words = %q", s)
		}
	}
}

// layer marks glyphs as drawn over the page by annotation n.
func layer(n int32, glyphs []Glyph) []Glyph {
	for i := range glyphs {
		glyphs[i].Layer = n
	}
	return glyphs
}

func TestLayers(t *testing.T) {
	page := func() []Glyph {
		return paragraph(100, 100, 10, 12, "The first line of the page", "and the second line of it")
	}
	join := func(parts ...[]Glyph) []Glyph {
		var out []Glyph
		for _, p := range parts {
			out = append(out, p...)
		}
		return out
	}
	tests := []struct {
		name   string
		glyphs []Glyph
		want   []string
	}{
		// A stamp across the text, twice its size, a little off its
		// baseline: it is read by itself, after the page.
		{"a stamp over the text",
			join(page(), layer(1, run(130, 103, 20, "PAID"))),
			[]string{"The first line of the page\nand the second line of it", "PAID"}},
		// The same glyphs drawn by the page itself are put into its line
		// as before: nothing says they are another thing.
		{"the same without a layer",
			join(page(), run(130, 103, 20, "PAID")),
			[]string{"The first PAID line of the page", "and the second line of it"}},
		// A stamp that starts right where the page's last word ended is
		// still not part of that word.
		{"a stamp after the last word drawn",
			join(run(118, 100, 10, "under"), run(100, 100, 10, "abc"), layer(1, run(115, 100, 10, "STAMP"))),
			[]string{"abc under", "STAMP"}},
		// A field's value beside its label is on the label's line.
		{"a value beside its label",
			join(run(100, 100, 10, "Name:"), layer(1, run(130, 100, 10, "Alice"))),
			[]string{"Name: Alice"}},
		// A value that touches its label, or the line above, overlaps it
		// by too little to count.
		{"a value close to its label",
			join(run(100, 100, 10, "Name:"), layer(1, run(123, 100, 10, "Alice")), run(100, 108, 10, "Street")),
			[]string{"Name:Alice\nStreet"}},
		// A value typed over a row of dots stays on its line: dots are not
		// words.
		{"a value over leader dots",
			join(run(100, 100, 10, "Name: ................"), layer(1, run(140, 101, 10, "Alice"))),
			[]string{"Name: ................ Alice"}},
		// A tick has no letters either, over a box or over a word.
		{"a tick over a box",
			join(run(100, 100, 10, "☐ Yes"), layer(1, run(100, 101, 10, "✓"))),
			[]string{"☐ ✓ Yes"}},
		{"a tick over a word",
			join(run(100, 100, 10, "Yes No"), layer(1, run(104, 101, 10, "✓"))),
			[]string{"Yes ✓ No"}},
		// Two annotations over each other, clear of the page's text: each
		// is read by itself, and before the page when above all its text.
		{"two stamps over each other",
			join(page(), layer(1, run(100, 300, 20, "FIRST STAMP")), layer(2, run(104, 305, 20, "SECOND ONE"))),
			[]string{"The first line of the page\nand the second line of it", "FIRST STAMP", "SECOND ONE"}},
		{"two stamps over each other, above the text",
			join(page(), layer(1, run(100, 40, 20, "FIRST STAMP")), layer(2, run(104, 45, 20, "SECOND ONE"))),
			[]string{"FIRST STAMP", "SECOND ONE", "The first line of the page\nand the second line of it"}},
		// Only the layer that lies over text is taken out; another stays.
		{"a stamp and a field",
			join(run(100, 100, 10, "Name:"), layer(1, run(130, 100, 10, "Alice")), run(100, 130, 10, "Some text here"), layer(2, run(104, 133, 20, "PAID"))),
			[]string{"Name: Alice", "Some text here", "PAID"}},
		// The words of a layer stay together when only one lies over text.
		{"a note half over the text",
			join(run(100, 100, 10, "Some text here"), layer(1, paragraph(150, 102, 10, 12, "see the", "note"))),
			[]string{"Some text here", "see the\nnote"}},
	}
	for _, tt := range tests {
		if got := texts(Analyze(tt.glyphs)); !equal(got, tt.want) {
			t.Errorf("%s:\n got %q\nwant %q", tt.name, got, tt.want)
		}
	}

	// A space drawn by a layer that is read apart is not a space of the
	// page: it does not break the word under it in two.
	loose := func(s string, x float64) []Glyph {
		// Letters set a quarter of a size apart: a gap that joins only on
		// a line with spaces of its own and none between the two.
		var out []Glyph
		for _, r := range s {
			out = append(out, Glyph{Text: string(r), X: x, Y: 100, UX: 1, Advance: 5, Size: 10})
			x += 7.5
		}
		return out
	}
	g := join(loose("ab", 100), run(120, 100, 10, " c d e"), layer(1, run(98.75, 102, 10, "X Y")))
	if got := texts(Analyze(g)); !equal(got, []string{"ab c d e", "X Y"}) {
		t.Errorf("a space of another layer: %q", got)
	}

	// More layers than there is time to compare: the page is laid out as
	// one, and nothing is lost.
	var many []Glyph
	for i := 0; i < 3000; i++ {
		many = append(many, layer(int32(i+1), run(100+float64(i%40)*12, 100+float64(i/40)*12, 10, "w"))...)
		many = append(many, layer(int32(i+1), run(102+float64(i%40)*12, 101+float64(i/40)*12, 10, "x"))...)
	}
	n := 0
	for _, b := range Analyze(many) {
		for _, l := range b.Lines {
			for _, w := range l.Words {
				n += len(w.Text)
			}
		}
	}
	if n != 6000 {
		t.Errorf("many layers: %d letters of 6000", n)
	}
}

// spread sets pieces of text along one line, each after a gap: a gap, a
// piece, a gap, a piece. Glyphs are 5 wide.
func spread(pieces ...any) []Glyph {
	var out []Glyph
	x := 100.0
	for _, p := range pieces {
		switch p := p.(type) {
		case int:
			x += float64(p)
		case string:
			out = append(out, run(x, 100, 10, p)...)
			x += 5 * float64(len([]rune(p)))
		}
	}
	return out
}

func TestLeaders(t *testing.T) {
	tests := []struct {
		name   string
		glyphs []Glyph
		want   string
	}{
		{"a leader set against the word before it", spread("Outlook..........", 5, "401"), "Outlook .......... 401"},
		{"against the number after it", spread("Summary", 5, "......401"), "Summary ...... 401"},
		{"against both", spread("Purpose.....1"), "Purpose ..... 1"},
		{"two leaders in a word", spread("a....b.....c"), "a .... b ..... c"},
		{"four dots are a leader", spread("End....9"), "End .... 9"},
		{"three are an ellipsis", spread("End...9", 5, "and", 5, "so", 5, "on..."), "End...9 and so on..."},
		{"dots inside words", spread("v1.2.3", 5, "e.g.", 5, "U.S.A.", 5, "...and"), "v1.2.3 e.g. U.S.A. ...and"},
		{"a leader that stands apart", spread("Title", 5, "........", 5, "7"), "Title ........ 7"},
		{"more leaders in a word than are looked for", spread("a....b....c....d....e....f....g"), "a .... b .... c .... d .... e....f....g"},
		{"the same, with a leader first", spread("....a....b....c....d....e....f"), ".... a .... b .... c .... d....e....f"},

		{"the first dots of a spaced leader", spread("Contents..", 5, ".", 5, ".", 5, ".", 5, ".", 5, "9"), "Contents .. . . . . 9"},
		{"one dot, set closer than the rest", spread("Groups.", 3, ".", 5, ".", 5, ".", 5, ".", 5, "37"), "Groups . . . . . 37"},
		{"spaced dots in twos", spread("Notes.", 5, "..", 5, "..", 5, "8"), "Notes . .. .. 8"},
		{"dots inside a word before a spaced leader", spread("...v1.2", 5, ".", 5, ".", 5, ".", 5, ".", 5, "9"), "...v1.2 . . . . 9"},
		{"a word between the full stop and the leader", spread("end.", 5, "x", 5, ".", 5, ".", 5, ".", 5, "."), "end. x . . . ."},
		{"a full stop and an ellipsis", spread("end.", 5, ".", 5, ".", 5, ".", 5, "Next"), "end. . . . Next"},
		{"a full stop, then a leader further off", spread("Inc.", 8, ".", 5, ".", 5, ".", 5, ".", 5, "12"), "Inc. . . . . 12"},
		{"a full stop, then a leader in one piece", spread("Inc.", 5, "......", 5, "12"), "Inc. ...... 12"},
		{"a full stop, then a leader in two pieces", spread("Inc.", 5, "..", 5, "....", 5, "12"), "Inc . .. .... 12"},
		{"a decimal point after a leader", spread("Total", 5, "......", 5, ".5"), "Total ...... .5"},
		{"a decimal point after a spaced leader", spread("Total", 5, ".", 5, ".", 5, ".", 5, ".", 5, ".5"), "Total . . . . .5"},
		{"a full stop at the end of the line", spread("Total", 5, ".", 5, ".", 5, ".", 5, ".", 5, "end."), "Total . . . . end."},
		{"a full stop and three dots in two pieces", spread("end.", 5, ".", 5, ".."), "end. . .."},
		{"a full stop and a leader that ends the line", spread("end.", 5, "...."), "end. ...."},
	}
	for _, tt := range tests {
		for _, tagged := range []bool{false, true} {
			g := append([]Glyph(nil), tt.glyphs...)
			analyze := Analyze
			if tagged {
				g, analyze = group(1, g), AnalyzeTagged
			}
			if got := Text(analyze(g)); got != tt.want {
				t.Errorf("%s (tagged %v): got %q, want %q", tt.name, tagged, got, tt.want)
			}
		}
	}

	// Each piece has the place of its own glyphs.
	words := Analyze(spread("Outlook....", 5, "....401"))[0].Lines[0].Words
	want := []Word{
		{Text: "Outlook", Box: Box{X0: 100, X1: 135}},
		{Text: "....", Box: Box{X0: 135, X1: 155}},
		{Text: "....", Box: Box{X0: 160, X1: 180}},
		{Text: "401", Box: Box{X0: 180, X1: 195}},
	}
	if len(words) != len(want) {
		t.Fatalf("words: %+v", words)
	}
	for i, w := range words {
		if w.Text != want[i].Text || w.Box.X0 != want[i].Box.X0 || w.Box.X1 != want[i].Box.X1 || w.Size != 10 || w.Font != "Body" {
			t.Errorf("word %d: %+v", i, w)
		}
	}

	// In a line of right-to-left script the leader is cut from the number
	// it touches, and comes after it as it did when they were one word.
	const shalom = "שלום"
	if got := Text(Analyze(visual(100, 100, "12......"+reverse(shalom)))); got != shalom+" 12 ......" {
		t.Errorf("right to left: %q", got)
	}
}

func TestDirections(t *testing.T) {
	// Upright text, a label reading up the page, and a slanted watermark.
	var g []Glyph
	g = append(g, paragraph(72, 100, 10, 12, "main text of the page", "in two lines")...)
	for i, r := range "side" {
		g = append(g, Glyph{Text: string(r), X: 40, Y: 300 - float64(i)*5, UX: 0, UY: -1, Advance: 5, Size: 10})
	}
	c, s := math.Cos(math.Pi/6), math.Sin(math.Pi/6)
	for i, r := range "DRAFT" {
		g = append(g, Glyph{Text: string(r), X: 200 + float64(i)*20*c, Y: 400 + float64(i)*20*s, UX: c, UY: s, Advance: 20, Size: 40})
	}
	blocks := Analyze(g)
	if len(blocks) != 3 {
		t.Fatalf("got %d blocks: %q", len(blocks), texts(blocks))
	}
	if blocks[0].Angle != 0 || blocks[0].Text() != "main text of the page\nin two lines" {
		t.Errorf("main block: angle %d, %q", blocks[0].Angle, blocks[0].Text())
	}
	byAngle := map[int]Block{}
	for _, b := range blocks[1:] {
		byAngle[b.Angle] = b
	}
	side, ok := byAngle[270]
	if !ok || side.Text() != "side" {
		t.Errorf("side label: %+v", byAngle)
	}
	// The label's box, in display space, is tall and narrow.
	if w, h := side.Box.X1-side.Box.X0, side.Box.Y1-side.Box.Y0; w >= h || math.Abs(h-20) > 1e-6 {
		t.Errorf("side label box %v x %v", w, h)
	}
	if mark, ok := byAngle[30]; !ok || mark.Text() != "DRAFT" {
		t.Errorf("watermark: %+v", byAngle)
	}

	// Vertical writing: columns run down the page and follow each other
	// from right to left.
	var v []Glyph
	for col, text := range []string{"ab", "cd"} {
		for i, r := range text {
			v = append(v, Glyph{Text: string(r), X: 300 - float64(col)*20, Y: 100 + float64(i)*10, UX: 0, UY: 1, Advance: 10, Size: 10})
		}
	}
	if got := strings.Join(texts(Analyze(v)), "\n"); got != "ab\ncd" {
		t.Errorf("vertical = %q", got)
	}
}

func TestMark(t *testing.T) {
	var g []Glyph
	g = append(g, paragraph(72, 30, 10, 12, "Running head", "first line of body", "second line of body")...)
	g = append(g, run(72, 760, 10, "Page 7")...)
	art := run(400, 30, 10, "Confidential")
	for i := range art {
		art[i].Artifact = true
	}
	g = append(g, art...)
	blocks := Analyze(g)
	// The artifact is furniture already, and kept apart from the head.
	foundArtifact := false
	for _, b := range blocks {
		if b.Furniture {
			foundArtifact = foundArtifact || b.Text() == "Confidential"
		}
	}
	if !foundArtifact {
		t.Errorf("artifact not marked: %q", texts(blocks))
	}

	asked := 0
	marked := Mark(blocks, func(text string, box Box) bool {
		asked++
		return text == "Running head" || strings.HasPrefix(text, "Page ")
	})
	var furniture, body []string
	for _, b := range marked {
		if b.Furniture {
			furniture = append(furniture, b.Text())
		} else {
			body = append(body, b.Text())
		}
	}
	if !equal(body, []string{"first line of body\nsecond line of body"}) {
		t.Errorf("body = %q", body)
	}
	if len(furniture) != 3 {
		t.Errorf("furniture = %q", furniture)
	}
	// The original blocks are untouched, and furniture is not asked about twice.
	for _, b := range blocks {
		if b.Furniture && b.Text() != "Confidential" {
			t.Errorf("Mark changed its input: %q", b.Text())
		}
	}
	if asked == 0 {
		t.Error("the test function was never called")
	}
}

func FuzzAnalyze(f *testing.F) {
	f.Add([]byte("hello world\nsecond line"), uint8(10), int16(72), int16(100), uint8(0))
	f.Add([]byte("שלום 12 ab,"), uint8(12), int16(300), int16(50), uint8(3))
	f.Add([]byte("a\x00\xff b-\nc"), uint8(0), int16(-5), int16(0), uint8(7))
	f.Add([]byte("第三条の項を、\n十法第二。改め"), uint8(8), int16(300), int16(100), uint8(8))
	f.Add([]byte("Contents.. . . . . 9\nOutlook.....401 שלום....12"), uint8(10), int16(72), int16(100), uint8(0))
	f.Fuzz(func(t *testing.T, data []byte, size uint8, x0, y0 int16, mode uint8) {
		var glyphs []Glyph
		x, y := float64(x0), float64(y0)
		dirs := [][2]float64{{1, 0}, {0, 1}, {-1, 0}, {0, -1}, {0.6, 0.8}, {0, 0}}
		for i, r := range string(data) {
			if i > 2000 {
				break
			}
			d := dirs[(int(mode)+i/40)%len(dirs)]
			g := Glyph{Text: string(r), X: x, Y: y, UX: d[0], UY: d[1], Advance: float64(size) / 2, Size: float64(size)}
			switch {
			case r == '\n':
				y += float64(size) * 1.2
				x = float64(x0)
				continue
			case mode&1 == 1 && i%7 == 0:
				g.Text = ""
			case mode&2 == 2 && i%5 == 0:
				x -= float64(size) // draw backwards now and then
			}
			glyphs = append(glyphs, g)
			if mode&8 == 8 && len(glyphs)%4 != 0 {
				// Upright characters set down the page one by one, now and
				// then turned with the rest.
				g.UX, g.UY = 1, 0
				glyphs[len(glyphs)-1] = g
				y += float64(size)
				continue
			}
			x += g.Advance
		}
		check := func(blocks []Block) {
			blocks = Mark(blocks, func(text string, box Box) bool { return len(text)%2 == 0 })
			Text(blocks)
			// Again with some lines marked as ending in a compound's hyphen.
			for _, b := range blocks {
				for i := range b.Lines {
					b.Lines[i].Compound = (i+int(mode))%2 == 0
				}
			}
			Text(blocks)
			for _, b := range blocks {
				for _, l := range b.Lines {
					for _, w := range l.Words {
						if math.IsNaN(w.Box.X0+w.Box.Y0+w.Box.X1+w.Box.Y1) || w.Text == "" {
							t.Fatalf("bad word %+v", w)
						}
					}
				}
			}
		}
		check(Analyze(glyphs))
		// The same glyphs sorted into blocks by a structure tree, some in
		// none, with advances that overstate now and then.
		for i := range glyphs {
			glyphs[i].Group = (i / (3 + int(mode)%11)) % 5
			if mode&4 == 4 {
				glyphs[i].Advance *= 2.5
			}
		}
		check(AnalyzeTagged(glyphs))
		// And as a page with annotations drawn over it.
		for i := range glyphs {
			glyphs[i].Group = 0
			glyphs[i].Layer = int32(i / (5 + int(mode)%7) % 4)
		}
		check(Analyze(glyphs))
	})
}

// group marks glyphs as part of one block of the document's structure.
func group(n int, glyphs []Glyph) []Glyph {
	for i := range glyphs {
		glyphs[i].Group = n
	}
	return glyphs
}

func TestOverstatedAdvances(t *testing.T) {
	// A font that gives no widths: every glyph claims a full em, and the
	// page sets each one in place itself, closer than that.
	var g []Glyph
	x := 100.0
	for _, r := range "Alabama" {
		g = append(g, Glyph{Text: string(r), X: x, Y: 100, UX: 1, Advance: 10, Size: 10})
		x += 4.5
	}
	g = append(g, Glyph{Text: " ", X: x, Y: 100, UX: 1, Advance: 10, Size: 10})
	x += 3
	for _, r := range "40,698" {
		g = append(g, Glyph{Text: string(r), X: x, Y: 100, UX: 1, Advance: 10, Size: 10})
		x += 4.5
	}
	blocks := Analyze(g)
	if got := texts(blocks); !equal(got, []string{"Alabama 40,698"}) {
		t.Errorf("got %q", got)
	}
	// Text drawn a second time over itself still starts a new word, which
	// is then dropped as a duplicate.
	twice := append(run(100, 100, 10, "bold"), run(100.2, 100, 10, "bold")...)
	if got := texts(Analyze(twice)); !equal(got, []string{"bold"}) {
		t.Errorf("drawn twice: %q", got)
	}
}

func TestAnalyzeTagged(t *testing.T) {
	var g []Glyph
	// The structure reads the right-hand box first, then a paragraph that
	// starts at the foot of the left column and ends at the head of the
	// right, then the heading at the top: nothing geometry would guess.
	g = append(g, group(1, run(300, 400, 10, "sidebar first"))...)
	g = append(g, group(2, paragraph(50, 600, 10, 12, "a paragraph that starts low", "in the first column and"))...)
	g = append(g, group(2, paragraph(300, 100, 10, 12, "goes on at the top of", "the second column"))...)
	g = append(g, group(3, run(50, 60, 20, "Heading"))...)
	// Text in no group: a running head above everything, a footer below.
	head := run(50, 20, 8, "Running head")
	foot := run(50, 760, 8, "Page 7")
	for i := range foot {
		foot[i].Artifact = true
	}
	g = append(g, head...)
	g = append(g, foot...)
	// Two cells of a table row, each its own block, side by side.
	g = append(g, group(4, run(50, 300, 10, "Cell one"))...)
	g = append(g, group(5, run(300, 300, 10, "Cell two"))...)

	blocks := AnalyzeTagged(g)
	want := []string{
		"Running head",
		"sidebar first",
		"a paragraph that starts low\nin the first column and\ngoes on at the top of\nthe second column",
		"Heading",
		"Cell one",
		"Cell two",
		"Page 7",
	}
	if got := texts(blocks); !equal(got, want) {
		t.Fatalf("got %q", got)
	}
	for i, n := range []int{0, 1, 2, 3, 4, 5, 0} {
		if blocks[i].Group != n {
			t.Errorf("block %d (%q) has group %d, want %d", i, blocks[i].Text(), blocks[i].Group, n)
		}
	}
	if !blocks[6].Furniture || blocks[1].Furniture {
		t.Errorf("furniture: footer %v, sidebar %v", blocks[6].Furniture, blocks[1].Furniture)
	}
	// Mark keeps a block's group.
	marked := Mark(blocks, func(text string, _ Box) bool { return text == "Running head" })
	if !marked[0].Furniture || marked[2].Group != 2 {
		t.Errorf("after Mark: furniture %v, group %d", marked[0].Furniture, marked[2].Group)
	}
	// Nothing tagged, and nothing at all.
	if got := texts(AnalyzeTagged(run(50, 60, 10, "plain"))); !equal(got, []string{"plain"}) {
		t.Errorf("untagged: %q", got)
	}
	if got := AnalyzeTagged(nil); len(got) != 0 {
		t.Errorf("empty: %v", got)
	}
}

func TestWordStyle(t *testing.T) {
	// styled sets the glyphs of s whose characters are marked with ^ in
	// mask in italic, and those marked with * in bold.
	styled := func(x, y float64, s, mask string) []Glyph {
		g := run(x, y, 10, s)
		m := []rune(mask)
		for i := range g {
			if i < len(m) {
				g[i].Italic = m[i] == '^'
				g[i].Bold = m[i] == '*'
			}
		}
		return g
	}
	for _, tc := range []struct {
		text, mask   string
		bold, italic bool
		lead, trail  int
	}{
		{"(Malus)", " ^^^^^ ", false, true, 1, 1},
		{"Reinette,", "^^^^^^^^ ", false, true, 0, 1},
		{"Note:", "**** ", true, false, 0, 1},
		{"interest—Cases", "^^^^^^^^^      ", false, true, 0, 5},
		{"plain", "     ", false, false, 0, 0},
		{"all", "^^^", false, true, 0, 0},
		// The style changes inside the word: it keeps that of its first
		// glyph, with nothing outside.
		{"aBcDe", "^ ^ ^", false, true, 0, 0},
	} {
		blocks := Analyze(styled(100, 100, tc.text, tc.mask))
		if len(blocks) != 1 || len(blocks[0].Lines[0].Words) != 1 {
			t.Fatalf("%q: %d blocks", tc.text, len(blocks))
		}
		w := blocks[0].Lines[0].Words[0]
		if w.Bold != tc.bold || w.Italic != tc.italic || w.Lead != tc.lead || w.Trail != tc.trail {
			t.Errorf("%q: bold %v italic %v lead %d trail %d, want %v %v %d %d",
				tc.text, w.Bold, w.Italic, w.Lead, w.Trail, tc.bold, tc.italic, tc.lead, tc.trail)
		}
	}
}

func TestTurnArrows(t *testing.T) {
	for _, tc := range []struct {
		in    string
		angle int
		want  string
	}{
		{"Starting Unit ←", 270, "Starting Unit ↓"}, // a line that runs up the page
		{"a ← b → c ↑ ↓", 90, "a ↑ b ↓ c → ←"},      // one that runs down
		{"⇐ ▶ ↔", 180, "⇒ ◀ ↔"},
		{"↦→", 180, "↤←"},
		{"↔ ↕", 90, "↕ ↔"},
		{"← unchanged", 0, "← unchanged"},
		{"← slanting", 45, "← slanting"},
		{"no arrows", 270, "no arrows"},
	} {
		if got := turnArrows(tc.in, tc.angle); got != tc.want {
			t.Errorf("turnArrows(%q, %d) = %q, want %q", tc.in, tc.angle, got, tc.want)
		}
	}
	// In a layout: a word set to run up the page.
	var g []Glyph
	for i, r := range "Unit ←" {
		g = append(g, Glyph{Text: string(r), X: 100, Y: 200 - float64(i)*5, UX: 0, UY: -1, Advance: 5, Size: 10, Font: "Body"})
	}
	if got := texts(Analyze(g)); len(got) != 1 || got[0] != "Unit ↓" {
		t.Errorf("sideways line: %q", got)
	}
}
