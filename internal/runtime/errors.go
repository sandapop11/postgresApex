// Package runtime executes app metadata for a session: page rendering,
// region data, submits, AJAX processes, LOVs.
package runtime

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"

	"apx/internal/auth"
	"apx/internal/meta"

	"github.com/jackc/pgx/v5/pgconn"
)

var (
	// ErrBadRequest marks client mistakes (unknown column, bad id, …). Wrap it
	// with detail: fmt.Errorf("%w: unknown sort column %q", ErrBadRequest, c).
	ErrBadRequest = errors.New("bad request")
	// ErrForbidden marks a page/app the user may not open.
	ErrForbidden = errors.New("forbidden")
)

// UserError maps an error to an HTTP status and a message safe to show.
// A workspace RAISE EXCEPTION (SQLSTATE P0001) message is shown as-is; a value
// of the wrong type (22P02, 22007, 22008, 22003) is a 400; other
// database/internal errors get a generic message with a reference id that
// is logged with the details. In dev mode the real message is returned.
func UserError(err error, dev bool) (status int, msg string, ref string) {
	var pgErr *pgconn.PgError
	switch {
	case errors.As(err, &pgErr) && pgErr.Code == "P0001":
		return http.StatusUnprocessableEntity, pgErr.Message, ""
	case errors.As(err, &pgErr) && badValueCodes[pgErr.Code]:
		// A client value of the wrong type for its bind (filter, form item).
		return http.StatusBadRequest, "invalid value: " + pgErr.Message, ""
	case errors.Is(err, meta.ErrNotFound):
		return http.StatusNotFound, "not found", ""
	case errors.Is(err, ErrBadRequest):
		return http.StatusBadRequest, err.Error(), ""
	case errors.Is(err, auth.ErrTooManyAttempts):
		return http.StatusTooManyRequests, err.Error(), ""
	case errors.Is(err, ErrForbidden):
		return http.StatusForbidden, "forbidden", ""
	}
	ref = newRef()
	slog.Error("request failed", "ref", ref, "err", err)
	if dev {
		return http.StatusInternalServerError, err.Error() + " (ref " + ref + ")", ref
	}
	return http.StatusInternalServerError, "An unexpected error occurred (ref " + ref + ")", ref
}

func newRef() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// badValueCodes are SQLSTATEs raised when a bound value cannot be read as
// its target type: invalid_text_representation, invalid_datetime_format,
// datetime_field_overflow, numeric_value_out_of_range.
var badValueCodes = map[string]bool{"22P02": true, "22007": true, "22008": true, "22003": true}
