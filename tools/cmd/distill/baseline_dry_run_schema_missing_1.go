package main

const baselineDryRunSchemaMissing1 = `libreoffice convert
qsv apply calcconv
qsv apply dynfmt
qsv apply emptyreplace
qsv apply operations
qsv behead
qsv blake3 hash
qsv cache add
qsv cache clear
qsv cache fetch
qsv cache list
qsv cache policy
qsv cache prune
qsv cache ttl
qsv cat columns
qsv cat rows
qsv cat rowskey
qsv clean
qsv datefmt
qsv dedup
qsv denull apply
qsv describegpt flush
qsv describegpt forget
qsv describegpt prepare
qsv describegpt process
qsv diff
qsv edit
qsv enum
qsv excel
qsv exclude
qsv explode
qsv extdedup
qsv extsort
qsv fill
qsv fixedwidth
qsv fixlengths
qsv fmt
qsv foreach
qsv foreach plan
qsv geocache clear
qsv geocache prune
qsv geoconvert
qsv implode
qsv index
qsv input
qsv join
qsv join cross
qsv joinp
qsv joinp asof
qsv joinp cross
qsv joinp where
qsv json
qsv jsonl
qsv luau filter
qsv luau map
qsv moarstats
qsv moarstats bivariate
qsv partition
qsv pivotp
qsv pivotp group
qsv profile
qsv pseudo
qsv readstat
qsv rename
qsv replace
qsv reverse
qsv safenames rename
qsv sample
qsv schema json
qsv schema polars
qsv search
qsv searchset
qsv select
qsv snappy compress
qsv snappy decompress
qsv sort
qsv split
qsv sqlp export
qsv synthesize
qsv synthesize fit
qsv synthesize model
qsv table
qsv template
qsv template files
qsv timebucketp
qsv timebucketp rolling
qsv to datapackage
qsv to ods
qsv to parquet
qsv to postgresdump
qsv to sqlite
qsv to sqlitedump
qsv to xlsx
qsv tojsonl
qsv transpose
qsv transpose long
qsv validate split
qsv viz bar
qsv viz barpolar
qsv viz box
qsv viz candlestick
qsv viz choropleth
qsv viz contour
qsv viz funnel
qsv viz geo
qsv viz heatmap
qsv viz histogram
qsv viz icicle
qsv viz line
qsv viz map
qsv viz ohlc
qsv viz parcats
qsv viz parcoords
qsv viz pie
qsv viz radar
qsv viz sankey
qsv viz scatter
qsv viz scatter3d
qsv viz smart
qsv viz splom
qsv viz sunburst
qsv viz ternary
qsv viz treemap
qsv viz violin
qsv writestat
`
