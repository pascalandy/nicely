---
name: xlsx2csv
description: Convert Excel XLSX worksheets to CSV or TSV, select sheets, format dates and numbers, expand merges or include hyperlinks.
---

Use `xlsx2csv convert` for local workbooks. It needs no account or payment.
The default is the first sheet. Choose all sheets for a single stream with numbered separator lines. Filters match from the start of a name.
Use the dry run to check the byte count and review_cells. This counts selected cells with numbers, formulas, errors or rich text. Check their display against Excel, especially long numbers, percentages, dates, durations and formulas without saved values. The converter does not calculate formulas.
Keep untrusted CSV out of applications that execute formulas. Conversion accepts up to 64 MiB of input or CSV and 128 MiB of expanded workbook data.
