---
name: gdal
description: Convert, reproject, clip, join, and inspect maps and satellite images, such as GeoTIFF, GeoJSON, GeoPackage, KML, CSV points, shapefiles, or Zarr. Make a hillshade, slope, contour lines, viewshed, or web map tiles from an elevation model, and buffer, intersect, repair, filter, or merge shapes.
---

# gdal

GDAL is free and local. It needs no account or key. Version 3.13.4 or newer is required. This provider reads and writes local files only: a map server, a web address, or a `/vsi` path is refused.

A raster is a grid of pixels, such as a photo or an elevation model. A vector file holds points, lines, and polygons with fields.

## Look first

- `ncly gdal dataset identify` says what a file is, and `ncly gdal dataset check` reads it to the end
- `ncly gdal raster info` and `ncly gdal vector info` give the size, CRS, extent, fields, and values. Read them before you choose numbers for another command
- `ncly gdal raster pixel-info` reads one pixel, and `ncly gdal raster compare` finds what differs between two rasters
- `ncly gdal driver cog validate` and `driver gpkg validate` check a file against its standard. `driver pdf list-layers` names the layers of a PDF
- `ncly gdal drivers` lists the formats. `ncly gdal mdim info` describes Zarr and other multidimensional data

## Choose a command

- Another format: `raster convert`, `vector convert`, `mdim convert`
- Another map projection: `raster reproject`, `vector reproject`. To correct a wrong or missing CRS without moving anything: `raster edit --crs`, `vector edit --crs`
- A part of a map: `raster clip`, `vector clip`, `vector filter`. Several maps in one: `raster mosaic` side by side, `raster stack` as bands, `vector concat`
- An elevation model: `raster hillshade`, `slope`, `aspect`, `contour`, `viewshed`, `tpi`, `tri`, `roughness`, `color-map`, `fill-nodata`
- Pixels: `raster calc` for a formula, `reclassify`, `scale`, `set-type`, `resize`, `neighbors`, `sieve`, `proximity`, `pansharpen`
- From raster to vector: `raster polygonize`, `contour`, `footprint`, `zonal-stats`. From vector to raster: `vector rasterize`, `vector grid`
- Shapes: `vector buffer`, `simplify`, `make-valid`, `dissolve`, `layer-algebra` for an intersection or a difference, `vector sql` for one SELECT
- Neighbor polygons that must stay joined, such as districts: `vector check-coverage`, `clean-coverage`, `simplify-coverage`
- Web map tiles: `raster tile`. It needs 8-bit pixels, so run `raster scale --output-data-type UInt8` first on an elevation model
- Several steps in one pass: `raster pipeline`, `vector pipeline`, or `pipeline` when the kind of data changes. A step takes the flags of the command with its name
- An index for a folder of Parquet files: `driver parquet create-metadata-file`
- A shapefile and its companion files: `dataset copy` and `dataset rename`

## Before a call

- Run `--dry-run` first. It does the whole work on private files, reads the result back, and saves nothing
- An existing file needs `--force`. A folder output, such as Zarr or tiles, needs a new name
- `raster edit`, `raster overview`, `raster update`, `vector update`, and the repack commands write a new file and leave the input as it was
- Write GeoPackage (`.gpkg`) when the CRS matters. GeoJSON and KML suit longitude and latitude. CSV keeps the shapes in a `WKT` column and drops the CRS. PNG and JPEG drop the CRS and the position. A shapefile is an input only
- Distances and sizes are in the units of the CRS. In EPSG:4326 a buffer of 1 is one degree, so reproject to a CRS in meters first
- `vector select` drops the shapes unless you also give `--fields _ogr_geometry_`
- `raster calc` treats nodata pixels as numbers unless you add `--propagate-nodata`
- `raster proximity` and `vector grid` guess nothing: give `--target-values`, or `--zfield` with the field to interpolate

## Not here

- No command deletes a file or a dataset
- For a plain photo without a position, use `ncly imagemagick`. For tables without shapes, use `ncly duckdb`

## Reading the answer

- `checksum`, `min`, `max`, and `mean` describe the first band. `same_pixels` says that a conversion lost nothing
- `features`, `vertices`, and the box from `min_x` to `max_y` describe the shapes. A result with 0 features often means that the two inputs have another CRS
- `has_value` of `raster pixel-info` is false for a pixel without data, and also for a place outside the raster
- `PREREQ_MISSING` can name an optional package, such as `python-gdal`. Ask the user to install it
- `messages` holds the warnings of GDAL. Tell the user when one says that an input was skipped or that a result can be wrong
