package staticfile

import (
	"crypto/sha256"
	"strings"
	"testing"
)

func TestCheckPath(t *testing.T) {
	for _, ok := range []string{"app.css", "img/logo.png", "a-b_c.1/x.js"} {
		if err := CheckPath(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "/a.css", "a/../b.css", "./a.css", `a\b.css`, "a b.css", "ü.css", "a//b.css", "a/", "..", strings.Repeat("a", 197) + ".css"} {
		if CheckPath(bad) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if err := CheckPath(strings.Repeat("a", 196) + ".css"); err != nil {
		t.Errorf("200 chars rejected: %v", err)
	}
}

func TestMimeFor(t *testing.T) {
	cases := map[string]string{"x.CSS": "text/css", "x.svg": "image/svg+xml", "a/b.mjs": "text/javascript", "x.woff2": "font/woff2"}
	for p, want := range cases {
		got, err := MimeFor(p)
		if err != nil || got != want {
			t.Errorf("%s: %q %v", p, got, err)
		}
	}
	for _, bad := range []string{"x.html", "x"} {
		if _, err := MimeFor(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestNewSizeCap(t *testing.T) {
	f, err := New("a.js", make([]byte, MaxSize))
	if err != nil {
		t.Fatal(err)
	}
	if f.Mime != "text/javascript" || f.SHA256 != sha256.Sum256(f.Data) {
		t.Fatal("bad file")
	}
	if m := f.Meta(); m.Size != MaxSize || m.Path != "a.js" {
		t.Fatalf("%+v", m)
	}
	_, err = New("a.js", make([]byte, MaxSize+1))
	if err == nil || !strings.Contains(err.Error(), "20 MB") {
		t.Fatalf("%v", err)
	}
	if _, err := New("bad name.js", nil); err == nil {
		t.Fatal("bad path accepted")
	}
}

func TestVersion(t *testing.T) {
	a := []Meta{{Path: "a.css", SHA256: sha256.Sum256([]byte("x"))}}
	if Version(a) != Version(a) || len(Version(a)) != 10 {
		t.Fatal("unstable/len")
	}
	if Version(nil) == Version(a) {
		t.Fatal("empty equals non-empty")
	}
	b := []Meta{{Path: "a.css", SHA256: sha256.Sum256([]byte("y"))}}
	if Version(a) == Version(b) {
		t.Fatal("content change kept version")
	}
	x := Meta{Path: "a.css", SHA256: sha256.Sum256([]byte("1"))}
	y := Meta{Path: "b.css", SHA256: sha256.Sum256([]byte("2"))}
	if Version([]Meta{x, y}) != Version([]Meta{y, x}) {
		t.Fatal("order dependent")
	}
}

func TestCheckPathRejectsSkippedNames(t *testing.T) {
	for _, p := range []string{".x.css", "img/.cache/a.png", "a.css~", "~a.css", "d~/a.css"} {
		if err := CheckPath(p); err == nil {
			t.Errorf("CheckPath(%q) accepted", p)
		}
	}
}
