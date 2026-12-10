package client

// The jobs of this file write one output file, which follows the options
// and so comes last. The handler gives a staging path, and publishes it.

// binaryLimit bounds the bytes of a stream or an attachment that qpdf
// writes on stdout, which the handler then writes to the output.
const binaryLimit = 512_000_000

// ObjectStream writes the stream data of an object on stdout: filtered, or
// raw when raw is set, as --show-object with --filtered-stream-data or
// --raw-stream-data does.
func ObjectStream(in Input, object string, raw bool) Job {
	data := "--filtered-stream-data"
	if raw {
		data = "--raw-stream-data"
	}
	j := job(in, "--show-object="+object, data)
	j.Limit = binaryLimit
	return j
}

// AttachmentExtract writes the bytes of the attachment key on stdout, as
// --show-attachment does.
func AttachmentExtract(in Input, key string) Job {
	j := job(in, "--show-attachment="+key)
	j.Limit = binaryLimit
	return j
}

// Rewrite holds the options of qpdf rewrite. A field that is empty or false
// leaves the behavior of qpdf as it is.
type Rewrite struct {
	Limits
	ObjectStreams, CompressStreams, DecodeLevel, CompressionLevel string
	NormalizeContent, MinVersion, ForceVersion, LinearizePass1    string
	RecompressFlate, CoalesceContents, NewlineBeforeEndstream     bool
	PreserveUnreferenced, QDF, NoOriginalObjectIDs, Linearize     bool
	RemoveRestrictions, DeterministicID, StaticID, Progress       bool
	NoWarn, IgnoreWarnings, ReportMemory                          bool
}

// RewriteJob writes in to out with the options. An empty out writes over
// the input, with --replace-input.
func RewriteJob(in Input, out string, o Rewrite) Job {
	a := o.args()
	a = value(a, "--object-streams", o.ObjectStreams)
	a = value(a, "--compress-streams", o.CompressStreams)
	a = value(a, "--decode-level", o.DecodeLevel)
	a = when(a, "--recompress-flate", o.RecompressFlate)
	a = value(a, "--compression-level", o.CompressionLevel)
	a = value(a, "--normalize-content", o.NormalizeContent)
	a = when(a, "--coalesce-contents", o.CoalesceContents)
	a = when(a, "--newline-before-endstream", o.NewlineBeforeEndstream)
	a = when(a, "--preserve-unreferenced", o.PreserveUnreferenced)
	a = value(a, "--min-version", o.MinVersion)
	a = value(a, "--force-version", o.ForceVersion)
	a = when(a, "--qdf", o.QDF)
	a = when(a, "--no-original-object-ids", o.NoOriginalObjectIDs)
	a = when(a, "--linearize", o.Linearize)
	a = value(a, "--linearize-pass1", o.LinearizePass1)
	a = when(a, "--remove-restrictions", o.RemoveRestrictions)
	a = when(a, "--deterministic-id", o.DeterministicID)
	a = when(a, "--static-id", o.StaticID)
	a = when(a, "--progress", o.Progress)
	a = when(a, "--no-warn", o.NoWarn || o.IgnoreWarnings)
	a = when(a, "--warning-exit-0", o.IgnoreWarnings)
	a = when(a, "--report-memory-usage", o.ReportMemory)
	if out == "" {
		return job(in, append(a, "--replace-input")...)
	}
	return job(in, append(a, out)...)
}

// Written is what a rewrite reports besides its file.
type Written struct {
	Progress    []int
	MemoryBytes int64
}

// ParseWritten reads the progress lines of a rewrite on stdout, and its
// memory line on stderr, as the experiment of --report-memory-usage shows.
// It reports false when a line drifts, or when an option asked for a line
// that is missing.
func ParseWritten(r Reply, o Rewrite) (Written, bool) {
	steps, ok := parseProgress(r.Stdout)
	w := Written{Progress: steps, MemoryBytes: r.MemoryBytes}
	return w, ok && (!o.Progress || len(steps) > 0) && (!o.ReportMemory || w.MemoryBytes >= 0)
}

// Images holds the options of --optimize-images. A bound is a number as
// text, and empty leaves its default.
type Images struct {
	MinWidth, MinHeight, MinArea, JPEGQuality string
	KeepInline                                bool
}

// ImagesOptimize writes in to out with --optimize-images.
func ImagesOptimize(in Input, out string, o Images) Job {
	a := []string{"--optimize-images"}
	a = value(a, "--oi-min-width", o.MinWidth)
	a = value(a, "--oi-min-height", o.MinHeight)
	a = value(a, "--oi-min-area", o.MinArea)
	a = value(a, "--jpeg-quality", o.JPEGQuality)
	a = when(a, "--keep-inline-images", o.KeepInline)
	return job(in, append(a, out)...)
}

// ImagesExternalize writes in to out with --externalize-inline-images.
func ImagesExternalize(in Input, out, minBytes string) Job {
	a := value([]string{"--externalize-inline-images"}, "--ii-min-bytes", minBytes)
	return job(in, append(a, out)...)
}

// Switch writes in to out with one option that takes no value of the
// caller, such as --remove-acroform or --flatten-annotations=all.
func Switch(in Input, out string, options ...string) Job {
	return job(in, append(options, out)...)
}

// LabelsSet writes in to out with --set-page-labels and its specs.
func LabelsSet(in Input, out string, specs []string) Job {
	a := append(append([]string{"--set-page-labels"}, specs...), "--")
	return job(in, append(a, out)...)
}

// JSON holds the options of --json and --json-output.
type JSON struct {
	Version, StreamData, StreamPrefix string
	Keys, Objects                     []string
	Faithful, CheckSchema             bool
}

// JSONExport writes the JSON of in to out.
func JSONExport(in Input, out string, o JSON) Job {
	mode := "--json"
	if o.Faithful {
		mode = "--json-output"
	}
	if o.Version != "" {
		mode += "=" + o.Version
	}
	a := []string{mode}
	for _, k := range o.Keys {
		a = append(a, "--json-key="+k)
	}
	for _, obj := range o.Objects {
		a = append(a, "--json-object="+obj)
	}
	a = value(a, "--json-stream-data", o.StreamData)
	a = value(a, "--json-stream-prefix", o.StreamPrefix)
	a = when(a, "--test-json-schema", o.CheckSchema)
	return job(in, append(a, out)...)
}

// JSONImport writes the PDF of the qpdf JSON file in to out.
func JSONImport(in, out string) Job {
	return Job{Args: []string{"--json-input", operand(in), out}, Input: in}
}

// JSONUpdate writes in to out, updated from the qpdf JSON file from.
func JSONUpdate(in Input, out, from string) Job {
	return job(in, "--update-from-json="+operand(from), out)
}
