package main

const baselineLiveMissingOverwrite1 = `atomicparsley clean
atomicparsley clear
atomicparsley clear-art
atomicparsley compact
atomicparsley delete
atomicparsley dump
atomicparsley embed
atomicparsley extract-art
atomicparsley extract-file
atomicparsley extract-files
atomicparsley extract-picture
atomicparsley ipod
atomicparsley remove
atomicparsley set
atomicparsley set-3gp
atomicparsley set-id3
atomicparsley set-iso
atool create-each
autoeditor cache clear
autoeditor clip-sequence
autoeditor edit
autoeditor edit-url
autoeditor export
autoeditor whisper write
avifenc grid
avifenc layered
avifenc progressive
csvkit any
csvkit asv
csvkit bom
csvkit columns
csvkit convert
csvkit create
csvkit cut
csvkit delimit
csvkit dialect
csvkit drop
csvkit exclude
csvkit export
csvkit fill
csvkit filter
csvkit fixed
csvkit format
csvkit from-geojson
csvkit from-key
csvkit geojson
csvkit group
csvkit groups
csvkit headerless
csvkit insert
csvkit join
csvkit json
csvkit keyed
csvkit left
csvkit look
csvkit match-file
csvkit merge
csvkit ndjson
csvkit normalize
csvkit number
csvkit omit
csvkit outer
csvkit parallel
csvkit query
csvkit regex
csvkit report
csvkit reverse
csvkit right
csvkit schema
csvkit sheet
csvkit sheets
csvkit sort
csvkit stack
csvkit stats
csvkit stream
csvkit trim
csvkit workbook
daff diff
daff html
daff merge
daff patch
daff render
daff trim
ddrescue copy-within
ddrescue simulate
duplicity cleanup
duplicity expire
duplicity prune
duplicity trim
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
ffmpegnormalize album
ffmpegnormalize peak
ffmpegnormalize preset
ffmpegnormalize replaygain
ffmpegnormalize rms
flac analyze
flac decode
gdal driver rpftoc create
ghostscript extract-text
ghostscript rewrite-pdf
gifsicle app-extension
gifsicle append
gifsicle background
gifsicle colormap
gifsicle colors
gifsicle comment
gifsicle crop
gifsicle delay
gifsicle delete
gifsicle disposal
gifsicle explode
gifsicle extension
gifsicle flip
gifsicle insert
gifsicle interlace
gifsicle loop
gifsicle name
gifsicle optimize
gifsicle palette
gifsicle position
gifsicle recolor
gifsicle replace
gifsicle resize
gifsicle rotate
gifsicle screen
gifsicle select
gifsicle strip
gifsicle transparent
gifsicle unoptimize
go build
go clean
go clean-build-cache
go clean-fuzz-cache
go clean-installed
go clean-module-cache
go clean-test-cache
go env-set
go env-unset
go fix
go fmt
go generate
go get
go get-tool
go get-upgrade
go install
go mod-download
go mod-edit
go mod-edit-dropexclude
go mod-edit-dropgodebug
go mod-edit-dropignore
go mod-edit-dropreplace
go mod-edit-droprequire
go mod-edit-dropretract
go mod-edit-droptool
go mod-edit-exclude
go mod-edit-format
go mod-edit-go
go mod-edit-godebug
go mod-edit-ignore
go mod-edit-module
go mod-edit-replace
go mod-edit-require
go mod-edit-retract
go mod-edit-tool
go mod-edit-toolchain
go mod-init
go mod-tidy
go mod-vendor
go run
go telemetry-local
go telemetry-off
go telemetry-on
go test
go test-benchmark
go test-compile
go test-coverage
go test-fuzz
go test-list
go vet
go work-edit
go work-edit-dropgodebug
go work-edit-dropreplace
go work-edit-dropuse
go work-edit-format
go work-edit-go
go work-edit-godebug
go work-edit-replace
go work-edit-toolchain
go work-edit-use
go work-init
go work-sync
go work-use
go work-vendor
gphoto2 file delete
gphoto2 folder delete
gpsbabel filter
gpsbabel last-position
gpsbabel merge
gpsbabel tag-photo
gzip decompress
handbrake encode
handbrake preset write
handbrake queue run
himalaya flag add
himalaya flag remove
himalaya flag set
himalaya message add
himalaya message compose
himalaya message copy
himalaya message delete
himalaya message forward
himalaya message move
himalaya message reply
inkscape clean
inkscape object
inkscape outline
inkscape page
inkscape plain
inkscape vector
jdupes backup
jdupes clean
jdupes dedupe
jdupes hardlink
jdupes index
jdupes split
jpegoptim compress
jpegoptim strip
jq seq
jq text
khard move
khard remove
lame decode
libheif frames
libheif tiles
markitdown pipe
mat2 clean
mat2 inplace
mat2 lightweight
mediainfo cover
mediainfo graph
mediainfo program
mediainfo trace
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
mkvtoolnix append
mkvtoolnix join
mpv audio extract
mpv encode
mpv frame extract
mpv play
mpv stats
mpv stream dump
mpv stream record
organize run
oxipng export
pdfcpu annotations remove
pdfcpu attachments remove
pdfcpu booklet
pdfcpu bookmarks remove
pdfcpu boxes add
pdfcpu boxes remove
pdfcpu changeopw
pdfcpu changeupw
pdfcpu collect
pdfcpu crop
pdfcpu decrypt
pdfcpu form export
pdfcpu form lock
pdfcpu form remove
pdfcpu form reset
pdfcpu form unlock
pdfcpu grid
pdfcpu keywords add
pdfcpu keywords remove
pdfcpu nup
pdfcpu pagelayout reset
pdfcpu pagelayout set
pdfcpu pagemode reset
pdfcpu pagemode set
pdfcpu pages insert
pdfcpu pages remove
pdfcpu permissions set
pdfcpu portfolio add
pdfcpu portfolio remove
pdfcpu properties add
pdfcpu properties remove
pdfcpu resize
pdfcpu rotate
pdfcpu stamp remove
pdfcpu stamp update
pdfcpu trim
pdfcpu viewerpref reset
pdfcpu viewerpref set
pdfcpu watermark add
pdfcpu watermark remove
pdfcpu watermark update
pdfcpu zoom
pdftk attach
pdftk background
pdftk cat
pdftk decrypt
pdftk encrypt
pdftk export-info
pdftk fill-form
pdftk generate-fdf
pdftk rotate
pdftk shuffle
pdftk stamp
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
qsv cache prune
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
`
