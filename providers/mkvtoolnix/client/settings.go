package client

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// setting is one option that applies to one track, as FILE:TRACK:VALUE.
type setting struct {
	// option is the option of mkvmerge.
	option string
	// kind is the only track type that takes the option. An empty kind takes each type.
	kind    string
	pattern *regexp.Regexp
	// seen tells whether a track of the output holds the value. A nil function leaves the value unchecked,
	// because mkvmerge -J shows no property that proves it.
	seen func(out Track, value string) bool
}

const (
	video     = "video"
	audio     = "audio"
	subtitles = "subtitles"
)

var (
	anyText   = regexp.MustCompile(`(?s)^.*$`)
	floatText = `\d+(\.\d+)?`
)

// flagNames maps the name of a track flag to the option of mkvmerge and to the property of -J.
var flagNames = map[string][2]string{
	"default":           {"--default-track-flag", "default_track"},
	"enabled":           {"--track-enabled-flag", "enabled_track"},
	"forced":            {"--forced-display-flag", "forced_track"},
	"hearing-impaired":  {"--hearing-impaired-flag", "flag_hearing_impaired"},
	"visual-impaired":   {"--visual-impaired-flag", "flag_visual_impaired"},
	"text-descriptions": {"--text-descriptions-flag", "flag_text_descriptions"},
	"original":          {"--original-flag", "flag_original"},
	"commentary":        {"--commentary-flag", "flag_commentary"},
}

// stereoModes and emphases hold the names of sources/mkvmerge-lists.txt. The place of a stereo mode is its number.
var stereoModes = []string{
	"mono", "side_by_side_left_first", "top_bottom_right_first", "top_bottom_left_first", "checkerboard_right_first",
	"checkerboard_left_first", "row_interleaved_right_first", "row_interleaved_left_first", "column_interleaved_right_first",
	"column_interleaved_left_first", "anaglyph_cyan_red", "side_by_side_right_first", "anaglyph_green_magenta",
	"both_eyes_laced_left_first", "both_eyes_laced_right_first",
}

var emphases = map[string]int64{
	"none": 0, "cd_audio": 1, "ccit_j_17": 3, "fm_50": 4, "fm_75": 5, "phono_riaa": 10, "phono_iec_n78": 11, "phono_teldec": 12,
	"phono_emi": 13, "phono_columbia_lp": 14, "phono_london": 15, "phono_nartb": 16,
}

// trackSettings maps each flag of merge that takes FILE:TRACK:VALUE. The flag track-flag has its own table.
var trackSettings = map[string]setting{
	"language": {"--language", "", regexp.MustCompile(`^[A-Za-z0-9-]+$`), func(t Track, v string) bool {
		tag := t.text("language_ietf")
		return strings.EqualFold(v, "und") == (tag == "und" || tag == "")
	}},
	"track-name": {"--track-name", "", anyText, func(t Track, v string) bool { return t.text("track_name") == v }},
	"sync": {"--sync", "", regexp.MustCompile(`^-?\d+(,` + floatText + `(/` + floatText + `)?)?$`), func(t Track, v string) bool {
		delay, _, drift := strings.Cut(v, ",")
		ms, err := strconv.ParseInt(delay, 10, 64)
		return err == nil && (drift || t.number("minimum_timestamp") >= ms*1e6)
	}},
	"compression": {"--compression", "", regexp.MustCompile(`^(none|zlib)$`), func(t Track, v string) bool {
		return t.text("content_encoding_algorithms") == map[string]string{"none": "", "zlib": "0"}[v]
	}},
	"cues": {"--cues", "", regexp.MustCompile(`^(none|iframes|all)$`), func(t Track, v string) bool {
		return (t.number("num_index_entries") > 0) == (v != "none")
	}},
	// A zero makes mkvmerge crash with a division by zero.
	"default-duration": {"--default-duration", "", regexp.MustCompile(`^0*[1-9]\d*(\.\d+)?(/0*[1-9]\d*)?(s|ms|us|ns|fps|p|i)$`), func(t Track, _ string) bool {
		return t.number("default_duration") > 0
	}},
	"display-dimensions": {"--display-dimensions", video, regexp.MustCompile(`^[1-9]\d*x[1-9]\d*$`), func(t Track, v string) bool {
		return t.text("display_dimensions") == v
	}},
	"aspect-ratio": {"--aspect-ratio", video, regexp.MustCompile(`^0*[1-9]\d*(\.\d+)?(/0*[1-9]\d*)?$`), hasRatio},
	"cropping":     {"--cropping", video, regexp.MustCompile(`^\d+,\d+,\d+,\d+$`), func(t Track, v string) bool { return t.text("cropping") == v }},
	"stereo-mode": {"--stereo-mode", video, regexp.MustCompile(`^(` + strings.Join(stereoModes, "|") + `)$`), func(t Track, v string) bool {
		return t.number("stereo_mode") == int64(slices.Index(stereoModes, v))
	}},
	"audio-emphasis": {"--audio-emphasis", audio, regexp.MustCompile(`^[a-z0-9_]+$`), func(t Track, v string) bool {
		n, known := emphases[v]
		return known && t.number("audio_emphasis") == n
	}},
	"sub-charset": {"--sub-charset", subtitles, regexp.MustCompile(`^[A-Za-z0-9._:-]+$`), nil},
	"timestamps":  {"--timestamps", "", anyText, nil},
	"track-tags":  {"--tags", "", anyText, nil},
}

