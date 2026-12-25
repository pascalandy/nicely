package sevenzip

import (
	"strings"

	"github.com/pascalandy/nicely/providers/sevenzip/client"
)

func list(r request) (answer, error) {
	l, err := r.client.Show(r.Args[0])
	if err != nil {
		return answer{}, err
	}
	entries, names := make([]fields, 0, len(l.Entries)), make([]string, 0, len(l.Entries))
	for _, e := range l.Entries {
		one := fields{"path": e.Path, "folder": e.Folder, "encrypted": e.Encrypted}
		for key, n := range map[string]int64{"size": e.Size, "packed": e.Packed} {
			if n >= 0 {
				one[key] = n
			}
		}
		for key, text := range map[string]string{"modified": e.Modified, "crc": strings.ToLower(e.CRC)} {
			if text != "" {
				one[key] = text
			}
		}
		entries, names = append(entries, one), append(names, "\n  "+show(e.Path))
	}
	n := l.Counts()
	return answer{
		fields{
			"archive": r.Args[0], "format": l.Type, "files": n.Files, "folders": n.Folders, "total_bytes": n.Bytes,
			"encrypted": l.Encrypted(), "volume_count": max(l.Volumes, 1), "tool_warnings": l.Warnings, "entries": entries,
		},
		fields{"Archive": show(r.Args[0]), "Files": n.Files, "Format": l.Type, "Size": r.size(n.Bytes), "Entries": strings.Join(names, "")},
	}, nil
}

func (r request) checked(n client.Counts, err error) (answer, error) {
	if err != nil {
		return answer{}, err
	}
	return answer{
		fields{"input": r.Args[0], "valid": true, "files": n.Files, "folders": n.Folders, "total_bytes": n.Bytes, "tool_warnings": n.Warnings},
		fields{"Input": show(r.Args[0]), "Files": n.Files},
	}, nil
}

func test(r request) (answer, error)   { return r.checked(r.client.Archive(r.Args[0])) }
func verify(r request) (answer, error) { return r.checked(r.client.VerifyChecksums(r.Args[0])) }

func hash(r request) (answer, error) {
	algorithm := "sha256"
	if value, given := r.Flags["algorithm"]; given {
		algorithm = value
	}
	hashed, err := r.client.Hash(r.Args, algorithm)
	if err != nil {
		return answer{}, err
	}
	files, lines, total := make([]fields, 0, len(hashed)), make([]string, 0, len(hashed)), int64(0)
	for _, h := range hashed {
		files = append(files, fields{"path": h.Path, "size": h.Size, "hash": h.Hash})
		lines = append(lines, h.Hash+"  "+show(h.Path))
		total += h.Size
	}
	return answer{
		fields{"algorithm": algorithm, "file_count": len(files), "total_bytes": total, "digest_bits": bits(hashed), "files": files},
		fields{"Lines": strings.Join(lines, "\n"), "Files": len(files)},
	}, nil
}

// bits gives the length of the hashes, and 0 without a file.
func bits(hashed []client.Hashed) int {
	if len(hashed) == 0 {
		return 0
	}
	return 4 * len(hashed[0].Hash)
}

func formats(r request) (answer, error) {
	all, err := r.client.Formats()
	if err != nil {
		return answer{}, err
	}
	creates := 0
	rows := func(list []client.Capability) []fields {
		out := make([]fields, 0, len(list))
		for _, c := range list {
			out = append(out, fields{"name": c.Name, "read": c.Read, "create": c.Create})
		}
		return out
	}
	names := make([]string, 0, len(all.Formats))
	for _, f := range all.Formats {
		names = append(names, f.Name)
		if f.Create {
			creates++
		}
	}
	return answer{
		fields{
			"formats": rows(all.Formats), "codecs": rows(all.Codecs), "hashes": rows(all.Hashes),
			"format_count": len(all.Formats), "create_count": creates, "codec_count": len(all.Codecs), "hash_count": len(all.Hashes),
		},
		fields{"Names": strings.Join(names, ", "), "Creates": creates, "Formats": len(names)},
	}, nil
}

func benchmark(r request) (answer, error) {
	passes, threads, dictionary := r.number("passes", 1), r.number("threads", 1), r.number("dictionary", 22)
	for _, limit := range []struct {
		hint             string
		value, low, high int
	}{{"passes", passes, 1, 10}, {"threads", threads, 1, 64}, {"dictionary", dictionary, 18, 27}} {
		if limit.value < limit.low || limit.value > limit.high {
			return answer{}, &client.Error{Code: "USAGE_INVALID", Hint: limit.hint, Path: r.Flags[limit.hint]}
		}
	}
	s, err := r.client.Benchmark(passes, threads, dictionary)
	if err != nil {
		return answer{}, err
	}
	return answer{
		fields{
			"passes": passes, "threads": threads, "dictionary": dictionary, "rating_mips": s.Rating,
			"compress_kib_per_second": s.CompressRate, "compress_mips": s.CompressRating,
			"decompress_kib_per_second": s.DecompressRate, "decompress_mips": s.DecompressRating,
		},
		fields{"Rating": s.Rating, "Compress": r.size(s.CompressRate * 1024), "Decompress": r.size(s.DecompressRate * 1024)},
	}, nil
}
