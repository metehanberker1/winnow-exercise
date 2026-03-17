package store

import (
	"encoding/json"
	"os"
	"sync"
	"time"

	"github.com/winnow/device-agent/internal/manifest"
)

// ItemState tracks a downloaded item
type ItemState struct {
	Name        string `json:"name"`
	URI         string `json:"uri"`
	ETag        string `json:"ETag"`
	ExpiresAt   string `json:"expiresAt"`
	Unavailable bool   `json:"unavailable"`
}

// State represents the current local state of downloaded content
type State struct {
	ManifestETag string               `json:"manifestETag"`
	Items        map[string]ItemState `json:"items"` // Keyed by item.Name
}

// Store manages persistence of the state
type Store struct {
	path  string
	state State
	mu    sync.RWMutex
}

// NewStore initializes a new state store backed by a file
func NewStore(path string) (*Store, error) {
	s := &Store{
		path: path,
		state: State{
			Items: make(map[string]ItemState),
		},
	}
	if err := s.load(); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	return s, nil
}

// load reads the state from disk
func (s *Store) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.path)
	if err != nil {
		return err
	}

	return json.Unmarshal(data, &s.state)
}

// Save writes the state to disk
func (s *Store) Save() error {
	s.mu.RLock()
	defer s.mu.RUnlock()

	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(s.path, data, 0644)
}

// GetManifestETag returns the last known manifest ETag
func (s *Store) GetManifestETag() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.ManifestETag
}

// SetManifestETag updates the manifest ETag
func (s *Store) SetManifestETag(eTag string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.ManifestETag = eTag
}

// GetItem returns the state for a specific item
func (s *Store) GetItem(name string) (ItemState, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.state.Items[name]
	return item, ok
}

// SetItem updates the state for a specific item
func (s *Store) SetItem(item manifest.ContentItem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Items[item.Name] = ItemState{
		Name:        item.Name,
		URI:         item.URI,
		ETag:        item.ETag,
		ExpiresAt:   item.ExpiresAt,
		Unavailable: item.Unavailable,
	}
}

// RemoveItem deletes an item from the state
func (s *Store) RemoveItem(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.state.Items, name)
}

// GetAllItems returns all tracked items
func (s *Store) GetAllItems() map[string]ItemState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	// Return a copy to prevent external mutation
	items := make(map[string]ItemState)
	for k, v := range s.state.Items {
		items[k] = v
	}
	return items
}

// NeedsDownload checks if an item needs to be downloaded based on its ETag
// Returns true if the item is new or its ETag has changed
func (s *Store) NeedsDownload(item manifest.ContentItem) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	existing, ok := s.state.Items[item.Name]
	if !ok {
		return true // New item
	}
	return existing.ETag != item.ETag // Changed item
}

// IsExpired checks if an item's expiration date has passed
func IsExpired(expiresAt string) bool {
	if expiresAt == "" {
		return false
	}
	t, err := time.Parse(time.RFC3339, expiresAt)
	if err != nil {
		return false // Assume not expired if we can't parse it
	}
	return time.Now().After(t)
}
