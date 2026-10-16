// Package httpapi exposes Vein over HTTP.
package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/logging"
)

// Pinger reports whether a dependency, such as the database, is reachable.
type Pinger interface {
	Ping(ctx context.Context) error
}

// New returns the HTTP handler for the Vein API. It panics if db is nil,
// because a missing dependency is a wiring bug that must surface at startup,
// not on the first request.
func New(db Pinger) http.Handler {
	if db == nil {
		panic("httpapi.New: nil Pinger")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz(db))
	return mux
}

func healthz(db Pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			// The cause goes to the log only; the body stays generic.
			logging.Error(r.Context(), "healthz: ping database", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// The status line is already sent, so an encoding error cannot change the response.
	_ = json.NewEncoder(w).Encode(body)
}
