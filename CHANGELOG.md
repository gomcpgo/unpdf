# Changelog

All notable changes to this package are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[semantic versioning](https://semver.org/). Until 1.0 the exported API may
still change in a minor version; each such change is listed here.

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