// hasRatio allows the pixel that mkvmerge rounds.
func hasRatio(t Track, value string) bool {
	top, bottom, fraction := strings.Cut(value, "/")
	ratio, err := strconv.ParseFloat(top, 64)
	if fraction && err == nil {
		var divisor float64
		divisor, err = strconv.ParseFloat(bottom, 64)
		ratio /= divisor
	}
	w, h, _ := strings.Cut(t.text("display_dimensions"), "x")
	width, wErr := strconv.ParseFloat(w, 64)
	height, hErr := strconv.ParseFloat(h, 64)
	if err != nil || wErr != nil || hErr != nil {
		return false
	}
	return math.Abs(width-height*ratio) <= 1 || math.Abs(height-width/ratio) <= 1
}

// change is one setting that the caller asked for one track.
type change struct {
	flag, value string
	setting
	file, track int
}

// splitTarget reads FILE:TRACK:VALUE.
func splitTarget(flag, text string) (file, track int, value string, err error) {
	parts := strings.SplitN(text, ":", 3)
	if len(parts) == 3 {
		f, fErr := strconv.ParseUint(parts[0], 10, 16)
		t, tErr := strconv.ParseUint(parts[1], 10, 31)
		if fErr == nil && tErr == nil {
			return int(f), int(t), parts[2], nil
		}
	}
	return 0, 0, "", invalid("track-value", "--%s %s", flag, text)
}

// readChanges reads each flag that names a track. The order of the flags stays the order of the caller.
func readChanges(lists map[string][]string) ([]change, error) {
	var found []change
	for _, flag := range changeFlags() {
		for _, text := range lists[flag] {
			file, track, value, err := splitTarget(flag, text)
			if err != nil {
				return nil, err
			}
			s := trackSettings[flag]
			if flag == "track-flag" {
				if s, value, err = flagSetting(text, value); err != nil {
					return nil, err
				}
			}
			_, emphasis := emphases[value]
			if !s.pattern.MatchString(value) || flag == "audio-emphasis" && !emphasis {
				return nil, invalid(flag, "--%s %s", flag, text)
			}
			found = append(found, change{flag, value, s, file, track})
		}
	}
	return found, nil
}

func changeFlags() []string {
	flags := []string{"track-flag"}
	for flag := range trackSettings {
		flags = append(flags, flag)
	}
	slices.Sort(flags)
	return flags
}

func flagSetting(text, value string) (setting, string, error) {
	name, state, given := strings.Cut(value, "=")
	names, known := flagNames[name]
	if !given {
		state = "1"
	}
	if !known || state != "0" && state != "1" {
		return setting{}, "", invalid("track-flag", "--track-flag %s", text)
	}
	return setting{names[0], "", anyText, func(t Track, v string) bool {
		set, _ := t.Properties[names[1]].(bool)
		return set == (v == "1")
	}}, state, nil
}
