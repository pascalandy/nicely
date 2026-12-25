package client

import "maps"

// Ops holds each operation under the words of its command, after the word qsv.
var Ops = func() map[string]Op {
	all := map[string]Op{}
	for _, part := range []map[string]Op{change, rows, combine, reading, statistics, scripts, conversions, checks, stores, charts} {
		maps.Copy(all, part)
	}
	return all
}()
