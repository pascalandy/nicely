package client

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// cached is one entry of the qsv cache.
type cached struct {
	Name     string `json:"logical_name"`
	Source   string `json:"source_uri"`
	Records  int64  `json:"record_count"`
	Size     int64  `json:"size_uncompressed"`
	Stored   int64  `json:"size_compressed"`
	TTL      int64  `json:"ttl_secs"`
	Refresh  string `json:"refresh_policy"`
	Compress string `json:"compression"`
}

func (e cached) data() facts {
	return facts{
		"name": e.Name, "source": e.Source, "record_count": e.Records, "size": e.Size, "stored_size": e.Stored,
		"ttl": e.TTL, "refresh": e.Refresh, "always_refresh": e.Refresh == "always", "never_refresh": e.Refresh == "never", "compressed": e.Compress != "none",
	}
}

func (j *job) entries() ([]cached, error) {
	end, err := j.exec(j.program([]string{"get", "cache-list", "--json"}))
	if err != nil {
		return nil, err
	}
	list := []cached{}
	err = decodeJSON(end.Stdout, &list)
	return list, err
}

func (j *job) entry(name string) (cached, error) {
	list, err := j.entries()
	if err != nil {
		return cached{}, err
	}
	for _, e := range list {
		if e.Name == strings.TrimPrefix(name, "dc:") {
			return e, nil
		}
	}
	return cached{}, &NotCachedError{Name: name}
}

// kept lists the cache of the caller, also for a dry run that works on a private cache.
func (j *job) kept() ([]cached, error) {
	p := j.program([]string{"get", "cache-list", "--json"})
	p.Env["QSV_CACHE_DIR"] = os.Getenv("QSV_CACHE_DIR")
	if p.Env["HOME"] != "" {
		p.Env["HOME"] = os.Getenv("HOME")
	}
	end, err := j.exec(p)
	if err != nil {
		return nil, err
	}
	list := []cached{}
	err = decodeJSON(end.Stdout, &list)
	return list, err
}

func (j *job) held(name string) (bool, error) {
	list, err := j.kept()
	return slices.ContainsFunc(list, func(e cached) bool { return e.Name == strings.TrimPrefix(name, "dc:") }), err
}

// checkSource refuses a source whose name the cache already holds. Only cache add --force replaces an entry.
func (j *job) checkSource() error {
	source := j.req.Args["source"]
	if source == "" {
		return nil
	}
	found, err := j.held(j.sourceName())
	if err == nil && found {
		err = &UsageError{Hint: "cached", Detail: j.sourceName()}
	}
	return err
}

func (j *job) sourceName() string {
	if name := j.req.Args["name"]; name != "" {
		return name
	}
	return filepath.Base(j.req.Args["source"])
}

// seed puts the file of the argument source in the cache first.
func (j *job) seed() error {
	if err := j.checkSource(); err != nil {
		return err
	}
	source := j.req.Args["source"]
	if source == "" || j.req.DryRun && j.op.Kind != Any {
		return nil
	}
	name := j.sourceName()
	_, err := j.exec(j.program([]string{"get", "--quiet", "--name=" + name, "--", platform.FileArg(source)}))
	return err
}

func (j *job) cache() (Result, error) {
	switch j.op.Kind {
	case Clean:
		return j.cleanFolder()
	case GeoInfo:
		return j.geoInfo()
	case ModelDelete:
		return j.modelDelete()
	case ModelForget:
		return j.modelForget()
	case GeoDelete:
		return j.geoDelete()
	case CacheWrite:
		return j.cacheWrite()
	case CacheDelete:
		return j.cacheDelete()
	}
	if err := j.seed(); err != nil {
		return Result{}, err
	}
	if j.req.on("verify") {
		return j.cacheVerify()
	}
	list, err := j.entries()
	if err != nil {
		return Result{}, err
	}
	items, text, size := []facts{}, "", 0
	for _, e := range list {
		items = append(items, e.data())
		text += e.Name + "\t" + e.Source + "\n"
		size += len(e.Name)
	}
	return Result{Data: facts{"items": items, "count": len(items), "names_length": size}, Text: text}, nil
}

func (j *job) cacheVerify() (Result, error) {
	end, err := j.start(1)
	if err != nil {
		return Result{}, err
	}
	var list []struct {
		Name string `json:"name"`
		OK   bool   `json:"ok"`
	}
	if err := decodeJSON(end.Stdout, &list); err != nil {
		return Result{}, err
	}
	items, text, passed := []facts{}, "", true
	for _, e := range list {
		items = append(items, facts{"name": e.Name, "intact": e.OK})
		text += e.Name + "\n"
		passed = passed && e.OK
	}
	return Result{Data: facts{"items": items, "count": len(items), "passed": passed}, Text: text}, nil
}

// cacheWrite reads the entry back, because the messages of qsv are for humans.
func (j *job) cacheWrite() (Result, error) {
	name := j.req.Args["name"]
	adds := strings.Contains(j.op.Call, "$&in")
	if adds && !j.req.Force {
		found, err := j.held(name)
		if err != nil {
			return Result{}, err
		}
		if found {
			return Result{}, &OverwriteRequiredError{Path: name}
		}
	}
	if j.req.DryRun {
		if err := j.checkSource(); err != nil {
			return Result{}, err
		}
		if !adds && j.req.Args["source"] == "" {
			if _, err := j.entry(name); err != nil {
				return Result{}, err
			}
		}
		return Result{Data: facts{"name": name}}, nil
	}
	if err := j.seed(); err != nil {
		return Result{}, err
	}
	if !adds {
		if _, err := j.entry(name); err != nil {
			return Result{}, err
		}
	}
	if _, err := j.start(); err != nil {
		return Result{}, err
	}
	e, err := j.entry(name)
	if err != nil {
		return Result{}, err
	}
	return Result{Data: e.data()}, nil
}

