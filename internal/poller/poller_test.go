package poller_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/winnow/device-agent/internal/manifest"
	"github.com/winnow/device-agent/internal/poller"
	"github.com/winnow/device-agent/internal/store"
)

// --- Mocks ---

type mockManifestClient struct {
	mu          sync.Mutex
	callCount   int
	returnValue *manifest.DeviceContentManifestResponseV2
	returnETag  string
	returnErr   error
}

func (f *mockManifestClient) GetManifest(eTag string) (*manifest.DeviceContentManifestResponseV2, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.callCount++
	return f.returnValue, f.returnETag, f.returnErr
}

type mockDownloader struct {
	mu          sync.Mutex
	downloaded  []string
	removed     []string
	downloadErr error
}

func (f *mockDownloader) DownloadFile(uri, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.downloadErr != nil {
		return f.downloadErr
	}
	f.downloaded = append(f.downloaded, name)
	return nil
}

func (f *mockDownloader) RemoveFile(name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removed = append(f.removed, name)
	return nil
}

type mockPublisher struct {
	mu     sync.Mutex
	events []string
}

func (f *mockPublisher) PublishEvent(action, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, action+":"+key)
	return nil
}

func tempStore(t *testing.T) *store.Store {
	t.Helper()
	dir := t.TempDir()
	s, err := store.NewStore(dir + "/state.json")
	if err != nil {
		t.Fatalf("failed to create temp store: %v", err)
	}
	return s
}

// singleItemManifest builds a manifest with one item under the "icons" group.
func singleItemManifest(name, uri, eTag string) *manifest.DeviceContentManifestResponseV2 {
	return &manifest.DeviceContentManifestResponseV2{
		Groups: map[string]manifest.ManifestItem{
			"icons": {
				Items: []manifest.ContentItem{
					{Name: name, URI: uri, ETag: eTag},
				},
			},
		},
	}
}

// emptyManifest returns a manifest with no groups.
func emptyManifest() *manifest.DeviceContentManifestResponseV2 {
	return &manifest.DeviceContentManifestResponseV2{
		Groups: map[string]manifest.ManifestItem{},
	}
}

// runPoller starts the poller with a short timeout to execute one poll cycle.
func runPoller(t *testing.T, p *poller.Poller, timeout time.Duration) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	p.Start(ctx)
}

// --- Tests ---

func TestPoller_DownloadsNewItem(t *testing.T) {
	client := &mockManifestClient{
		returnValue: singleItemManifest("icon-1.png", "http://example.com/icon-1.png", "etag-1"),
		returnETag:  "manifest-etag-1",
	}
	dl := &mockDownloader{}
	pub := &mockPublisher{}
	s := tempStore(t)

	p := poller.NewPoller(client, s, dl, pub, time.Hour)
	runPoller(t, p, 100*time.Millisecond)

	dl.mu.Lock()
	defer dl.mu.Unlock()
	if len(dl.downloaded) != 1 || dl.downloaded[0] != "icon-1.png" {
		t.Errorf("expected icon-1.png to be downloaded, got %v", dl.downloaded)
	}

	pub.mu.Lock()
	defer pub.mu.Unlock()
	if len(pub.events) != 1 || pub.events[0] != "ADDED:icon-1.png" {
		t.Errorf("expected ADDED:icon-1.png event, got %v", pub.events)
	}
}

func TestPoller_SkipsDownloadWhenNotModified(t *testing.T) {
	client := &mockManifestClient{returnErr: manifest.ErrNotModified}
	dl := &mockDownloader{}
	pub := &mockPublisher{}
	s := tempStore(t)

	p := poller.NewPoller(client, s, dl, pub, time.Hour)
	runPoller(t, p, 100*time.Millisecond)

	dl.mu.Lock()
	defer dl.mu.Unlock()
	if len(dl.downloaded) != 0 {
		t.Errorf("expected no downloads on 304, got %v", dl.downloaded)
	}
}

