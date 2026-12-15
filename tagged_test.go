// Copyright 2026 The unpdf Authors
// SPDX-License-Identifier: Apache-2.0

package unpdf

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/gomcpgo/unpdf/internal/pdftest"
)

// taggedDoc builds a one-page tagged document. Its structure tree reads:
// a heading (tagged with a type of the document's own, mapped to H1, and
// set no larger than the text), a paragraph, a list of two items, a table,
// a paragraph with a footnote, and last a paragraph that stands at the top
// of the page. A running head is marked as an artifact.
func taggedDoc(t *testing.T, markInfo, extraContent string, damage func(b *pdftest.Builder, elems map[string]int)) *Document {
	t.Helper()
	return openBytes(t, taggedBytes(markInfo, extraContent, damage), Options{})
}

func taggedBytes(markInfo, extraContent string, damage func(b *pdftest.Builder, elems map[string]int)) []byte {
	b := pdftest.New()
	res := fmt.Sprintf("<< /Font << /F1 %d 0 R >> >>", b.Add(helvetica))
	e := map[string]int{}
	for _, name := range strings.Fields("root doc h p1 l li1 lbl1 lbody1 li2 lbody2 tb r1 th1 th2 th3 r2 td1 td2 td3 r3 tdspan tdtotal p2 note p3 parents") {
		e[name] = b.Reserve()
	}
	ref := func(names ...string) string {
		var out []string
		for _, n := range names {
			out = append(out, fmt.Sprintf("%d 0 R", e[n]))
		}
		return strings.Join(out, " ")
	}
	elem := func(name, role, parent, kids, more string) {
		b.Set(e[name], fmt.Sprintf("<< /Type /StructElem /S /%s /P %s /K [%s] %s >>", role, ref(parent), kids, more))
	}
	b.Set(e["root"], fmt.Sprintf("<< /Type /StructTreeRoot /K %s /ParentTree %s /RoleMap << /Heading1 /H1 /Chapter /Sect >> >>", ref("doc"), ref("parents")))
	elem("doc", "Document", "root", ref("h", "p1", "l", "tb", "p2", "p3"), "")
	elem("h", "Heading1", "doc", "0", "")
	elem("p1", "P", "doc", "1", "")
	elem("l", "L", "doc", ref("li1", "li2"), "")
	elem("li1", "LI", "l", ref("lbl1", "lbody1"), "")
	elem("lbl1", "Lbl", "li1", "2", "")
	elem("lbody1", "LBody", "li1", "3", "")
	elem("li2", "LI", "l", ref("lbody2"), "")
	elem("lbody2", "LBody", "li2", "4", "")
	elem("tb", "Table", "doc", ref("r1", "r2", "r3"), "")
	elem("r1", "TR", "tb", ref("th1", "th2", "th3"), "")
	elem("th1", "TH", "r1", "5", "")
	elem("th2", "TH", "r1", "6", "")
	elem("th3", "TH", "r1", "7", "")
	elem("r2", "TR", "tb", ref("td1", "td2", "td3"), "")
	elem("td1", "TD", "r2", "8", "")
	elem("td2", "TD", "r2", "", "") // an empty cell: nothing on the page
	elem("td3", "TD", "r2", "9", "")
	elem("r3", "TR", "tb", ref("tdspan", "tdtotal"), "")
	elem("tdspan", "TD", "r3", "10", "/A << /O /Table /ColSpan 2 >>")
	elem("tdtotal", "TD", "r3", "11", "")
	elem("p2", "P", "doc", "12 "+ref("note"), "")
	elem("note", "Note", "p2", "13", "")
	elem("p3", "P", "doc", "14", "")
	b.Set(e["parents"], fmt.Sprintf("<< /Nums [0 [%s]] >>",
		ref("h", "p1", "lbl1", "lbody1", "lbody2", "th1", "th2", "th3", "td1", "td3", "tdspan", "tdtotal", "p2", "note", "p3")))
	if damage != nil {
		damage(b, e)
	}

	mc := func(tag string, id, size, x, y int, text string) string {
		return fmt.Sprintf("/%s << /MCID %d >> BDC BT /F1 %d Tf %d %d Td (%s) Tj ET EMC ", tag, id, size, x, y, text)
	}
	content := "/Artifact BMC BT /F1 8 Tf 72 770 Td (Running head) Tj ET EMC " +
		mc("P", 14, 10, 72, 740, "Set at the top of the page but read last.") +
		mc("Heading1", 0, 10, 72, 700, "Annual report") +
		mc("P", 1, 10, 72, 680, "Revenue grew in every region.") +
		mc("Lbl", 2, 10, 72, 660, "1.") + mc("LBody", 3, 10, 90, 660, "first step") +
		mc("LBody", 4, 10, 90, 645, "an item with a drawn bullet") +
		mc("TH", 5, 10, 72, 610, "Team") + mc("TH", 6, 10, 250, 610, "Start") + mc("TH", 7, 10, 350, 610, "End") +
		mc("TD", 8, 10, 72, 595, "Support") + mc("TD", 9, 10, 350, 595, "97") +
		mc("TD", 10, 10, 72, 580, "Total staff") + mc("TD", 11, 10, 350, 580, "455") +
		mc("P", 12, 10, 72, 540, "A closing paragraph.") +
		mc("Note", 13, 8, 72, 100, "1 A footnote.") + extraContent
	b.CatalogExtra = fmt.Sprintf("/StructTreeRoot %s /MarkInfo %s", ref("root"), markInfo)
	b.Pages(pdftest.PageSpec{Content: content, Resources: res, Extra: "/StructParents 0"})
	return b.Bytes()
}

func TestTaggedPage(t *testing.T) {
	doc := taggedDoc(t, "<< /Marked true >>", "", nil)
	p, _ := doc.Page(ctx, 1)
	blocks, err := p.Blocks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		text      string
		kind      BlockKind
		level     int
		marker    string
		furniture bool
	}
	want := []row{
		{"Running head", Paragraph, 0, "", true},
		{"Annual report", Heading, 1, "", false},
		{"Revenue grew in every region.", Paragraph, 0, "", false},
		{"1. first step", ListItem, 0, "1.", false},
		{"an item with a drawn bullet", ListItem, 0, "", false},
		// The cells of the table, read row by row as one block.
		{"Team Start End\nSupport 97\nTotal staff 455", Paragraph, 0, "", false},
		{"A closing paragraph.", Paragraph, 0, "", false},
		{"Set at the top of the page but read last.", Paragraph, 0, "", false},
		{"1 A footnote.", Paragraph, 0, "", false},
	}
	var got []row
	for _, b := range blocks {
		got = append(got, row{b.Text(), b.Kind, b.Level, b.Marker, b.Furniture})
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("blocks:\n got %+v\nwant %+v", got, want)
	}

	tables, err := p.Tables(ctx)
	if err != nil || len(tables) != 1 {
		t.Fatalf("tables = %+v, %v", tables, err)
	}
	tb := tables[0]
	if tb.Method != TableFromStructure || tb.Rows != 3 || tb.Cols != 3 || tb.HeaderRows != 1 || tb.Confidence < 0.9 {
		t.Errorf("table: %s, %d x %d, %d header rows, confidence %.2f", tb.Method, tb.Rows, tb.Cols, tb.HeaderRows, tb.Confidence)
	}
	// The empty cell holds its place, and the merged cell spans two.
	if got, want := tb.Grid(), [][]string{{"Team", "Start", "End"}, {"Support", "", "97"}, {"Total staff", "", "455"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("grid = %q", got)
	}
	for _, c := range tb.Cells {
		if wantSpan := map[bool]int{true: 2, false: 1}[c.Text == "Total staff"]; c.ColSpan != wantSpan || c.RowSpan != 1 {
			t.Errorf("cell %q spans %d x %d", c.Text, c.RowSpan, c.ColSpan)
		}
	}

	md, _ := doc.Markdown(ctx, MarkdownOptions{OmitPageMarkers: true})
	wantMD := "# Annual report\n\n" +
		"Revenue grew in every region.\n\n" +
		"1. first step\n- an item with a drawn bullet\n\n" +
		"| Team | Start | End |\n| --- | --- | --- |\n| Support |  | 97 |\n| Total staff |  | 455 |\n\n" +
		"A closing paragraph.\n\n" +
		"Set at the top of the page but read last.\n\n" +
		"1 A footnote.\n"
	if md != wantMD {
		t.Errorf("Markdown:\n%s\nwant:\n%s", md, wantMD)
	}
	if text, _ := p.Text(ctx); !strings.HasPrefix(text, "Running head\n\nAnnual report\n\nRevenue grew") ||
		!strings.Contains(text, "\n\nTeam Start End\nSupport 97\nTotal staff 455\n\n") {
		t.Errorf("text = %q", text)
	}
}

