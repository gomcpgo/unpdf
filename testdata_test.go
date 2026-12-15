// Copyright 2026 The unpdf Authors
// SPDX-License-Identifier: Apache-2.0

package unpdf_test

// Tests over the real documents in testdata. testdata/README.md says where
// each came from and what its expected files hold. The expected text and
// tables come from the documents' sources, or were checked against the
// page; none of them is the output of this package or of another
// extractor.

import (
	"context"
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/gomcpgo/unpdf"
)

// difference is a known way in which the package's output differs from
// what the page shows: want is in the expected output, got in what the
// package returns. A test fails when the difference goes away, so that it
// is removed from the list.
type difference struct {
	want, got string
	why       string
}

// knownText lists the known differences in Page.Text, by file.
var knownText = map[string][]difference{
	"generated/invoice": {{
		want: "0.75 kW Includes mounting kit and terminal box 212.00 636.00",
		got:  "0.75 kW 212.00 636.00 Includes mounting kit and terminal box",
		why:  "text is read a line of the page at a time; the second line of the cell is below the figures",
	}},
	"generated/guide": {{
		want: "Fruit Harvest (kg) Trees", got: "Harvest (kg) Fruit Trees",
		why: "headings over two rows of the header stand halfway down them, below the heading over two columns, and text is read a line of the page at a time",
	}},
	"generated/hebrew": {{
		want: "217 A (III),", got: "A (III) 217,",
		why: "a number next to a Latin phrase in right-to-left text keeps its place on the page",
	}},
	"generated/arabic": {{
		want: "217 A (III)", got: "A (III) 217",
		why: "a number next to a Latin phrase in right-to-left text keeps its place on the page",
	}},
}

// knownTables lists the known differences in tables, by file. Cells are
// compared without white space.
var knownTables = map[string][]difference{
	"tables/bea-scb-gdp-2024-t1": {{
		want: "Shareofcurrent-dollarGDP(percent)", got: "ShareofcurrentdollarGDP(percent)",
		why: "a compound broken at its hyphen that the document never writes again loses the hyphen (issue 16)",
	}},
}

func openTestdata(t *testing.T, name, password string) *unpdf.Document {
	t.Helper()
	doc, err := unpdf.OpenFile(context.Background(), filepath.Join("testdata", name), unpdf.Options{Password: password})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	t.Cleanup(func() { doc.Close() })
	return doc
}

// expectKnown compares got with want once the known differences are made
// in want. It fails when a known difference is not in want, or no longer
// in got.
func expectKnown(t *testing.T, name, want, got string, known []difference) {
	t.Helper()
	for _, d := range known {
		if !strings.Contains(want, d.want) {
			t.Errorf("%s: the known difference %q is not in the expected output", name, d.want)
			continue
		}
		if !strings.Contains(got, d.got) {
			t.Errorf("%s: the known difference %q -> %q is gone (%s); remove it from the list", name, d.want, d.got, d.why)
		}
		want = strings.Replace(want, d.want, d.got, 1)
	}
	if got != want {
		t.Errorf("%s: output differs from the expected output\n%s", name, firstDifference(want, got))
	}
}

// firstDifference shows where two texts part, with some context.
func firstDifference(want, got string) string {
	w, g := []rune(want), []rune(got)
	i := 0
	for i < len(w) && i < len(g) && w[i] == g[i] {
		i++
	}
	clip := func(r []rune) string {
		from, to := max(0, i-40), min(len(r), i+40)
		return string(r[from:to])
	}
	return fmt.Sprintf("at %d:\n want …%s…\n  got …%s…", i, clip(w), clip(g))
}

// words returns the words of a text separated by single spaces. Dot
// leaders, which lead the eye and say nothing, are left out: a contents
// page sets them as spaced dots.
func words(text string) string {
	var out []string
	for _, w := range strings.Fields(text) {
		if strings.Trim(w, ".") != "" {
			out = append(out, w)
		}
	}
	return strings.Join(out, " ")
}

// TestKnownText compares the text of the documents generated for testdata
// with the text of their sources, word by word and in order.
func TestKnownText(t *testing.T) {
	ctx := context.Background()
	files, _ := filepath.Glob("testdata/generated/*.txt")
	if len(files) == 0 {
		t.Fatal("no known text in testdata/generated")
	}
	for _, file := range files {
		name := strings.TrimSuffix(strings.TrimPrefix(filepath.ToSlash(file), "testdata/"), ".txt")
		t.Run(filepath.Base(name), func(t *testing.T) {
			want, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			doc := openTestdata(t, name+".pdf", "")
			var got strings.Builder
			for page, err := range doc.Pages(ctx) {
				if err != nil {
					t.Fatal(err)
				}
				text, err := page.Text(ctx)
				if err != nil {
					t.Fatal(err)
				}
				got.WriteString(text + "\n")
			}
			expectKnown(t, name, words(string(want)), words(got.String()), knownText[name])
		})
	}
}

