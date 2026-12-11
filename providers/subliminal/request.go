package subliminal

import (
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/providers/subliminal/client"
	"github.com/pascalandy/nicely/sdk/provider"
)

type request struct {
	call provider.Call
	err  error
}

func newRequest(call provider.Call) *request {
	r := &request{call: call}
	r.validateNoNUL()
	return r
}

func (r *request) flag(name string) string   { return r.call.Flags[name] }
func (r *request) is(name string) bool       { return r.flag(name) == "true" }
func (r *request) list(name string) []string { return r.call.Lists[name] }

func (r *request) reject(err error) {
	if r.err == nil {
		r.err = err
	}
}

func (r *request) invalid(name, hint string) {
	r.reject(&client.UsageError{Name: name, HintKey: hint})
}

func (r *request) integer(name string) *int {
	value, given := r.call.Flags[name]
	if !given {
		return nil
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		r.invalid(name, "integer")
		return nil
	}
	return &n
}

func (r *request) duration(name string, fallback time.Duration) time.Duration {
	value, given := r.call.Flags[name]
	if !given || value == "" {
		return fallback
	}
	if secs, err := strconv.Atoi(value); err == nil {
		if secs <= 0 {
			r.invalid(name, "timeout")
			return 0
		}
		return time.Duration(secs) * time.Second
	}
	d, err := time.ParseDuration(value)
	if err != nil || d <= 0 {
		r.invalid(name, "timeout")
		return 0
	}
	return d
}

func (r *request) validateNoNUL() {
	for _, arg := range r.call.Args {
		if strings.IndexByte(arg, 0) >= 0 {
			r.invalid("", "nul")
		}
	}
	for name, value := range r.call.Flags {
		if strings.IndexByte(value, 0) >= 0 {
			r.invalid(name, "nul")
		}
	}
	for name, values := range r.call.Lists {
		for _, value := range values {
			if strings.IndexByte(value, 0) >= 0 {
				r.invalid(name, "nul")
			}
		}
	}
}

func (r *request) downloadRequest() client.DownloadRequest {
	enc, encSet := r.call.Flags["encoding"]
	return client.DownloadRequest{
		Paths:                  r.call.Args,
		Languages:              r.list("language"),
		Providers:              r.list("provider"),
		ExtendProviders:        r.list("extend-provider"),
		IgnoreProviders:        r.list("ignore-provider"),
		Refiners:               r.list("refiner"),
		ExtendRefiners:         r.list("extend-refiner"),
		IgnoreRefiners:         r.list("ignore-refiner"),
		IgnoreSubtitles:        r.list("ignore-subtitles"),
		Age:                    r.flag("age"),
		NoUseCtime:             r.is("no-use-ctime"),
		Directory:              r.flag("directory"),
		Encoding:               enc,
		EncodingSet:            encSet,
		SubtitleFormat:         r.flag("subtitle-format"),
		Single:                 r.is("single"),
		ForceExternalSubtitles: r.is("force-external-subtitles"),
		ForceEmbeddedSubtitles: r.is("force-embedded-subtitles"),
		Force:                  r.is("force"),
		SkipWrongFPS:           r.is("skip-wrong-fps"),
		SubtitleCategories:     r.flag("subtitle-categories"),
		MinScore:               r.integer("min-score"),
		CategorySuffix:         r.is("category-suffix"),
		LanguageFormat:         r.flag("language-format"),
		MaxWorkers:             r.integer("max-workers"),
		NoArchives:             r.is("no-archives"),
		UseAbsolutePath:        r.flag("use-absolute-path"),
		Names:                  r.list("name"),
		Config:                 r.flag("config"),
		CacheDir:               r.flag("cache-dir"),
		Logfile:                r.flag("logfile"),
		LogfileLevel:           r.flag("logfile-level"),
		MetadataProvider:       r.flag("metadata-provider"),
		Addic7edAllowSearches:  r.is("addic7ed-allow-searches"),
		BSPlayerSearchURL:      r.flag("bsplayer-search-url"),
		OpenSubComMaxPages:     r.integer("opensubtitlescom-max-result-pages"),
		OMDBForce:              r.is("omdb-force"),
		TMDBForce:              r.is("tmdb-force"),
		TVDBForce:              r.is("tvdb-force"),
		Timeout:                r.duration("timeout", client.DefaultTimeout),
	}
}
