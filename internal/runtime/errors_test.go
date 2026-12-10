package runtime_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"apx/internal/meta"
	"apx/internal/runtime"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestUserError(t *testing.T) {
	status, msg, _ := runtime.UserError(&pgconn.PgError{Code: "P0001", Message: "Stock too low"}, false)
	if status != http.StatusUnprocessableEntity || msg != "Stock too low" {
		t.Fatalf("P0001: %d %q", status, msg)
	}

	status, msg, ref := runtime.UserError(&pgconn.PgError{Code: "23505", Message: "duplicate key"}, false)
	if status != http.StatusInternalServerError || !strings.HasPrefix(msg, "An unexpected error occurred (ref ") || ref == "" {
		t.Fatalf("prod 23505: %d %q %q", status, msg, ref)
	}
	if strings.Contains(msg, "duplicate") {
		t.Fatal("prod message leaks DB detail")
	}

	_, msg, _ = runtime.UserError(&pgconn.PgError{Code: "23505", Message: "duplicate key"}, true)
	if !strings.Contains(msg, "duplicate key") {
		t.Fatalf("dev mode should show DB message, got %q", msg)
	}

	if status, _, _ := runtime.UserError(fmt.Errorf("wrap: %w", meta.ErrNotFound), false); status != http.StatusNotFound {
		t.Fatalf("not found: %d", status)
	}
	if status, msg, _ := runtime.UserError(fmt.Errorf("%w: sort column", runtime.ErrBadRequest), false); status != http.StatusBadRequest || !strings.Contains(msg, "sort column") {
		t.Fatalf("bad request: %d %q", status, msg)
	}
	if status, _, _ := runtime.UserError(runtime.ErrForbidden, false); status != http.StatusForbidden {
		t.Fatalf("forbidden: %d", status)
	}
}