var headingRE = regexp.MustCompile(`(?s)<h([1-6])[^>]*>(.*?)</h[1-6]>`)
var tagRE = regexp.MustCompile(`<[^>]+>`)

// generatedFrom returns the documents generated from an HTML source:
// generated/<name>.pdf, and generated/<name>-<producer>.pdf where the same
// source was made into a PDF by another program as well.
func generatedFrom(src string) []string {
	base := strings.TrimSuffix(filepath.Base(src), ".html")
	files, _ := filepath.Glob(filepath.Join("testdata", "generated", base+"-*.pdf"))
	out := []string{"generated/" + base}
	for _, f := range files {
		out = append(out, strings.TrimSuffix(strings.TrimPrefix(filepath.ToSlash(f), "testdata/"), ".pdf"))
	}
	return out
}

// knownHeadings lists the known differences in the headings of the
// Markdown, by file.
var knownHeadings = map[string][]difference{
	"generated/paper": {{
		want: "## 1 Introduction\n## 2 Method\n### 2.1 Sensors and loggers\n### 2.2 Field layout\n## 3 Calibration\n## 4 Results\n### 4.1 Drift\n### 4.2 How many sensors\n## 5 Conclusion",
		got:  "## Ilse Varga, Dmitri Halloran and Ana Beltrão\n### Field Station for Applied Hydrology\n### Department of Agricultural Measurement\n## March 2026",
		why:  "numbered headings set at body size are found only from an outline (issue 18), and the lines of a title page set large are taken for headings (issue 17)",
	}},
	"generated/paper-word": {{
		want: "## 1 Introduction\n## 2 Method\n### 2.1 Sensors and loggers\n### 2.2 Field layout\n## 3 Calibration\n## 4 Results\n### 4.1 Drift\n### 4.2 How many sensors\n## 5 Conclusion",
		got:  "## Ilse Varga, Dmitri Halloran and Ana Beltrão\n### Field Station for Applied Hydrology Department of Agricultural Measurement\n## March 2026",
		why:  "numbered headings set at body size are found only from an outline (issue 18), and the lines of a title page set large are taken for headings (issue 17)",
	}},
}

// TestKnownHeadings compares the headings of the Markdown of the documents
// generated from HTML with the headings of their sources, text and level.
func TestKnownHeadings(t *testing.T) {
	ctx := context.Background()
	sources, _ := filepath.Glob("testdata/src/*.html")
	if len(sources) == 0 {
		t.Fatal("no HTML sources in testdata/src")
	}
	for _, src := range sources {
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		var want []string
		for _, m := range headingRE.FindAllStringSubmatch(string(data), -1) {
			level, _ := strconv.Atoi(m[1])
			want = append(want, strings.Repeat("#", level)+" "+html.UnescapeString(tagRE.ReplaceAllString(m[2], "")))
		}
		for _, name := range generatedFrom(src) {
			t.Run(filepath.Base(name), func(t *testing.T) {
				doc := openTestdata(t, name+".pdf", "")
				md, err := doc.Markdown(ctx, unpdf.MarkdownOptions{})
				if err != nil {
					t.Fatal(err)
				}
				var got []string
				for _, line := range strings.Split(md, "\n") {
					if strings.HasPrefix(line, "#") {
						got = append(got, line)
					}
				}
				expectKnown(t, name, strings.Join(want, "\n"), strings.Join(got, "\n"), knownHeadings[name])
			})
		}
	}
}

var blockRE = regexp.MustCompile(`(?s)<(p|li)[^>]*>(.*?)</(?:p|li|ul|ol)>|<(?:p|li)[^>]*>(.*?)<(?:ul|ol)`)
var emphasisRE = regexp.MustCompile(`(?s)<(b|strong|i|em)>(.*?)</(?:b|strong|i|em)>`)
var markdownEmphasisRE = regexp.MustCompile(`(\*{1,3})([^*\s](?:[^*]*[^*\s])?)(\*{1,3})`)

