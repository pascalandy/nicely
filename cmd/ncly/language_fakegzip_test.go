package main

import (
	"bytes"
	stdgzip "compress/gzip"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

// fakeGzipMain emulates GNU gzip 1.15 using Go's standard compress/gzip package.
// It keeps gzip provider tests deterministic across Linux and macOS.
func fakeGzipMain() {
	os.Exit(runFakeGzip(os.Args[1:]))
}

func runFakeGzip(args []string) int {
	if slices.Contains(args, "--version") {
		fmt.Println("gzip 1.15")
		return 0
	}
	var decompress, testMode, listMode bool
	var positional []string
	afterDoubleDash := false
	for _, a := range args {
		if !afterDoubleDash {
			switch {
			case a == "--":
				afterDoubleDash = true
				continue
			case a == "-d":
				decompress = true
				continue
			case a == "-t":
				testMode = true
				continue
			case a == "-l":
				listMode = true
				continue
			case a == "-c" || a == "-n" || a == "--rsyncable":
				continue
			case len(a) == 2 && a[0] == '-' && a[1] >= '1' && a[1] <= '9':
				continue
			}
		}
		positional = append(positional, a)
	}
	if len(positional) == 0 {
		fmt.Fprintln(os.Stderr, "gzip: missing file")
		return 1
	}
	data, err := os.ReadFile(positional[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "gzip: %s: %v\n", positional[0], err)
		return 1
	}
	switch {
	case testMode:
		gr, err := stdgzip.NewReader(bytes.NewReader(data))
		if err != nil {
			fmt.Fprintf(os.Stderr, "gzip: %s: not in gzip format\n", positional[0])
			return 1
		}
		_, err = io.Copy(io.Discard, gr)
		_ = gr.Close()
		if err != nil {
			fmt.Fprintf(os.Stderr, "gzip: %s: invalid compressed data\n", positional[0])
			return 1
		}
		return 0
	case listMode:
		gr, err := stdgzip.NewReader(bytes.NewReader(data))
		if err != nil {
			fmt.Fprintf(os.Stderr, "gzip: %s: not in gzip format\n", positional[0])
			return 1
		}
		plain, err := io.ReadAll(gr)
		_ = gr.Close()
		if err != nil {
			return 1
		}
		ratio := 0.0
		if len(plain) > 0 {
			ratio = 100.0 * (1.0 - float64(len(data))/float64(len(plain)))
		}
		fmt.Println("compressed uncompressed ratio uncompressed_name")
		fmt.Printf("%d %d %.1f%% %s\n", len(data), len(plain), ratio, strings.TrimSuffix(positional[0], ".gz"))
		return 0
	case decompress:
		gr, err := stdgzip.NewReader(bytes.NewReader(data))
		if err != nil {
			fmt.Fprintf(os.Stderr, "gzip: %s: not in gzip format\n", positional[0])
			return 1
		}
		_, err = io.Copy(os.Stdout, gr)
		_ = gr.Close()
		if err != nil {
			return 1
		}
		return 0
	default:
		gw := stdgzip.NewWriter(os.Stdout)
		_, err := gw.Write(data)
		if closeErr := gw.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return 1
		}
		return 0
	}
}
