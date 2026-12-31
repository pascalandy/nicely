package eagle

import "encoding/json"

const (
	defaultPrompt = "Décris cette image en français canadien en 2 ou 3 phrases factuelles. Commence par le sujet principal, puis l'action, le lieu, les détails distinctifs et tout texte visible important entre guillemets dans sa langue originale. N'invente aucun nom ou lieu, ne parle pas de l'ambiance ou de l'émotion, n'ajoute aucun préambule. Réponds uniquement avec la description."
	pageSize      = 1000
)

type folder struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	ParentID string   `json:"parentId"`
	Parent   string   `json:"parent"`
	Children []folder `json:"children"`
}
type item struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Annotation   string   `json:"annotation"`
	Tags         []string `json:"tags"`
	FilePath     string   `json:"filePath"`
	FileURL      string   `json:"fileURL"`
	URL          string   `json:"url"`
	ThumbnailURL string   `json:"thumbnailURL"`
}
type counts struct {
	Total               int `json:"total"`
	TaggedToSkip        int `json:"tagged_to_skip"`
	DescribedWithoutTag int `json:"already_described_without_tag"`
	ToProcess           int `json:"to_process"`
}
type answer struct {
	DryRun             bool         `json:"dry_run,omitempty"`
	RunID              string       `json:"run_id"`
	Folder             string       `json:"folder"`
	IncludeDescendants bool         `json:"include_descendants"`
	Replace            bool         `json:"replace"`
	Counts             counts       `json:"counts"`
	Plan               []planItem   `json:"plan,omitempty"`
	Items              []itemResult `json:"items"`
	Pending            []check      `json:"pending_checks,omitempty"`
}
type planItem struct {
	Key   string   `json:"key"`
	Steps []string `json:"steps"`
}
type itemResult struct {
	ID         string `json:"id"`
	Status     string `json:"status"`
	Annotation string `json:"annotation,omitempty"`
}
type check struct {
	ID      string `json:"id"`
	Message string `json:"message"`
}
type evidence struct {
	FormatVersion int    `json:"format_version"`
	Text          string `json:"text"`
	ModelSHA256   string `json:"model_sha256"`
	PromptSHA256  string `json:"prompt_sha256"`
}
type jsend struct {
	Status  string          `json:"status"`
	Data    json.RawMessage `json:"data"`
	Message string          `json:"message"`
}
type page struct {
	Data  json.RawMessage `json:"data"`
	Total int             `json:"total"`
}
