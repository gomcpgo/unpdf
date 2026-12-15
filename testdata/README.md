# Test data

Every file here may be redistributed. Each group below says where its files
came from and under what terms. Files with other structures (encryption,
incremental updates, damage) are built in memory by `internal/pdftest`;
the files here are real output of other programs, which a builder of our
own cannot stand in for.

No expected output here comes from this package or from another extractor.
The expected text and tables of the generated files come from their sources;
those of the government tables were checked against the page.

## Built for this repository

| File | What it is | Source |
|---|---|---|
| `classic.pdf` | Two pages, PDF 1.4, classic cross-reference table, no object streams | `src/classic.tex`, built with pdfTeX |
| `compressed.pdf` | Three pages, PDF 1.5, cross-reference stream and object streams | `src/compressed.tex`, built with pdfTeX |
| `generated/report.pdf` | Two pages: headings at three levels, lists, a ruled table and one without rules, a link, a section in two columns with hyphenation; tagged | `src/report.html`, printed by headless Chrome |
| `generated/invoice.pdf` | An invoice: a table of items with a cell of two lines, a table of totals without rules; tagged | `src/invoice.html`, printed by headless Chrome |
| `generated/hebrew.pdf` | Hebrew, right to left, with numbers and English words inside; tagged | `src/hebrew.html`, printed by headless Chrome |
| `generated/arabic.pdf` | Arabic, right to left, with numbers and English words inside; tagged | `src/arabic.html`, printed by headless Chrome |
| `generated/xelatex-unicode.pdf` | Two pages: accented Latin, Greek, Cyrillic, ligatures, symbols, a contents page, a ruled table, an outline | `src/xelatex-unicode.tex`, built twice with XeLaTeX |
| `generated/guide.pdf` | Three pages: headings at four sizes, bold and italic inside paragraphs, a paragraph bold throughout and one italic throughout, lists three deep with bullets drawn as shapes and with numbers, a ruled table with a group heading; untagged, no outline | `src/guide.html`, printed by headless Chrome on Windows |
| `generated/paper.pdf` | Three pages: a title page, numbered section headings set at body size, two columns, a figure with a caption, notes; untagged, no outline | `src/paper.html`, printed by headless Chrome on Windows |
| `generated/paper-word.pdf` | The same paper exported by Word, in one column; untagged, no outline | `src/paper.html`, opened in Microsoft Word and exported as PDF |

The fonts embedded in these files are subsets: Computer Modern (SIL Open Font
License) in the pdfTeX files, and fonts installed with macOS (Georgia,
Helvetica, Arial, Arial Hebrew, Geeza Pro, Times New Roman, Helvetica Neue) in
the others, embedded as in any document printed to PDF. The files made on
Windows embed subsets of Georgia; `paper-word.pdf` also names Arial without
embedding it. The Hebrew and Arabic
pages quote articles 1 and 3 of the Universal Declaration of Human Rights in
the translations published by the United Nations, which may be freely
reproduced.

The Chrome files were made with

```sh
chrome --headless=new --no-pdf-header-footer --print-to-pdf=report.pdf src/report.html
```

except `guide.pdf` and `paper.pdf`, which were printed through the DevTools
protocol (`Page.printToPDF` with `generateTaggedPDF` false), so that they have
no tags: their headings and lists have to be found from the page. `paper-word.pdf`
was exported with `ExportAsFixedFormat`, no structure tags and no bookmarks.

For each file in `generated/` there are:

- `<name>.txt`, its text as the page shows it, taken from the source: a line
  for each heading, paragraph, list item and table row. `TestKnownText`
  compares it with `Page.Text` word by word, leaving out dot leaders.
- `<name>.md`, the tables on each page, in the format below, taken from the
  source. For the HTML files the header rows are the rows of `<th>` cells.

