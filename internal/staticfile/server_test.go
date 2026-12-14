package staticfile

import "testing"

func TestContentLRUEvictsByBytes(t *testing.T) {
	s := NewServer(nil)
	add := func(i int, n int) {
		k := contentKey{wsID: 1, path: string(rune('a' + i))}
		s.items[k] = s.lru.PushFront(&contentEntry{k, make([]byte, n)})
		s.bytes += n
		for s.bytes > maxCachedBytes {
			s.removeLocked(s.lru.Back())
		}
	}
	for i := 0; i < 70; i++ {
		add(i, 1<<20)
	}
	if s.bytes > maxCachedBytes || s.lru.Len() != 64 || len(s.items) != 64 {
		t.Fatalf("bytes=%d len=%d items=%d", s.bytes, s.lru.Len(), len(s.items))
	}
	s.Invalidate(1)
	if s.bytes != 0 || s.lru.Len() != 0 {
		t.Fatalf("after invalidate bytes=%d len=%d", s.bytes, s.lru.Len())
	}
}

func TestInvalidateWorkspaceByName(t *testing.T) {
	s := NewServer(nil)
	s.scopes[scopeKey{"demo", 0}] = &scope{wsID: 1}
	s.scopes[scopeKey{"demo", 100}] = &scope{wsID: 1}
	s.scopes[scopeKey{"other", 0}] = &scope{wsID: 2}
	for _, k := range []contentKey{{wsID: 1, path: "a"}, {wsID: 1, app: 100, path: "b"}, {wsID: 2, path: "c"}} {
		s.items[k] = s.lru.PushFront(&contentEntry{k, []byte("x")})
		s.bytes++
	}
	gen := s.gen
	s.InvalidateWorkspace("demo")
	if len(s.scopes) != 1 || s.scopes[scopeKey{"other", 0}] == nil {
		t.Fatalf("scopes %v", s.scopes)
	}
	if len(s.items) != 1 || s.bytes != 1 || s.gen == gen {
		t.Fatalf("items %d bytes %d gen %d", len(s.items), s.bytes, s.gen)
	}
}
