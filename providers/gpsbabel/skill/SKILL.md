---
name: gpsbabel
description: Convert GPS files between formats such as GPX, KML, FIT, TCX, NMEA, GeoJSON, shapefile, and CSV, merge tracks and waypoints, filter or simplify or split or time-shift them, geotag a photo from a track, count and list the points of a file, and map the last position of an NMEA log.
---

# gpsbabel

GPSBabel 1.10.0 or newer is required. It is free, works offline, and needs no account.

This provider works on files. It does not talk to a GPS receiver. When the data is still on a device, ask the user to copy its files first.

Run `ncly describe gpsbabel <command> --json` for a command's flags, result schema, and declared error codes.

## Choose a command

- Use `ncly gpsbabel show` first on an unknown file. It counts the waypoints, routes, and tracks, and gives the bounds
- Use `ncly gpsbabel convert` to change the format
- Use `ncly gpsbabel merge` to put several files in one. Follow it with the filter `duplicate` to drop points that appear twice
- Use `ncly gpsbabel filter` to keep an area, thin a track, split or join tracks, move times, sort, or turn waypoints into a route
- Use `ncly gpsbabel tag-photo` to write a position in a copy of a photo
- Use `ncly gpsbabel last-position` to map the last fix of an NMEA log
- Use `ncly gpsbabel formats` and `ncly gpsbabel filters` with one name to read its options before you use them

## Filter well

- Steps run in order, and one call can chain several. One long call is better than several files between
- Give each length its unit, such as `500m` or `2km`. The default unit differs between filters
- `radius`, `polygon`, and `arc` test waypoints only. Tracks and routes pass through. Turn a track into waypoints with `transform,wpt=trk,del` first
- `discard,matchdesc` tests the `cmt` of a GPX point, and `discard,matchcmt` tests its `desc`
- For a union of two areas, chain `stack,push,copy`, a filter, `stack,swap`, the other filter, and `stack,pop,append`

## Read the answer

- `GPSBABEL_POINTS_LOST` means that the output format cannot hold all the data. Tell the user what is lost before you accept it
- `lost_altitudes` and `lost_times` count the points whose altitude or time the output does not hold, as in GeoJSON. Choose GPX, KML, or unicsv to keep them. They stay 0 when `verified` is false
- `verified` is false for an output that gpsbabel cannot read again, such as HTML. Look at such a file
- `messages` holds the notes of gpsbabel. Read them when `message_count` is over zero
- A text file that was cut between two lines looks complete. Compare the number of points with what the user expects
- A text file in the wrong format can give invented coordinates. Compare the bounds of `show` with the place that the user expects
- All times are in UTC. A split by day follows UTC days, and a photo without an offset counts as UTC
- One output can be several files, such as a shapefile. `outputs` lists them all
