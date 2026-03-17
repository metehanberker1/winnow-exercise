package manifest

// DeviceContentManifestResponseV2 represents the manifest response.
// Content groups (e.g. "menus", "icons") are keyed dynamically so that
// new content types added to the cloud service require no code changes here.
type DeviceContentManifestResponseV2 struct {
	Groups map[string]ManifestItem `json:"-"` // populated by custom UnmarshalJSON
}

// UnmarshalJSON decodes the top-level JSON object into Groups so any key is
// handled automatically (menus, icons, translations, firmware, …).
func (r *DeviceContentManifestResponseV2) UnmarshalJSON(data []byte) error {
	var raw map[string]ManifestItem
	if err := unmarshalManifestGroups(data, &raw); err != nil {
		return err
	}
	r.Groups = raw
	return nil
}

// MarshalJSON encodes Groups back to a flat JSON object.
func (r DeviceContentManifestResponseV2) MarshalJSON() ([]byte, error) {
	return marshalManifestGroups(r.Groups)
}

// ManifestItem represents a collection of content items under one group key.
type ManifestItem struct {
	Unavailable bool          `json:"unavailable"`
	Items       []ContentItem `json:"items"`
}

// ContentItem represents a specific downloadable content item.
type ContentItem struct {
	Unavailable bool   `json:"unavailable"`
	Name        string `json:"name"`
	URI         string `json:"uri"`
	ExpiresAt   string `json:"expiresAt"`
	ETag        string `json:"ETag"`
}
