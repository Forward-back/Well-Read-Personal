package types

// KnowledgeAssetUploadResult is returned by the KB image upload endpoint.
type KnowledgeAssetUploadResult struct {
	Reference    string `json:"reference"`
	Handle       string `json:"handle"`
	MimeType     string `json:"mime_type"`
	Size         int64  `json:"size"`
	OriginalName string `json:"original_name"`
	Deduped      bool   `json:"deduped"`
	AssetGroup   string `json:"asset_group,omitempty"`
}
