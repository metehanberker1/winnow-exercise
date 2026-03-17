# Winnow Device Agent

This service runs on Winnow's IoT kitchen waste tracking devices to manage customer-specific content. It continuously polls a Cloud Manifest Service for available menus, icons, and other content, downloading changes to the local filesystem (`/tmp/winnow`) and announcing them via an MQTT publisher (currently a dummy implementation outputting to `stdout`).

It is designed to be resilient, bandwidth-efficient (using `ETag` for caching), and tolerant to intermittent connectivity issues, keeping content locally until it explicitly expires.

## Features
- **Bandwidth Efficient:** Uses HTTP `If-None-Match` indicating ETag to avoid re-downloading unchanged manifests.
- **Resilient Polling:** Continues operating quietly if the manifest server is temporarily down.
- **Smart Content Expiration:** Deletes downloaded content only after its `expiresAt` date passes. Skips expiring items explicitly marked `unavailable = true`.
- **Local State tracking:** Maintains an internal state store mapping the currently cached manifest ETag and downloaded items, ensuring device reboots don't cause unnecessary re-downloads.

## Requirements
- Go 1.21+ (if building/running outside Docker)
- Docker (for building and running containerized)
- Unix-like environment or WSL for testing.

## Building and Running Locally

To simplify development, a `Makefile` is provided.

1. **Start the Stub Server** (in Terminal 1)
   The stub server emulates the Cloud Manifest endpoint at `http://localhost:8080` and returns a mock content manifest.

   ```bash
   make run-stub
   ```

2. **Start the Device Service** (in Terminal 2)
   The device service will begin polling the stub server every 5 seconds.

   ```bash
   make run-device
   ```

3. **Verify the Downloads**
   When the device agent runs the first time, you should see output mapping to `ADDED` events:
   
   ```
   Publishing {"action":"ADDED","key":"menu-1.json"}
   Publishing {"action":"ADDED","key":"icon-1.png"}
   ```

   Check the `/tmp/winnow` directory to verify the mock files were downloaded:
   ```bash
   ls -la /tmp/winnow
   cat /tmp/winnow/menu-1.json # Should output: dummy content for menu-1.json
   ```

4. **Trigger a Manifest Update** (in Terminal 3)
   To simulate the cloud manifest changing, hit the `/update` endpoint on the stub server.
   
   ```bash
   # Use curl or Postman
   curl -X POST http://localhost:8080/update
   ```

   In the Device Agent terminal, you'll see a log noting the Manifest changed and a new `ADDED` event published for the newly provisioned icon.

## Running Tests

Unit tests cover the core orchestrator (Poller), State Store logic, and API mapping.

```bash
make test
```

## Running as a Docker Container

To reflect production environments, you can bundle the agent into an Alpine-based Docker container.

```bash
# Build the image
make docker-build

# Run the container (connecting to the host's stub server)
make docker-run
```

## Configuration
Configuration is managed via Environment Variables.

| Variable | Default Value | Description |
|---|---|---|
| `WINNOW_DEVICE_TOKEN` | `dummy-device-token` | Used in the `X-Authorization-Device` header. |
| `WINNOW_ENDPOINT_URL` | `http://localhost:8080/v2/manifest` | URL to the Cloud Manifest Service. |
| `WINNOW_POLL_INTERVAL`| `5s` | How often the service fetches the manifest. |
| `WINNOW_OUTPUT_DIR` | `/tmp/winnow` | The folder where downloaded content is written. |
| `WINNOW_STATE_STORE_PATH` | `/tmp/winnow_state.json` | Path to save the local device state. |
