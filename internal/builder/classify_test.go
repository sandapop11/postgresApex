package builder

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"testing"
)

func TestClassify(t *testing.T) {
	plain := errors.New("import failed")
	cases := []struct {
		name   string
		err    error
		fnDone bool
		want   int // 0 = returned unchanged
	}{
		{"typed error kept", conflict("h"), true, 409},
		{"import failure", plain, true, 422},
		{"path error", &fs.PathError{Op: "open", Path: "x", Err: plain}, true, 0},
		{"link error", &os.LinkError{Op: "rename", Old: "a", New: "b", Err: plain}, true, 0},
		{"syscall error", os.NewSyscallError("write", plain), true, 0},
		{"wrapped link error", errors.Join(plain, fmt.Errorf("w: %w", &os.LinkError{Op: "rename", Err: plain})), true, 0},
		{"before fn finished", plain, false, 0},
	}
	for _, c := range cases {
		got := classify(c.err, c.fnDone)
		var ae *apiError
		isAPI := errors.As(got, &ae)
		switch {
		case c.want == 0 && isAPI:
			t.Errorf("%s: got api error %d, want raw error", c.name, ae.status)
		case c.want != 0 && (!isAPI || ae.status != c.want):
			t.Errorf("%s: got %v, want status %d", c.name, got, c.want)
		}
	}
}