// TestKnownEmphasis compares the bold and italic of the Markdown of the
// documents generated from HTML with the b, strong, i and em of their
// paragraphs and list items. A paragraph that is bold or italic throughout
// has no emphasis of its own.
func TestKnownEmphasis(t *testing.T) {
	ctx := context.Background()
	sources, _ := filepath.Glob("testdata/src/*.html")
	for _, src := range sources {
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		var want []string
		for _, m := range blockRE.FindAllStringSubmatch(string(data), -1) {
			block := strings.TrimSpace(m[2] + m[3])
			for _, e := range emphasisRE.FindAllStringSubmatch(block, -1) {
				if e[0] == block {
					continue // the whole paragraph
				}
				mark := "*"
				if e[1] == "b" || e[1] == "strong" {
					mark = "**"
				}
				// b round i, or i round b: the match ends at the inner element.
				if tagRE.FindStringIndex(e[2]) != nil {
					mark = "***"
				}
				want = append(want, mark+strings.Join(strings.Fields(html.UnescapeString(tagRE.ReplaceAllString(e[2], ""))), " ")+mark)
			}
		}
		for _, name := range generatedFrom(src) {
			t.Run(filepath.Base(name), func(t *testing.T) {
				doc := openTestdata(t, name+".pdf", "")
				md, err := doc.Markdown(ctx, unpdf.MarkdownOptions{OmitPageMarkers: true})
				if err != nil {
					t.Fatal(err)
				}
				var got []string
				for _, m := range markdownEmphasisRE.FindAllStringSubmatch(strings.ReplaceAll(md, `\*`, ""), -1) {
					got = append(got, m[0])
				}
				expectKnown(t, name, strings.Join(want, "\n"), strings.Join(got, "\n"), nil)
			})
		}
	}
}

var pageRE = regexp.MustCompile(`^<!-- page (\d+) -->$`)
var headerRE = regexp.MustCompile(`^<!-- header rows: (\d+) -->$`)

// expectedTables reads an expected file: for each page it names, the
// tables that page should give, in order, written out as tableText does.
// testdata/README.md describes the format.
func expectedTables(t *testing.T, path string) map[int]string {
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := map[int]string{}
	page := 0
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		switch m, h := pageRE.FindStringSubmatch(line), headerRE.FindStringSubmatch(line); {
		case m != nil:
			page, _ = strconv.Atoi(m[1])
			out[page] += ""
		case h != nil:
			out[page] += "header rows: " + h[1] + "\n"
		case strings.HasPrefix(line, "|"):
			if row, rule := pipeRow(line); !rule {
				out[page] += row + "\n"
			}
		case line == "" && strings.HasSuffix(out[page], "|\n"):
			out[page] += "\n"
		}
	}
	for p := range out {
		out[p] = strings.TrimRight(out[p], "\n")
	}
	return out
}

// pipeRow returns the cells of a row of a Markdown table without white
// space, separated by "|", and reports whether the row is the rule under
// the header.
func pipeRow(line string) (string, bool) {
	line = strings.TrimSuffix(strings.TrimPrefix(line, "|"), "|")
	var cells []string
	var cur strings.Builder
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '\\' && i+1 < len(line) && line[i+1] == '|':
			cur.WriteByte('|')
			i++
		case line[i] == '|':
			cells = append(cells, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(line[i])
		}
	}
	cells = append(cells, cur.String())
	rule := true
	for i, c := range cells {
		rule = rule && strings.Trim(c, "-: ") == "" && strings.Contains(c, "-")
		cells[i] = strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return -1
			}
			return r
		}, c)
	}
	return "|" + strings.Join(cells, "|") + "|", rule
}

// tableText writes out a table found by the package as expectedTables
// writes out an expected one: its header rows, then its rows as a reader
// of its Markdown sees them, with a row for each level of headings.
func tableText(tb unpdf.Table) string {
	var b strings.Builder
	fmt.Fprintf(&b, "header rows: %d\n", tb.HeaderRows)
	tb.HeaderRows = 0 // a row for each level, not the joined header row
	for _, line := range strings.Split(tb.Markdown(), "\n") {
		if row, rule := pipeRow(strings.TrimSpace(line)); line != "" && !rule {
			b.WriteString(row + "\n")
		}
	}
	return b.String()
}

// TestKnownTables compares the tables found on the pages that each
// expected file names with the tables it gives, cell by cell, with the
// number of header rows. Only tables that Markdown shows as tables count.
func TestKnownTables(t *testing.T) {
	ctx := context.Background()
	files, _ := filepath.Glob("testdata/*/*.md")
	if len(files) == 0 {
		t.Fatal("no expected tables in testdata")
	}
	for _, file := range files {
		name := strings.TrimSuffix(strings.TrimPrefix(filepath.ToSlash(file), "testdata/"), ".md")
		t.Run(name, func(t *testing.T) {
			want := expectedTables(t, file)
			doc := openTestdata(t, name+".pdf", "")
			for n, w := range want {
				page, err := doc.Page(ctx, n)
				if err != nil {
					t.Fatal(err)
				}
				tables, err := page.Tables(ctx)
				if err != nil {
					t.Fatal(err)
				}
				var got []string
				for _, tb := range tables {
					if tb.Confidence >= unpdf.DefaultTableConfidence {
						got = append(got, tableText(tb))
					}
				}
				expectKnown(t, fmt.Sprintf("%s page %d", name, n), w, strings.TrimRight(strings.Join(got, "\n"), "\n"), knownTables[name])
			}
		})
	}
}

