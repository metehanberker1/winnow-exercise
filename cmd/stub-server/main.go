package main

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/winnow/device-agent/internal/manifest"
)

// State is protected by a mutex so the /update handler is safe to call
// concurrently during tests.
var (
	mu          sync.RWMutex
	currentETag = "etag-1"
	mockGroups  = map[string]manifest.ManifestItem{
		"menus": {
			Unavailable: false,
			Items: []manifest.ContentItem{
				{
					Name:      "menu-1.json",
					URI:       "http://localhost:8080/content/menu-1.json",
					ExpiresAt: time.Now().Add(24 * time.Hour).Format(time.RFC3339),
					ETag:      "item-etag-1",
				},
			},
		},
		"icons": {
			Unavailable: false,
			Items: []manifest.ContentItem{
				{
					Name:      "icon-1.png",
					URI:       "http://localhost:8080/content/icon-1.png",
					ExpiresAt: time.Now().Add(48 * time.Hour).Format(time.RFC3339),
					ETag:      "item-etag-2",
				},
			},
		},
	}
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))

	http.HandleFunc("/v2/manifest", handleManifest)
	http.HandleFunc("/content/", handleContent)
	http.HandleFunc("/update", handleUpdate)

	port := ":8080"
	slog.Info("Starting stub manifest server", "addr", port)
	slog.Info("Endpoints available",
		"manifest", "GET /v2/manifest",
		"content", "GET /content/<name>",
		"update", "POST /update (simulate manifest change)",
	)
	if err := http.ListenAndServe(port, nil); err != nil {
		slog.Error("Stub server failed", "error", err)
		os.Exit(1)
	}
}

func handleManifest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	token := r.Header.Get("X-Authorization-Device")
	if token == "" {
		sendError(w, http.StatusUnauthorized, "Missing device token")
		return
	}

	mu.RLock()
	etag := currentETag
	groups := mockGroups
	mu.RUnlock()

	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	payload := manifest.DeviceContentManifestResponseV2{Groups: groups}
	data, err := json.Marshal(payload)
	if err != nil {
		http.Error(w, "marshal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("ETag", etag)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

func handleContent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	filename := r.URL.Path[len("/content/"):]
	if filename == "" {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "dummy content for %s\n", filename)
}

// handleUpdate simulates the manifest changing — increments ETag and adds a new icon.
// Call with: curl -X POST http://localhost:8080/update
func handleUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	mu.Lock()
	defer mu.Unlock()

	ts := time.Now().Unix()
	currentETag = fmt.Sprintf("etag-%d", ts)
	icons := mockGroups["icons"]
	icons.Items = append(icons.Items, manifest.ContentItem{
		Name:      fmt.Sprintf("icon-new-%d.png", ts),
		URI:       fmt.Sprintf("http://localhost:8080/content/icon-new-%d.png", ts),
		ExpiresAt: time.Now().Add(24 * time.Hour).Format(time.RFC3339),
		ETag:      fmt.Sprintf("item-etag-%d", ts),
	})
	mockGroups["icons"] = icons

	slog.Info("Manifest updated", "new_etag", currentETag)
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "Manifest updated. New ETag: %s\n", currentETag)
}

func sendError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	fmt.Fprintf(w, `{"errors":[{"key":"AuthError","message":"%s","source":"header"}]}`, msg)
}
