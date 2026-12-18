package api

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/argus-foundry/takk/internal/board"
)

func (s server) stageReplyImage(r request) {
	item, itemErr := strconv.ParseInt(r.PathValue("item"), 10, 64)
	revision, revisionErr := strconv.ParseInt(r.Request.Header.Get("X-Expected-Revision"), 10, 64)
	if itemErr != nil || revisionErr != nil || item <= 0 || revision <= 0 {
		fail(r.ResponseWriter, board.ErrInvalid)
		return
	}
	body := http.MaxBytesReader(r.ResponseWriter, r.Body, board.MaxReplyImageBytes)
	defer body.Close()
	data, err := io.ReadAll(body)
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		http.Error(r.ResponseWriter, "Image uploads are limited to 25 MiB.", http.StatusRequestEntityTooLarge)
	case err != nil:
		fail(r.ResponseWriter, board.ErrInvalid)
	default:
		reply(r.ResponseWriter, http.StatusNoContent, nil, s.service.StageReplyImage(r.Context(), r.cred, r.id, item, revision, r.PathValue("attachment"), data))
	}
}

func (s server) replyImage(r request) {
	image, err := s.service.GetReplyImage(r.Context(), r.cred, r.id, r.PathValue("principal"), r.PathValue("action"), r.PathValue("attachment"))
	if err != nil {
		fail(r.ResponseWriter, err)
		return
	}
	r.ResponseWriter.Header().Set("Content-Type", image.MediaType)
	_, _ = r.ResponseWriter.Write(image.Data)
}
