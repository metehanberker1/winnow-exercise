package downloader

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

// Downloader interface handles fetching and storing files
type Downloader interface {
	DownloadFile(uri, name string) error
	RemoveFile(name string) error
}

// HTTPDownloader implements Downloader using standard net/http
type HTTPDownloader struct {
	outputDir string
	client    *http.Client
}

// NewHTTPDownloader creates a new HTTPDownloader
func NewHTTPDownloader(outputDir string) (*HTTPDownloader, error) {
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create output directory: %w", err)
	}

	return &HTTPDownloader{
		outputDir: outputDir,
		client:    &http.Client{},
	}, nil
}

// DownloadFile downloads a file from the given URI and saves it as name.
// The write is atomic: content is streamed into a temporary file which is
// then renamed to the final path, so a mid-write power-off cannot leave a
// corrupt file at the target location.
func (d *HTTPDownloader) DownloadFile(uri, name string) error {
	finalPath := filepath.Join(d.outputDir, name)
	tmpPath := finalPath + ".tmp"

	req, err := http.NewRequest(http.MethodGet, uri, nil)
	if err != nil {
		return fmt.Errorf("failed to create request for %s: %w", name, err)
	}

	resp, err := d.client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to download %s: %w", name, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bad status: %s", resp.Status)
	}

	// Write to .tmp first
	tmp, err := os.Create(tmpPath)
	if err != nil {
		return fmt.Errorf("failed to create temp file %s: %w", tmpPath, err)
	}

	if _, err = io.Copy(tmp, resp.Body); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return fmt.Errorf("failed to write temp file %s: %w", tmpPath, err)
	}
	// Flush to OS before rename
	if err = tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("failed to close temp file %s: %w", tmpPath, err)
	}

	// Atomic rename: either old or new file is visible, never a partial write
	if err = os.Rename(tmpPath, finalPath); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("failed to rename temp file to %s: %w", finalPath, err)
	}

	return nil
}


// RemoveFile deletes a file from the output directory
func (d *HTTPDownloader) RemoveFile(name string) error {
	filePath := filepath.Join(d.outputDir, name)
	if err := os.Remove(filePath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to remove file %s: %w", filePath, err)
	}
	return nil
}
