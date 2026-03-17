package poller

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"math/rand"
	"sync"
	"time"

	"github.com/winnow/device-agent/internal/downloader"
	"github.com/winnow/device-agent/internal/manifest"
	"github.com/winnow/device-agent/internal/publisher"
	"github.com/winnow/device-agent/internal/store"
)

const (
	// MaxWorkers limits concurrent downloads to protect device resources.
	MaxWorkers = 4

	// retryAttempts is the maximum number of download attempts per item.
	retryAttempts = 3
	// retryBaseDelay is the initial backoff delay.
	retryBaseDelay = 500 * time.Millisecond
	// retryMaxDelay caps the backoff period.
	retryMaxDelay = 10 * time.Second
)

// Poller orchestrates the manifest polling and content downloading.
type Poller struct {
	client     manifest.Client
	stateStore *store.Store
	downloader downloader.Downloader
	publisher  publisher.Publisher
	interval   time.Duration
}

// NewPoller creates a new Poller.
func NewPoller(
	client manifest.Client,
	stateStore *store.Store,
	dl downloader.Downloader,
	pub publisher.Publisher,
	interval time.Duration,
) *Poller {
	return &Poller{
		client:     client,
		stateStore: stateStore,
		downloader: dl,
		publisher:  pub,
		interval:   interval,
	}
}

// Start begins polling the manifest. It blocks until ctx is cancelled.
// In-flight downloads are drained before the function returns so that a
// SIGTERM mid-batch does not leave partial files.
func (p *Poller) Start(ctx context.Context) {
	slog.Info("Starting poller", "interval", p.interval)
	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()

	// Initial poll immediately on startup.
	p.poll(ctx)

	for {
		select {
		case <-ctx.Done():
			slog.Info("Stopping poller — draining in-flight work...")
			return
		case <-ticker.C:
			p.poll(ctx)
		}
	}
}

func (p *Poller) poll(ctx context.Context) {
	currentETag := p.stateStore.GetManifestETag()

	manifestResp, newETag, err := p.client.GetManifest(currentETag)
	if err != nil {
		if errors.Is(err, manifest.ErrNotModified) {
			slog.Info("Manifest not modified (304), skipping download phase")
			p.cleanupExpiredItems()
			return
		}
		slog.Error("Error fetching manifest", "error", err)
		return
	}

	slog.Info("Manifest changed", "old_etag", currentETag, "new_etag", newETag)
	p.processManifest(ctx, manifestResp)
	p.cleanupStaleItems(manifestResp)
	p.cleanupExpiredItems()

	// Save ETag only after processing so restart resumes cleanly.
	p.stateStore.SetManifestETag(newETag)
	if err := p.stateStore.Save(); err != nil {
		slog.Warn("Failed to save state", "error", err)
	}
}

// processManifest fans out downloads using a bounded worker pool.
// The pool limits concurrency to MaxWorkers, respecting device resource limits.
// All workers are joined before returning (graceful drain on shutdown).
func (p *Poller) processManifest(ctx context.Context, m *manifest.DeviceContentManifestResponseV2) {
	// Collect all downloadable items across all dynamic groups.
	var items []manifest.ContentItem
	for groupName, group := range m.Groups {
		if group.Unavailable {
			slog.Info("Content group is temporarily unavailable, preserving existing content", "group", groupName)
			continue
		}
		items = append(items, group.Items...)
	}

	if len(items) == 0 {
		return
	}

	// Bounded worker pool: BufferedChannel acts as a semaphore.
	sem := make(chan struct{}, MaxWorkers)
	var wg sync.WaitGroup

	for _, item := range items {
		item := item // capture loop variable
		select {
		case <-ctx.Done():
			slog.Info("Context cancelled, stopping new downloads")
			break
		case sem <- struct{}{}: // acquire slot
		}
		if ctx.Err() != nil {
			break
		}

		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }() // release slot
			p.processItem(ctx, item)
		}()
	}

	// Drain: wait for all in-flight downloads before returning.
	wg.Wait()
}

