package httpapi

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strconv"

	"apx/internal/auth"
	"apx/internal/files"
	"apx/internal/runtime"
)

// inlineMimes may render inline; anything else downloads as an attachment
// so an uploaded HTML/SVG file cannot run script on the app origin.
var inlineMimes = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true, "application/pdf": true}

// handleFileUpload stores multipart field "file" and returns {"id"}.
func (s *server) handleFileUpload(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	r.Body = http.MaxBytesReader(w, r.Body, files.MaxSize+1<<20)
	f, hdr, err := r.FormFile("file")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, files.ErrTooLarge.Error(), "")
			return
		}
		s.fail(w, errors.Join(runtime.ErrBadRequest, err))
		return
	}
	defer f.Close()
	typ := hdr.Header.Get("Content-Type")
	if typ == "" {
		typ = "application/octet-stream"
	}
	id, err := s.Files.Save(r.Context(), sess, filepath.Base(hdr.Filename), typ, f)
	if errors.Is(err, files.ErrTooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, err.Error(), "")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": id})
}

func (s *server) handleFileDownload(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	rc, fm, err := s.Files.Open(r.Context(), sess, r.PathValue("id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	defer rc.Close()
	h := w.Header()
	typ := "application/octet-stream"
	disp := "attachment"
	if mt, _, perr := mime.ParseMediaType(fm.Mime); perr == nil {
		typ = mt
		if inlineMimes[mt] {
			disp = "inline"
		}
	}
	h.Set("Content-Type", typ)
	h.Set("Content-Disposition", mime.FormatMediaType(disp, map[string]string{"filename": fm.Filename}))
	h.Set("Content-Length", strconv.FormatInt(fm.Size, 10))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox")
	h.Set("Cache-Control", "private, no-store")
	_, _ = io.Copy(w, rc)
}