func TestTagsNotUsed(t *testing.T) {
	geometric := func(name string, doc *Document) {
		t.Helper()
		p, _ := doc.Page(ctx, 1)
		blocks, err := p.Blocks(ctx)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var first *Block
		for i := range blocks {
			if !blocks[i].Furniture {
				first = &blocks[i]
				break
			}
		}
		// Read from the top of the page down, as the layout has it.
		if first == nil || !strings.HasPrefix(first.Text(), "Set at the top of the page") {
			t.Errorf("%s: the page was not laid out by its geometry: %v", name, first)
		}
		if tables, _ := p.Tables(ctx); len(tables) != 1 || tables[0].Method != TableFromAlignment {
			t.Errorf("%s: tables = %+v", name, tables)
		}
	}
	// The document calls its own tags suspect.
	geometric("suspect", taggedDoc(t, "<< /Marked true /Suspects true >>", "", nil))
	// Much of the page's text is in no tag at all.
	loose := ""
	for i := 0; i < 8; i++ {
		loose += fmt.Sprintf("BT /F1 10 Tf 72 %d Td (A line of text that the structure tree does not know about.) Tj ET ", 480-12*i)
	}
	geometric("untagged text", taggedDoc(t, "<< /Marked true >>", loose, nil))
	// The parent tree is missing, or has no entry for the page.
	geometric("no parent tree", taggedDoc(t, "<< /Marked true >>", "", func(b *pdftest.Builder, e map[string]int) {
		b.Set(e["parents"], "null")
	}))
	geometric("no entry", taggedDoc(t, "<< /Marked true >>", "", func(b *pdftest.Builder, e map[string]int) {
		b.Set(e["parents"], "<< /Nums [5 []] >>")
	}))
}

func TestDamagedTags(t *testing.T) {
	// Whatever is wrong with the tree, the page still gives all its text.
	for name, damage := range map[string]func(b *pdftest.Builder, e map[string]int){
		"an element that is its own parent": func(b *pdftest.Builder, e map[string]int) {
			b.Set(e["p1"], fmt.Sprintf("<< /Type /StructElem /S /P /P %d 0 R /K 1 >>", e["p1"]))
		},
		"two elements that are each other's parent": func(b *pdftest.Builder, e map[string]int) {
			b.Set(e["l"], fmt.Sprintf("<< /S /L /P %d 0 R /K [] >>", e["li1"]))
		},
		"a cell with no row": func(b *pdftest.Builder, e map[string]int) {
			b.Set(e["td1"], fmt.Sprintf("<< /S /TD /P %d 0 R /K 8 >>", e["tb"]))
		},
		"a parent tree of the wrong kind": func(b *pdftest.Builder, e map[string]int) {
			b.Set(e["parents"], "<< /Nums [0 [1 2 (three) null << >>]] >>")
		},
		"a parent tree that is its own child": func(b *pdftest.Builder, e map[string]int) {
			b.Set(e["parents"], fmt.Sprintf("<< /Kids [%d 0 R %d 0 R %d 0 R] >>", e["parents"], e["parents"], e["parents"]))
		},
		"elements that are not dictionaries": func(b *pdftest.Builder, e map[string]int) {
			b.Set(e["h"], "42")
			b.Set(e["tb"], "[1 2 3]")
		},
		"a role map that goes round in a circle": func(b *pdftest.Builder, e map[string]int) {
			b.Set(e["root"], fmt.Sprintf("<< /K %d 0 R /ParentTree %d 0 R /RoleMap << /Heading1 /Other /Other /Heading1 >> >>", e["doc"], e["parents"]))
		},
		"absurd spans": func(b *pdftest.Builder, e map[string]int) {
			b.Set(e["tdspan"], fmt.Sprintf("<< /S /TD /P %d 0 R /K 10 /A [<< /ColSpan 99999999 /RowSpan -4 >> 0 << /RowSpan 900 >>] >>", e["r3"]))
		},
	} {
		doc := taggedDoc(t, "<< /Marked true >>", "", damage)
		p, _ := doc.Page(ctx, 1)
		text, err := p.Text(ctx)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		for _, want := range []string{"Annual report", "first step", "Support", "455", "A closing paragraph.", "footnote"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: %q is missing from the text", name, want)
			}
		}
		if _, err := p.Tables(ctx); err != nil {
			t.Errorf("%s: tables: %v", name, err)
		}
		if _, err := doc.Markdown(ctx, MarkdownOptions{}); err != nil {
			t.Errorf("%s: Markdown: %v", name, err)
		}
	}
}

func TestTaggedHeaderRowsMustBeFew(t *testing.T) {
	// Some producers tag every row but the last as headings. The second
	// row of this table is tagged like the first, which makes two rows of
	// three: only the first is believed.
	doc := taggedDoc(t, "<< /Marked true >>", "", func(b *pdftest.Builder, e map[string]int) {
		b.Set(e["td1"], fmt.Sprintf("<< /Type /StructElem /S /TH /P %d 0 R /K 8 >>", e["r2"]))
		b.Set(e["td2"], fmt.Sprintf("<< /Type /StructElem /S /TH /P %d 0 R /K [] >>", e["r2"]))
		b.Set(e["td3"], fmt.Sprintf("<< /Type /StructElem /S /TH /P %d 0 R /K 9 >>", e["r2"]))
	})
	p, _ := doc.Page(ctx, 1)
	tables, err := p.Tables(ctx)
	if err != nil || len(tables) != 1 {
		t.Fatalf("tables = %+v, %v", tables, err)
	}
	if tb := tables[0]; tb.Rows != 3 || tb.HeaderRows != 1 {
		t.Errorf("%d rows, %d header rows", tb.Rows, tb.HeaderRows)
	}
	if got := tables[0].Markdown(); !strings.HasPrefix(got, "| Team | Start | End |\n| --- | --- | --- |\n| Support |") {
		t.Errorf("Markdown:\n%s", got)
	}
}

func TestHeadingNumber(t *testing.T) {
	for role, want := range map[string]int{"H1": 1, "H6": 6, "H12": 12, "H": 0, "H0": 0, "Hx": 0, "H123": 0, "P": 0, "": 0, "TH": 0} {
		if got := headingNumber(role); got != want {
			t.Errorf("headingNumber(%q) = %d, want %d", role, got, want)
		}
	}
}