func (p *Poller) processItem(ctx context.Context, item manifest.ContentItem) {
	if item.Unavailable {
		slog.Info("Item marked unavailable, preserving existing content", "name", item.Name)
		return
	}

	if !p.stateStore.NeedsDownload(item) {
		// Refresh metadata (e.g. expiresAt extension) even if file is current.
		p.stateStore.SetItem(item)
		return
	}

	slog.Info("Downloading item", "name", item.Name, "uri", item.URI)

	// Retry with exponential backoff and jitter.
	var lastErr error
	for attempt := 0; attempt < retryAttempts; attempt++ {
		if ctx.Err() != nil {
			slog.Info("Context cancelled, aborting download", "name", item.Name)
			return
		}
		if attempt > 0 {
			delay := backoffDelay(attempt)
			slog.Info("Retrying download", "name", item.Name, "attempt", attempt+1, "backoff", delay)
			select {
			case <-time.After(delay):
			case <-ctx.Done():
				return
			}
		}
		lastErr = p.downloader.DownloadFile(item.URI, item.Name)
		if lastErr == nil {
			break
		}
		slog.Warn("Download attempt failed", "name", item.Name, "attempt", attempt+1, "error", lastErr)
	}

	if lastErr != nil {
		slog.Error("Failed to download item after retries", "name", item.Name, "error", lastErr)
		return
	}

	p.stateStore.SetItem(item)
	if err := p.publisher.PublishEvent("ADDED", item.Name); err != nil {
		slog.Warn("Failed to publish ADDED event", "name", item.Name, "error", err)
	}
}

// cleanupStaleItems removes local files that are no longer present in the
// manifest at all (set-diff: state \ manifest). Items that are unavailable or
// have an expired ETag are left in place until expiry handles them.
func (p *Poller) cleanupStaleItems(m *manifest.DeviceContentManifestResponseV2) {
	// Build a set of all names currently present in the manifest.
	manifestNames := make(map[string]struct{})
	for _, group := range m.Groups {
		for _, item := range group.Items {
			manifestNames[item.Name] = struct{}{}
		}
	}

	for name, stateItem := range p.stateStore.GetAllItems() {
		if _, inManifest := manifestNames[name]; inManifest {
			continue
		}
		// Preserve items explicitly marked unavailable; they represent stale-but-preferable content.
		if stateItem.Unavailable {
			continue
		}
		// Item no longer in manifest: remove it.
		slog.Info("Item removed from manifest, deleting local file", "name", name)
		if err := p.downloader.RemoveFile(name); err != nil {
			slog.Error("Failed to remove stale file", "name", name, "error", err)
		}
		p.stateStore.RemoveItem(name)
		_ = stateItem // used for logging if needed in future
		_ = p.publisher.PublishEvent("REMOVED", name)
	}
}

// cleanupExpiredItems removes locally stored files whose expiresAt has passed,
// unless they are marked unavailable (stale content preferred over nothing).
func (p *Poller) cleanupExpiredItems() {
	for name, item := range p.stateStore.GetAllItems() {
		if item.Unavailable {
			continue
		}
		if store.IsExpired(item.ExpiresAt) {
			slog.Info("Item expired, removing", "name", item.Name)
			if err := p.downloader.RemoveFile(name); err != nil {
				slog.Error("Failed to remove expired file", "name", name, "error", err)
			}
			p.stateStore.RemoveItem(name)
			_ = p.publisher.PublishEvent("REMOVED", name)
		}
	}
}

// backoffDelay returns an exponential backoff duration with ±25% jitter.
func backoffDelay(attempt int) time.Duration {
	exp := math.Pow(2, float64(attempt-1))
	base := time.Duration(float64(retryBaseDelay) * exp)
	if base > retryMaxDelay {
		base = retryMaxDelay
	}
	// Add ±25% jitter to spread retries across devices in the fleet.
	jitter := time.Duration(float64(base) * (rand.Float64()*0.5 - 0.25))
	return base + jitter
}
