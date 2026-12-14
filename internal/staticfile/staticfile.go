// Package staticfile holds the pure (database-free) rules for developer-supplied
// static files: path validation, MIME allowlist, size cap, versioning, the
// on-disk folder format and the #APP_FILES# / #WORKSPACE_FILES# tokens.
package staticfile

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"sort"
	"strings"
)

// MaxSize is the largest allowed file size (20 MB).
const MaxSize = 20 << 20

const maxPathLen = 200

// File is a validated static file with its content.
type File struct {
	Path, Mime string
	Data       []byte
	SHA256     [32]byte
}

// Meta is a File without its content.
type Meta struct {
	Path, Mime string
	Size       int64
	SHA256     [32]byte
}

// Meta returns the content-free description of f.
func (f File) Meta() Meta {
	return Meta{Path: f.Path, Mime: f.Mime, Size: int64(len(f.Data)), SHA256: f.SHA256}
}

var mimes = map[string]string{
	"css": "text/css", "js": "text/javascript", "mjs": "text/javascript",
	"json": "application/json", "map": "application/json",
	"png": "image/png", "jpg": "image/jpeg", "jpeg": "image/jpeg", "gif": "image/gif",
	"webp": "image/webp", "avif": "image/avif", "ico": "image/x-icon", "svg": "image/svg+xml",
	"woff": "font/woff", "woff2": "font/woff2", "ttf": "font/ttf", "otf": "font/otf",
	"txt": "text/plain", "pdf": "application/pdf",
}

func validSegChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-'
}

// CheckPath validates a scope-relative file path.
func CheckPath(p string) error {
	if p == "" {
		return fmt.Errorf("file path is empty")
	}
	if len(p) > maxPathLen {
		return fmt.Errorf("file path %q is longer than %d characters", p, maxPathLen)
	}
	if strings.HasPrefix(p, "/") {
		return fmt.Errorf("file path %q must not start with /", p)
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("file path %q has an empty, . or .. segment", p)
		}
		if Skip(seg) {
			return fmt.Errorf("file path %q: names starting with . or ~ or ending with ~ are ignored as hidden/temp files", p)
		}
		for i := 0; i < len(seg); i++ {
			if !validSegChar(seg[i]) {
				return fmt.Errorf("file path %q: only letters, digits, . _ - are allowed in names (no spaces or non-ASCII)", p)
			}
		}
	}
	return nil
}

// MimeFor returns the MIME type for the path's extension (case-insensitive).
func MimeFor(p string) (string, error) {
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(p), "."))
	if m, ok := mimes[ext]; ok {
		return m, nil
	}
	return "", fmt.Errorf("file %q: extension %q is not an allowed static file type", p, ext)
}

// New validates and builds a File.
func New(p string, data []byte) (File, error) {
	if err := CheckPath(p); err != nil {
		return File{}, err
	}
	m, err := MimeFor(p)
	if err != nil {
		return File{}, err
	}
	if len(data) > MaxSize {
		return File{}, fmt.Errorf("file %q is %d bytes; the limit is 20 MB", p, len(data))
	}
	return File{Path: p, Mime: m, Data: data, SHA256: sha256.Sum256(data)}, nil
}

// Version is a stable 10-hex-char fingerprint of a set of files.
func Version(files []Meta) string {
	s := append([]Meta(nil), files...)
	sort.Slice(s, func(i, j int) bool { return s[i].Path < s[j].Path })
	h := sha256.New()
	for _, f := range s {
		fmt.Fprintf(h, "%s\x00%s\n", f.Path, hex.EncodeToString(f.SHA256[:]))
	}
	return hex.EncodeToString(h.Sum(nil))[:10]
}
