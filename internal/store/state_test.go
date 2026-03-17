package store_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/winnow/device-agent/internal/manifest"
	"github.com/winnow/device-agent/internal/store"
)

func tempStorePath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "state.json")
}

func TestStoreNewItemNeedsDownload(t *testing.T) {
	s, err := store.NewStore(tempStorePath(t))
	if err != nil {
		t.Fatalf("unexpected error creating store: %v", err)
	}

	item := manifest.ContentItem{Name: "icon-1.png", ETag: "etag-1"}
	if !s.NeedsDownload(item) {
		t.Error("expected new item to need download")
	}
}

func TestStoreExistingItemSameETagNoDownload(t *testing.T) {
	s, err := store.NewStore(tempStorePath(t))
	if err != nil {
		t.Fatalf("unexpected error creating store: %v", err)
	}

	item := manifest.ContentItem{Name: "icon-1.png", ETag: "etag-1"}
	s.SetItem(item)

	if s.NeedsDownload(item) {
		t.Error("expected item with same ETag not to need download")
	}
}

func TestStoreExistingItemChangedETagNeedsDownload(t *testing.T) {
	s, err := store.NewStore(tempStorePath(t))
	if err != nil {
		t.Fatalf("unexpected error creating store: %v", err)
	}

	original := manifest.ContentItem{Name: "icon-1.png", ETag: "etag-1"}
	s.SetItem(original)

	updated := manifest.ContentItem{Name: "icon-1.png", ETag: "etag-2"}
	if !s.NeedsDownload(updated) {
		t.Error("expected item with changed ETag to need download")
	}
}

func TestStorePersistsAndLoadState(t *testing.T) {
	path := tempStorePath(t)
	s1, _ := store.NewStore(path)
	s1.SetManifestETag("etag-100")
	s1.SetItem(manifest.ContentItem{Name: "menu-1.json", ETag: "item-etag-1"})
	if err := s1.Save(); err != nil {
		t.Fatalf("expected save to succeed: %v", err)
	}

	// Reload store from same path
	s2, err := store.NewStore(path)
	if err != nil {
		t.Fatalf("expected reload to succeed: %v", err)
	}
	if s2.GetManifestETag() != "etag-100" {
		t.Errorf("expected manifest ETag 'etag-100', got %q", s2.GetManifestETag())
	}
	item, ok := s2.GetItem("menu-1.json")
	if !ok || item.ETag != "item-etag-1" {
		t.Errorf("expected item ETag 'item-etag-1', got %v", item)
	}
}

func TestStoreRemoveItem(t *testing.T) {
	s, _ := store.NewStore(tempStorePath(t))
	s.SetItem(manifest.ContentItem{Name: "icon-2.png", ETag: "etag-x"})
	s.RemoveItem("icon-2.png")

	items := s.GetAllItems()
	if _, ok := items["icon-2.png"]; ok {
		t.Error("expected item to be removed")
	}
}

func TestIsExpiredReturnsTrueForPastDate(t *testing.T) {
	past := time.Now().Add(-1 * time.Hour).Format(time.RFC3339)
	if !store.IsExpired(past) {
		t.Error("expected past date to be expired")
	}
}

func TestIsExpiredReturnsFalseForFutureDate(t *testing.T) {
	future := time.Now().Add(1 * time.Hour).Format(time.RFC3339)
	if store.IsExpired(future) {
		t.Error("expected future date not to be expired")
	}
}

func TestIsExpiredReturnsFalseForEmptyString(t *testing.T) {
	if store.IsExpired("") {
		t.Error("expected empty string not to be expired")
	}
}

func TestNewStoreWithMissingFileIsOK(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nonexistent.json")
	_, err := store.NewStore(path)
	if err != nil {
		t.Errorf("expected no error for missing file, got: %v", err)
	}
}

func TestNewStoreWithCorruptFileReturnsError(t *testing.T) {
	path := tempStorePath(t)
	os.WriteFile(path, []byte("not valid json"), 0644)

	_, err := store.NewStore(path)
	if err == nil {
		t.Error("expected error for corrupt state file, got nil")
	}
}
