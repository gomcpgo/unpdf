// Copyright 2026 The unpdf Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"math"
	"unicode"
	"unicode/utf8"
)

// standUp finds text written down the page in a horizontal font, and turns
// its glyphs into the glyphs of vertical writing.
//
// Chinese and Japanese are written in columns, read down the page and from
// right to left. A document sets them so either with a vertical font, whose
// glyphs come here running down the page already, or with an ordinary
// horizontal font, each character placed upright by itself under the one
// before it. Nothing in the second kind says which way it reads. Laid out
// as it stands, every character is a word, and the words are put into lines
// across the page, cutting through the columns.
//
// What gives it away is the drawing order. The characters are drawn down
// each column, every one right under the one before it, where text across
// the page is drawn along the line. A run of such characters is a column
// when three of them in a row stand with no space between, or when it goes
// on with glyphs of a vertical font, as when only the punctuation is set
// in one. Within the run, a character may stand an em below the one before:
// the space after the number of an item. A run's glyphs are given the direction, origin and advance a
// vertical font would have given them, and are laid out with the rest of
// the vertical text.
//
// The glyphs are returned as they came when there is no such run, and
// otherwise in a new slice.
func standUp(glyphs []Glyph) []Glyph {
	var (
		out        []Glyph
		start      = -1 // the first glyph of the current run
		prev       cell // the last glyph of the run
		horizontal int  // glyphs of the run set in a horizontal font
		n          int  // glyphs in the run
		streak     int  // glyphs set solid, each right under the one before, ending with prev
		solid      int  // the longest such streak of the run
	)
	flush := func(next int) {
		if start < 0 || horizontal == 0 || (n == horizontal && solid < 3) {
			return
		}
		if out == nil {
			out = append([]Glyph(nil), glyphs...)
		}
		for i := start; i < next; i++ {
			g := &out[i]
			if g.Size <= 0 || direction(g.UX, g.UY) != 0 {
				continue
			}
			// A vertical font's glyph has its origin at the middle of the
			// top of its cell and advances down by the height of a line.
			g.X += g.Advance / 2
			g.Y -= ascent * g.Size
			g.UX, g.UY = 0, 1
			g.Advance = g.Size
		}
	}
	for i := range glyphs {
		g := &glyphs[i]
		if g.Size <= 0 || g.Text == "" {
			// A glyph that draws nothing, or one of a cluster: it neither
			// ends a run nor goes on with it.
			continue
		}
		c, ok := cellOf(g)
		if ok && start >= 0 {
			if under, touches := below(prev, c); under {
				prev, n = c, n+1
				if c.horizontal {
					horizontal++
				}
				streak++
				if !touches {
					streak = 1
				}
				solid = max(solid, streak)
				continue
			}
		}
		flush(i)
		start, n, horizontal = -1, 0, 0
		if ok {
			start, prev, n, streak, solid = i, c, 1, 1, 1
			if c.horizontal {
				horizontal = 1
			}
		}
	}
	flush(len(glyphs))
	if out == nil {
		return glyphs
	}
	return out
}

// cell is where a glyph that may belong to a column stands: the middle of
// the column, and the top and bottom of the glyph within it.
type cell struct {
	mid, top, bottom, size float64
	horizontal             bool
}

// cellOf places a glyph that can belong to a column: one written down the
// page, or a single character of a script written that way, set upright.
func cellOf(g *Glyph) (cell, bool) {
	switch direction(g.UX, g.UY) {
	case 90:
		return cell{mid: g.X, top: g.Y, bottom: g.Y + math.Max(g.Advance, 0), size: g.Size}, true
	case 0:
		r, size := utf8.DecodeRuneInString(g.Text)
		if size != len(g.Text) || !upright(r) {
			return cell{}, false
		}
		return cell{
			mid: g.X + g.Advance/2, top: g.Y - ascent*g.Size, bottom: g.Y + descent*g.Size,
			size: g.Size, horizontal: true,
		}, true
	}
	return cell{}, false
}

// below reports whether c stands under p in the same column: the same
// middle, the same size, and its top further down than p's but no more than
// an em below p's bottom. touching reports that there is no space between
// them. Punctuation in a vertical font often takes half the height it
// advances by, and the glyph after it then overlaps its cell.
func below(p, c cell) (under, touching bool) {
	size := math.Max(p.size, c.size)
	under = math.Abs(c.mid-p.mid) <= 0.25*size &&
		math.Abs(c.size-p.size) <= 0.2*size &&
		c.top >= p.top+0.3*size &&
		c.top <= p.bottom+1.25*size
	return under, under && c.top <= p.bottom+0.25*size
}

// upright reports a character of a script that is written down the page
// with its characters upright: Chinese characters, kana and hangul, and the
// punctuation and full-width forms set with them.
func upright(r rune) bool {
	if r < 0x1100 {
		return false
	}
	return r >= 0x3000 && r <= 0x303F || r >= 0xFF00 && r <= 0xFFEF ||
		unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}
