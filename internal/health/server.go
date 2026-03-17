package health

import (
	"fmt"
	"log/slog"
	"net/http"
)

// Server runs a lightweight HTTP health check endpoint.
// GET /healthz returns 200 OK, usable by Docker health checks and Kubernetes
// liveness probes across the device fleet.
type Server struct {
	addr string
}

// NewServer creates a new health check server on the given addr (e.g. ":9090").
func NewServer(addr string) *Server {
	return &Server{addr: addr}
}

// Start begins listening in a background goroutine. It returns immediately.
func (s *Server) Start() {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, "ok")
	})

	srv := &http.Server{Addr: s.addr, Handler: mux}
	go func() {
		slog.Info("Health check server listening", "addr", s.addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("Health check server stopped", "error", err)
		}
	}()
}
