package client

import (
	"fmt"
	"regexp"
	"strconv"

	"github.com/pascalandy/nicely/sdk/provider"
)

var versionSyntax = regexp.MustCompile(`^[0-9]+\.[0-9]+(\.[0-9]+)?$`)

func scalarOptions(call provider.Call) ([]string, error) {
	var args []string
	if call.Flags["coalesce-contents"] == "true" {
		args = append(args, "--coalesce-contents")
	}
	if call.Flags["decrypt"] == "true" {
		args = append(args, "--decrypt")
	}
	if call.Flags["deterministic-id"] == "true" {
		args = append(args, "--deterministic-id")
	}
	if call.Flags["externalize-inline-images"] == "true" {
		args = append(args, "--externalize-inline-images")
	}
	if call.Flags["flatten-rotation"] == "true" {
		args = append(args, "--flatten-rotation")
	}
	if call.Flags["generate-appearances"] == "true" {
		args = append(args, "--generate-appearances")
	}
	if call.Flags["ignore-xref-streams"] == "true" {
		args = append(args, "--ignore-xref-streams")
	}
	if call.Flags["keep-inline-images"] == "true" {
		args = append(args, "--keep-inline-images")
	}
	if call.Flags["linearize"] == "true" {
		args = append(args, "--linearize")
	}
	if call.Flags["newline-before-endstream"] == "true" {
		args = append(args, "--newline-before-endstream")
	}
	if call.Flags["no-original-object-ids"] == "true" {
		args = append(args, "--no-original-object-ids")
	}
	if call.Flags["no-warn"] == "true" {
		args = append(args, "--no-warn")
	}
	if call.Flags["optimize-images"] == "true" {
		args = append(args, "--optimize-images")
	}
	if call.Flags["password-is-hex-key"] == "true" {
		args = append(args, "--password-is-hex-key")
	}
	if call.Flags["preserve-unreferenced"] == "true" {
		args = append(args, "--preserve-unreferenced")
	}
	if call.Flags["qdf"] == "true" {
		args = append(args, "--qdf")
	}
	if call.Flags["recompress-flate"] == "true" {
		args = append(args, "--recompress-flate")
	}
	if call.Flags["remove-acroform"] == "true" {
		args = append(args, "--remove-acroform")
	}
	if call.Flags["remove-info"] == "true" {
		args = append(args, "--remove-info")
	}
	if call.Flags["remove-metadata"] == "true" {
		args = append(args, "--remove-metadata")
	}
	if call.Flags["remove-page-labels"] == "true" {
		args = append(args, "--remove-page-labels")
	}
	if call.Flags["remove-restrictions"] == "true" {
		args = append(args, "--remove-restrictions")
	}
	if call.Flags["remove-structure"] == "true" {
		args = append(args, "--remove-structure")
	}
	if call.Flags["report-memory-usage"] == "true" {
		args = append(args, "--report-memory-usage")
	}
	if call.Flags["static-aes-iv"] == "true" {
		args = append(args, "--static-aes-iv")
	}
	if call.Flags["static-id"] == "true" {
		args = append(args, "--static-id")
	}
	if call.Flags["suppress-password-recovery"] == "true" {
		args = append(args, "--suppress-password-recovery")
	}
	if call.Flags["suppress-recovery"] == "true" {
		args = append(args, "--suppress-recovery")
	}
	if call.Flags["test-json-schema"] == "true" {
		args = append(args, "--test-json-schema")
	}
	if call.Flags["warning-exit-0"] == "true" {
		args = append(args, "--warning-exit-0")
	}
	if value := call.Flags["normalize-content"]; value != "" {
		args = append(args, "--normalize-content="+value)
	}
	if value := call.Flags["compress-streams"]; value != "" {
		args = append(args, "--compress-streams="+value)
	}
	if value := call.Flags["stream-data"]; value != "" {
		args = append(args, "--stream-data="+value)
	}
	if value := call.Flags["decode-level"]; value != "" {
		args = append(args, "--decode-level="+value)
	}
	if value := call.Flags["object-streams"]; value != "" {
		args = append(args, "--object-streams="+value)
	}
	if value := call.Flags["keep-files-open"]; value != "" {
		args = append(args, "--keep-files-open="+value)
	}
	if value := call.Flags["password-mode"]; value != "" {
		args = append(args, "--password-mode="+value)
	}
	if value := call.Flags["remove-unreferenced-resources"]; value != "" {
		args = append(args, "--remove-unreferenced-resources="+value)
	}
	if value := call.Flags["flatten-annotations"]; value != "" {
		args = append(args, "--flatten-annotations="+value)
	}
	if value := call.Flags["compression-level"]; value != "" {
		n, e := strconv.Atoi(value)
		if e != nil || n < 1 || n > 9 {
			return nil, fmt.Errorf("compression-level: %d..%d", 1, 9)
		}
		args = append(args, "--compression-level="+value)
	}
	if value := call.Flags["jpeg-quality"]; value != "" {
		n, e := strconv.Atoi(value)
		if e != nil || n < 0 || n > 100 {
			return nil, fmt.Errorf("jpeg-quality: %d..%d", 0, 100)
		}
		args = append(args, "--jpeg-quality="+value)
	}
	if value := call.Flags["ii-min-bytes"]; value != "" {
		n, e := strconv.Atoi(value)
		if e != nil || n < 0 || n > 2147483647 {
			return nil, fmt.Errorf("ii-min-bytes: %d..%d", 0, 2147483647)
		}
		args = append(args, "--ii-min-bytes="+value)
	}
	if value := call.Flags["oi-min-area"]; value != "" {
		n, e := strconv.Atoi(value)
		if e != nil || n < 0 || n > 2147483647 {
			return nil, fmt.Errorf("oi-min-area: %d..%d", 0, 2147483647)
		}
		args = append(args, "--oi-min-area="+value)
	}
	if value := call.Flags["oi-min-height"]; value != "" {
		n, e := strconv.Atoi(value)
		if e != nil || n < 0 || n > 2147483647 {
			return nil, fmt.Errorf("oi-min-height: %d..%d", 0, 2147483647)
		}
		args = append(args, "--oi-min-height="+value)
	}
	if value := call.Flags["oi-min-width"]; value != "" {
		n, e := strconv.Atoi(value)
		if e != nil || n < 0 || n > 2147483647 {
			return nil, fmt.Errorf("oi-min-width: %d..%d", 0, 2147483647)
		}
		args = append(args, "--oi-min-width="+value)
	}
	if value := call.Flags["keep-files-open-threshold"]; value != "" {
		n, e := strconv.Atoi(value)
		if e != nil || n < 1 || n > 2147483647 {
			return nil, fmt.Errorf("keep-files-open-threshold: %d..%d", 1, 2147483647)
		}
		args = append(args, "--keep-files-open-threshold="+value)
	}
	if value := call.Flags["min-version"]; value != "" {
		if !versionSyntax.MatchString(value) {
			return nil, fmt.Errorf("min-version: major.minor[.extension]")
		}
		args = append(args, "--min-version="+value)
	}
	if value := call.Flags["force-version"]; value != "" {
		if !versionSyntax.MatchString(value) {
			return nil, fmt.Errorf("force-version: major.minor[.extension]")
		}
		args = append(args, "--force-version="+value)
	}
	if call.Flags["tool-verbose"] == "true" {
		args = append(args, "--verbose")
	}
	if call.Flags["progress"] == "true" {
		args = append(args, "--progress")
	}
	if value := call.Flags["split-pages"]; value != "" {
		n, e := strconv.Atoi(value)
		if e != nil || n < 1 {
			return nil, fmt.Errorf("split-pages: positive integer")
		}
	}
	return args, nil
}