func TestPoller_SkipsAlreadyDownloadedItem(t *testing.T) {
	client := &mockManifestClient{
		returnValue: singleItemManifest("icon-1.png", "http://example.com/icon-1.png", "etag-stable"),
		returnETag:  "manifest-etag-1",
	}
	dl := &mockDownloader{}
	pub := &mockPublisher{}
	s := tempStore(t)
	s.SetItem(manifest.ContentItem{Name: "icon-1.png", ETag: "etag-stable"})

	p := poller.NewPoller(client, s, dl, pub, time.Hour)
	runPoller(t, p, 100*time.Millisecond)

	dl.mu.Lock()
	defer dl.mu.Unlock()
	if len(dl.downloaded) != 0 {
		t.Errorf("expected no download for unchanged ETag, got %v", dl.downloaded)
	}
}

func TestPoller_RedownloadsItemOnETagChange(t *testing.T) {
	client := &mockManifestClient{
		returnValue: singleItemManifest("icon-1.png", "http://example.com/icon-1.png", "etag-new"),
		returnETag:  "manifest-etag-2",
	}
	dl := &mockDownloader{}
	pub := &mockPublisher{}
	s := tempStore(t)
	s.SetItem(manifest.ContentItem{Name: "icon-1.png", ETag: "etag-old"})

	p := poller.NewPoller(client, s, dl, pub, time.Hour)
	runPoller(t, p, 100*time.Millisecond)

	dl.mu.Lock()
	defer dl.mu.Unlock()
	if len(dl.downloaded) != 1 || dl.downloaded[0] != "icon-1.png" {
		t.Errorf("expected icon-1.png to be re-downloaded, got %v", dl.downloaded)
	}
}

func TestPoller_SkipsUnavailableItem(t *testing.T) {
	m := &manifest.DeviceContentManifestResponseV2{
		Groups: map[string]manifest.ManifestItem{
			"icons": {
				Items: []manifest.ContentItem{
					{Name: "icon-1.png", Unavailable: true},
				},
			},
		},
	}
	client := &mockManifestClient{returnValue: m, returnETag: "manifest-etag-1"}
	dl := &mockDownloader{}
	pub := &mockPublisher{}
	s := tempStore(t)

	p := poller.NewPoller(client, s, dl, pub, time.Hour)
	runPoller(t, p, 100*time.Millisecond)

	dl.mu.Lock()
	defer dl.mu.Unlock()
	if len(dl.downloaded) != 0 {
		t.Errorf("expected no download for unavailable item, got %v", dl.downloaded)
	}
}

func TestPoller_SkipsGroupWhenManifestGroupUnavailable(t *testing.T) {
	m := &manifest.DeviceContentManifestResponseV2{
		Groups: map[string]manifest.ManifestItem{
			"icons": {
				Unavailable: true, // entire group unavailable
				Items: []manifest.ContentItem{
					{Name: "icon-1.png", URI: "http://example.com/icon-1.png", ETag: "etag-1"},
				},
			},
		},
	}
	client := &mockManifestClient{returnValue: m, returnETag: "manifest-etag-1"}
	dl := &mockDownloader{}
	pub := &mockPublisher{}
	s := tempStore(t)

	p := poller.NewPoller(client, s, dl, pub, time.Hour)
	runPoller(t, p, 100*time.Millisecond)

	dl.mu.Lock()
	defer dl.mu.Unlock()
	if len(dl.downloaded) != 0 {
		t.Errorf("expected no download when group is unavailable, got %v", dl.downloaded)
	}
}

