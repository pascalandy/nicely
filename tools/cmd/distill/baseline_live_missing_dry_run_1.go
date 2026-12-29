package main

const baselineLiveMissingDryRun1 = `autoeditor cache clear
autoeditor clip-sequence
autoeditor edit
autoeditor edit-url
autoeditor export
autoeditor whisper write
editly compose
editly render
exiftool copy
exiftool create
exiftool database
exiftool dump
exiftool extract
exiftool geotag
exiftool import
exiftool plot
exiftool rename
exiftool restore
exiftool shift
exiftool sidecar
exiftool strip
ffmpeg attachment add
ffmpeg attachment extract
ffmpeg attachment extract-all
ffmpeg audio convert
ffmpeg audio extract
ffmpeg audio strip
ffmpeg capture
ffmpeg concat
ffmpeg convert
ffmpeg filter
ffmpeg generate
ffmpeg metadata set
ffmpeg mux
ffmpeg remux
ffmpeg sdp
ffmpeg subtitle add
ffmpeg subtitle extract
ffmpeg subtitle strip
ffmpeg trim
ffmpeg video frames
ffmpeg video from-images
ffmpeg video gif
ffmpeg video scale
ffmpeg video two-pass
gphoto2 folder delete
handbrake encode
handbrake preset write
handbrake queue run
miller altkv
miller bar
miller bootstrap
miller bootstrap-ci
miller case
miller clean-whitespace
miller count
miller count-distinct
miller count-similar
miller cut
miller decimate
miller describe
miller fill-down
miller fill-empty
miller filter
miller flatten
miller format-values
miller fraction
miller gap
miller grep
miller group-by
miller group-like
miller gsub
miller having-fields
miller head
miller histogram
miller join
miller json-parse
miller json-stringify
miller label
miller latin1-to-utf8
miller least-frequent
miller lecat
miller merge-fields
miller most-frequent
miller nest
miller nothing
miller put
miller rank
miller regularize
miller remove-empty-columns
miller rename
miller reorder
miller repeat
miller reshape
miller sample
miller sec2gmt
miller sec2gmtdate
miller seqgen
miller shuffle
miller skip-trivial-records
miller sort
miller sort-within-records
miller sparkline
miller sparsify
miller ssub
miller stats1
miller stats2
miller step
miller sub
miller summary
miller surv
miller tac
miller tail
miller template
miller top
miller unflatten
miller unhex
miller uniq
miller unspace
miller unsparsify
miller utf8-to-latin1
mpv audio extract
mpv encode
mpv frame extract
mpv play
mpv stats
mpv stream dump
mpv stream record
pdftk attach
pdftk background
pdftk burst
pdftk cat
pdftk decrypt
pdftk encrypt
pdftk export-info
pdftk fill-form
pdftk generate-fdf
pdftk rotate
pdftk shuffle
pdftk stamp
pdftk unpack
pdftk update-info
qpdf attachment add
qpdf attachment copy
qpdf attachment export
qpdf attachment remove
qpdf copy-encryption
qpdf decrypt
qpdf encrypt
qpdf form flatten-annotations
qpdf form generate-appearances
qpdf form remove
qpdf json create
qpdf json update
qpdf json write
qpdf linearize
qpdf metadata remove
qpdf optimize-images
qpdf page overlay
qpdf page remove-labels
qpdf page rotate
qpdf page select
qpdf page set-labels
qpdf page split
qpdf page underlay
qpdf remove-restrictions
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
subliminal cache clear
subliminal download
taskwarrior annotate
taskwarrior append
taskwarrior config set
taskwarrior config unset
taskwarrior context define
taskwarrior context delete
taskwarrior context none
taskwarrior context use
taskwarrior delete
taskwarrior denotate
taskwarrior duplicate
taskwarrior import-v2
taskwarrior log
taskwarrior prepend
taskwarrior purge
taskwarrior start
taskwarrior stop
taskwarrior undo
tesseract alto
tesseract hocr
tesseract pdf
tesseract tsv
uv python uninstall
`
