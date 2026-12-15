// Copyright 2026 The unpdf Authors
// SPDX-License-Identifier: Apache-2.0

package unpdf

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gomcpgo/unpdf/internal/pdftest"
)

const (
	helveticaBold    = `<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>`
	helveticaOblique = `<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Oblique /Encoding /WinAnsiEncoding >>`
	// filler is enough body text for the document to know its body size.
	filler = "BT /F1 10 Tf 72 300 Td (Body text that sets the usual size of the document, in several lines,) Tj " +
		"0 -12 Td (so that there is no doubt about which size is the size of ordinary paragraphs) Tj " +
		"0 -12 Td (and which sizes are used for the headings that stand above those paragraphs.) Tj " +
		"0 -12 Td (A fourth line makes this block too long to be taken for a heading itself.) Tj ET "
)

// structured builds a one-page document with F1 Helvetica and F2
// Helvetica-Bold, and returns its blocks without the filler paragraph.
func structured(t *testing.T, content string, more func(b *pdftest.Builder)) (*Document, []Block) {
	t.Helper()
	b := pdftest.New()
	f1, f2 := b.Add(helvetica), b.Add(helveticaBold)
	b.Pages(pdftest.PageSpec{Content: content + filler, Resources: fmt.Sprintf("<< /Font << /F1 %d 0 R /F2 %d 0 R >> >>", f1, f2)})
	if more != nil {
		more(b)
	}
	doc := openBytes(t, b.Bytes(), Options{})
	p, err := doc.Page(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	blocks, err := p.Blocks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var out []Block
	for _, blk := range blocks {
		if !strings.HasPrefix(blk.Text(), "Body text that sets") {
			out = append(out, blk)
		}
	}
	return doc, out
}

// describe renders blocks as "kind/level: text" for comparison.
func describe(blocks []Block) []string {
	var out []string
	for _, b := range blocks {
		tag := "p"
		switch b.Kind {
		case Heading:
			tag = fmt.Sprintf("h%d", b.Level)
		case ListItem:
			tag = fmt.Sprintf("li%d[%s]", b.Level, b.Marker)
		}
		out = append(out, tag+": "+strings.ReplaceAll(b.Text(), "\n", " / "))
	}
	return out
}

func sameStrings(t *testing.T, name string, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s:\n got %q\nwant %q", name, got, want)
	}
}

func TestHeadings(t *testing.T) {
	_, blocks := structured(t,
		"BT /F1 24 Tf 72 740 Td (The Title) Tj ET "+
			"BT /F1 16 Tf 72 700 Td (1. A numbered section) Tj ET "+
			"BT /F1 10 Tf 72 680 Td (A short paragraph.) Tj ET "+
			"BT /F1 16 Tf 72 650 Td (Another section) Tj ET "+
			"BT /F1 13 Tf 72 620 Td (A subsection) Tj ET "+
			"BT /F2 10 Tf 72 590 Td (A minor heading in bold) Tj ET "+
			"BT /F2 10 Tf 72 560 Td (A bold sentence that ends with a full stop.) Tj ET "+
			"BT /F2 10 Tf 72 530 Td (Region) Tj 200 0 Td (Units) Tj 100 0 Td (Share) Tj ET "+
			"BT /F1 16 Tf 72 500 Td (Chapter one . . . . . . . . 12) Tj ET "+
			"BT /F1 30 Tf 72 450 Td (7) Tj ET ", nil)
	sameStrings(t, "headings", describe(blocks), []string{
		"h1: The Title",
		"h2: 1. A numbered section", // a heading, although it starts like a list item
		"p: A short paragraph.",
		"h2: Another section",
		"h3: A subsection",
		"h4: A minor heading in bold",
		"p: A bold sentence that ends with a full stop.",
		"p: Region Units Share",             // a table's header row
		"p: Chapter one . . . . . . . . 12", // a line of a table of contents
		"p: 7",                              // a number is not a heading, however large
	})
}

