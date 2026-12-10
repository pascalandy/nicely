package client

import "strings"

// FilterOpts holds HandBrakeCLI video filter flags.
type FilterOpts struct {
	CombDetect       string
	NoCombDetect     bool
	Deinterlace      string
	NoDeinterlace    bool
	Bwdif            string
	NoBwdif          bool
	Decomb           string
	NoDecomb         bool
	Detelecine       string
	NoDetelecine     bool
	HQDN3D           string
	NoHQDN3D         bool
	NLMeans          string
	NoNLMeans        bool
	NLMeansTune      string
	ChromaSmooth     string
	NoChromaSmooth   bool
	ChromaSmoothTune string
	Unsharp          string
	NoUnsharp        bool
	UnsharpTune      string
	Lapsharp         string
	NoLapsharp       bool
	LapsharpTune     string
	Deblock          string
	NoDeblock        bool
	DeblockTune      string
	Rotate           string
	Pad              string
	Colorspace       string
	Grayscale        bool
	NoGrayscale      bool
}

// SubtitleOpts holds HandBrakeCLI embedded and external subtitle flags.
type SubtitleOpts struct {
	LangList       string
	AllSubtitles   bool
	FirstSubtitle  bool
	Subtitle       string
	KeepSubName    bool
	NoKeepSubName  bool
	SubName        string
	SubtitleForced string
	SubtitleBurned string
	SubtitleDef    string
	NativeLanguage string
	NativeDub      bool
	SRTFiles       []string
	SRTCodeset     string
	SRTOffset      string
	SRTLang        string
	SRTDefault     string
	SRTBurn        string
	SSAFiles       []string
	SSAOffset      string
	SSALang        string
	SSADefault     string
	SSABurn        string
}

func buildFilterArgs(f FilterOpts) ([]string, error) {
	var args []string
	args = appendOptionalArgFlag(args, "--comb-detect", f.CombDetect)
	args = appendBoolFlag(args, f.NoCombDetect, "--no-comb-detect")
	args = appendOptionalArgFlag(args, "--deinterlace", f.Deinterlace)
	args = appendBoolFlag(args, f.NoDeinterlace, "--no-deinterlace")
	args = appendOptionalArgFlag(args, "--bwdif", f.Bwdif)
	args = appendBoolFlag(args, f.NoBwdif, "--no-bwdif")
	args = appendOptionalArgFlag(args, "--decomb", f.Decomb)
	args = appendBoolFlag(args, f.NoDecomb, "--no-decomb")
	args = appendOptionalArgFlag(args, "--detelecine", f.Detelecine)
	args = appendBoolFlag(args, f.NoDetelecine, "--no-detelecine")
	args = appendOptionalArgFlag(args, "--hqdn3d", f.HQDN3D)
	args = appendBoolFlag(args, f.NoHQDN3D, "--no-hqdn3d")
	args = appendOptionalArgFlag(args, "--nlmeans", f.NLMeans)
	args = appendBoolFlag(args, f.NoNLMeans, "--no-nlmeans")
	if f.NLMeansTune != "" {
		if err := ValidateChoice("nlmeans-tune", f.NLMeansTune, ValidNLMeansTunes); err != nil {
			return nil, err
		}
		args = append(args, "--nlmeans-tune", f.NLMeansTune)
	}
	args = appendOptionalArgFlag(args, "--chroma-smooth", f.ChromaSmooth)
	args = appendBoolFlag(args, f.NoChromaSmooth, "--no-chroma-smooth")
	if f.ChromaSmoothTune != "" {
		if err := ValidateChoice("chroma-smooth-tune", f.ChromaSmoothTune, ValidChromaTunes); err != nil {
			return nil, err
		}
		args = append(args, "--chroma-smooth-tune", f.ChromaSmoothTune)
	}
	args = appendOptionalArgFlag(args, "--unsharp", f.Unsharp)
	args = appendBoolFlag(args, f.NoUnsharp, "--no-unsharp")
	if f.UnsharpTune != "" {
		if err := ValidateChoice("unsharp-tune", f.UnsharpTune, ValidUnsharpTunes); err != nil {
			return nil, err
		}
		args = append(args, "--unsharp-tune", f.UnsharpTune)
	}
	args = appendOptionalArgFlag(args, "--lapsharp", f.Lapsharp)
	args = appendBoolFlag(args, f.NoLapsharp, "--no-lapsharp")
	if f.LapsharpTune != "" {
		if err := ValidateChoice("lapsharp-tune", f.LapsharpTune, ValidLapsharpTunes); err != nil {
			return nil, err
		}
		args = append(args, "--lapsharp-tune", f.LapsharpTune)
	}
	args = appendOptionalArgFlag(args, "--deblock", f.Deblock)
	args = appendBoolFlag(args, f.NoDeblock, "--no-deblock")
	if f.DeblockTune != "" {
		if err := ValidateChoice("deblock-tune", f.DeblockTune, ValidDeblockTunes); err != nil {
			return nil, err
		}
		args = append(args, "--deblock-tune", f.DeblockTune)
	}
	args = appendOptionalArgFlag(args, "--rotate", f.Rotate)
	args = appendStrFlag(args, "--pad", f.Pad)
	args = appendStrFlag(args, "--colorspace", f.Colorspace)
	args = appendBoolFlag(args, f.Grayscale, "--grayscale")
	args = appendBoolFlag(args, f.NoGrayscale, "--no-grayscale")
	return args, nil
}

