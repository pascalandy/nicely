package client

import (
	"encoding/json"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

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

// rehearse tries the call on an empty private cache, with its source, so a wrong value fails before the cache of the caller changes.
func (j *job) rehearse() error {
	run := func(args []string) error {
		p := j.program(args)
		p.Env["QSV_CACHE_DIR"], p.Env["HOME"] = j.ws.path("tmp"), j.ws.path("tmp")
		_, err := j.exec(p)
		return err
	}
	if source := j.req.Args["source"]; source != "" {
		if err := run([]string{"get", "--quiet", "--name=" + j.sourceName(), "--", platform.FileArg(source)}); err != nil {
			return err
		}
	}
	return run(j.argv())
}

func (j *job) geoDelete() (Result, error) {
	if err := j.rehearse(); err != nil {
		return Result{}, err
	}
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