func TestSecondBodySize(t *testing.T) {
	// A letter set in 12 point before accounts in 10 point: the 12 point
	// text is body text too, and its short paragraphs are not headings.
	letter := "BT /F1 12 Tf 72 740 Td (A paragraph of the letter, which is set larger than the accounts) Tj " +
		"0 -14 Td (that follow it, and runs to several lines as paragraphs do, so the) Tj " +
		"0 -14 Td (size it is set in is plainly a size for running text and not one) Tj " +
		"0 -14 Td (that is kept for headings, however much larger than the rest it is.) Tj ET " +
		"BT /F1 12 Tf 72 660 Td (A short paragraph of the same letter.) Tj ET " +
		"BT /F1 18 Tf 72 620 Td (A real heading) Tj ET "
	more := "BT /F1 10 Tf 72 240 Td (" + strings.Repeat("More of the accounts in the smaller size. ", 2) + ") Tj " +
		strings.Repeat("0 -12 Td (And more of them, line after line after line after line after line.) Tj ", 8) + "ET "
	_, blocks := structured(t, letter+more, nil)
	got := describe(blocks)
	if len(got) < 3 || !strings.HasPrefix(got[0], "p: A paragraph of the letter") || got[1] != "p: A short paragraph of the same letter." || got[2] != "h1: A real heading" {
		t.Errorf("blocks = %q", got)
	}
}

func TestLists(t *testing.T) {
	_, blocks := structured(t,
		"BT /F1 10 Tf 72 740 Td (An introduction to the list:) Tj "+
			"0 -12 Td (\\225 first item, which is long enough) Tj 10 -12 Td (to continue on a second line) Tj "+
			"-10 -12 Td (\\225 second item) Tj "+
			"20 -12 Td (- nested item) Tj 0 -12 Td (- another nested item) Tj "+
			"-20 -12 Td (\\225 third item) Tj ET "+
			"BT /F1 10 Tf 72 620 Td (1. step one) Tj 0 -12 Td (2. step two) Tj 0 -12 Td (10. step ten) Tj ET "+
			"BT /F1 10 Tf 72 560 Td (\\(a\\) lettered) Tj 0 -12 Td (b\\) also lettered) Tj ET "+
			"BT /F1 10 Tf 72 500 Td (A. Smith wrote this sentence.) Tj ET "+
			"BT /F1 10 Tf 72 470 Td (* * * * *) Tj ET "+
			"BT /F1 10 Tf 72 440 Td (2024. A year, not a list.) Tj ET "+
			"BT /F1 10 Tf 72 410 Td (-) Tj ET ", nil)
	bullet := string(rune(0x2022))
	sameStrings(t, "lists", describe(blocks), []string{
		"p: An introduction to the list:",
		"li0[" + bullet + "]: " + bullet + " first item, which is long enough / to continue on a second line",
		"li0[" + bullet + "]: " + bullet + " second item",
		"li1[-]: - nested item",
		"li1[-]: - another nested item",
		"li0[" + bullet + "]: " + bullet + " third item",
		"li0[1.]: 1. step one",
		"li0[2.]: 2. step two",
		"li0[10.]: 10. step ten",
		"li0[(a)]: (a) lettered",
		"li0[b)]: b) also lettered",
		"p: A. Smith wrote this sentence.", // an initial, with no list around it
		"p: * * * * *",                     // a separator
		"p: 2024. A year, not a list.",
		"p: -",
	})
}

func TestListMarker(t *testing.T) {
	tests := []struct {
		word                 string
		ordered, certain, ok bool
	}{
		{string(rune(0x2022)), false, true, true}, {"-", false, true, true}, {"*", false, true, true}, {string(rune(0x2013)), false, true, true},
		{"1.", true, true, true}, {"12)", true, true, true}, {"(3)", true, true, true}, {"999.", true, true, true},
		{"a)", true, true, true}, {"(b)", true, true, true}, {"A.", true, false, true}, {"iv.", true, false, true}, {"XII)", true, false, true},
		{"1000.", false, false, false}, {"1", false, false, false}, {"a", false, false, false}, {"(a", false, false, false},
		{"1.5", false, false, false}, {"e.g.", false, false, false}, {"word.", false, false, false}, {"--", false, false, false},
		{"", false, false, false}, {".", false, false, false}, {"()", false, false, false}, {"(1.", false, false, false},
	}
	for _, tt := range tests {
		ordered, certain, ok := listMarker(tt.word)
		if ordered != tt.ordered || certain != tt.certain || ok != tt.ok {
			t.Errorf("listMarker(%q) = %v, %v, %v; want %v, %v, %v", tt.word, ordered, certain, ok, tt.ordered, tt.certain, tt.ok)
		}
	}
}