func buildSubtitleArgs(s SubtitleOpts) ([]string, error) {
	var args []string
	args = appendStrFlag(args, "--subtitle-lang-list", s.LangList)
	args = appendBoolFlag(args, s.AllSubtitles, "--all-subtitles")
	args = appendBoolFlag(args, s.FirstSubtitle, "--first-subtitle")
	args = appendStrFlag(args, "--subtitle", s.Subtitle)
	args = appendBoolFlag(args, s.KeepSubName, "--keep-subname")
	args = appendBoolFlag(args, s.NoKeepSubName, "--no-keep-subname")
	args = appendStrFlag(args, "--subname", s.SubName)
	args = appendOptionalArgFlag(args, "--subtitle-forced", s.SubtitleForced)
	args = appendOptionalArgFlag(args, "--subtitle-burned", s.SubtitleBurned)
	args = appendOptionalArgFlag(args, "--subtitle-default", s.SubtitleDef)
	args = appendStrFlag(args, "--native-language", s.NativeLanguage)
	args = appendBoolFlag(args, s.NativeDub, "--native-dub")
	if len(s.SRTFiles) > 0 {
		for _, path := range s.SRTFiles {
			if err := ValidateRegularFile(path, "srt-file"); err != nil {
				return nil, err
			}
		}
		args = append(args, "--srt-file", strings.Join(s.SRTFiles, ","))
	}
	args = appendStrFlag(args, "--srt-codeset", s.SRTCodeset)
	args = appendStrFlag(args, "--srt-offset", s.SRTOffset)
	args = appendStrFlag(args, "--srt-lang", s.SRTLang)
	args = appendOptionalArgFlag(args, "--srt-default", s.SRTDefault)
	args = appendOptionalArgFlag(args, "--srt-burn", s.SRTBurn)
	if len(s.SSAFiles) > 0 {
		for _, path := range s.SSAFiles {
			if err := ValidateRegularFile(path, "ssa-file"); err != nil {
				return nil, err
			}
		}
		args = append(args, "--ssa-file", strings.Join(s.SSAFiles, ","))
	}
	args = appendStrFlag(args, "--ssa-offset", s.SSAOffset)
	args = appendStrFlag(args, "--ssa-lang", s.SSALang)
	args = appendOptionalArgFlag(args, "--ssa-default", s.SSADefault)
	args = appendOptionalArgFlag(args, "--ssa-burn", s.SSABurn)
	return args, nil
}