func TestTaggedTitleRow(t *testing.T) {
	// Some producers tag a table's title as its first row: one cell. Here
	// the first row keeps only "Team", and the other two cells become
	// part of the first paragraph.
	doc := taggedDoc(t, "<< /Marked true >>", "", func(b *pdftest.Builder, e map[string]int) {
		b.Set(e["r1"], fmt.Sprintf("<< /S /TR /P %d 0 R /K [%d 0 R] >>", e["tb"], e["th1"]))
		b.Set(e["th2"], fmt.Sprintf("<< /S /Span /P %d 0 R /K 6 >>", e["p1"]))
		b.Set(e["th3"], fmt.Sprintf("<< /S /Span /P %d 0 R /K 7 >>", e["p1"]))
	})
	p, _ := doc.Page(ctx, 1)
	tables, err := p.Tables(ctx)
	if err != nil || len(tables) != 1 {
		t.Fatalf("tables = %+v, %v", tables, err)
	}
	if got, want := tables[0].Grid(), [][]string{{"Support", "", "97"}, {"Total staff", "", "455"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("grid = %q", got)
	}
	// The title is a block of its own, not a line of the table's block.
	blocks, _ := p.Blocks(ctx)
	var texts []string
	for _, b := range blocks {
		texts = append(texts, b.Text())
	}
	joined := strings.Join(texts, " / ")
	if !strings.Contains(joined, " / Team / Support 97\nTotal staff 455 / ") {
		t.Errorf("blocks = %q", joined)
	}
	md, _ := doc.Markdown(ctx, MarkdownOptions{OmitPageMarkers: true})
	if !strings.Contains(md, "\n\nTeam\n\n| Support | 97 |\n| --- | --- |\n| Total staff | 455 |\n\n") {
		t.Errorf("Markdown:\n%s", md)
	}
}

// taggedTable builds a one-page tagged document that holds one table. Each
// cell is given as its tag and its text, "TH:Team", and a cell with nothing
// in it as its tag alone. A cell stands at the left of its column, 130
// points from the one before, unless the tag says where its text starts,
// "TH@226:Team"; "TH^:Team" sets the text sideways, to read up the page.
func taggedTable(t *testing.T, rows ...[]string) *Document {
	t.Helper()
	b := pdftest.New()
	res := fmt.Sprintf("<< /Font << /F1 %d 0 R >> >>", b.Add(helvetica))
	root, doc, tb, parents := b.Reserve(), b.Reserve(), b.Reserve(), b.Reserve()
	var content, trs, marked []string
	for r, row := range rows {
		tr := b.Reserve()
		trs = append(trs, fmt.Sprintf("%d 0 R", tr))
		var kids []string
		for c, cell := range row {
			tag, text, _ := strings.Cut(cell, ":")
			elem := b.Reserve()
			kids = append(kids, fmt.Sprintf("%d 0 R", elem))
			k := ""
			if text != "" {
				k = fmt.Sprint(len(marked))
				text = strings.NewReplacer("(", `\(`, ")", `\)`).Replace(text)
				x, place := float64(72+130*c), "%.2f %d Td"
				if name, at, ok := strings.Cut(tag, "@"); ok {
					tag = name
					fmt.Sscan(at, &x)
				}
				if name, ok := strings.CutSuffix(tag, "^"); ok {
					tag, place = name, "0 1 -1 0 %.2f %d Tm"
				}
				content = append(content, fmt.Sprintf("/%s << /MCID %d >> BDC BT /F1 10 Tf "+place+" (%s) Tj ET EMC", tag, len(marked), x, 700-15*r, text))
				marked = append(marked, fmt.Sprintf("%d 0 R", elem))
			}
			b.Set(elem, fmt.Sprintf("<< /Type /StructElem /S /%s /P %d 0 R /K [%s] >>", tag, tr, k))
		}
		b.Set(tr, fmt.Sprintf("<< /Type /StructElem /S /TR /P %d 0 R /K [%s] >>", tb, strings.Join(kids, " ")))
	}
	b.Set(root, fmt.Sprintf("<< /Type /StructTreeRoot /K %d 0 R /ParentTree %d 0 R >>", doc, parents))
	b.Set(doc, fmt.Sprintf("<< /Type /StructElem /S /Document /P %d 0 R /K [%d 0 R] >>", root, tb))
	b.Set(tb, fmt.Sprintf("<< /Type /StructElem /S /Table /P %d 0 R /K [%s] >>", doc, strings.Join(trs, " ")))
	b.Set(parents, fmt.Sprintf("<< /Nums [0 [%s]] >>", strings.Join(marked, " ")))
	b.CatalogExtra = fmt.Sprintf("/StructTreeRoot %d 0 R /MarkInfo << /Marked true >>", root)
	b.Pages(pdftest.PageSpec{Content: strings.Join(content, " "), Resources: res, Extra: "/StructParents 0"})
	return openBytes(t, b.Bytes(), Options{})
}

func TestTaggedHeaderRowsFromTheText(t *testing.T) {
	for _, tc := range []struct {
		name string
		rows [][]string
		want int
		grid []string // the first row left
	}{
		// The title is tagged as the table's one header row, and the
		// column headings and the row that numbers them as data. The
		// title is text around the table; the text shows the header.
		{"the title as the only header row", [][]string{{"TH:Cases in the year"},
			{"TD:Type of case", "TD:Cases received", "TD:Cases closed"}, {"TD", "TD:(1)", "TD:(2)"},
			{"TD:Total", "TD:60,933", "TD:52,997"}, {"TD:Other", "TD:4,772", "TD:4,741"}},
			2, []string{"Type of case", "Cases received", "Cases closed"}},
		{"no header tagged", [][]string{{"TD:Region", "TD:Second", "TD:Third"},
			{"TD:North", "TD:1,204", "TD:1,318"}, {"TD:South", "TD:982", "TD:1,045"}},
			1, []string{"Region", "Second", "Third"}},
		// What the tags say is not second-guessed.
		{"a header tagged", [][]string{{"TH:Region", "TH:Second", "TH:Third"}, {"TD:Kind", "TD:wood", "TD:metal"},
			{"TD:North", "TD:1,204", "TD:1,318"}, {"TD:South", "TD:982", "TD:1,045"}},
			1, []string{"Region", "Second", "Third"}},
		{"words only", [][]string{{"TD:Name", "TD:Kind", "TD:Place"}, {"TD:Alpha", "TD:wood", "TD:north"},
			{"TD:Beta", "TD:metal", "TD:south"}},
			0, []string{"Name", "Kind", "Place"}},
	} {
		p, _ := taggedTable(t, tc.rows...).Page(ctx, 1)
		tables, err := p.Tables(ctx)
		if err != nil || len(tables) != 1 {
			t.Fatalf("%s: tables = %+v, %v", tc.name, tables, err)
		}
		if tb := tables[0]; tb.Method != TableFromStructure || tb.HeaderRows != tc.want || !reflect.DeepEqual(tb.Grid()[0], tc.grid) {
			t.Errorf("%s: %s, %d header rows, want %d; first row %q", tc.name, tb.Method, tb.HeaderRows, tc.want, tb.Grid()[0])
		}
	}
}

// spanTable is a table of five columns of figures, each 30 points wide and
// 100 from the next, whose rows fill every column but for the rows given:
// each of those is a short row, its cells as the tags place them.
func spanTable(rows int, short map[int][]TableCell) Table {
	tb := Table{Rows: rows, Cols: 5}
	for r := 0; r < rows; r++ {
		y := float64(100 + 15*r)
		if cells, ok := short[r]; ok {
			for _, c := range cells {
				c.Row, c.RowSpan, c.ColSpan = r, 1, 1
				c.Box.Y0, c.Box.Y1 = y, y+10
				tb.Cells = append(tb.Cells, c)
			}
			continue
		}
		for c := 0; c < 5; c++ {
			x := float64(72 + 100*c)
			tb.Cells = append(tb.Cells, TableCell{Row: r, Col: c, RowSpan: 1, ColSpan: 1, Box: Box{x, y, x + 30, y + 10}, Text: "1,204"})
		}
	}
	return tb
}

func TestSpansTheTagsLeaveOut(t *testing.T) {
	at := func(col int, x0, x1 float64, text string) TableCell {
		return TableCell{Col: col, Box: Box{X0: x0, X1: x1}, Text: text}
	}
	stub := at(0, 72, 102, "Unit")
	type place struct{ col, span int }
	for _, tc := range []struct {
		name  string
		rows  int
		short map[int][]TableCell
		row   int // the row looked at
		want  []place
	}{
		// The text of a cell stays in the cell: over two columns, it
		// covers both.
		{"over two columns", 4, map[int][]TableCell{0: {stub, at(1, 180, 300, "Both halves")}}, 0, []place{{0, 1}, {1, 2}}},
		// Up to two points over the next column is the slant of a letter.
		{"touching the next column", 4, map[int][]TableCell{0: {stub, at(1, 180, 273.5, "First half")}}, 0, []place{{0, 1}, {1, 1}}},
		// A heading centred over four columns that stops short of the
		// first and the last of them. The tags put it second in its row.
		{"centred on the columns left free", 4, map[int][]TableCell{0: {stub, at(1, 227, 412, "Multiply by the factor")}}, 0, []place{{0, 1}, {1, 4}}},
		// Off the middle of that run, it covers what it stands over.
		{"off centre", 4, map[int][]TableCell{0: {stub, at(1, 260, 445, "Multiply by the factor")}}, 0, []place{{0, 1}, {2, 2}}},
		// Under the headings, a line across the columns is set from the
		// left, and being near the middle says nothing.
		{"centred, but a row of the body", 5, map[int][]TableCell{2: {stub, at(1, 227, 412, "of which, in the second half")}}, 2, []place{{0, 1}, {2, 2}}},
		// A heading that stands over one column is not merged, wherever
		// it is centred.
		{"over one column", 4, map[int][]TableCell{0: {at(0, 277, 297, "Mid")}}, 0, []place{{2, 1}}},
		// A title in the middle of its row, as the tags of some documents
		// have it: centred on the whole table.
		{"a title", 4, map[int][]TableCell{0: {at(4, 190, 384, "Checks by month, 2021")}}, 0, []place{{0, 5}}},
		// The columns a heading may cover end where the next cell of its
		// row stands: centred on the four, it still has only two.
		{"centred on a run that another cell stands in", 4, map[int][]TableCell{0: {stub, at(1, 227, 412, "Multiply by the factor"), at(2, 472, 502, "Notes")}}, 0, []place{{0, 1}, {2, 2}, {4, 1}}},
		// Two headings side by side each keep to their own columns.
		{"two groups", 4, map[int][]TableCell{0: {at(0, 180, 300, "First year"), at(1, 380, 500, "Second year")}}, 0, []place{{1, 2}, {3, 2}}},
	} {
		tb := spanTable(tc.rows, tc.short)
		settleColumns(&tb)
		var got []place
		for _, c := range tb.Cells {
			if c.Row == tc.row {
				got = append(got, place{c.Col, c.ColSpan})
			}
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: columns and spans %v, want %v", tc.name, got, tc.want)
		}
	}

	// Columns whose text runs into each other show nothing sure: the cell
	// is set under a column as before, and no span is claimed.
	tb := spanTable(4, map[int][]TableCell{0: {stub, at(1, 180, 300, "Both halves")}})
	for i := range tb.Cells {
		if c := &tb.Cells[i]; c.Row == 2 && c.Col == 1 {
			c.Box.X1 = 280 // into the third column, which starts at 272
		}
	}
	settleColumns(&tb)
	if c := tb.Cells[1]; c.Col != 1 || c.ColSpan != 1 {
		t.Errorf("columns that overlap: column %d, span %d", c.Col, c.ColSpan)
	}

	// One row of figures, set to the right, shows little of where its
	// columns lie. The headings over each of them, centred, show the
	// rest, and the heading of the group is then seen to cover all three.
	one := Table{Rows: 3, Cols: 4}
	add := func(row, col int, x0, x1 float64, text string) {
		y := float64(100 + 20*row)
		one.Cells = append(one.Cells, TableCell{Row: row, Col: col, RowSpan: 1, ColSpan: 1, Box: Box{x0, y, x1, y + 10}, Text: text})
	}
	add(0, 0, 101, 135, "Unit")
	add(0, 1, 226, 477, "Multiply by the factor under the unit:")
	add(1, 1, 207, 235, "Inches")
	add(1, 2, 313, 363, "Millimeters")
	add(1, 3, 441, 496, "Micrometers")
	add(2, 0, 79, 157, "1 mil =")
	add(2, 1, 251, 274, "0.001")
	add(2, 2, 361, 391, "0.025 4")
	add(2, 3, 517, 535, "25.4")
	settleColumns(&one)
	if c := one.Cells[1]; c.Col != 1 || c.ColSpan != 3 {
		t.Errorf("one row of figures: the group's heading is at column %d with span %d, want 1 and 3", c.Col, c.ColSpan)
	}
	if !groupHeading(&one, 0) || groupHeading(&one, 1) {
		t.Errorf("group heading: row 0 %v, row 1 %v", groupHeading(&one, 0), groupHeading(&one, 1))
	}
	// A heading across the whole table heads no group of columns, and nor
	// does one with a single cell under it.
	whole := Table{Rows: 2, Cols: 2, Cells: []TableCell{{Row: 0, Col: 0, RowSpan: 1, ColSpan: 2, Text: "All"},
		{Row: 1, Col: 0, RowSpan: 1, ColSpan: 1, Text: "a"}, {Row: 1, Col: 1, RowSpan: 1, ColSpan: 1, Text: "b"}}}
	lone := Table{Rows: 2, Cols: 3, Cells: []TableCell{{Row: 0, Col: 1, RowSpan: 1, ColSpan: 2, Text: "Both"},
		{Row: 1, Col: 0, RowSpan: 1, ColSpan: 1, Text: "a"}, {Row: 1, Col: 1, RowSpan: 1, ColSpan: 1, Text: "b"}}}
	if groupHeading(&whole, 0) || groupHeading(&lone, 0) {
		t.Errorf("group heading: across the table %v, over one cell %v", groupHeading(&whole, 0), groupHeading(&lone, 0))
	}
}

func TestTrimTitle(t *testing.T) {
	cell := func(row, col, span int, text string) TableCell {
		return TableCell{Row: row, Col: col, RowSpan: 1, ColSpan: span, Text: text, Box: Box{float64(col), float64(row), float64(col + span), float64(row + 1)}}
	}
	// A title across the table goes; a note across it at the foot stays,
	// and so does a last row of one cell, which is as likely the rest of
	// the row above.
	tb := Table{Rows: 5, Cols: 2, HeaderRows: 2, Cells: []TableCell{
		cell(0, 0, 2, "Title"), cell(1, 0, 1, "a"), cell(1, 1, 1, "b"), cell(2, 0, 1, "c"), cell(2, 1, 1, "d"),
		cell(3, 0, 1, "= 1 mile"), cell(4, 0, 2, "Note"),
	}}
	if cut := trimTitle(&tb); len(cut) != 1 || cut[0].Text != "Title" || tb.Rows != 4 || tb.HeaderRows != 1 {
		t.Errorf("cut %d cells, %d rows left, %d header rows", len(cut), tb.Rows, tb.HeaderRows)
	}
	// A first row of one cell that is not known to run across the table
	// is left to trimRows.
	one := Table{Rows: 3, Cols: 2, Cells: []TableCell{cell(0, 0, 1, "Title?"), cell(1, 0, 1, "a"), cell(1, 1, 1, "b"), cell(2, 0, 1, "c"), cell(2, 1, 1, "d")}}
	if cut := trimTitle(&one); cut != nil || one.Rows != 3 {
		t.Errorf("a cell of one column was cut as a title: %d rows left", one.Rows)
	}
}

// textWidth returns the width of text as taggedTable sets it.
func textWidth(t *testing.T, text string) float64 {
	t.Helper()
	p, _ := taggedTable(t, []string{"TD:" + text, "TD:b"}, []string{"TD:c", "TD:d"}).Page(ctx, 1)
	tables, err := p.Tables(ctx)
	if err != nil || len(tables) != 1 || len(tables[0].Cells) == 0 {
		t.Fatalf("measuring %q: %+v, %v", text, tables, err)
	}
	return tables[0].Cells[0].Box.X1 - tables[0].Cells[0].Box.X0
}

func TestTaggedSpansAndTitle(t *testing.T) {
	// The heading of a group of columns, with no ColSpan in its tags, and
	// only the top row tagged as a header. The heading stands over both
	// columns, so it covers both, the row under it names them, and
	// Markdown says the heading over each.
	doc := taggedTable(t, []string{"TH:Region", "TH:Sales in both halves of the year"},
		[]string{"TD", "TD:First half", "TD:Second half"},
		[]string{"TD:North", "TD:1,204", "TD:1,318"}, []string{"TD:South", "TD:982", "TD:1,045"})
	p, _ := doc.Page(ctx, 1)
	tables, err := p.Tables(ctx)
	if err != nil || len(tables) != 1 {
		t.Fatalf("tables = %+v, %v", tables, err)
	}
	tb := tables[0]
	if c := tb.Cells[1]; c.Text != "Sales in both halves of the year" || c.Col != 1 || c.ColSpan != 2 || tb.HeaderRows != 2 {
		t.Errorf("heading %q at column %d, span %d; %d header rows", c.Text, c.Col, c.ColSpan, tb.HeaderRows)
	}
	want := "| Region | Sales in both halves of the year / First half | Sales in both halves of the year / Second half |\n"
	if md := tb.Markdown(); !strings.HasPrefix(md, want) {
		t.Errorf("Markdown:\n%s", md)
	}

	// With figures straight under the heading of the group, the header is
	// the one row the tags name.
	p, _ = taggedTable(t, []string{"TH:Region", "TH:Sales in both halves of the year"},
		[]string{"TD:North", "TD:1,204", "TD:1,318"}, []string{"TD:South", "TD:982", "TD:1,045"}).Page(ctx, 1)
	if tables, _ = p.Tables(ctx); len(tables) != 1 || tables[0].HeaderRows != 1 || tables[0].Cells[1].ColSpan != 2 {
		t.Errorf("figures under the heading of a group: %+v", tables)
	}

	// A last row of one cell, the rest of the row above it, that stands
	// under the first column though the tags put it in the second. It is
	// a row of the table, not a note under it.
	p, _ = taggedTable(t, []string{"TD:12 inches (in)", "TD:= 1 foot (ft)"}, []string{"TD:1 852 meters (m)", "TD:= 6 076 feet"},
		[]string{"TD", "TD@100:= 1 nautical mile"}).Page(ctx, 1)
	if tables, _ = p.Tables(ctx); len(tables) != 1 || tables[0].Rows != 3 {
		t.Errorf("a last row of one cell: %+v", tables)
	}

	// A title tagged as the last cell of the first row, after empty
	// cells, and set over the middle of the table. It is text above the
	// table, and the row under it is the header.
	title := "Checks by month and region, 2021"
	width := 3*130 + textWidth(t, "1,270") // of the table
	x := 72 + (width-textWidth(t, title))/2
	doc = taggedTable(t, []string{"TD", "TD", "TD", fmt.Sprintf("TD@%.2f:%s", x, title)},
		[]string{"TD:Region", "TD:Jan", "TD:Feb", "TD:Mar"},
		[]string{"TD:North", "TD:1,204", "TD:1,318", "TD:1,270"}, []string{"TD:South", "TD:982", "TD:1,045", "TD:1,270"})
	p, _ = doc.Page(ctx, 1)
	tables, err = p.Tables(ctx)
	if err != nil || len(tables) != 1 {
		t.Fatalf("tables = %+v, %v", tables, err)
	}
	if tb := tables[0]; tb.Rows != 3 || tb.HeaderRows != 1 || !reflect.DeepEqual(tb.Grid()[0], []string{"Region", "Jan", "Feb", "Mar"}) {
		t.Errorf("%d rows, %d header rows, first row %q", tb.Rows, tb.HeaderRows, tb.Grid()[0])
	}
	md, _ := doc.Markdown(ctx, MarkdownOptions{OmitPageMarkers: true})
	if !strings.Contains(md, title+"\n\n| Region | Jan | Feb | Mar |\n") {
		t.Errorf("Markdown:\n%s", md)
	}
	// Set off the middle of the table, the same cell is a heading over
	// the two columns it stands on, and stays in the table.
	doc = taggedTable(t, []string{"TD", "TD", "TD", "TD@224:" + title},
		[]string{"TD:Region", "TD:Jan", "TD:Feb", "TD:Mar"},
		[]string{"TD:North", "TD:1,204", "TD:1,318", "TD:1,270"}, []string{"TD:South", "TD:982", "TD:1,045", "TD:1,270"})
	p, _ = doc.Page(ctx, 1)
	if tables, _ = p.Tables(ctx); len(tables) != 1 || tables[0].Rows != 4 || tables[0].Cells[0].Col != 1 || tables[0].Cells[0].ColSpan != 2 {
		t.Errorf("a heading off the middle: %+v", tables)
	}
}

func TestTaggedCellSetSideways(t *testing.T) {
	// The heading of the first column reads up the page. It is a cell of
	// the table all the same, and Markdown does not say it a second time
	// beside the table.
	doc := taggedTable(t, []string{"TH^:Unit", "TH:Inches", "TH:Millimeters"},
		[]string{"TD:1 mil =", "TD:0.001", "TD:0.025 4"}, []string{"TD:1 rod =", "TD:198", "TD:5 029.2"})
	p, _ := doc.Page(ctx, 1)
	tables, err := p.Tables(ctx)
	if err != nil || len(tables) != 1 {
		t.Fatalf("tables = %+v, %v", tables, err)
	}
	if got, want := tables[0].Grid()[0], []string{"Unit", "Inches", "Millimeters"}; !reflect.DeepEqual(got, want) || tables[0].HeaderRows != 1 {
		t.Errorf("first row %q, %d header rows", got, tables[0].HeaderRows)
	}
	md, _ := doc.Markdown(ctx, MarkdownOptions{OmitPageMarkers: true})
	if !strings.Contains(md, "| Unit | Inches | Millimeters |\n") || strings.Count(md, "Unit") != 1 {
		t.Errorf("Markdown:\n%s", md)
	}
}

// A form XObject may number its marked content apart from the page's, with
// an entry of its own in the parent tree.
func TestTaggedFormXObject(t *testing.T) {
	b := pdftest.New()
	font := b.Add(helvetica)
	e := map[string]int{}
	for _, name := range strings.Fields("root doc first inform1 inform2 last other parents") {
		e[name] = b.Reserve()
	}
	ref := func(names ...string) string {
		var out []string
		for _, n := range names {
			out = append(out, fmt.Sprintf("%d 0 R", e[n]))
		}
		return strings.Join(out, " ")
	}
	b.Set(e["root"], fmt.Sprintf("<< /Type /StructTreeRoot /K %s /ParentTree %s >>", ref("doc"), ref("parents")))
	b.Set(e["doc"], fmt.Sprintf("<< /Type /StructElem /S /Document /P %s /K [%s] >>", ref("root"), ref("first", "inform1", "inform2", "last", "other")))
	for _, name := range strings.Fields("first inform1 inform2 last other") {
		b.Set(e[name], fmt.Sprintf("<< /Type /StructElem /S /P /P %s /K 0 >>", ref("doc")))
	}
	// The page has the key 0, the first form 1 and the third 3. The second
	// form names a key that the tree has not got.
	b.Set(e["parents"], fmt.Sprintf("<< /Nums [0 [%s] 1 [%s] 3 [%s]] >>", ref("first", "last"), ref("inform1", "inform2"), ref("other")))
	mc := func(id, y int, text string) string {
		return fmt.Sprintf("/P << /MCID %d >> BDC BT /F1 10 Tf 72 %d Td (%s) Tj ET EMC ", id, y, text)
	}
	form := func(key int, content string) int {
		return b.AddStream(fmt.Sprintf("<< /Type /XObject /Subtype /Form /BBox [0 0 612 792] /StructParents %d >>", key), []byte(content))
	}
	// The first form's third identifier is one it has not got: its text is
	// not the third form's, whose identifiers come next.
	fm1 := form(1, mc(0, 700, "Drawn by a form and read second.")+mc(1, 680, "Drawn by the form too and read third.")+mc(2, 500, "stray"))
	fm2 := form(2, mc(0, 480, "lost"))
	fm3 := form(3, mc(0, 560, "Drawn by another form and read last."))
	res := fmt.Sprintf("<< /Font << /F1 %d 0 R >> /XObject << /Fm1 %d 0 R /Fm2 %d 0 R /Fm3 %d 0 R >> >>", font, fm1, fm2, fm3)
	// On the page the tree's last paragraph of the page stands first and
	// its first one last.
	content := mc(1, 740, "Set at the top of the page and read fourth.") + "/Fm1 Do /Fm2 Do /Fm3 Do " + mc(0, 600, "Set under the forms and read first.")
	content += "/Fm3 Do" // drawn twice, looked up once
	b.CatalogExtra = fmt.Sprintf("/StructTreeRoot %s /MarkInfo << /Marked true >>", ref("root"))
	b.Pages(pdftest.PageSpec{Content: content, Resources: res, Extra: "/StructParents 0"})

	p, _ := openBytes(t, b.Bytes(), Options{}).Page(ctx, 1)
	blocks, err := p.Blocks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var tagged, loose []string
	for _, b := range blocks {
		if b.tagged {
			tagged = append(tagged, b.Text())
		} else {
			loose = append(loose, b.Text())
		}
	}
	want := []string{"Set under the forms and read first.", "Drawn by a form and read second.", "Drawn by the form too and read third.",
		"Set at the top of the page and read fourth.", "Drawn by another form and read last."}
	if !reflect.DeepEqual(tagged, want) {
		t.Errorf("tagged blocks:\n got %q\nwant %q", tagged, want)
	}
	if want := []string{"stray", "lost"}; !reflect.DeepEqual(loose, want) {
		t.Errorf("blocks outside the tree: got %q, want %q", loose, want)
	}
	if n := len(p.content.formOwners); n != 3 {
		t.Errorf("%d owners of marked content in forms, want 3", n)
	}
}

// taggedText builds a tagged page of one element for each item, set one
// under the other. An item is "P:text"; "P*:text" sets it in bold and
// "H1 14:text" at 14 points, where the rest are at 10. An item with no text
// is an element whose content is a drawing.
func taggedText(t *testing.T, items ...string) *Document {
	t.Helper()
	b := pdftest.New()
	res := fmt.Sprintf("<< /Font << /F1 %d 0 R /F2 %d 0 R >> >>", b.Add(helvetica), b.Add(helveticaBold))
	root, doc, parents := b.Reserve(), b.Reserve(), b.Reserve()
	var kids, content []string
	y := 740
	for id, item := range items {
		head, text, _ := strings.Cut(item, ":")
		role, size, _ := strings.Cut(head, " ")
		font := "F1"
		if strings.HasSuffix(role, "*") {
			role, font = strings.TrimSuffix(role, "*"), "F2"
		}
		if size == "" {
			size = "10"
		}
		kids = append(kids, fmt.Sprintf("%d 0 R", b.Add(fmt.Sprintf("<< /Type /StructElem /S /%s /P %d 0 R /K %d >>", role, doc, id))))
		shown := fmt.Sprintf("BT /%s %s Tf 72 %d Td (%s) Tj ET", font, size, y, text)
		if text == "" {
			shown = fmt.Sprintf("72 %d 200 12 re f", y)
		}
		content = append(content, fmt.Sprintf("/%s << /MCID %d >> BDC %s EMC", role, id, shown))
		y -= 24
	}
	b.Set(root, fmt.Sprintf("<< /Type /StructTreeRoot /K %d 0 R /ParentTree %d 0 R >>", doc, parents))
	b.Set(doc, fmt.Sprintf("<< /Type /StructElem /S /Document /P %d 0 R /K [%s] >>", root, strings.Join(kids, " ")))
	b.Set(parents, fmt.Sprintf("<< /Nums [0 [%s]] >>", strings.Join(kids, " ")))
	b.CatalogExtra = fmt.Sprintf("/StructTreeRoot %d 0 R /MarkInfo << /Marked true >>", root)
	b.Pages(pdftest.PageSpec{Content: strings.Join(content, " "), Resources: res, Extra: "/StructParents 0"})
	return openBytes(t, b.Bytes(), Options{})
}

// headingsOf returns the text of the headings of a document's first page.
func headingsOf(t *testing.T, doc *Document) []string {
	t.Helper()
	p, _ := doc.Page(ctx, 1)
	blocks, err := p.Blocks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, b := range blocks {
		if b.Kind == Heading {
			out = append(out, b.Text())
		}
	}
	return out
}

func TestHeadingsOfATaggedDocument(t *testing.T) {
	body := []string{"P:Revenue grew in every region, and fastest in the north.", "P:Costs fell for the third year running, as the plan foresaw."}
	// Where the document tags its headings, bold text that it tags as a
	// paragraph is a paragraph.
	doc := taggedText(t, append([]string{"H1 14:Annual report", "P*:Summary"}, body...)...)
	if got, want := headingsOf(t, doc), []string{"Annual report"}; !reflect.DeepEqual(got, want) {
		t.Errorf("headings = %q, want %q", got, want)
	}
	// A heading that the tree names and the page has no text for, a title
	// drawn as a picture, does not show how the document tags the headings
	// in its text.
	doc = taggedText(t, append([]string{"H1:", "P*:Summary"}, body...)...)
	if got, want := headingsOf(t, doc), []string{"Summary"}; !reflect.DeepEqual(got, want) {
		t.Errorf("headings beside a drawn one = %q, want %q", got, want)
	}
}

// What is looked up for the forms of one page is capped: how many forms,
// and how many owners of marked content between them.
func TestTaggedFormLimits(t *testing.T) {
	build := func(forms int, owners func(form int) int, content func(form int) string) *Page {
		b := pdftest.New()
		font := b.Add(helvetica)
		root, doc, para, parents := b.Reserve(), b.Reserve(), b.Reserve(), b.Reserve()
		b.Set(root, fmt.Sprintf("<< /Type /StructTreeRoot /K %d 0 R /ParentTree %d 0 R >>", doc, parents))
		b.Set(doc, fmt.Sprintf("<< /Type /StructElem /S /Document /P %d 0 R /K [%d 0 R] >>", root, para))
		b.Set(para, fmt.Sprintf("<< /Type /StructElem /S /P /P %d 0 R /K 0 >>", doc))
		var nums, xobjects, page strings.Builder
		for i := 1; i <= forms; i++ {
			fmt.Fprintf(&nums, "%d [%s] ", i, strings.Repeat(fmt.Sprintf("%d 0 R ", para), owners(i)))
			form := b.AddStream(fmt.Sprintf("<< /Type /XObject /Subtype /Form /BBox [0 0 612 792] /StructParents %d >>", i), []byte(content(i)))
			fmt.Fprintf(&xobjects, "/Fm%d %d 0 R ", i, form)
			fmt.Fprintf(&page, "/Fm%d Do ", i)
		}
		b.Set(parents, fmt.Sprintf("<< /Nums [%s] >>", nums.String()))
		b.CatalogExtra = fmt.Sprintf("/StructTreeRoot %d 0 R /MarkInfo << /Marked true >>", root)
		b.Pages(pdftest.PageSpec{Content: page.String(), Resources: fmt.Sprintf("<< /Font << /F1 %d 0 R >> /XObject << %s >> >>", font, xobjects.String())})
		p, err := openBytes(t, b.Bytes(), Options{}).Page(ctx, 1)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	loose := func(p *Page) []string {
		blocks, err := p.Blocks(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, b := range blocks {
			if !b.tagged {
				out = append(out, b.Text())
			}
		}
		return out
	}
	mc := func(id, y int, text string) string {
		return fmt.Sprintf("/P << /MCID %d >> BDC BT /F1 2 Tf 72 %d Td (%s) Tj ET EMC ", id, y, text)
	}

	// One form more than is looked up: its text is outside the tree.
	p := build(maxFormScopes+1, func(int) int { return 1 }, func(i int) string { return mc(0, 3*i, fmt.Sprintf("form %d", i)) })
	if got, want := loose(p), []string{fmt.Sprintf("form %d", maxFormScopes+1)}; !reflect.DeepEqual(got, want) {
		t.Errorf("past the last form looked up: %q outside the tree, want %q", got, want)
	}
	if n := len(p.content.formScopes); n != maxFormScopes {
		t.Errorf("%d forms looked up, want %d", n, maxFormScopes)
	}

	// The first form takes all the owners there is room for but two, so the
	// second has two of its three.
	p = build(2, func(i int) int { return []int{maxPageMCIDs - 2, 3}[i-1] }, func(i int) string {
		if i == 1 {
			return mc(maxPageMCIDs-3, 700, "The first form has the last of its identifiers.")
		}
		return mc(1, 600, "The second has its second one.") + mc(2, 500, "cut off")
	})
	if got, want := loose(p), []string{"cut off"}; !reflect.DeepEqual(got, want) {
		t.Errorf("past the last owner looked up: %q outside the tree, want %q", got, want)
	}
	if n := len(p.content.formOwners); n != maxPageMCIDs {
		t.Errorf("%d owners looked up, want %d", n, maxPageMCIDs)
	}
}

// A figure that the structure tree describes in words: the description is
// the Alt of its images, and a line of the Markdown where the tree has the
// figure.
func TestFigureDescriptions(t *testing.T) {
	b := pdftest.New()
	font := b.Add(helvetica)
	names := strings.Fields("root doc p1 chart p2 tip drawing bullet org span link dash photo inform p3 parents")
	e := map[string]int{}
	for _, name := range names {
		e[name] = b.Reserve()
	}
	ref := func(names ...string) string {
		var out []string
		for _, n := range names {
			out = append(out, fmt.Sprintf("%d 0 R", e[n]))
		}
		return strings.Join(out, " ")
	}
	elem := func(name, role, parent, more string) {
		b.Set(e[name], fmt.Sprintf("<< /Type /StructElem /S /%s /P %s %s >>", role, ref(parent), more))
	}
	b.Set(e["root"], fmt.Sprintf("<< /Type /StructTreeRoot /K %s /ParentTree %s >>", ref("doc"), ref("parents")))
	elem("doc", "Document", "root", "/K ["+ref("p1", "chart", "p2", "tip", "drawing", "org", "link", "dash", "photo", "p3", "inform", "bullet")+"]")
	elem("p1", "P", "doc", "")
	elem("chart", "Figure", "doc", "/Alt (A chart of sales\\nby   region)")
	elem("p2", "P", "doc", "")
	elem("tip", "Figure", "doc", "/Alt (Tip)")                          // says what its own text says
	elem("drawing", "Figure", "doc", "/Alt (A drawing [of] the plant)") // no image and no text
	elem("bullet", "Figure", "doc", "/Alt (bullet)")                    // one image, too small to be a picture
	elem("org", "Figure", "doc", "/ActualText (Organisation chart) /K "+ref("span"))
	elem("span", "Span", "org", "")
	elem("link", "Link", "doc", "/Alt (https://example.com/)")    // describes a link, not a picture
	elem("dash", "Figure", "doc", "/Alt (-)")                     // says nothing
	elem("photo", "Figure", "doc", "/Alt <FEFF00430061006600E9>") // an image that is its content as a whole
	elem("inform", "Figure", "doc", "/Alt (Drawn inside a form)")
	elem("p3", "P", "doc", "")
	b.Set(e["parents"], fmt.Sprintf("<< /Nums [0 [%s] 1 %s 2 [%s]] >>",
		ref("p1", "chart", "p2", "tip", "drawing", "bullet", "span", "link", "dash", "p3"), ref("photo"), ref("inform")))

	image := "/Type /XObject /Subtype /Image /Width 2 /Height 2 /ColorSpace /DeviceGray /BitsPerComponent 8"
	im1 := b.AddStream("<< "+image+" >>", []byte{0, 85, 170, 255})
	im2 := b.AddStream("<< "+image+" /StructParent 1 >>", []byte{0, 85, 170, 255})
	draw := func(name string, w, h, x, y int) string {
		return fmt.Sprintf("q %d 0 0 %d %d %d cm /%s Do Q ", w, h, x, y, name)
	}
	mc := func(tag string, id int, content string) string {
		return fmt.Sprintf("/%s << /MCID %d >> BDC %s EMC ", tag, id, content)
	}
	text := func(y int, s string) string { return fmt.Sprintf("BT /F1 10 Tf 72 %d Td (%s) Tj ET", y, s) }
	form := b.AddStream(fmt.Sprintf("<< /Type /XObject /Subtype /Form /BBox [0 0 612 792] /StructParents 2 /Resources << /XObject << /Im1 %d 0 R >> >> >>", im1),
		[]byte(mc("Figure", 0, draw("Im1", 90, 90, 450, 400))))
	res := fmt.Sprintf("<< /Font << /F1 %d 0 R >> /XObject << /Im1 %d 0 R /Im2 %d 0 R /Fm %d 0 R >> >>", font, im1, im2, form)
	content := mc("P", 0, text(700, "Sales rose in every region last year.")) +
		mc("Figure", 1, draw("Im1", 200, 100, 72, 400)) + // drawn under the next paragraph, read before it
		mc("P", 2, text(680, "The chart shows them side by side.")) +
		mc("Figure", 3, text(640, "TIP")) +
		mc("Figure", 4, "300 600 50 50 re f") +
		mc("Figure", 5, draw("Im1", 10, 10, 400, 700)) +
		mc("Span", 6, draw("Im1", 100, 50, 300, 300)) +
		mc("Link", 7, draw("Im1", 60, 60, 100, 200)) +
		mc("Figure", 8, draw("Im1", 60, 60, 200, 200)) +
		"/Artifact BMC " + draw("Im1", 60, 60, 300, 200) + "EMC " +
		draw("Im2", 80, 80, 400, 200) + "/Fm Do " +
		mc("P", 9, text(100, "A closing paragraph of some length."))
	b.CatalogExtra = fmt.Sprintf("/StructTreeRoot %s /MarkInfo << /Marked true >>", ref("root"))
	b.Pages(pdftest.PageSpec{Content: content, Resources: res, Extra: "/StructParents 0"})
	doc := openBytes(t, b.Bytes(), Options{})

	p, _ := doc.Page(ctx, 1)
	images, err := p.Images(ctx, ImageOptions{IncludeSmall: true})
	if err != nil {
		t.Fatal(err)
	}
	var alts []string
	for _, img := range images {
		alts = append(alts, img.Alt)
	}
	if want := []string{"A chart of sales by region", "bullet", "Organisation chart", "", "", "", "Café", "Drawn inside a form"}; !reflect.DeepEqual(alts, want) {
		t.Errorf("Alt of the images:\n got %q\nwant %q", alts, want)
	}

	md, err := doc.Markdown(ctx, MarkdownOptions{OmitPageMarkers: true})
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		"Sales rose in every region last year.",
		"![A chart of sales by region]()",
		"The chart shows them side by side.",
		"TIP",
		`![A drawing \[of\] the plant]()`,
		"![Organisation chart]()",
		"![Café]()",
		"A closing paragraph of some length.",
		"![Drawn inside a form]()",
	}, "\n\n")
	if strings.TrimSpace(md) != want {
		t.Errorf("Markdown:\n%s\nwant:\n%s", md, want)
	}
}

func TestAltText(t *testing.T) {
	for in, want := range map[string]string{
		"A map of the\r\n  region":         "A map of the region",
		" \tLogo\x00 of the\x07 office \n": "Logo of the office",
		"caf��":                            "caf",
		"-":                                "",
		" \n ":                             "",
		"2":                                "2",
		strings.Repeat("ab ", maxAltText):  strings.TrimSpace(strings.Repeat("ab ", maxAltText/2)),
	} {
		if got := altText(in); got != want {
			t.Errorf("altText(%.30q) = %.60q (%d bytes), want %.60q (%d bytes)", in, got, len(got), want, len(want))
		}
	}
}

// The figures of one page whose descriptions are kept are capped.
func TestFigureDescriptionsAreCapped(t *testing.T) {
	b := pdftest.New()
	root, doc, parents := b.Reserve(), b.Reserve(), b.Reserve()
	var kids, content []string
	for id := 0; id <= maxPageFigures; id++ {
		kids = append(kids, fmt.Sprintf("%d 0 R", b.Add(fmt.Sprintf("<< /Type /StructElem /S /Figure /P %d 0 R /K %d /Alt (Figure %d) >>", doc, id, id))))
		content = append(content, fmt.Sprintf("/Figure << /MCID %d >> BDC %d 700 2 2 re f EMC", id, 3*id))
	}
	kids = append(kids, fmt.Sprintf("%d 0 R", b.Add(fmt.Sprintf("<< /Type /StructElem /S /P /P %d 0 R /K %d >>", doc, len(kids)))))
	content = append(content, fmt.Sprintf("/P << /MCID %d >> BDC BT /F1 10 Tf 72 600 Td (Text) Tj ET EMC", len(kids)-1))
	b.Set(root, fmt.Sprintf("<< /Type /StructTreeRoot /K %d 0 R /ParentTree %d 0 R >>", doc, parents))
	b.Set(doc, fmt.Sprintf("<< /Type /StructElem /S /Document /P %d 0 R /K [%s] >>", root, strings.Join(kids, " ")))
	b.Set(parents, fmt.Sprintf("<< /Nums [0 [%s]] >>", strings.Join(kids, " ")))
	b.CatalogExtra = fmt.Sprintf("/StructTreeRoot %d 0 R /MarkInfo << /Marked true >>", root)
	b.Pages(pdftest.PageSpec{Content: strings.Join(content, " "), Resources: fmt.Sprintf("<< /Font << /F1 %d 0 R >> >>", b.Add(helvetica)), Extra: "/StructParents 0"})
	md, err := openBytes(t, b.Bytes(), Options{}).Markdown(ctx, MarkdownOptions{OmitPageMarkers: true})
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(md, "![Figure "); n != maxPageFigures || !strings.HasSuffix(strings.TrimSpace(md), "Text") {
		t.Errorf("%d figures described, want %d, then the text:\n%.200s", n, maxPageFigures, md)
	}
}

func TestReplacementTextOfElements(t *testing.T) {
	b := pdftest.New()
	font := b.Add(helvetica)
	names := strings.Fields("root doc p1 soft p2 p3 brk p4 bad fig p5 outer inner p6 own parents")
	e := map[string]int{}
	for _, name := range names {
		e[name] = b.Reserve()
	}
	ref := func(names ...string) string {
		var out []string
		for _, n := range names {
			out = append(out, fmt.Sprintf("%d 0 R", e[n]))
		}
		return strings.Join(out, " ")
	}
	elem := func(name, role, parent, more string) {
		b.Set(e[name], fmt.Sprintf("<< /Type /StructElem /S /%s /P %s %s >>", role, ref(parent), more))
	}
	b.Set(e["root"], fmt.Sprintf("<< /Type /StructTreeRoot /K %s /ParentTree %s >>", ref("doc"), ref("parents")))
	elem("doc", "Document", "root", "/K ["+ref("p1", "p2", "p3", "p4", "fig", "p5", "p6")+"]")
	elem("p1", "P", "doc", "/K [0 "+ref("soft")+" 2]")
	elem("soft", "Span", "p1", "/ActualText <FEFF00AD> /K 1") // the hyphen at a line's end is soft
	elem("p2", "P", "doc", "/ActualText (Replaced words) /K 3")
	elem("p3", "P", "doc", "/K "+ref("brk"))
	elem("brk", "Span", "p3", "/ActualText (\\n) /K 4") // a line break says nothing
	elem("p4", "P", "doc", "/K "+ref("bad"))
	elem("bad", "Span", "p4", "/ActualText <FEFFFFFD> /K 5")    // nor does text that could not be told
	elem("fig", "Figure", "doc", "/ActualText (A figure) /K 6") // a figure's is its description
	elem("p5", "P", "doc", "/K "+ref("outer"))
	elem("outer", "Span", "p5", "/ActualText (Outer) /K "+ref("inner"))
	elem("inner", "Span", "outer", "/ActualText (Inner) /K 7")
	elem("p6", "P", "doc", "/K "+ref("own"))
	elem("own", "Span", "p6", "/ActualText (Element) /K 8")
	b.Set(e["parents"], fmt.Sprintf("<< /Nums [0 [%s]] >>", ref("p1", "soft", "p1", "p2", "brk", "bad", "fig", "inner", "own")))
	mc := func(id int, content string) string {
		return fmt.Sprintf("/Span << /MCID %d >> BDC %s EMC ", id, content)
	}
	content := "BT /F1 10 Tf 72 700 Td " + mc(0, "(an exam) Tj") + mc(1, "(-) Tj") + "0 -12 Td " + mc(2, "(ple here) Tj") + "ET " +
		"BT /F1 10 Tf 72 660 Td " + mc(3, "(Old text) Tj") + "ET " +
		"BT /F1 10 Tf 72 630 Td " + mc(4, "(kept) Tj") + "ET " +
		"BT /F1 10 Tf 72 600 Td " + mc(5, "(also kept) Tj") + "ET " +
		"BT /F1 10 Tf 72 570 Td " + mc(6, "(Label) Tj") + "ET " +
		"BT /F1 10 Tf 72 540 Td " + mc(7, "(nested) Tj") + "ET " +
		"BT /F1 10 Tf 72 510 Td /Span << /MCID 8 /ActualText (Own) >> BDC (x) Tj EMC ET "
	b.CatalogExtra = fmt.Sprintf("/StructTreeRoot %s /MarkInfo << /Marked true >>", ref("root"))
	b.Pages(pdftest.PageSpec{Content: content, Resources: fmt.Sprintf("<< /Font << /F1 %d 0 R >> >>", font), Extra: "/StructParents 0"})
	doc := openBytes(t, b.Bytes(), Options{})

	p, _ := doc.Page(ctx, 1)
	blocks, err := p.Blocks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, blk := range blocks {
		for _, l := range blk.Lines {
			got = append(got, l.Text())
		}
	}
	want := []string{"an exam­", "ple here", "Replaced words", "kept", "also kept", "Label", "Outer", "Own"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines:\n got %q\nwant %q", got, want)
	}
}
