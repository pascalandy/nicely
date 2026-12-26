package client

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

type options map[string]string

func (o options) on(k string) bool { return o[k] == "true" }

var (
	clock   = regexp.MustCompile("^(%[aAbBcdHIjmMpSUwWxXyYZf%]|[- /:.,T]){1,64}$")
	decimal = regexp.MustCompile("^%([.][0-9]{1,2})?[fFeEgG]$")
)

func (o options) selectSheets(sheets []sheet) ([]sheet, []string, error) {
	var args []string
	if o["name"] != "" && o["sheet"] != "" || o.on("all") && (o["name"] != "" || o["sheet"] != "") || !o.on("all") && (o["include"] != "" || o["exclude"] != "" || o.on("visible")) {
		return nil, nil, usage
	}
	if o.on("all") {
		args = append(args, "-a")
		for _, key := range []string{"include", "exclude"} {
			pattern := o[key]
			if pattern == "" {
				continue
			}
			re, err := regexp.Compile("^(?:" + pattern + ")")
			if err != nil {
				return nil, nil, usage
			}
			var keep []sheet
			for _, s := range sheets {
				if re.MatchString(s.Name) == (key == "include") {
					keep = append(keep, s)
				}
			}
			sheets = keep
		}
		if o.on("visible") {
			var keep []sheet
			for _, s := range sheets {
				if s.State != "hidden" && s.State != "veryHidden" {
					keep = append(keep, s)
				}
			}
			sheets = keep
		}
		var names []string
		for _, s := range sheets {
			names = append(names, regexp.QuoteMeta(s.Name))
		}
		args = append(args, "-I=^(?:"+strings.Join(names, "|")+")$")
	} else if name := o["name"]; name != "" {
		args = append(args, "--sheetname="+name)
		var found []sheet
		for _, s := range sheets {
			if s.Name == name {
				found = append(found, s)
			}
		}
		sheets = found
	} else {
		n := 1
		if v := o["sheet"]; v != "" {
			var err error
			n, err = strconv.Atoi(v)
			if err != nil || n < 1 {
				return nil, nil, usage
			}
			args = append(args, "-s", strconv.Itoa(n))
		}
		if n > len(sheets) {
			return nil, nil, missing
		}
		sheets = sheets[n-1 : n]
	}
	if len(sheets) == 0 {
		return nil, nil, missing
	}
	for _, k := range []string{"date", "time", "float", "delimiter", "quoting"} {
		v := o[k]
		if v == "" {
			continue
		}
		switch k {
		case "date", "time":
			if !clock.MatchString(v) {
				return nil, nil, usage
			}
		case "float":
			if !decimal.MatchString(v) {
				return nil, nil, usage
			}
		case "delimiter":
			if v != "tab" && (utf8.RuneCountInString(v) != 1 || strings.ContainsAny(v, "\n\r\"\x00")) {
				return nil, nil, usage
			}
		case "quoting":
			switch v {
			case "minimal", "none", "all", "nonnumeric":
			default:
				return nil, nil, usage
			}
		}
		flag := map[string]string{"date": "-f", "time": "-t", "float": "--floatformat", "delimiter": "-d", "quoting": "-q"}[k]
		args = append(args, flag+"="+v)
	}
	if o.on("merge") {
		args = append(args, "-m")
	}
	if o.on("hyperlinks") {
		args = append(args, "--hyperlinks")
	}
	if o.on("include-hidden-rows") {
		args = append(args, "--include-hidden-rows")
	}
	return sheets, args, nil
}