func TestOutlineConfirmsHeadings(t *testing.T) {
	// Headings at body size and weight, which only the outline gives away.
	// One has a section number on the page that the outline leaves out.
	content := "BT /F1 10 Tf 72 740 Td (Introduction) Tj ET " +
		"BT /F1 10 Tf 72 700 Td (2.1 Method and materials) Tj ET " +
		"BT /F1 10 Tf 72 660 Td (Not in the outline) Tj ET "
	_, blocks := structured(t, content, func(b *pdftest.Builder) {
		root := b.Reserve()
		first, child := b.Reserve(), b.Reserve()
		// The page object is number 4: fonts are 1 and 2, the page tree 3.
		b.Set(first, fmt.Sprintf("<< /Title (Introduction) /Parent %d 0 R /Dest [5 0 R /Fit] /First %d 0 R /Last %d 0 R >>", root, child, child))
		b.Set(child, fmt.Sprintf("<< /Title (Method and Materials) /Parent %d 0 R /Dest [5 0 R /XYZ 0 700 0] >>", first))
		b.Set(root, fmt.Sprintf("<< /Type /Outlines /First %d 0 R /Last %d 0 R >>", first, first))
		b.Set(b.Root, fmt.Sprintf("<< /Type /Catalog /Pages 3 0 R /Outlines %d 0 R >>", root))
	})
	sameStrings(t, "outline headings", describe(blocks), []string{
		"h1: Introduction", "h2: 2.1 Method and materials", "p: Not in the outline",
	})
}

func TestBlockKindString(t *testing.T) {
	if Paragraph.String() != "paragraph" || Heading.String() != "heading" || ListItem.String() != "list item" {
		t.Error("BlockKind names changed")
	}
}

func TestNumberedHeadingsAtBodySize(t *testing.T) {
	para := func(y int, text string) string {
		return fmt.Sprintf("BT /F1 10 Tf 72 %d Td (%s) Tj 0 -12 Td (%s) Tj ET ", y, text, "and a second line to make a paragraph of it, as body text is.")
	}
	line := func(y int, text string) string { return fmt.Sprintf("BT /F1 10 Tf 72 %d Td (%s) Tj ET ", y, text) }
	_, blocks := structured(t,
		"BT /F1 20 Tf 72 760 Td (A Title) Tj ET "+
			line(730, "1 Introduction")+para(712, "The first section starts here")+
			line(680, "2 Method")+line(660, "2.1 Sensors")+para(642, "The method is told here")+
			line(610, "2.2 Field Layout")+para(592, "The field is told of here")+
			// Numbered lines one after the other are the items of a list.
			line(555, "1 Apples")+line(535, "2 Pears")+line(515, "3 Plums")+
			// A line of a table of contents ends with its page number; a
			// label and a colon start a paragraph; a number with no
			// neighbour in the document is not a section.
			line(490, "3 Results 12")+line(465, "3. Case: When Both Are Set")+line(440, "9 Lives")+line(415, "4 ways round it"),
		nil)
	sameStrings(t, "numbered headings", describe(blocks), []string{
		"h1: A Title",
		"h2: 1 Introduction",
		"p: The first section starts here / and a second line to make a paragraph of it, as body text is.",
		"h2: 2 Method",
		"h3: 2.1 Sensors",
		"p: The method is told here / and a second line to make a paragraph of it, as body text is.",
		"h3: 2.2 Field Layout",
		"p: The field is told of here / and a second line to make a paragraph of it, as body text is.",
		"p: 1 Apples",
		"p: 2 Pears",
		"p: 3 Plums",
		"p: 3 Results 12",
		"li0[3.]: 3. Case: When Both Are Set",
		"p: 9 Lives",
		"p: 4 ways round it", // no capital letter: a sentence
	})
}

func TestTitlePage(t *testing.T) {
	// block makes a one-line block from x0 to x1 at y, in 10 point type.
	block := func(kind BlockKind, level int, looks bool, x0, x1, y float64, text string) Block {
		w := Word{Text: text, Size: 10, Box: Box{x0, y, x1, y + 10}}
		return Block{Kind: kind, Level: level, looks: looks, Box: w.Box, Lines: []Line{{Words: []Word{w}, Box: w.Box}}}
	}
	page := []Block{
		block(Heading, 1, true, 150, 450, 100, "The Title"),
		block(Heading, 2, true, 200, 400, 140, "The Authors"),
		block(Heading, 3, true, 220, 380, 160, "An Affiliation"),
		block(Heading, 2, true, 260, 340, 200, "A Date"),
		block(Paragraph, 0, false, 180, 420, 240, "A notice, centred too."),
		block(Heading, 3, true, 270, 330, 300, "Abstract"),
		block(Paragraph, 0, false, 72, 528, 320, "The abstract, set full width under its heading."),
		block(Heading, 3, true, 72, 200, 400, "Left Aligned"),
		block(Heading, 2, false, 250, 350, 450, "From The Outline"),
		block(Paragraph, 0, false, 250, 350, 470, "Centred words."),
		block(Heading, 3, true, 250, 350, 500, "Over A Heading"),
		block(Heading, 4, true, 72, 200, 520, "Under It"),
		block(Paragraph, 0, false, 72, 528, 540, "Body text under both."),
	}
	titlePage(page)
	sameStrings(t, "title page", describe(page), []string{
		"h1: The Title",
		"p: The Authors",
		"p: An Affiliation",
		"p: A Date",
		"p: A notice, centred too.",
		"h3: Abstract",
		"p: The abstract, set full width under its heading.",
		"h3: Left Aligned",     // not centred
		"h2: From The Outline", // not found by its looks
		"p: Centred words.",
		"h3: Over A Heading", // a heading under it, and text under that
		"h4: Under It",
		"p: Body text under both.",
	})
}

