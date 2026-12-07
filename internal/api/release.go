package api

import (
	"net/http"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/release"
)

// MountRelease lets the standalone server say that a newer release exists.
// Embedding hosts own their upgrades and do not mount it.
func MountRelease(mux *http.ServeMux, service *board.Service, read func() release.Notice) {
	s := server{service}
	mux.HandleFunc("GET "+prefix+"/release", s.endpoint("", true, func(r request) {
		noStore(r.ResponseWriter)
		if _, err := s.service.Authenticate(r.Context(), r.cred); err != nil {
			fail(r.ResponseWriter, err)
			return
		}
		jsonResponse(r.ResponseWriter, http.StatusOK, read())
	}))
}
