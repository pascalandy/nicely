---
name: xlsx2csv
description: Convert Excel XLSX worksheets to CSV or TSV, select sheets, format dates and numbers, expand merges or include hyperlinks.
---

Use `xlsx2csv convert` for local workbooks. It needs no account or payment.
The first sheet is the default. Use all sheets for a stream with numbered separators. Include and exclude expressions use Go regular expressions anchored at the start of the sheet name.
Use a dry run to see the byte count and the number of source rows with cells. Sheet numbers include chart sheets. An empty or chart sheet has a separator in an all-sheet export. Selecting it alone gives XLSX2CSV_SHEET_EMPTY.
Hidden rows are omitted and counted unless requested. Merge expansion copies the top-left value only into cells present in the workbook XML. Excel can omit the other cells of a merged range entirely.

Check rounded_numbers, wrapped_durations, uncached_formulas and changed_cells. The examples list gives up to five references per category. The converter does not calculate formulas. An elapsed time of 24 hours or more can wrap to a clock time. Explicit number formatting can round by request. Ordinary date formatting is not an exact date round-trip check. A literal _x000D_ can remain in the text. Inspect changed cells against the workbook.
Keep untrusted CSV out of applications that execute formulas. Conversion accepts up to 64 MiB of input or CSV and 128 MiB of expanded workbook data.