`TestKnownHeadings` also compares the headings of the Markdown with the
`<h1>` to `<h6>` of the HTML sources, and `TestKnownEmphasis` its bold and
italic with the `<b>`, `<strong>`, `<i>` and `<em>` inside their paragraphs and
list items. Each covers `generated/<name>.pdf` and any `generated/<name>-*.pdf`
made from `src/<name>.html` by another program.

## US government tables

Single pages of US government publications. As works of the US government
they are in the public domain (17 U.S.C. § 105). They were taken unmodified
from the test corpus of [GoPDF](https://github.com/Detective-XH/GoPDF)
(`testdata/corpus/tables/`, tag v0.8.7), which made the excerpts.

| File | What it is |
|---|---|
| `tables/bea-scb-gdp-2024-t1.pdf` | BEA, *Survey of Current Business*, April 2025, "GDP and the Economy", table 1. Rules round the header and the columns only; three levels of headings; a row label of two lines. |
| `tables/eia-aer-t3-1-2011.pdf` | EIA, *Annual Energy Review 2011*, table 3.1. A rule under the header only; groups of columns; a merged heading set on the lower line. |
| `tables/erp-2024-tb1-gdp-pctchg.pdf` | *Economic Report of the President 2024*, table B-1. Four levels of headings, thirteen columns, dot leaders for missing figures. |
| `tables/hhs-aspe-vsl-2024.pdf` | HHS ASPE, "Standard Values for Regulatory Analysis, 2024", table 1. A plain ruled grid in a tagged document. |
| `tables/irs-soi-inpre-t1-2022.pdf` | IRS, *SOI Bulletin*, spring 2024, table 1. Headings that name groups of rows between the rows of figures. |
| `tables/nass-cropan-2024-planted-harvested.pdf` | USDA NASS, *Crop Production 2024 Summary*, "Principal Crops Area Planted and Harvested". Row labels outside the ruled columns, with dot leaders. |

`tables/<name>.md` holds each file's expected tables. They were drafted from
the tables found, then read against the page and corrected where the page
says otherwise; a second, independent reading of the text was used to find the
rows to read again.

## Encrypted files from other writers

Small files encrypted by other programs, so that decryption is checked
against more than our own test builder. `TestEncryptedFiles` opens them.

| Files | Source | Passwords |
|---|---|---|
| `encrypted/gopdf-*.pdf` | `testdata/encrypted/` of [GoPDF](https://github.com/Detective-XH/GoPDF), tag v0.8.7, written by Ghostscript: RC4 revisions 2 to 4 (40 and 128 bits), AES-128, AES-256 revisions 5 and 6, two with metadata left unencrypted. BSD 3-Clause. | user `user-secret`, owner `owner-secret` |
| `encrypted/empty-pw-*.pdf` | `pdf/testdata/*-nouser.pdf` of [razvandimescu/gopdf](https://github.com/razvandimescu/gopdf): RC4 40 and 128 bits, AES-128, AES-256. MIT. | empty user password |

Their licences are reproduced in `../NOTICE`.

## The format of expected tables

A file holds, for each page it names with `<!-- page N -->`, the tables that
page should give, in order, as pipe tables. Pages that are not named are not
checked, and a page named with no table after it should give none. Only the
tables that Markdown shows as tables count, those with a confidence of at
least `DefaultTableConfidence`.

- Each table has a comment before it, `<!-- header rows: N -->`, with the
  number of its rows, from the top, that are headings. A pipe table can mark
  only its first row as the header, so the number has a place of its own.
- A header that runs over several levels has one row for each level, as on
  the page.
- A cell merged across columns has its text in the first of them, and the rest
  are empty. A cell merged down several rows has its text in the row whose line
  of text it stands on.
- The lines of a cell are joined with a space. Dot leaders are not text.
  Footnote marks stay where the page has them, as plain characters ("GDP1").
- A title above a table and notes below it are not rows.
- Cells are compared without white space.

Where the package is known to differ from an expected file, the test lists the
difference with its reason, and fails once it goes away.