func (j *job) cacheDelete() (Result, error) {
	if j.req.DryRun || !j.req.Force {
		if err := j.checkSource(); err != nil {
			return Result{}, err
		}
		list, err := j.kept()
		if err != nil {
			return Result{}, err
		}
		names := []string{}
		for _, e := range list {
			names = append(names, e.Name)
		}
		if j.req.Args["source"] != "" {
			// The run adds this copy first.
			names = append(names, j.sourceName())
		}
		if j.req.DryRun {
			return Result{Data: facts{"cached": names}}, nil
		}
		return Result{}, &DeleteRequiredError{Count: len(names)}
	}
	if err := j.seed(); err != nil {
		return Result{}, err
	}
	before, err := j.entries()
	if err != nil {
		return Result{}, err
	}
	names, size := []string{}, 0
	for _, e := range before {
		names = append(names, e.Name)
		size += len(e.Name)
	}
	if _, err := j.start(); err != nil {
		return Result{}, err
	}
	after, err := j.entries()
	if err != nil {
		return Result{}, err
	}
	return Result{Data: facts{"cached": names, "names_length": size, "deleted_count": len(before) - len(after), "remaining_count": len(after)}}, nil
}

// cleanLine is a line of qsv clean (sources/qsv-runs.txt).
var cleanLine = regexp.MustCompile(`^(?:would remove|removed): (.+) \(([0-9,]+) bytes\)$`)

// cleanEnd is the last line of qsv clean, which tells that its list is whole.
var cleanEnd = regexp.MustCompile(`^(?:Dry-run: would remove|Removed) [0-9,]+ file\(s\), [0-9,]+ bytes\.|^No qsv cache files found to clean\.$`)

func (j *job) cleanFolder() (Result, error) {
	folder := j.req.Args["folder"]
	if info, err := os.Stat(folder); err != nil || !info.IsDir() {
		return Result{}, &UsageError{Hint: "folder", Detail: folder}
	}
	args := append(j.argv(), "--", platform.FileArg(folder))
	names := func(args []string) ([]string, error) {
		end, err := j.exec(j.program(args))
		if err != nil {
			return nil, err
		}
		found, whole := []string{}, false
		for _, line := range lines(string(end.Stdout) + string(end.Stderr)) {
			m := cleanLine.FindStringSubmatch(line)
			switch {
			case m != nil:
				found = append(found, m[1])
			case cleanEnd.MatchString(line):
				whole = true
			case line != "":
				return nil, malformed("list of files")
			}
		}
		if !whole {
			return nil, malformed("list of files")
		}
		return found, nil
	}
	plan, err := names(args)
	if err != nil {
		return Result{}, err
	}
	if j.req.DryRun {
		return Result{Data: facts{"files": plan, "file_count": len(plan)}}, nil
	}
	if len(plan) > 0 && !j.req.Force {
		return Result{}, &DeleteRequiredError{Count: len(plan)}
	}
	done := []string{}
	if len(plan) > 0 {
		if done, err = names(append([]string{args[0], "--force"}, args[1:]...)); err != nil {
			return Result{}, err
		}
	}
	for _, path := range done {
		if _, err := os.Lstat(path); err == nil {
			return Result{}, &RuntimeError{Detail: "qsv kept " + path}
		}
	}
	return Result{Data: facts{"files": done, "file_count": len(done)}}, nil
}

// geoStore is one stored set of answers of online geocoding.
type geoStore struct {
	Provider string `json:"provider"`
	Exists   bool   `json:"exists"`
	Entries  int    `json:"entry_count"`
}

func (j *job) geoStores() ([]geoStore, error) {
	end, err := j.exec(j.program([]string{"geocode", "cache-info"}))
	if err != nil {
		return nil, err
	}
	stores := []geoStore{}
	for _, line := range lines(string(end.Stdout)) {
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var s geoStore
		if err := decodeJSON([]byte(line), &s); err != nil {
			return nil, err
		}
		stores = append(stores, s)
	}
	if len(stores) == 0 {
		return nil, malformed("JSON")
	}
	return stores, nil
}

func entryCount(stores []geoStore) int {
	total := 0
	for _, s := range stores {
		total += s.Entries
	}
	return total
}

func (j *job) geoInfo() (Result, error) {
	stores, err := j.geoStores()
	if err != nil {
		return Result{}, err
	}
	text, err := json.Marshal(stores)
	if err != nil {
		return Result{}, &RuntimeError{Detail: err.Error()}
	}
	return Result{Data: facts{"stores": stores, "count": len(stores), "entry_count": entryCount(stores)}, Text: string(text) + "\n"}, nil
}

func (j *job) geoDelete() (Result, error) {
	before, err := j.geoStores()
	if err != nil {
		return Result{}, err
	}
	total := entryCount(before)
	if j.req.DryRun {
		return Result{Data: facts{"entry_count": total}}, nil
	}
	if !j.req.Force {
		return Result{}, &DeleteRequiredError{Count: total}
	}
	if _, err := j.start(); err != nil {
		return Result{}, err
	}
	after, err := j.geoStores()
	if err != nil {
		return Result{}, err
	}
	return Result{Data: facts{"deleted_count": total - entryCount(after), "remaining_count": entryCount(after)}}, nil
}
