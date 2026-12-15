# Changelog

All notable changes to this package are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[semantic versioning](https://semver.org/). Until 1.0 the exported API may
still change in a minor version; each such change is listed here.

## [Unreleased]

### Added

- `Image.Alt`: the description that a tagged document gives of the figure an
  image is part of, its alternative text (#9).
- Markdown writes the description of a figure where the figure stands in
  reading order, as a picture with alternative text and no file:
  `![A chart of sales by region]()`. A figure drawn with lines, which has
  no image, is described too. A description that only repeats the figure's
  own text is left out, and so is that of a figure made of images too small
  to be pictures (#9).
- Markdown writes bold and italic: a run of words set in bold or italic where
  the rest of its paragraph or list item is not becomes `**bold**` or
  `*italic*`. A paragraph bold or italic throughout, a heading and a table
  cell get none. `MarkdownOptions.OmitEmphasis`, and `-no-emphasis` on the
  command line, turn it off. Asterisks in the text, and underscores at the
  start or end of a word, are escaped (#19).
- Without tags, a numbered heading set at body size and weight, "2.1 Results"
  on a line of its own, is a heading when the document has a section number
  next to its own, such as "2" or "2.2". Its level is the depth of its number,
  one lower where the document has a title set larger. Numbers one after
  another with nothing between are a list, and a line that ends with a page
  number or starts with a label and a colon is not a heading (#18).
- Without tags, a list whose bullets are drawn as small discs or squares, as
  web browsers print them, is a list: a line with such a mark just before its
  first word, level with its text, is an item, where the same mark stands at
  the same distance before another line of the page. Its `Marker` is empty
  (#66).
- A lone "o" or "§" at the start of a line, set apart from the next word by a
  tab or by its font, is a bullet: Word sets the items of a second level
  with an "o" in Courier New. Untagged, those items ran into the line of their
  parent; tagged, they kept the "o" in their text (#67).
- In a tagged document, the `/ActualText` of a structure element replaces the
  text of everything the element owns, as it did for marked content in the
  page: the first glyph carries the text and the others none. Some programs
  mark the hyphen at the end of a broken line this way as a soft hyphen,
  which says for certain that the word goes on. Text that could not be told
  (U+FFFD), text that is only a line break, and the `/ActualText` of a
  figure, which is its description, are left alone (#65).

### Changed

- A word whose glyphs are not all in one style, such as "(Malus)" with the
  name in italic, takes `Bold` and `Italic` from most of its letters. It
  took them from its largest glyph, which is most often its first (#19).
- Tables read from structure tags report the columns a cell covers where the
  tags leave `ColSpan` out: a heading that stands over several columns, or
  is centred on the columns its row leaves free, has its `ColSpan`, and
  Markdown says it over each of those columns (#7).
- A title tagged as a cell in the middle of a table's first row is text
  above the table, not a row of it (#7).
- A cell of a tagged table whose text is set sideways is part of the table.
  It was left out, and Markdown gave its text beside the table (#7).
- Where the last header row that the tags name holds the heading of a group
  of columns, the rows under it that name those columns are header rows
  too (#7).
- Text drawn by a form XObject that numbers its marked content apart from
  the page's, with a `/StructParents` entry of its own, is read by its
  tags. It counted as untagged text, and a page with much of it was laid
  out from its geometry and not from the structure tree (#9).
- A heading that the structure tree names and the page has no text for,
  such as a title drawn as a picture, no longer counts as a sign that the
  document tags its headings, which stops untagged text from being made a
  heading for its size or weight (#9).

### Fixed

- A soft hyphen at the end of a line joins the word to the next line only
  where the next line goes on as a word does, with a lower-case letter or a
  capital after a capital. Where it does not, the next line in reading order
  is not where the word went on, and the hyphen is printed as "-". It was
  dropped and the two lines run together (#65).
- An arrow in text set sideways or upside down points the way it points on the
  page: "←" in a line that runs up the page is "↓". Letters are read in the
  text's own direction, but an arrow is a direction (#64).
- On the first page of a document without tags, the lines of a title page
  set large or bold, such as the names of the authors, their affiliations
  and a date, are no longer headings: a centred heading found by its looks,
  other than the page's largest, with no body text under it before the next
  heading, is a paragraph (#17).

## [0.1.0] - 2026-12-02

The first tagged version. It needs Go 1.25 or later, and nothing outside the
standard library.

### Reading PDF files

- Classic cross-reference tables, cross-reference streams, object streams,
  hybrid files and incremental updates.
- Repair of damaged files by scanning for objects, with warnings that say so.
- The standard security handler: RC4 of 40 to 128 bits, AES-128 and AES-256,
  revisions 2 to 6. Files with an empty user password open without asking.
- Metadata from the information dictionary and from XMP.
- Limits on memory, objects, nesting, stream sizes, glyphs and image pixels,
  for untrusted input. Malformed input gives an error or a warning, never a
  panic.

### Text and structure

- Text in reading order, as plain text (`Page.Text`) or as blocks of lines of
  words with their boxes, fonts and sizes (`Page.Blocks`).
- Markdown for a document or a range of pages (`Document.Markdown`,
  `Document.WriteMarkdown`), with headings, lists, tables and links, running
  heads and page numbers left out, and a marker before each page.
- Columns, right-to-left scripts, rotated text, words hyphenated at a line
  end, dot leaders, running heads and page numbers, scanned pages.
- Tagged PDFs read through their structure tree.
- Tables from tags, from ruling lines and from aligned text, each with how
  it was found and a confidence (`Page.Tables`).
- The outline, links, comments and form fields.

### Images

- The images of each page with their place and size (`Page.Images`), and
  their bytes (`Image.Extract`): JPEG as stored, JPEG 2000, JBIG2 and CCITT as
  stored, everything else converted to PNG with masks as alpha.

### For those who used `main` before this version

- `ImageOptions.Small` and `ImageOptions.Repeated` are now `IncludeSmall`
  and `IncludeRepeated`; `MarkdownOptions.Furniture` is `IncludeFurniture`.
- `Table.Method` is a `TableMethod` and `Warning.Code` a `WarningCode`. The
  constants keep their names and values.
- The owner password of an RC4 file with a key shorter than 128 bits is
  accepted when the file was written as Ghostscript writes it.

What does not work yet is listed in the README.

[0.1.0]: https://github.com/gomcpgo/unpdf/releases/tag/v0.1.0