func TestPoller_RemovesExpiredItem(t *testing.T) {
	past := time.Now().Add(-2 * time.Hour).Format(time.RFC3339)
	client := &mockManifestClient{returnValue: emptyManifest(), returnETag: "manifest-etag-1"}
	dl := &mockDownloader{}
	pub := &mockPublisher{}
	s := tempStore(t)
	s.SetItem(manifest.ContentItem{Name: "old-icon.png", ETag: "etag-old", ExpiresAt: past})

	p := poller.NewPoller(client, s, dl, pub, time.Hour)
	runPoller(t, p, 100*time.Millisecond)

	dl.mu.Lock()
	defer dl.mu.Unlock()
	// The item is stale (not in manifest), so it gets cleaned up via cleanupStaleItems;
	// additionally it's expired, so cleanupExpiredItems also fires. At minimum one removal.
	found := false
	for _, r := range dl.removed {
		if r == "old-icon.png" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected old-icon.png to be removed, got %v", dl.removed)
	}

	pub.mu.Lock()
	defer pub.mu.Unlock()
	hasRemoved := false
	for _, e := range pub.events {
		if strings.HasPrefix(e, "REMOVED:old-icon.png") {
			hasRemoved = true
		}
	}
	if !hasRemoved {
		t.Errorf("expected REMOVED event for expired item, got %v", pub.events)
	}
}

func TestPoller_DoesNotRemoveUnavailableExpiredItem(t *testing.T) {
	past := time.Now().Add(-2 * time.Hour).Format(time.RFC3339)
	client := &mockManifestClient{returnValue: emptyManifest(), returnETag: "manifest-etag-1"}
	dl := &mockDownloader{}
	pub := &mockPublisher{}
	s := tempStore(t)
	// Item is expired but marked unavailable — must not be removed.
	s.SetItem(manifest.ContentItem{Name: "unavailable-icon.png", ETag: "etag-x", ExpiresAt: past, Unavailable: true})

	p := poller.NewPoller(client, s, dl, pub, time.Hour)
	runPoller(t, p, 100*time.Millisecond)

	dl.mu.Lock()
	defer dl.mu.Unlock()
	if len(dl.removed) != 0 {
		t.Errorf("expected unavailable item NOT to be removed, got %v", dl.removed)
	}
}

func TestPoller_RemovesItemRemovedFromManifest(t *testing.T) {
	// State has item-A, manifest no longer mentions it.
	client := &mockManifestClient{returnValue: emptyManifest(), returnETag: "manifest-etag-1"}
	dl := &mockDownloader{}
	pub := &mockPublisher{}
	s := tempStore(t)
	future := time.Now().Add(24 * time.Hour).Format(time.RFC3339)
	s.SetItem(manifest.ContentItem{Name: "old-menu.json", ETag: "etag-stale", ExpiresAt: future})

	p := poller.NewPoller(client, s, dl, pub, time.Hour)
	runPoller(t, p, 100*time.Millisecond)

	dl.mu.Lock()
	defer dl.mu.Unlock()
	if len(dl.removed) != 1 || dl.removed[0] != "old-menu.json" {
		t.Errorf("expected old-menu.json to be removed (set-diff), got %v", dl.removed)
	}
}

func TestPoller_ContinuesOnDownloadError(t *testing.T) {
	// With retries, "icon-bad.png" will fail all 3 attempts then give up.
	// "icon-good.png" should still be downloaded successfully.
	m := &manifest.DeviceContentManifestResponseV2{
		Groups: map[string]manifest.ManifestItem{
			"icons": {
				Items: []manifest.ContentItem{
					{Name: "icon-bad.png", URI: "http://example.com/bad.png", ETag: "etag-1"},
					{Name: "icon-good.png", URI: "http://example.com/good.png", ETag: "etag-2"},
				},
			},
		},
	}

	dl := &mockDownloaderFn{
		downloadFn: func(uri, name string) error {
			if name == "icon-bad.png" {
				return errors.New("network error")
			}
			return nil
		},
	}
	client := &mockManifestClient{returnValue: m, returnETag: "etag-manifest"}
	pub := &mockPublisher{}
	s := tempStore(t)

	p := poller.NewPoller(client, s, dl, pub, time.Hour)
	// Retry introduces delays, give generous timeout (3 retries × up to 0.75s each ≈ 2.25s max)
	runPoller(t, p, 5*time.Second)

	pub.mu.Lock()
	defer pub.mu.Unlock()
	if len(pub.events) != 1 || pub.events[0] != "ADDED:icon-good.png" {
		t.Errorf("expected only ADDED:icon-good.png, got %v", pub.events)
	}
}

