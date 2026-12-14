// Package httpapi expone la API HTTP: router, middlewares y handlers.
// Los handlers son finos: validan la entrada y delegan en los paquetes de dominio
// (auth, device, clip). Nada de lógica de negocio aquí.
package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/FaberGG/wow-clipboard-server/internal/httpapi/middleware"
)

// Pinger es cualquier dependencia que pueda comprobar su disponibilidad.
type Pinger interface {
	Ping(ctx context.Context) error
}

// NewRouter construye el handler HTTP raíz con sus middlewares.
func NewRouter(logger *slog.Logger, db Pinger, version string) http.Handler {
	mux := http.NewServeMux()

	// Liveness: el proceso responde.
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": version})
	})

	// Readiness: el proceso puede atender tráfico (la BD responde).
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			logger.WarnContext(r.Context(), "readyz: base de datos no disponible", "err", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	// Aquí se montarán las rutas /v1/... (auth, devices, clips, blobs) y /v1/ws.

	return middleware.Chain(mux,
		middleware.RequestID,
		middleware.Logging(logger),
		middleware.Recover(logger),
	)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
