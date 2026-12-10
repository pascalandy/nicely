package client

import "testing"

func TestParsersRejectMalformedShapes(t *testing.T) {
	_, err := parseScanJSON([]byte("not json"))
	assertClientError(t, err, "RUNTIME", 1)
	_, err = parseScanJSON([]byte("Version: {}\nJSON Title Set: {\"TitleList\":[{}]}\n"))
	assertClientError(t, err, "RUNTIME", 1)
	_, err = parseScanJSON([]byte("Version: {\"Version\":{\"Major\":1,\"Minor\":11,\"Point\":2}}\nJSON Title Set: {\"TitleList\":[{}]}\n"))
	assertClientError(t, err, "RUNTIME", 1)
	_, err = parseScanJSON([]byte("Version: {\"Version\":{\"Major\":1,\"Minor\":11,\"Point\":2}}\nJSON Title Set: {\"TitleList\":[{\"Index\":1,\"Path\":\"/a.mkv\",\"Container\":\"mkv\",\"VideoCodec\":\"h264\",\"Geometry\":{\"Width\":320,\"Height\":240},\"AudioList\":[{}]}]}\n"))
	assertClientError(t, err, "RUNTIME", 1)
	_, err = parseScanJSON([]byte("Version: {\"Version\":{\"Major\":1,\"Minor\":11,\"Point\":2}}\nJSON Title Set: {\"TitleList\":[{\"Index\":1,\"Path\":\"/a.mkv\",\"Container\":\"mkv\",\"VideoCodec\":\"h264\",\"Geometry\":{\"Width\":320,\"Height\":240,\"PAR\":{\"Num\":1,\"Den\":1}},\"FrameRate\":{\"Num\":24,\"Den\":1},\"Duration\":{\"Hours\":0,\"Minutes\":0,\"Seconds\":1,\"Ticks\":90000},\"AudioList\":[{}]}]}\n"))
	assertClientError(t, err, "RUNTIME", 1)
	_, err = parseScanJSON([]byte("Version: {\"Version\":{\"Major\":1,\"Minor\":11,\"Point\":2}}\nJSON Title Set: {\"TitleList\":[{\"Index\":1,\"Path\":\"/a.mkv\",\"Container\":\"mkv\",\"VideoCodec\":\"h264\",\"Geometry\":{\"Width\":320,\"Height\":240,\"PAR\":{\"Num\":1,\"Den\":1}},\"FrameRate\":{\"Num\":24,\"Den\":1},\"Duration\":{\"Hours\":0,\"Minutes\":0,\"Seconds\":1,\"Ticks\":90000},\"SubtitleList\":[{}]}]}\n"))
	assertClientError(t, err, "RUNTIME", 1)
	_, err = parseScanJSON([]byte("Version: {\"Version\":{\"Major\":1,\"Minor\":11,\"Point\":2}}\nJSON Title Set: {\"TitleList\":[{\"Index\":1,\"Path\":\"/a.mkv\",\"Container\":\"mkv\",\"VideoCodec\":\"h264\",\"Geometry\":{\"Width\":320,\"Height\":240,\"PAR\":{\"Num\":1,\"Den\":1}},\"FrameRate\":{\"Num\":24,\"Den\":1},\"Duration\":{\"Hours\":0,\"Minutes\":0,\"Seconds\":1,\"Ticks\":90000},\"ChapterList\":[{}]}]}\n"))
	assertClientError(t, err, "RUNTIME", 1)

	_, err = parsePresetList([]byte("[12:00:00] hb_init\nHandBrake has exited.\n"))
	assertClientError(t, err, "RUNTIME", 1)
	_, err = parsePresetList([]byte("changed output\n"))
	assertClientError(t, err, "RUNTIME", 1)
	_, err = parsePresetList([]byte("changed output\nHandBrake has exited.\n"))
	assertClientError(t, err, "RUNTIME", 1)

	_, err = parseEncoderList([]byte("garbage\n"), "--encoder-preset")
	assertClientError(t, err, "RUNTIME", 1)
	_, err = parseEncoderList([]byte("Available --encoder-preset values for '(null)' encoder:\n    auto\n"), "--encoder-preset")
	assertClientError(t, err, "USAGE_INVALID", 2)

	_, err = parsePresetDocument([]byte(`{"PresetList":[]}`))
	assertClientError(t, err, "RUNTIME", 1)
	_, err = parsePresetDocument([]byte(`{"PresetList":[{}]}`))
	assertClientError(t, err, "RUNTIME", 1)
	_, err = parsePresetDocument([]byte(`{"VersionMajor":72,"VersionMinor":0,"VersionMicro":0,"PresetList":[{}]}`))
	assertClientError(t, err, "RUNTIME", 1)
}

func TestParsePresetListHandlesCategoriesAndCustom(t *testing.T) {
	raw := "[12:00:00] hb_init\nGeneral/\n    Fast 1080p30\n        H.264 video\n        in MP4.\nCustom Preset\n    My custom description\nHandBrake has exited.\n"
	got, err := parsePresetList([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2: %#v", len(got), got)
	}
	if got[0].Category != "General" || got[0].Name != "Fast 1080p30" || got[0].Description != "H.264 video in MP4." {
		t.Fatalf("entry 0 = %#v", got[0])
	}
	if got[1].Category != "" || got[1].Name != "Custom Preset" || got[1].Description != "My custom description" {
		t.Fatalf("entry 1 = %#v", got[1])
	}
}
