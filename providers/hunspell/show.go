package hunspell

import (
	"context"
	"strings"

	"github.com/pascalandy/nicely/providers/hunspell/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func printLines(call provider.Call, lines []string) {
	for _, line := range lines {
		provider.PrintLine(call, line)
	}
}

func listing(key string, mode client.Mode) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		input := argAt(call.Args, 0)
		found, err := hunspell.List(ctx, call, input, options(call), mode)
		if err != nil {
			return mapError(call, err)
		}
		printLines(call, found.Items)
		return answer(call, fields{"input": input, "count": len(found.Items), key: found.Items}, found.Lost)
	}
}

func handleLines(ctx context.Context, call provider.Call) contract.Outcome {
	if call.Flags["correct"] == "true" {
		return listing("lines", client.CorrectLines)(ctx, call)
	}
	return listing("lines", client.BadLines)(ctx, call)
}

func handleEntries(ctx context.Context, call provider.Call) contract.Outcome {
	input := argAt(call.Args, 0)
	found, err := hunspell.Entries(ctx, call, input, options(call))
	if err != nil {
		return mapError(call, err)
	}
	printLines(call, found.Items)
	return answer(call, fields{"input": input, "count": len(found.Items), "words": found.Items}, found.Lost)
}

func handleSedScript(ctx context.Context, call provider.Call) contract.Outcome {
	input := argAt(call.Args, 0)
	found, err := hunspell.SedScript(ctx, call, input, options(call))
	if err != nil {
		return mapError(call, err)
	}
	printLines(call, found.Items)
	script := ""
	if len(found.Items) > 0 {
		script = strings.Join(found.Items, "\n") + "\n"
	}
	return answer(call, fields{"input": input, "count": len(found.Items), "script": script}, found.Lost)
}

func handleCheck(ctx context.Context, call provider.Call) contract.Outcome {
	input := argAt(call.Args, 0)
	report, err := hunspell.Check(ctx, call, input, options(call))
	if err != nil {
		return mapError(call, err)
	}
	misses := make([]fields, 0, len(report.Misses))
	for _, miss := range report.Misses {
		item := fields{"line": miss.Line, "word": miss.Word, "suggestions": miss.Suggestions}
		if miss.Column > 0 {
			item["column"] = miss.Column
		}
		misses = append(misses, item)
		line := "hunspell.text.miss"
		if len(miss.Suggestions) == 0 {
			line = "hunspell.text.miss_alone"
		}
		provider.PrintLine(call, call.Printer.T(line, fields{
			"Line": miss.Line, "Word": miss.Word, "Suggestions": strings.Join(miss.Suggestions, ", "),
		}))
	}
	provider.PrintLine(call, call.Printer.T("hunspell.text.checked", fields{"Words": report.Words, "Misspelled": len(misses)}))
	return answer(call, fields{
		"input": input, "word_count": report.Words, "correct_count": report.Correct,
		"misspelled_count": len(misses), "misspellings": misses,
	}, report.Lost)
}

func handleLocate(ctx context.Context, call provider.Call) contract.Outcome {
	input := argAt(call.Args, 0)
	found, lost, err := hunspell.Locate(ctx, call, input, options(call))
	if err != nil {
		return mapError(call, err)
	}
	places := make([]fields, 0, len(found))
	suggested := 0
	for _, place := range found {
		item := fields{"line": place.Line, "word": place.Word}
		line := "hunspell.text.miss_alone"
		if place.Suggestion != "" {
			item["suggestion"] = place.Suggestion
			line = "hunspell.text.miss"
			suggested++
		}
		places = append(places, item)
		provider.PrintLine(call, call.Printer.T(line, fields{"Line": place.Line, "Word": place.Word, "Suggestions": place.Suggestion}))
	}
	return answer(call, fields{"input": input, "count": len(places), "suggested_count": suggested, "locations": places}, lost)
}

func reading(key, flag string) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		input := argAt(call.Args, 0)
		words, lost, err := hunspell.Read(ctx, call, input, options(call), flag)
		if err != nil {
			return mapError(call, err)
		}
		items := make([]fields, 0, len(words))
		known := 0
		for _, word := range words {
			if len(word.Readings) > 0 {
				known++
			}
			items = append(items, fields{"word": word.Word, key: word.Readings})
			provider.PrintLine(call, word.Word+": "+strings.Join(word.Readings, "; "))
		}
		return answer(call, fields{"input": input, "word_count": len(items), "known_count": known, "words": items}, lost)
	}
}

func handleTrace(ctx context.Context, call provider.Call) contract.Outcome {
	input := argAt(call.Args, 0)
	decisions, lost, err := hunspell.Trace(ctx, call, input, options(call))
	if err != nil {
		return mapError(call, err)
	}
	items := make([]fields, 0, len(decisions))
	correct := 0
	for _, d := range decisions {
		if d.Correct {
			correct++
		}
		items = append(items, fields{"word": d.Word, "correct": d.Correct, "records": d.Records})
		provider.PrintLine(call, d.Word)
		for _, record := range d.Records {
			provider.PrintLine(call, "  "+record)
		}
	}
	return answer(call, fields{"input": input, "word_count": len(items), "correct_count": correct, "words": items}, lost)
}

func handleSuffixes(ctx context.Context, call provider.Call) contract.Outcome {
	word := argAt(call.Args, 0)
	forms, err := hunspell.Suffixes(ctx, call, word, options(call))
	if err != nil {
		return mapError(call, err)
	}
	printLines(call, forms)
	return answer(call, fields{"word": word, "count": len(forms), "forms": forms}, false)
}

func handleDictionaries(ctx context.Context, call provider.Call) contract.Outcome {
	found, err := hunspell.Dictionaries(ctx, call, call.Flags["dictionary"])
	if err != nil {
		return mapError(call, err)
	}
	if len(found.Available) == 0 {
		provider.PrintLine(call, call.Printer.T("hunspell.text.no_dictionary"))
	}
	printLines(call, found.Available)
	return answer(call, fields{
		"count": len(found.Available), "dictionaries": found.Available, "search_path": found.SearchPath,
		"loaded_count": len(found.Loaded), "loaded_files": found.Loaded,
	}, false)
}