func TestDrawnBullets(t *testing.T) {
	// dot draws a bullet 3 points square that ends 7 points before x, level
	// with the middle of 10 point text on the baseline y.
	dot := func(x, y float64) string { return fmt.Sprintf("%.1f %.1f 3 3 re f ", x-10, y+2) }
	text := func(x, y float64, s string) string {
		return fmt.Sprintf("BT /F1 10 Tf %.1f %.1f Td (%s) Tj ET ", x, y, s)
	}
	_, blocks := structured(t,
		text(72, 740, "An introduction to the list:")+
			dot(84, 728)+text(84, 728, "First item")+
			dot(100, 716)+text(100, 716, "Nested item")+
			dot(84, 704)+text(84, 704, "Second item, which is long enough")+text(84, 692, "to go on to a second line")+
			// The keys of a legend set in a row.
			dot(84, 650)+text(84, 650, "Apples")+dot(160, 650)+text(160, 650, "Pears")+
			dot(84, 638)+text(84, 638, "Plums")+dot(160, 638)+text(160, 638, "Quinces")+
			// A mark beside one line only, and one beside a letter.
			fmt.Sprintf("%.1f %.1f 3 3 re f ", 59.0, 602.0)+text(72, 600, "A paragraph with a mark beside it.")+
			// Marks as high as the capitals, not level with the middle.
			fmt.Sprintf("%.1f %.1f 3 3 re f ", 71.0, 586.0)+text(84, 580, "High mark")+fmt.Sprintf("%.1f %.1f 3 3 re f ", 71.0, 574.0)+text(84, 568, "Another high mark")+
			dot(84, 540)+text(84, 540, "x")+dot(84, 528)+text(84, 528, "y"),
		nil)
	sameStrings(t, "drawn bullets", describe(blocks), []string{
		"p: An introduction to the list:",
		"li0[]: First item",
		"li1[]: Nested item",
		"li0[]: Second item, which is long enough / to go on to a second line",
		"p: Apples Pears / Plums Quinces",
		"p: A paragraph with a mark beside it.",
		"p: High mark / Another high mark",
		"p: x / y",
	})
}

func TestLetterBullets(t *testing.T) {
	_, blocks := structured(t,
		"BT /F1 10 Tf 72 740 Td (\\225) Tj 14 0 Td (Prune the apples and pears.) Tj "+
			// "o" set apart by a tab, and in another font.
			"22 -12 Td (o) Tj 14 0 Td (Start with dead wood.) Tj "+
			"-14 -12 Td /F2 10 Tf (o) Tj /F1 10 Tf ( Then open the centre.) Tj "+
			"-36 -12 Td (\\225) Tj 14 0 Td (Check the ties.) Tj ET "+
			// "o" as a word: "or", with a plain space, in the same font.
			"BT /F1 10 Tf 72 660 Td (Se puede podar en invierno) Tj 0 -12 Td (o en verano, segun el arbol.) Tj ET "+
			"BT /F1 10 Tf 72 620 Td (\\247) Tj 20 0 Td (A section sign set apart.) Tj ET ",
		nil)
	bullet := string(rune(0x2022))
	sameStrings(t, "letter bullets", describe(blocks), []string{
		"li0[" + bullet + "]: " + bullet + " Prune the apples and pears.",
		"li1[o]: o Start with dead wood.",
		"li1[o]: o Then open the centre.",
		"li0[" + bullet + "]: " + bullet + " Check the ties.",
		"p: Se puede podar en invierno / o en verano, segun el arbol.",
		"li0[§]: § A section sign set apart.",
	})
}
