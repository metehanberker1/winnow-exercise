package manifest

import (
	"encoding/json"
)

// unmarshalManifestGroups decodes raw JSON bytes into a map of ManifestItems.
// It treats every top-level key as a content group (e.g. "menus", "icons",
// future types), making the service extensible without code changes.
func unmarshalManifestGroups(data []byte, out *map[string]ManifestItem) error {
	return json.Unmarshal(data, out)
}

// marshalManifestGroups encodes a groups map back into flat JSON.
func marshalManifestGroups(groups map[string]ManifestItem) ([]byte, error) {
	return json.Marshal(groups)
}
