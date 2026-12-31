package eagle

import (
	"cmp"
	"context"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/providers/eagle/batch"
	"github.com/pascalandy/nicely/providers/eagle/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

const (
	codeUnreachable          contract.Code = "EAGLE_UNREACHABLE"
	codeLMUnreachable        contract.Code = "EAGLE_LM_UNREACHABLE"
	codeFolderNotFound       contract.Code = "EAGLE_FOLDER_NOT_FOUND"
	codeFolderAmbiguous      contract.Code = "EAGLE_FOLDER_AMBIGUOUS"
	codeModelNotFound        contract.Code = "EAGLE_MODEL_NOT_FOUND"
	codeModelNoVision        contract.Code = "EAGLE_MODEL_NO_VISION"
	codeReasoningUnsupported contract.Code = "EAGLE_REASONING_UNSUPPORTED"
	codePromptInvalid        contract.Code = "EAGLE_PROMPT_INVALID"
	codePartialFailure       contract.Code = "EAGLE_PARTIAL_FAILURE"
)

func displayList(items []string) string {
	safe := make([]string, len(items))
	for i, s := range items {
		safe[i] = provider.Display(s)
	}
	return strings.Join(safe, ", ")
}

func mapError(call provider.Call, err error) contract.Outcome {
	if errors.Is(err, context.Canceled) {
		return contract.Outcome{}
	}
	var unreach *client.UnreachableError
	if errors.As(err, &unreach) {
		return provider.Fail(call, codeUnreachable, "eagle.error.unreachable", "eagle.hint.unreachable", fields{"URL": unreach.URL, "Detail": provider.Display(unreach.Detail)})
	}
	var lmUnreach *client.LMUnreachableError
	if errors.As(err, &lmUnreach) {
		return provider.Fail(call, codeLMUnreachable, "eagle.error.lm_unreachable", "eagle.hint.lm_unreachable", fields{"URL": lmUnreach.URL, "Detail": provider.Display(lmUnreach.Detail)})
	}
	var notFound *batch.FolderNotFoundError
	if errors.As(err, &notFound) {
		return provider.Fail(call, codeFolderNotFound, "eagle.error.folder_not_found", "eagle.hint.folder_not_found", fields{"Folder": provider.Display(notFound.Query)})
	}
	var ambig *batch.AmbiguousFolderError
	if errors.As(err, &ambig) {
		return provider.Fail(call, codeFolderAmbiguous, "eagle.error.folder_ambiguous", "eagle.hint.folder_ambiguous", fields{"Folder": provider.Display(ambig.Query), "Matches": ambig.FormatMatches()})
	}
	var modelMissing *client.ModelNotFoundError
	if errors.As(err, &modelMissing) {
		return provider.Fail(call, codeModelNotFound, "eagle.error.model_not_found", "eagle.hint.model_not_found", fields{"Model": provider.Display(modelMissing.Model), "URL": modelMissing.URL})
	}
	var noVision *client.ModelNoVisionError
	if errors.As(err, &noVision) {
		return provider.Fail(call, codeModelNoVision, "eagle.error.model_no_vision", "eagle.hint.model_no_vision", fields{"Model": provider.Display(noVision.Model)})
	}
	var badReason *client.ReasoningUnsupportedError
	if errors.As(err, &badReason) {
		return provider.Fail(call, codeReasoningUnsupported, "eagle.error.reasoning_unsupported", "eagle.hint.reasoning_unsupported", fields{
			"Model":     provider.Display(badReason.Model),
			"Reasoning": provider.Display(badReason.Reasoning),
			"Allowed":   displayList(badReason.Allowed),
		})
	}
	var apiErr *client.APIError
	if errors.As(err, &apiErr) {
		lower := strings.ToLower(apiErr.Message)
		if strings.Contains(lower, "invalid api token") || strings.Contains(lower, "authentication rejected") {
			return provider.Fail(call, codeUnreachable, "eagle.error.unreachable", "eagle.hint.unreachable", fields{"URL": cmp.Or(apiErr.URL, apiErr.Endpoint), "Detail": provider.Display(apiErr.Message)})
		}
		return provider.Fail(call, contract.Runtime, "eagle.error.runtime", "eagle.hint.runtime", fields{"Detail": provider.Display(apiErr.Message)})
	}
	return provider.Fail(call, contract.Runtime, "eagle.error.runtime", "eagle.hint.runtime", fields{"Detail": provider.Display(err.Error())})
}
