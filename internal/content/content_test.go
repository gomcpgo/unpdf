// Copyright 2026 The unpdf Authors
// SPDX-License-Identifier: Apache-2.0

package content

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/gomcpgo/unpdf/internal/font"
	"github.com/gomcpgo/unpdf/internal/pdfobj"
	"github.com/gomcpgo/unpdf/internal/pdftest"
	"github.com/gomcpgo/unpdf/internal/reader"
)

var ctx = context.Background()

// fixture is a document with two fonts, F1 (Helvetica) and F2 (Courier),
// both without widths so that the standard metrics apply, plus whatever
// extra objects a test adds.
type fixture struct {
	f   *reader.File
	res pdfobj.Dict
}

func newFixture(t *testing.T, extra func(b *pdftest.Builder) (xobjects string)) *fixture {
	t.Helper()
	b := pdftest.New()
	f1 := b.Add(`<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>`)
	f2 := b.Add(`<< /Type /Font /Subtype /Type1 /BaseFont /Courier /Encoding /WinAnsiEncoding >>`)
	xobjects := ""
	if extra != nil {
		xobjects = extra(b)
	}
	res := fmt.Sprintf("<< /Font << /F1 %d 0 R /F2 %d 0 R >> /XObject << %s >> /Properties << /P1 << /MCID 7 >> >> "+
		"/ExtGState << /G1 << /Font [%d 0 R 20] >> >> >>", f1, f2, xobjects, f2)
	b.Pages(pdftest.PageSpec{Resources: res})
	data := b.Bytes()
	f, err := reader.Open(ctx, bytes.NewReader(data), int64(len(data)), "", reader.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{f: f, res: pdftest.Parse(res).(pdfobj.Dict)}
}

func (fx *fixture) run(content string) ([]Glyph, []Image) {
	var glyphs []Glyph
	var images []Image
	in := New(fx.f, font.NewCache(fx.f), Sink{
		Glyph: func(g *Glyph) bool { glyphs = append(glyphs, *g); return true },
		Image: func(img Image) {
			img.Data = append([]byte(nil), img.Data...) // only valid during the call
			images = append(images, img)
		},
	})
	in.Run(ctx, []byte(content), fx.res, Identity)
	return glyphs, images
}

func text(glyphs []Glyph) string {
	var b strings.Builder
	for _, g := range glyphs {
		b.WriteString(g.Text)
	}
	return b.String()
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func at(t *testing.T, g Glyph, wantText string, x, y float64) {
	t.Helper()
	if g.Text != wantText || !near(g.X, x) || !near(g.Y, y) {
		t.Errorf("glyph %q at (%.4f, %.4f); want %q at (%.4f, %.4f)", g.Text, g.X, g.Y, wantText, x, y)
	}
}

func TestTextPositioning(t *testing.T) {
	fx := newFixture(t, nil)

	// Courier glyphs are 0.6 em wide, which keeps the arithmetic exact.
	g, _ := fx.run("BT /F2 10 Tf 100 700 Td (AB) Tj ET")
	if len(g) != 2 {
		t.Fatalf("got %d glyphs", len(g))
	}
	at(t, g[0], "A", 100, 700)
	at(t, g[1], "B", 106, 700)
	if !near(g[0].DX, 6) || !near(g[0].DY, 0) || !near(g[0].Size, 10) || g[0].Font.Name != "Courier" {
		t.Errorf("first glyph: %+v", g[0])
	}

	// Td is relative to the start of the line, TD also sets the leading,
	// T* and the quote operators move down by it.
	g, _ = fx.run("BT /F2 10 Tf 100 700 Td (A) Tj 0 -12 TD (B) Tj T* (C) Tj (D) ' 1 2 (E F) \" ET")
	at(t, g[0], "A", 100, 700)
	at(t, g[1], "B", 100, 688)
	at(t, g[2], "C", 100, 676)
	at(t, g[3], "D", 100, 664)
	at(t, g[4], "E", 100, 652)
	at(t, g[5], " ", 108, 652)       // E: 6 wide plus 2 of character spacing
	at(t, g[6], "F", 108+6+2+1, 652) // space: 6 wide, plus character and word spacing

	// TJ numbers move back by thousandths of the font size.
	g, _ = fx.run("BT /F2 10 Tf 0 0 Td [(A) -500 (B) 1000 (C)] TJ ET")
	at(t, g[1], "B", 6+5, 0)
	at(t, g[2], "C", 6+5+6-10, 0)

	// Tm replaces the matrix; horizontal scaling stretches advances; text
	// rise lifts the origin.
	g, _ = fx.run("BT /F2 10 Tf 2 0 0 2 50 60 Tm 50 Tz 3 Ts (AB) Tj ET")
	at(t, g[0], "A", 50, 66)
	at(t, g[1], "B", 50+6, 66) // 6 wide, halved by Tz, doubled by Tm
	if !near(g[0].Size, 20) || !near(g[0].DX, 6) {
		t.Errorf("scaled glyph: size %v dx %v", g[0].Size, g[0].DX)
	}
}

func TestGraphicsState(t *testing.T) {
	fx := newFixture(t, nil)

	// cm applies to what follows; q and Q bracket it; the font is part of
	// the saved state.
	g, _ := fx.run("q 2 0 0 2 10 20 cm BT /F2 10 Tf 5 5 Td (A) Tj ET Q BT /F2 10 Tf 5 5 Td (B) Tj ET")
	at(t, g[0], "A", 20, 30)
	at(t, g[1], "B", 5, 5)
	if !near(g[0].Size, 20) || !near(g[0].DX, 12) {
		t.Errorf("under cm: size %v dx %v", g[0].Size, g[0].DX)
	}

	// Rotation by 90 degrees: the baseline runs up the page.
	g, _ = fx.run("BT /F2 10 Tf 0 1 -1 0 100 100 Tm (AB) Tj ET")
	at(t, g[1], "B", 100, 106)
	if !near(g[0].DX, 0) || !near(g[0].DY, 6) {
		t.Errorf("rotated advance: %v, %v", g[0].DX, g[0].DY)
	}

	// A font set through an ExtGState, rendering mode 3, unbalanced Q.
	g, _ = fx.run("Q Q /G1 gs BT 3 Tr (A) Tj 0 Tr (B) Tj ET")
	if len(g) != 2 || !g[0].Invisible || g[1].Invisible || !near(g[0].Size, 20) {
		t.Errorf("ExtGState font or render mode: %+v", g)
	}

	// No font selected, or an unknown one: nothing can be decoded.
	if g, _ := fx.run("BT (A) Tj /Nope 10 Tf (B) Tj ET"); len(g) != 0 {
		t.Errorf("text without a font produced %d glyphs", len(g))
	}
}

func TestFormXObjects(t *testing.T) {
	var self int
	fx := newFixture(t, func(b *pdftest.Builder) string {
		inner := b.AddStream("<< /Type /XObject /Subtype /Form /BBox [0 0 100 100] >>", []byte("BT /F2 10 Tf (in) Tj ET"))
		// The outer form has its own resources and a matrix, and calls the
		// inner form, which has none and so uses the outer form's.
		f3 := b.Add(`<< /Type /Font /Subtype /Type1 /BaseFont /Courier-Bold >>`)
		outer := b.AddStream(fmt.Sprintf("<< /Type /XObject /Subtype /Form /BBox [0 0 100 100] /Matrix [1 0 0 1 300 400] "+
			"/Resources << /Font << /F2 %d 0 R >> /XObject << /Inner %d 0 R >> >> >>", f3, inner),
			[]byte("BT /F2 10 Tf (out) Tj ET q 1 0 0 1 0 50 cm /Inner Do Q"))
		self = b.Reserve()
		b.SetStream(self, fmt.Sprintf("<< /Type /XObject /Subtype /Form /Resources << /XObject << /Self %d 0 R >> /Font << /F2 %d 0 R >> >> >>", self, f3),
			[]byte("BT /F2 10 Tf (x) Tj ET /Self Do"))
		img := b.AddStream("<< /Type /XObject /Subtype /Image /Width 1 /Height 1 >>", []byte{0})
		return fmt.Sprintf("/Outer %d 0 R /Self %d 0 R /Img %d 0 R", outer, self, img)
	})

	g, _ := fx.run("BT /F2 10 Tf 7 7 Td (a) Tj ET q 1 0 0 1 10 10 cm /Outer Do Q BT /F2 10 Tf (z) Tj ET")
	if text(g) != "aoutinz" {
		t.Fatalf("text = %q", text(g))
	}
	at(t, g[1], "o", 310, 410)
	at(t, g[4], "i", 310, 460)
	if g[1].Font.Name != "Courier-Bold" || g[4].Font.Name != "Courier-Bold" || g[0].Font.Name != "Courier" {
		t.Errorf("fonts: %s, %s, %s", g[0].Font.Name, g[1].Font.Name, g[4].Font.Name)
	}
	// The form does not disturb the caller's state.
	at(t, g[6], "z", 0, 0)

	// A form that draws itself is entered once.
	if g, _ := fx.run("/Self Do"); text(g) != "x" {
		t.Errorf("self-referential form: %q", text(g))
	}

	// An image is reported with its box under the current matrix.
	_, images := fx.run("q 200 0 0 100 50 60 cm /Img Do Q")
	if len(images) != 1 || whole(images[0]) != [4]float64{50, 60, 250, 160} || visible(images[0]) != [4]float64{50, 60, 250, 160} {
		t.Fatalf("images = %+v", images)
	}
	if img := images[0]; img.Stream == nil || img.Inline || img.Hidden || img.Stream.Dict["Width"] != int64(1) {
		t.Errorf("image = %+v; want the image XObject", img)
	}
}

func whole(img Image) [4]float64   { return [4]float64{img.X0, img.Y0, img.X1, img.Y1} }
func visible(img Image) [4]float64 { return [4]float64{img.VX0, img.VY0, img.VX1, img.VY1} }

func TestImageClipping(t *testing.T) {
	fx := newFixture(t, func(b *pdftest.Builder) string {
		return fmt.Sprintf("/Img %d 0 R", b.AddStream("<< /Subtype /Image /Width 1 /Height 1 >>", []byte{0}))
	})
	// A picture cropped by a clipping path shows only inside the path. One
	// that lies outside it altogether does not show.
	_, images := fx.run("q 100 100 50 50 re W n q 200 0 0 200 0 0 cm /Img Do Q q 10 0 0 10 500 500 cm /Img Do Q Q " +
		"q 10 0 0 10 500 500 cm /Img Do Q")
	if len(images) != 3 {
		t.Fatalf("got %d images, want 3", len(images))
	}
	if whole(images[0]) != [4]float64{0, 0, 200, 200} || visible(images[0]) != [4]float64{100, 100, 150, 150} || images[0].Hidden {
		t.Errorf("cropped image: %+v", images[0])
	}
	if !images[1].Hidden {
		t.Errorf("an image outside the clipping path is not hidden: %+v", images[1])
	}
	if images[2].Hidden || visible(images[2]) != [4]float64{500, 500, 510, 510} {
		t.Errorf("after the clip was popped: %+v", images[2])
	}
}

func TestClippedGlyphs(t *testing.T) {
	fx := newFixture(t, nil)
	// A clip from 100 to 200 across and from 100 to 120 up. Courier at 10
	// points: every glyph is 6 wide, and the slack is 5.
	const clip = "100 100 100 20 re W n "
	tests := []struct {
		name, text string
		clipped    bool
	}{
		{"inside", "BT /F2 10 Tf 150 105 Td (A) Tj ET", false},
		{"far outside", "BT /F2 10 Tf 50 105 Td (A) Tj ET", true},
		// Along the line a glyph shows when part of it is inside the clip,
		// and not when all of it is outside, however near.
		{"half inside", "BT /F2 10 Tf 96 105 Td (A) Tj ET", false},
		{"all outside, by less than the slack", "BT /F2 10 Tf 93 105 Td (A) Tj ET", true},
		{"all outside at the far end", "BT /F2 10 Tf 201 105 Td (A) Tj ET", true},
		// The outer tenth of a glyph's width is white space beside it.
		{"an eighth inside", "BT /F2 10 Tf 94.9 105 Td (A) Tj ET", false},
		{"a twentieth inside", "BT /F2 10 Tf 94.3 105 Td (A) Tj ET", true},
		// Across the line there is slack: the baseline may be on the edge.
		{"baseline under the clip, within the slack", "BT /F2 10 Tf 150 96 Td (A) Tj ET", false},
		{"baseline under the clip, beyond the slack", "BT /F2 10 Tf 150 94 Td (A) Tj ET", true},
		{"baseline over the clip, within the slack", "BT /F2 10 Tf 150 124 Td (A) Tj ET", false},
		// A glyph of no width has only its starting point to go by, and
		// the slack holds along the line too.
		{"no width, within the slack", "BT /F2 10 Tf 0 Tz 96 105 Td (A) Tj ET", false},
		{"no width, beyond the slack", "BT /F2 10 Tf 0 Tz 94 105 Td (A) Tj ET", true},
		// Text that runs up the page: along is up, across is sideways.
		{"upward, all below the clip", "BT /F2 10 Tf 0 1 -1 0 150 93 Tm (A) Tj ET", true},
		{"upward, half inside", "BT /F2 10 Tf 0 1 -1 0 150 96 Tm (A) Tj ET", false},
		{"upward, beside the clip within the slack", "BT /F2 10 Tf 0 1 -1 0 204 105 Tm (A) Tj ET", false},
		{"upward, beside the clip beyond the slack", "BT /F2 10 Tf 0 1 -1 0 206 105 Tm (A) Tj ET", true},
		// A glyph wider than the clip, with both ends outside it.
		{"across the whole clip", "BT /F2 400 Tf 30 105 Td (A) Tj ET", false},
	}
	for _, tt := range tests {
		g, _ := fx.run("q " + clip + tt.text + " Q")
		if len(g) != 1 || g[0].Clipped != tt.clipped {
			t.Errorf("%s: clipped = %v, want %v", tt.name, len(g) == 1 && g[0].Clipped, tt.clipped)
		}
	}
	// A word that runs out of its clip loses the letters that are out of
	// sight and keeps the one the edge cuts through.
	g, _ := fx.run("q " + clip + "BT /F2 10 Tf 180 105 Td (ABCDEF) Tj ET Q")
	shown := ""
	for _, gl := range g {
		if !gl.Clipped {
			shown += gl.Text
		}
	}
	if shown != "ABCD" {
		t.Errorf("a word cut by its clip shows %q", shown)
	}
}

func TestInlineImages(t *testing.T) {
	fx := newFixture(t, nil)
	fx.res["ColorSpace"] = pdftest.Parse("<< /Named [/ICCBased 99 0 R] >>")

	// Abbreviated keys and names are written out.
	g, images := fx.run("q 20 0 0 10 5 5 cm BI /W 2 /H 1 /BPC 8 /CS /RGB /F [/AHx /Fl] /DP [null << /Predictor 12 >>] /IM false /D [1 0] /I true ID 00ff> EI Q BT /F1 9 Tf (after) Tj ET")
	if len(images) != 1 || text(g) != "after" {
		t.Fatalf("got %d images and text %q", len(images), text(g))
	}
	img := images[0]
	if !img.Inline || img.Stream != nil || whole(img) != [4]float64{5, 5, 25, 15} {
		t.Errorf("inline image: %+v", img)
	}
	want := pdftest.Parse("<< /Width 2 /Height 1 /BitsPerComponent 8 /ColorSpace /DeviceRGB /Filter [/ASCIIHexDecode /FlateDecode] " +
		"/DecodeParms [null << /Predictor 12 >>] /ImageMask false /Decode [1 0] /Interpolate true >>")
	if got := string(pdftest.Serialize(img.Dict)); got != string(pdftest.Serialize(want)) {
		t.Errorf("dictionary:\n got %s\nwant %s", got, pdftest.Serialize(want))
	}
	if string(img.Data) != "00ff> " { // a space before EI may be data; an end of line is not
		t.Errorf("data = %q", img.Data)
	}

	// An indexed space written out, and a space named in the resources.
	_, images = fx.run("BI /W 1 /H 1 /BPC 8 /CS [/I /RGB 1 <000000ffffff>] ID \x01 EI BI /W 1 /H 1 /BPC 8 /CS /Named ID \x01\x02\x03 EI")
	if len(images) != 2 {
		t.Fatalf("got %d images, want 2", len(images))
	}
	if got := string(pdftest.Serialize(images[0].Dict["ColorSpace"])); got != "[/Indexed /DeviceRGB 1 <000000FFFFFF>]" {
		t.Errorf("indexed space = %s", got)
	}
	if got := string(pdftest.Serialize(images[1].Dict["ColorSpace"])); got != "[/ICCBased 99 0 R]" {
		t.Errorf("named space = %s", got)
	}

	// The data of an image with no filter has a known length, so bytes
	// that look like its end do not end it.
	_, images = fx.run("BI /W 4 /H 3 /BPC 8 /CS /G ID ab EI cd EI!\nEI BI /W 1 /H 1 /IM true ID \x80 EI")
	if len(images) != 2 || string(images[0].Data) != "ab EI cd EI!" || string(images[1].Data) != "\x80" {
		t.Errorf("images of known length: %+v", images)
	}
	// When the length is wrong, the end is searched for.
	_, images = fx.run("BI /W 40 /H 3 /BPC 8 /CS /G ID abc\r\nEI BT ET BI /W 40 /H 3 /BPC 8 /CS /G ID abc\n\nEI")
	if len(images) != 2 || string(images[0].Data) != "abc" || string(images[1].Data) != "abc\n" {
		t.Errorf("image of wrong length: %+v", images)
	}
	// A dictionary cut short, and one with no data.
	_, images = fx.run("BI /W 1 /H EI BI /W 3 ID")
	if len(images) != 2 || images[0].Dict["Width"] != int64(1) || len(images[1].Data) != 0 {
		t.Errorf("damaged inline images: %+v", images)
	}
}

func TestMarkedContent(t *testing.T) {
	fx := newFixture(t, nil)
	g, _ := fx.run(`BT /F2 10 Tf
		/P << /MCID 3 >> BDC (a) Tj EMC
		/P /P1 BDC (b) Tj /Span << /ActualText (fi) >> BDC (xy) Tj EMC (c) Tj EMC
		/Artifact BMC (h) Tj /Span << /ActualText <FEFF00E9> >> BDC (q) Tj EMC EMC
		/Span << /ActualText () >> BDC (gone) Tj EMC
		/Span << /ActualText <FEFF0009FFFDFFFD000D> >> BDC (..) Tj EMC
		(d) Tj EMC EMC ET`)
	type want struct {
		text     string
		mcid     int
		artifact bool
		replaced bool
	}
	wants := []want{
		{"a", 3, false, false},
		{"b", 7, false, false},
		{"fi", 7, false, true}, {"", 7, false, true}, // "xy" is replaced by its ActualText
		{"c", 7, false, false},
		{"h", -1, true, false},
		{string(rune(0xE9)), -1, true, true},
		{"", -1, false, true}, {"", -1, false, true}, {"", -1, false, true}, {"", -1, false, true},
		{".", -1, false, false}, {".", -1, false, false}, // ActualText holding U+FFFD is not believed
		{"d", -1, false, false},
	}
	if len(g) != len(wants) {
		t.Fatalf("got %d glyphs (%q), want %d", len(g), text(g), len(wants))
	}
	for i, w := range wants {
		if g[i].Text != w.text || g[i].MCID != w.mcid || g[i].Artifact != w.artifact || g[i].Replaced != w.replaced {
			t.Errorf("glyph %d = {%q mcid %d artifact %v replaced %v}, want %+v", i, g[i].Text, g[i].MCID, g[i].Artifact, g[i].Replaced, w)
		}
	}
}

func TestInlineImagesAndDamage(t *testing.T) {
	fx := newFixture(t, nil)

	// Image data that contains "EI" and brackets must not derail the parser.
	data := "BT /F2 10 Tf (a) Tj ET q 10 0 0 10 0 0 cm BI /W 2 /H 2 /BPC 8 /CS /G ID \x00EI\xff(]>> EI\x01\x02 EI Q BT /F2 10 Tf (b) Tj ET"
	g, images := fx.run(data)
	if text(g) != "ab" || len(images) != 1 || !images[0].Inline || images[0].X1 != 10 {
		t.Errorf("text %q, images %+v", text(g), images)
	}

	// Damage: operators without operands, stray brackets, a string that
	// never ends, an inline image that never ends.
	for _, in := range []string{
		"Tj TJ Td Tm cm Tf ' \" gs Do BDC EMC EMC Q", "BT /F2 10 Tf ) ] >> (ok) Tj ET", "BT /F2 10 Tf (ok) Tj (unterminated",
		"BT /F2 10 Tf (ok) Tj ET BI /W 1 ID \x00\x01\x02", "BT /F2 1e400 Tf 1e400 0 0 1e400 0 0 Tm (ok) Tj ET",
		"BT /F2 10 Tf [(ok) [nested] << /a 1 >> null] TJ ET", strings.Repeat("q ", 5000) + "BT /F2 10 Tf (ok) Tj ET",
		strings.Repeat("/X BMC ", 5000) + "BT /F2 10 Tf (ok) Tj ET",
	} {
		g, _ := fx.run(in)
		for _, gl := range g {
			if math.IsNaN(gl.X+gl.Y+gl.DX+gl.DY+gl.Size) || math.IsInf(gl.X+gl.Y+gl.DX+gl.DY+gl.Size, 0) {
				t.Errorf("%q: non-finite glyph %+v", in[:20], gl)
			}
		}
	}
	if g, _ := fx.run("BT /F2 10 Tf ) ] >> (ok) Tj ET"); text(g) != "ok" {
		t.Errorf("text after stray brackets = %q", text(g))
	}
}

func TestStoppingEarly(t *testing.T) {
	fx := newFixture(t, nil)
	n := 0
	in := New(fx.f, font.NewCache(fx.f), Sink{Glyph: func(*Glyph) bool { n++; return n < 3 }})
	if err := in.Run(ctx, []byte("BT /F2 10 Tf (abcdefgh) Tj [(ij)] TJ ET"), fx.res, Identity); err != nil || n != 3 {
		t.Errorf("stopped after %d glyphs, err %v", n, err)
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	in = New(fx.f, font.NewCache(fx.f), Sink{})
	if err := in.Run(cancelled, []byte(strings.Repeat("q Q ", 10000)), fx.res, Identity); err == nil {
		t.Error("a cancelled run returned no error")
	}
}

func TestMatrix(t *testing.T) {
	scale := Matrix{2, 0, 0, 3, 0, 0}
	move := Matrix{1, 0, 0, 1, 10, 20}
	// Scale then move: (1,1) -> (2,3) -> (12,23).
	if m := scale.Mul(move); m != (Matrix{2, 0, 0, 3, 10, 20}) {
		t.Errorf("scale then move = %v", m)
	}
	// Move then scale: (1,1) -> (11,21) -> (22,63).
	if m := move.Mul(scale); m != (Matrix{2, 0, 0, 3, 20, 60}) {
		t.Errorf("move then scale = %v", m)
	}
}

func FuzzRun(f *testing.F) {
	f.Add([]byte("BT /F1 12 Tf 72 720 Td (Hello) Tj [(a) -250 (b)] TJ T* (c) ' ET"))
	f.Add([]byte("q 1 0 0 1 5 5 cm /Outer Do Q /Self Do /Img Do"))
	f.Add([]byte("/P << /MCID 1 /ActualText (x) >> BDC BT /F2 9 Tf (y) Tj ET EMC BI /W 1 /H 1 ID \x00 EI"))
	f.Add([]byte("BT /F2 10 Tf 0 1 -1 0 9 9 Tm 3 Tr 50 Tz 2 Tc 1 Tw 4 Ts (x y) Tj ET"))
	f.Add([]byte("/P << /MCID 2 >> BDC /Own Do EMC /Own Do"))
	b := pdftest.New()
	f1 := b.Add(`<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>`)
	cid := b.Add(`<< /Type /Font /Subtype /CIDFontType0 /CIDSystemInfo << /Registry (Adobe) /Ordering (Japan1) /Supplement 2 >> /W [1 [500 600] 10 20 300] >>`)
	f2 := b.Add(fmt.Sprintf("<< /Type /Font /Subtype /Type0 /Encoding /90ms-RKSJ-V /DescendantFonts [%d 0 R] >>", cid))
	self := b.Reserve()
	b.SetStream(self, fmt.Sprintf("<< /Subtype /Form /Resources << /XObject << /Self %d 0 R >> >> >>", self), []byte("/Self Do"))
	img := b.AddStream("<< /Subtype /Image >>", nil)
	own := b.AddStream("<< /Subtype /Form /StructParents 3 >>", []byte("/P << /MCID 1 >> BDC BT /F1 9 Tf (in) Tj ET EMC /Self Do"))
	res := fmt.Sprintf("<< /Font << /F1 %d 0 R /F2 %d 0 R >> /XObject << /Self %d 0 R /Outer %d 0 R /Img %d 0 R /Own %d 0 R >> >>", f1, f2, self, self, img, own)
	b.Pages(pdftest.PageSpec{Resources: res})
	data := b.Bytes()
	file, err := reader.Open(ctx, bytes.NewReader(data), int64(len(data)), "", reader.Limits{})
	if err != nil {
		f.Fatal(err)
	}
	resources := pdftest.Parse(res).(pdfobj.Dict)
	cache := font.NewCache(file)
	f.Fuzz(func(t *testing.T, content []byte) {
		n := 0
		in := New(file, cache, Sink{
			Glyph: func(g *Glyph) bool {
				n++
				if math.IsNaN(g.X+g.Y+g.DX+g.DY+g.Size) || math.IsInf(g.X+g.Y+g.DX+g.DY+g.Size, 0) {
					t.Fatalf("non-finite glyph %+v", g)
				}
				if g.MCID < -1 || g.MCID >= FormMCID+5 {
					t.Fatalf("identifier %d", g.MCID)
				}
				return n < 10000
			},
			Scope: func(key int64) (int, int) { return int(key), 2 },
			Image: func(Image) {},
			Rule: func(r Rule) {
				if math.IsNaN(r.X0+r.Y0+r.X1+r.Y1) || math.IsInf(r.X0+r.Y0+r.X1+r.Y1, 0) {
					t.Fatalf("non-finite rule %+v", r)
				}
			},
			Shape: func(s Shape) {
				if math.IsNaN(s.X0+s.Y0+s.X1+s.Y1) || math.IsInf(s.X0+s.Y0+s.X1+s.Y1, 0) || s.X1 < s.X0 || s.Y1 < s.Y0 {
					t.Fatalf("bad shape %+v", s)
				}
			},
		})
		in.Run(ctx, content, resources, Identity)
	})
}

func (fx *fixture) rules(content string) []Rule {
	var rules []Rule
	in := New(fx.f, font.NewCache(fx.f), Sink{Rule: func(r Rule) { rules = append(rules, r) }})
	in.Run(ctx, []byte(content), fx.res, Identity)
	return rules
}

func TestRules(t *testing.T) {
	fx := newFixture(t, func(b *pdftest.Builder) string {
		form := b.AddStream("<< /Type /XObject /Subtype /Form /BBox [0 0 100 100] /Matrix [1 0 0 1 0 500] >>", []byte("0 5 m 60 5 l S"))
		return fmt.Sprintf("/Fm %d 0 R", form)
	})
	for _, tc := range []struct {
		name, content string
		want          []Rule
	}{
		{"a stroked horizontal line", "10 100 m 200 100 l S", []Rule{{10, 100, 200, 100}}},
		{"a stroked vertical line, drawn downward", "50 300 m 50 20 l S", []Rule{{50, 20, 50, 300}}},
		{"a slanted line is no rule", "10 10 m 200 100 l S", nil},
		{"a line too short to rule anything", "10 10 m 12 10 l S", nil},
		{"a path that is not painted", "10 100 m 200 100 l n", nil},
		{"a curve is no rule", "10 100 m 20 120 40 120 200 100 c S", nil},
		{"two lines in one path", "10 100 m 200 100 l 10 80 m 200 80 l S", []Rule{{10, 100, 200, 100}, {10, 80, 200, 80}}},
		{"a stroked rectangle is four rules", "10 20 100 50 re S",
			[]Rule{{10, 20, 110, 20}, {10, 70, 110, 70}, {10, 20, 10, 70}, {110, 20, 110, 70}}},
		{"a thin filled rectangle is one rule", "10 20 100 0.5 re f", []Rule{{10, 20.25, 110, 20.25}}},
		{"a thin filled rectangle, upright", "10 20 0.8 100 re f*", []Rule{{10.4, 20, 10.4, 120}}},
		{"a filled box is no rule", "10 20 100 50 re f", nil},
		{"a thin rectangle drawn with lines and filled", "10 20 m 110 20 l 110 21 l 10 21 l h f", []Rule{{10, 20.5, 110, 20.5}}},
		{"closing a path adds its last side", "10 10 m 100 10 l 100 80 l s",
			[]Rule{{10, 10, 100, 10}, {100, 10, 100, 80}}},
		{"the transformation applies", "2 0 0 2 5 5 cm 10 100 m 200 100 l S", []Rule{{25, 205, 405, 205}}},
		{"a rotation turns a horizontal line upright", "0 1 -1 0 0 0 cm 10 100 m 200 100 l S", []Rule{{-100, 10, -100, 200}}},
		{"a line inside a form", "/Fm Do", []Rule{{0, 505, 60, 505}}},
		{"a path left open by a form does not leak", "10 100 m /Fm Do 200 100 l S", []Rule{{0, 505, 60, 505}}},
	} {
		got := fx.rules(tc.content)
		ok := len(got) == len(tc.want)
		for i := 0; ok && i < len(got); i++ {
			ok = near(got[i].X0, tc.want[i].X0) && near(got[i].Y0, tc.want[i].Y0) && near(got[i].X1, tc.want[i].X1) && near(got[i].Y1, tc.want[i].Y1)
		}
		if !ok {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}

	// A path with more segments than are kept does no harm.
	var b strings.Builder
	b.WriteString("0 0 m ")
	for i := 0; i < 3*maxPathSegments; i++ {
		fmt.Fprintf(&b, "%d %d l ", i%500, 10*(i%2))
	}
	b.WriteString("S")
	if got := fx.rules(b.String()); len(got) > maxPathSegments {
		t.Errorf("%d rules from one path, more than the %d segments kept", len(got), maxPathSegments)
	}
}

func TestShapes(t *testing.T) {
	fx := newFixture(t, func(b *pdftest.Builder) string {
		form := b.AddStream("<< /Type /XObject /Subtype /Form /BBox [0 0 100 100] /Matrix [1 0 0 1 0 500] >>", []byte("0 0 m 30 40 l S"))
		return fmt.Sprintf("/Fm %d 0 R", form)
	})
	shapes := func(content string) []Shape {
		var out []Shape
		in := New(fx.f, font.NewCache(fx.f), Sink{Shape: func(s Shape) { out = append(out, s) }})
		in.Run(ctx, []byte(content), fx.res, Identity)
		return out
	}
	for _, tc := range []struct {
		name, content string
		want          []Shape
	}{
		{"a curve, with its control points", "10 100 m 20 120 40 120 200 100 c S", []Shape{{10, 100, 200, 120}}},
		{"a curve given by two points", "10 100 m 40 130 200 100 v S", []Shape{{10, 100, 200, 130}}},
		{"a slanting line", "10 10 m 200 100 l S", []Shape{{10, 10, 200, 100}}},
		{"lines across and down are rulings", "10 100 m 200 100 l 200 20 l S", nil},
		{"a box is rulings", "10 20 100 50 re S", nil},
		{"a filled box", "10 20 100 50 re f", nil},
		{"a path that is not painted", "10 10 m 200 100 l n", nil},
		{"a line of a chart is one shape", "10 10 m 30 40 l 50 20 l 70 60 l S", []Shape{{10, 10, 70, 60}}},
		{"two strokes in one path", "10 10 m 30 40 l 100 10 m 130 40 l S", []Shape{{10, 10, 30, 40}, {100, 10, 130, 40}}},
		{"a filled arrowhead", "50 50 m 55 60 l 60 50 l h f", []Shape{{50, 50, 60, 60}}},
		{"the rounded corners of a box, not its sides",
			"20 10 m 90 10 l 100 10 100 10 100 20 c 100 70 l 100 80 100 80 90 80 c 20 80 l 10 80 10 80 10 70 c 10 20 l 10 10 10 10 20 10 c h S",
			[]Shape{{90, 10, 100, 20}, {90, 70, 100, 80}, {10, 70, 20, 80}, {10, 10, 20, 20}}},
		{"the transformation applies", "2 0 0 2 5 5 cm 10 10 m 20 30 l S", []Shape{{25, 25, 45, 65}}},
		{"what the clipping path leaves", "0 0 50 50 re W n 10 10 m 200 100 l S", []Shape{{10, 10, 50, 50}}},
		{"hidden by the clipping path", "0 0 5 5 re W n 10 10 m 200 100 l S", nil},
		{"a line inside a form", "/Fm Do", []Shape{{0, 500, 30, 540}}},
		{"a path left open by a form does not leak", "10 10 m /Fm Do 200 100 l S", []Shape{{0, 500, 30, 540}}},
	} {
		got := shapes(tc.content)
		ok := len(got) == len(tc.want)
		for i := 0; ok && i < len(got); i++ {
			ok = near(got[i].X0, tc.want[i].X0) && near(got[i].Y0, tc.want[i].Y0) && near(got[i].X1, tc.want[i].X1) && near(got[i].Y1, tc.want[i].Y1)
		}
		if !ok {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}

	// A path with more pieces than are kept does no harm.
	var b strings.Builder
	for i := 0; i < 3*maxPathSegments; i++ {
		fmt.Fprintf(&b, "%d 0 m %d 9 l ", i%500, i%500+7)
	}
	b.WriteString("S")
	if got := shapes(b.String()); len(got) != maxPathSegments {
		t.Errorf("%d shapes from one path, want the %d that are kept", len(got), maxPathSegments)
	}
}

func TestMarkedContentInForms(t *testing.T) {
	fx := newFixture(t, func(b *pdftest.Builder) string {
		form := b.AddStream("<< /Type /XObject /Subtype /Form /BBox [0 0 100 100] >>",
			[]byte("/Span << /MCID 3 >> BDC BT /F1 10 Tf (in) Tj ET EMC"))
		return fmt.Sprintf("/Fm %d 0 R", form)
	})
	// A form numbers its marked content apart from the page: its numbers
	// are not the page's. The page's own number carries into the form.
	glyphs, _ := fx.run("/Fm Do /P << /MCID 7 >> BDC /Fm Do EMC")
	if len(glyphs) != 4 || glyphs[0].MCID != -1 || glyphs[2].MCID != 7 {
		t.Errorf("identifiers: %d glyphs, %d and %d", len(glyphs), glyphs[0].MCID, glyphs[2].MCID)
	}
}

func TestMarkedContentInFormsWithTheirOwnNumbers(t *testing.T) {
	text := func(id int, s string) string {
		return fmt.Sprintf("/P << /MCID %d >> BDC BT /F1 10 Tf (%s) Tj ET EMC ", id, s)
	}
	fx := newFixture(t, func(b *pdftest.Builder) string {
		form := func(more, content string) int {
			return b.AddStream("<< /Type /XObject /Subtype /Form /BBox [0 0 100 100] "+more+" >>", []byte(content))
		}
		// A form with two identifiers of its own. It uses a third that it
		// has not got, and draws a form with none and a form with others.
		own := form("/StructParents 4", text(0, "a")+text(2, "b")+"/Plain Do /Other Do "+text(1, "c"))
		plain := form("", text(0, "p"))
		other := form("/StructParents 5", text(1, "o"))
		wild := form("/StructParents 9", text(0, "w"))
		return fmt.Sprintf("/Own %d 0 R /Plain %d 0 R /Other %d 0 R /Wild %d 0 R", own, plain, other, wild)
	})
	var glyphs []Glyph
	scope := func(key int64) (int, int) {
		switch key {
		case 4:
			return 0, 2
		case 5:
			return 2, 3
		}
		return FormMCID - 1, 2 // more than there is room for
	}
	in := New(fx.f, font.NewCache(fx.f), Sink{Glyph: func(g *Glyph) bool { glyphs = append(glyphs, *g); return true }, Scope: scope})
	in.Run(ctx, []byte(text(1, "x")+"/Own Do /Wild Do "+text(2, "y")+text(FormMCID, "z")), fx.res, Identity)
	want := []struct {
		text string
		mcid int
	}{{"x", 1}, {"a", FormMCID}, {"b", -1}, {"p", -1}, {"o", FormMCID + 3}, {"c", FormMCID + 1}, {"w", -1}, {"y", 2}, {"z", -1}}
	if len(glyphs) != len(want) {
		t.Fatalf("%d glyphs, want %d", len(glyphs), len(want))
	}
	for i, w := range want {
		if glyphs[i].Text != w.text || glyphs[i].MCID != w.mcid {
			t.Errorf("glyph %d = %q with identifier %d, want %q with %d", i, glyphs[i].Text, glyphs[i].MCID, w.text, w.mcid)
		}
	}
}

func TestMarks(t *testing.T) {
	fx := newFixture(t, nil)
	marks := func(content string) []Mark {
		var out []Mark
		in := New(fx.f, font.NewCache(fx.f), Sink{Mark: func(m Mark) { out = append(out, m) }})
		in.Run(ctx, []byte(content), fx.res, Identity)
		return out
	}
	disc := "10 12 m 10 13.1 10.9 14 12 14 c 13.1 14 14 13.1 14 12 c 14 10.9 13.1 10 12 10 c 10.9 10 10 10.9 10 12 c "
	for _, tc := range []struct {
		name, content string
		want          []Mark
	}{
		{"a filled disc", disc + "f", []Mark{{10, 10, 14, 14}}},
		{"a stroked circle", disc + "S", []Mark{{10, 10, 14, 14}}},
		{"a filled square", "10 10 3 3 re f", []Mark{{10, 10, 13, 13}}},
		{"the transformation applies", "2 0 0 2 0 0 cm 10 10 3 3 re f", []Mark{{20, 20, 26, 26}}},
		{"too large", "10 10 20 20 re f", nil},
		{"too small", "10 10 0.5 0.5 re f", nil},
		{"too long for its height", "10 10 9 3 re f", nil},
		{"not painted", "10 10 3 3 re n", nil},
		{"hidden by the clipping path", "0 0 5 5 re W n 10 10 3 3 re f", nil},
	} {
		got := marks(tc.content)
		ok := len(got) == len(tc.want)
		for i := 0; ok && i < len(got); i++ {
			ok = near(got[i].X0, tc.want[i].X0) && near(got[i].Y0, tc.want[i].Y0) && near(got[i].X1, tc.want[i].X1) && near(got[i].Y1, tc.want[i].Y1)
		}
		if !ok {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
