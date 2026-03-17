# TODO / Future Improvements

## 1. Harden HTTP clients and context handling
The HTTP clients used for manifest fetching and content downloads currently rely on the default `http.Client` with no timeouts or shared transport configuration. This can lead to hung connections that ignore shutdown signals and inconsistent behavior across different environments. Refactor the clients to use a centrally configured `*http.Client` (with sensible timeouts and transport settings) and to propagate `context.Context` from the poller down into every `Do` call so that SIGTERM and cancellation are respected in-flight.

## 2. End-to-end test harness for device-service and stub-server
Existing tests cover individual components (poller, manifest client, downloader) and a small integration using `httptest`, but they do not validate the full data path across binaries. Introduce an end-to-end test suite that boots the real `stub-server` and `device-service` together, targeting a temporary data directory and test configuration. These tests should assert that health checks pass, manifests are polled, files are downloaded and stored correctly, state is persisted, and publish events are emitted to a test sink instead of stdout.

