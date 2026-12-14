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