func TestPoller_MultipleGroups_AllDownloaded(t *testing.T) {
	// Verify both "menus" and "icons" groups (and hypothetical future groups) are processed.
	m := &manifest.DeviceContentManifestResponseV2{
		Groups: map[string]manifest.ManifestItem{
			"menus": {
				Items: []manifest.ContentItem{
					{Name: "menu-1.json", URI: "http://example.com/menu-1.json", ETag: "etag-m1"},
				},
			},
			"icons": {
				Items: []manifest.ContentItem{
					{Name: "icon-1.png", URI: "http://example.com/icon-1.png", ETag: "etag-i1"},
				},
			},
			"translations": { // hypothetical new content type
				Items: []manifest.ContentItem{
					{Name: "en-GB.json", URI: "http://example.com/en-GB.json", ETag: "etag-t1"},
				},
			},
		},
	}
	client := &mockManifestClient{returnValue: m, returnETag: "etag-manifest"}
	dl := &mockDownloader{}
	pub := &mockPublisher{}
	s := tempStore(t)

	p := poller.NewPoller(client, s, dl, pub, time.Hour)
	runPoller(t, p, 300*time.Millisecond)

	dl.mu.Lock()
	defer dl.mu.Unlock()
	if len(dl.downloaded) != 3 {
		t.Errorf("expected 3 files downloaded (from 3 groups), got %v", dl.downloaded)
	}
}

// mockDownloaderFn allows per-call custom logic.
type mockDownloaderFn struct {
	mu         sync.Mutex
	downloadFn func(uri, name string) error
	removed    []string
}

func (f *mockDownloaderFn) DownloadFile(uri, name string) error {
	return f.downloadFn(uri, name)
}
func (f *mockDownloaderFn) RemoveFile(name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removed = append(f.removed, name)
	return nil
}

// --- Integration smoke test using a real httptest server ---

func TestPoller_Integration_DownloadFromHTTPServer(t *testing.T) {
	// Small content server that serves dummy bytes.
	contentServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("image bytes"))
	}))
	defer contentServer.Close()

	m := &manifest.DeviceContentManifestResponseV2{
		Groups: map[string]manifest.ManifestItem{
			"icons": {
				Items: []manifest.ContentItem{
					{Name: "real-icon.png", URI: contentServer.URL + "/real-icon.png", ETag: "etag-real"},
				},
			},
		},
	}
	client := &mockManifestClient{returnValue: m, returnETag: "manifest-r1"}

	outputDir := t.TempDir()
	realDl := &realHTTPDownloader{dir: outputDir}
	pub := &mockPublisher{}
	s := tempStore(t)

	p := poller.NewPoller(client, s, realDl, pub, time.Hour)
	runPoller(t, p, 500*time.Millisecond)

	data, err := os.ReadFile(outputDir + "/real-icon.png")
	if err != nil {
		t.Fatalf("expected file to exist: %v", err)
	}
	if string(data) != "image bytes" {
		t.Errorf("unexpected file content: %q", string(data))
	}

	pub.mu.Lock()
	defer pub.mu.Unlock()
	if len(pub.events) != 1 || pub.events[0] != "ADDED:real-icon.png" {
		t.Errorf("expected ADDED event, got %v", pub.events)
	}
}

// realHTTPDownloader is a simple real downloader for integration tests.
type realHTTPDownloader struct {
	dir string
}

func (r *realHTTPDownloader) DownloadFile(uri, name string) error {
	resp, err := http.Get(uri) //nolint:gosec
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	f, err := os.Create(r.dir + "/" + name)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.ReadFrom(resp.Body)
	return err
}

func (r *realHTTPDownloader) RemoveFile(name string) error {
	return os.Remove(r.dir + "/" + name)
}
