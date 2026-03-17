package manifest

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// ErrNotModified is returned when the server responds with 304 Not Modified
var ErrNotModified = errors.New("manifest not modified")

// Client interface for fetching the manifest
type Client interface {
	GetManifest(eTag string) (*DeviceContentManifestResponseV2, string, error)
}

// HTTPClient implements the Client interface
type HTTPClient struct {
	client      *http.Client
	endpointURL string
	deviceToken string
}

// NewHTTPClient creates a new HTTPClient
func NewHTTPClient(endpointURL, deviceToken string) *HTTPClient {
	return &HTTPClient{
		client:      &http.Client{},
		endpointURL: endpointURL,
		deviceToken: deviceToken,
	}
}

// GetManifest calls the /v2/manifest endpoint with the given ETag
func (c *HTTPClient) GetManifest(eTag string) (*DeviceContentManifestResponseV2, string, error) {
	req, err := http.NewRequest(http.MethodGet, c.endpointURL, nil)
	if err != nil {
		return nil, "", fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("X-Authorization-Device", c.deviceToken)
	if eTag != "" {
		req.Header.Set("If-None-Match", eTag)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		return nil, eTag, ErrNotModified
	}

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, "", fmt.Errorf("unexpected status code: %d, body: %s", resp.StatusCode, string(bodyBytes))
	}

	newETag := resp.Header.Get("ETag")
	
	var manifestResponse DeviceContentManifestResponseV2
	if err := json.NewDecoder(resp.Body).Decode(&manifestResponse); err != nil {
		return nil, "", fmt.Errorf("failed to decode response: %w", err)
	}

	return &manifestResponse, newETag, nil
}