// TestEncryptedFiles opens files encrypted by other writers than this
// package's own test builder.
func TestEncryptedFiles(t *testing.T) {
	ctx := context.Background()
	text := func(t *testing.T, doc *unpdf.Document) string {
		t.Helper()
		page, err := doc.Page(ctx, 1)
		if err != nil {
			t.Fatal(err)
		}
		s, err := page.Text(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(s)
	}

	empty, _ := filepath.Glob("testdata/encrypted/empty-pw-*.pdf")
	protected, _ := filepath.Glob("testdata/encrypted/gopdf-*.pdf")
	if len(empty) != 4 || len(protected) != 9 {
		t.Fatalf("found %d files with an empty password and %d with one, want 4 and 9", len(empty), len(protected))
	}
	for _, file := range empty {
		name := strings.TrimPrefix(filepath.ToSlash(file), "testdata/")
		t.Run(filepath.Base(file), func(t *testing.T) {
			doc := openTestdata(t, name, "")
			if !doc.Info().Encrypted {
				t.Error("Info().Encrypted is false")
			}
			if got := text(t, doc); got != "Encrypted Hello" {
				t.Errorf("text %q, want %q", got, "Encrypted Hello")
			}
		})
	}
	for _, file := range protected {
		name := strings.TrimPrefix(filepath.ToSlash(file), "testdata/")
		t.Run(filepath.Base(file), func(t *testing.T) {
			if _, err := unpdf.OpenFile(ctx, file, unpdf.Options{}); !errors.Is(err, unpdf.ErrPasswordRequired) || errors.Is(err, unpdf.ErrWrongPassword) {
				t.Errorf("no password: got %v, want ErrPasswordRequired", err)
			}
			if _, err := unpdf.OpenFile(ctx, file, unpdf.Options{Password: "wrong-password"}); !errors.Is(err, unpdf.ErrWrongPassword) {
				t.Errorf("wrong password: got %v, want ErrWrongPassword", err)
			}
			for _, pw := range []string{"user-secret", "owner-secret"} {
				doc := openTestdata(t, name, pw)
				if got := text(t, doc); got != "GoPDF owner password fixture" {
					t.Errorf("%s: text %q", pw, got)
				}
				// The producer is a string in the information dictionary,
				// so it is decrypted too.
				if p := doc.Info().Producer; !strings.Contains(p, "Ghostscript") {
					t.Errorf("%s: producer %q, want Ghostscript", pw, p)
				}
			}
		})
	}
}

// TestEveryDocument runs every part of the package over every document in
// testdata, and expects no error.
func TestEveryDocument(t *testing.T) {
	ctx := context.Background()
	var files []string
	for _, pattern := range []string{"testdata/*.pdf", "testdata/*/*.pdf"} {
		found, _ := filepath.Glob(pattern)
		files = append(files, found...)
	}
	if len(files) != 29 {
		t.Fatalf("found %d documents, want 29", len(files))
	}
	for _, file := range files {
		name := strings.TrimPrefix(filepath.ToSlash(file), "testdata/")
		t.Run(name, func(t *testing.T) {
			password := ""
			if strings.Contains(name, "gopdf-") {
				password = "user-secret"
			}
			doc := openTestdata(t, name, password)
			if _, err := doc.Markdown(ctx, unpdf.MarkdownOptions{}); err != nil {
				t.Errorf("Markdown: %v", err)
			}
			if _, err := doc.Outline(ctx); err != nil {
				t.Errorf("Outline: %v", err)
			}
			if _, err := doc.FormFields(ctx); err != nil {
				t.Errorf("FormFields: %v", err)
			}
			for page, err := range doc.Pages(ctx) {
				if err != nil {
					t.Fatal(err)
				}
				if _, err := page.Blocks(ctx); err != nil {
					t.Errorf("page %d: Blocks: %v", page.Number, err)
				}
				if _, err := page.Tables(ctx); err != nil {
					t.Errorf("page %d: Tables: %v", page.Number, err)
				}
				if _, err := page.Links(ctx); err != nil {
					t.Errorf("page %d: Links: %v", page.Number, err)
				}
				if _, err := page.Annotations(ctx); err != nil {
					t.Errorf("page %d: Annotations: %v", page.Number, err)
				}
				images, err := page.Images(ctx, unpdf.ImageOptions{IncludeSmall: true, IncludeRepeated: true})
				if err != nil {
					t.Errorf("page %d: Images: %v", page.Number, err)
				}
				for i := range images {
					if _, err := images[i].Extract(ctx); err != nil {
						var unsupported *unpdf.UnsupportedError
						if !errors.As(err, &unsupported) {
							t.Errorf("page %d: image %d: %v", page.Number, i+1, err)
						}
					}
				}
			}
		})
	}
}
