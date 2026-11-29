// Copyright 2026 The unpdf Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"strings"
	"testing"
)

// column sets text down the page in a horizontal font, each character
// placed upright by itself under the one before, from the baseline at x, y.
// A space leaves a character's room empty.
func column(x, y, size float64, s string) []Glyph {
	var out []Glyph
	for _, r := range s {
		if r != ' ' {
			out = append(out, Glyph{Text: string(r), X: x, Y: y, UX: 1, Advance: size, Size: size, Font: "Mincho"})
		}
		y += size
	}
	return out
}

// downward is a glyph of a vertical font whose cell's top is at y, in the
// column whose left edge is x.
func downward(x, y, size float64, s string) Glyph {
	return Glyph{Text: s, X: x + size/2, Y: y, UY: 1, Advance: size, Size: size, Font: "Mincho-V"}
}

// lines returns the text of every line of the blocks, in order.
func lines(blocks []Block) []string {
	var out []string
	for _, b := range blocks {
		for _, l := range b.Lines {
			out = append(out, l.Text())
		}
	}
	return out
}

func TestStackedCharacters(t *testing.T) {
	// Two tiers of eight columns, read down each column, the columns from
	// right to left, the upper tier first. An em and a half parts the
	// tiers. The first column of the upper tier ends in a comma of a
	// vertical font hung below the column's end, into that space; the first
	// of the lower tier starts with the number of an item and an em of
	// space.
	const size = 10
	upper := []string{"春夏秋冬東西南北", "上下左右前後内外", "山川海空花鳥風月", "赤青黄白黒金銀銅", "朝昼夕夜今昔先後", "天地人心手足目耳", "子丑寅卯辰巳午未", "東西南北上下左右"}
	lower := []string{"一 甲乙丙丁戊己", "日月火水木金土曜", "米麦豆芋茶酒塩糖", "犬猫馬牛羊豚鶏魚", "松竹梅桜菊蘭杉桐", "門戸窓壁床柱梁瓦", "糸布紙皮石鉄銅錫", "雨雪雲霧雷霜露虹"}
	var g []Glyph
	g = append(g, Glyph{Text: "官報", X: 200, Y: 60, UX: 1, Advance: 2 * size, Size: size, Font: "Gothic"})
	for tier, cols := range [][]string{upper, lower} {
		top := 100.0 + float64(tier)*9.5*size
		for i, text := range cols {
			x := 300 - float64(i)*1.5*size
			g = append(g, column(x, top, size, text)...)
			if tier == 0 && i == 0 {
				// The comma's cell starts where the last character's ends.
				g = append(g, downward(x, top+float64(len([]rune(text)))*size-ascent*size, size, "、"))
			}
		}
	}
	want := append([]string{"官報"}, upper...)
	want[1] += "、"
	want = append(want, lower...)
	got := lines(Analyze(g))
	if !equal(got, want) {
		t.Errorf("tiers:\n got %q\nwant %q", got, want)
	}
	for _, b := range Analyze(g)[1:] {
		if b.Angle != 90 {
			t.Errorf("block %q at angle %d", b.Text(), b.Angle)
		}
	}

	// Punctuation set in a vertical font among characters set in a
	// horizontal one: a run of a single character goes on with it.
	g = append(column(300, 100, size, "は"), downward(300, 100+size-ascent*size, size, "、"))
	g = append(g, column(285, 100, size, "を")...)
	g = append(g, downward(285, 100+size-ascent*size, size, "。"))
	if got := lines(Analyze(g)); !equal(got, []string{"は、", "を。"}) {
		t.Errorf("with punctuation: %q", got)
	}
}

func TestStackedCharactersLeftAcross(t *testing.T) {
	const size = 10
	// Text across the page, drawn along each line, set solid.
	var g []Glyph
	for i, text := range []string{"東京大阪京都", "札幌仙台新潟", "福岡那覇広島"} {
		for j, r := range []rune(text) {
			g = append(g, Glyph{Text: string(r), X: 100 + float64(j)*size, Y: 100 + float64(i)*size, UX: 1, Advance: size, Size: size})
		}
	}
	if got := strings.Join(lines(Analyze(g)), "|"); got != "東京大阪京都|札幌仙台新潟|福岡那覇広島" {
		t.Errorf("text across: %q", got)
	}

	// A column of single characters with space between them, drawn from
	// top to bottom: the rows of a table, not a column of text.
	g = nil
	for i, r := range []rune("月火水木") {
		g = append(g, Glyph{Text: string(r), X: 100, Y: 100 + float64(i)*1.6*size, UX: 1, Advance: size, Size: size})
	}
	for _, b := range Analyze(g) {
		if b.Angle != 0 {
			t.Errorf("rows set apart read as a column: %q", b.Text())
		}
	}

	// Two characters, one under the other, are not enough to tell.
	g = column(100, 100, size, "合計")
	for _, b := range Analyze(g) {
		if b.Angle != 0 {
			t.Errorf("two characters read as a column: %q", b.Text())
		}
	}

	// Latin letters are not set upright in columns.
	g = column(100, 100, size, "abcd")
	for _, b := range Analyze(g) {
		if b.Angle != 0 {
			t.Errorf("Latin letters read as a column: %q", b.Text())
		}
	}
}
