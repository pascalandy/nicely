package client

import (
	"maps"
	"slices"
)

// shape says how the positional arguments of a command become inputs and an output.
type shape int

const (
	// one is <input> <output>.
	one shape = iota
	// many is <output> <input>...
	many
	// none is <output>.
	none
	// edited is <input> <output>: gdal changes a private copy of the input.
	edited
	// based is <input> <base> <output>: gdal applies the input to a private copy of the base.
	based
)

// job describes one command that writes. option names the argument of gdal that takes the edited copy.
type job struct {
	shape  shape
	out    kind
	option string
	// folderInput means that a folder can be the input.
	folderInput bool
	// run replaces the plain call of gdal.
	run func(*session, *task) error
	// check looks at the paths before any work.
	check func(Request, *task) error
}

var jobs = map[string]job{
	"dataset copy":                        {out: plain, run: copySet},
	"dataset rename":                      {out: plain, run: copySet},
	"driver gpkg repack":                  {out: vector, shape: edited, option: "dataset"},
	"driver gti create":                   {out: vector, shape: many},
	"driver openfilegdb repack":           {out: folder, shape: edited, option: "dataset", folderInput: true},
	"driver parquet create-metadata-file": {out: plain, shape: many, run: indexParts, check: besideParts},
	"driver rpftoc create":                {out: plain, folderInput: true, run: framesIndex, check: besideFrames},
	"mdim convert":                        {out: cube, folderInput: true},
	"mdim mosaic":                         {out: cube, shape: many, folderInput: true},
	"pipeline":                            {out: either, run: pipeline, check: readSteps},
	"raster as-features":                  {out: vector},
	"raster aspect":                       {out: raster},
	"raster blend":                        {out: raster},
	"raster calc":                         {out: raster, shape: many},
	"raster clean-collar":                 {out: raster},
	"raster clip":                         {out: raster},
	"raster color-map":                    {out: raster},
	"raster contour":                      {out: vector},
	"raster convert":                      {out: raster},
	"raster create":                       {out: raster, shape: none},
	"raster edit":                         {out: raster, shape: edited, option: "dataset"},
	"raster fill-nodata":                  {out: raster},
	"raster footprint":                    {out: vector},
	"raster hillshade":                    {out: raster},
	"raster index":                        {out: vector, shape: many},
	"raster mosaic":                       {out: raster, shape: many},
	"raster neighbors":                    {out: raster},
	"raster nodata-to-alpha":              {out: raster},
	"raster overview add":                 {out: raster, shape: edited, option: "input"},
	"raster overview delete":              {out: raster, shape: edited, option: "input"},
	"raster overview refresh":             {out: raster, shape: edited, option: "input"},
	"raster pansharpen":                   {out: raster},
	"raster pipeline":                     {out: raster, run: pipeline, check: readSteps},
	"raster polygonize":                   {out: vector},
	"raster proximity":                    {out: raster},
	"raster reclassify":                   {out: raster},
	"raster reproject":                    {out: raster},
	"raster resize":                       {out: raster},
	"raster rgb-to-palette":               {out: raster},
	"raster roughness":                    {out: raster},
	"raster scale":                        {out: raster},
	"raster select":                       {out: raster},
	"raster set-type":                     {out: raster},
	"raster sieve":                        {out: raster},
	"raster slope":                        {out: raster},
	"raster stack":                        {out: raster, shape: many},
	"raster tile":                         {out: folder},
	"raster tpi":                          {out: raster},
	"raster tri":                          {out: raster},
	"raster unscale":                      {out: raster},
	"raster update":                       {out: raster, shape: based},
	"raster viewshed":                     {out: raster},
	"raster zonal-stats":                  {out: vector},
	"vector buffer":                       {out: vector},
	"vector check-coverage":               {out: vector},
	"vector check-geometry":               {out: vector},
	"vector clean-coverage":               {out: vector},
	"vector clip":                         {out: vector},
	"vector combine":                      {out: vector},
	"vector concat":                       {out: vector, shape: many},
	"vector concave-hull":                 {out: vector},
	"vector convert":                      {out: vector},
	"vector convex-hull":                  {out: vector},
	"vector create":                       {out: vector, shape: none},
	"vector dissolve":                     {out: vector},
	"vector edit":                         {out: vector},
	"vector explode-collections":          {out: vector},
	"vector filter":                       {out: vector},
	"vector grid":                         {out: raster},
	"vector index":                        {out: vector, shape: many},
	"vector layer-algebra":                {out: vector},
	"vector make-point":                   {out: vector},
	"vector make-valid":                   {out: vector},
	"vector partition":                    {out: folder},
	"vector pipeline":                     {out: vector, run: pipeline, check: readSteps},
	"vector rasterize":                    {out: raster},
	"vector rename-layer":                 {out: vector},
	"vector reproject":                    {out: vector},
	"vector segmentize":                   {out: vector},
	"vector select":                       {out: vector},
	"vector set-field-type":               {out: vector},
	"vector set-geom-type":                {out: vector},
	"vector simplify":                     {out: vector},
	"vector simplify-coverage":            {out: vector},
	"vector sort":                         {out: vector},
	"vector sql":                          {out: vector},
	"vector swap-xy":                      {out: vector},
	"vector update":                       {out: vector, shape: based},
	"vsi copy":                            {out: plain, folderInput: true, run: copyPath},
	"vsi move":                            {out: plain, run: copyPath},
	"vsi sozip create":                    {out: plain, shape: many, run: zipFiles},
	"vsi sozip optimize":                  {out: plain, run: zipFiles},
	"vsi sync":                            {out: plain, folderInput: true, run: syncPath},
}

// Writers lists the commands that write, and Readers those that only read.
func Writers() []string { return slices.Sorted(maps.Keys(jobs)) }

// Readers lists the commands that only read.
func Readers() []string { return slices.Sorted(maps.Keys(reads)) }
