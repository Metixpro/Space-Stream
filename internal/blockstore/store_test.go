package blockstore

import (
	"bytes"
	"io"
	"sync"
	"testing"
)

func makeBlock(b byte, n int) []byte { return bytes.Repeat([]byte{b}, n) }

func TestPutGetAndEvictionCap(t *testing.T) {
	s, err := Open(t.TempDir(), 25)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Get(1, 0); ok {
		t.Fatal("empty store returned a block")
	}
	if err := s.Put(1, 0, makeBlock('a', 10)); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(1, 1, makeBlock('b', 10)); err != nil {
		t.Fatal(err)
	}
	// Promote block 0 so block 1 becomes least recently used.
	got, ok := s.Get(1, 0)
	if !ok || !bytes.Equal(got, makeBlock('a', 10)) {
		t.Fatalf("unexpected block 0: ok=%v", ok)
	}
	if err := s.Put(1, 2, makeBlock('c', 10)); err != nil {
		t.Fatal(err)
	}
	if s.Has(1, 1) {
		t.Error("oldest block was not evicted under cache cap")
	}
	if !s.Has(1, 0) || !s.Has(1, 2) {
		t.Error("recent blocks were evicted")
	}
	if s.Used() > 25 || s.Used() != 20 {
		t.Errorf("used = %d, want 20 (cap 25)", s.Used())
	}
}

func TestZeroCapAndOversizedBlock(t *testing.T) {
	s, err := Open(t.TempDir(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put(1, 0, makeBlock('a', 10)); err != nil {
		t.Fatal(err)
	}
	if s.Used() != 0 || s.Has(1, 0) {
		t.Fatalf("zero-cap store cached a block: used=%d", s.Used())
	}

	s2, err := Open(t.TempDir(), 15)
	if err != nil {
		t.Fatal(err)
	}
	if err := s2.Put(1, 0, makeBlock('z', 20)); err != nil {
		t.Fatal(err)
	}
	if s2.Used() != 0 || s2.Has(1, 0) {
		t.Fatalf("oversized block exceeded cap: used=%d", s2.Used())
	}
}

func TestRestartReloadsAndEnforcesNewCap(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir, 50)
	if err != nil {
		t.Fatal(err)
	}
	for i := int64(0); i < 4; i++ {
		if err := s.Put(-55, i, makeBlock(byte('a'+i), 10)); err != nil {
			t.Fatal(err)
		}
	}
	reopened, err := Open(dir, 25)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Used() > 25 || reopened.Count() != 2 {
		t.Fatalf("after restart with smaller cap: used=%d count=%d", reopened.Used(), reopened.Count())
	}
}

func TestConcurrentAccessAndRemoveDoc(t *testing.T) {
	s, err := Open(t.TempDir(), 1024)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func(id int64) {
			defer wg.Done()
			for b := range int64(10) {
				_ = s.Put(id, b, makeBlock('x', 32))
				_, _ = s.Get(id, b)
			}
		}(int64(g + 1))
	}
	wg.Wait()
	if s.Used() > 1024 {
		t.Fatalf("used %d exceeded cap 1024", s.Used())
	}
	if err := s.RemoveDoc(1); err != nil {
		t.Fatal(err)
	}
	if s.Has(1, 0) {
		t.Error("doc 1 remained after RemoveDoc")
	}
}

func TestClearCache(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir, 1024)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put(10, 0, makeBlock('a', 64)); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(20, 1, makeBlock('b', 64)); err != nil {
		t.Fatal(err)
	}
	if s.Count() != 2 || s.Used() != 128 {
		t.Fatalf("unexpected pre-clear count=%d used=%d", s.Count(), s.Used())
	}
	if err := s.Clear(); err != nil {
		t.Fatal(err)
	}
	if s.Count() != 0 || s.Used() != 0 || s.Has(10, 0) || s.Has(20, 1) {
		t.Fatalf("cache not empty after Clear: count=%d used=%d", s.Count(), s.Used())
	}
	if err := s.Put(30, 0, makeBlock('c', 32)); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(dir, 1024)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Count() != 1 || reopened.Used() != 32 || !reopened.Has(30, 0) {
		t.Fatalf("reopen after Clear failed: count=%d used=%d", reopened.Count(), reopened.Used())
	}
}

func TestL1RAMSharedSlicesAndResizing(t *testing.T) {
	s, err := OpenWithRAM(t.TempDir(), 1024, 100)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put(1, 0, makeBlock('a', 60)); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(1, 1, makeBlock('b', 60)); err != nil {
		t.Fatal(err)
	}
	// RAM cap is 100, so block 0 was evicted from RAM while staying on disk.
	if s.RAMUsed() != 60 || s.Used() != 120 {
		t.Fatalf("unexpected usage: ram=%d disk=%d", s.RAMUsed(), s.Used())
	}

	// Hit block 1 directly in RAM, then promote block 0 from disk back into RAM.
	d1, ok := s.Get(1, 1)
	if !ok || !bytes.Equal(d1, makeBlock('b', 60)) {
		t.Fatalf("expected RAM hit for block 1")
	}
	d0, ok := s.Get(1, 0)
	if !ok || !bytes.Equal(d0, makeBlock('a', 60)) {
		t.Fatalf("expected disk hit for block 0")
	}

	st := s.Stats()
	if st.RAMHits != 1 || st.DiskHits != 1 || st.Hits != 2 {
		t.Fatalf("unexpected hit stats: %+v", st)
	}

	// Resize RAM to 0 and verify L1 RAM is emptied without touching disk.
	if err := s.SetRAMMaxBytes(0); err != nil {
		t.Fatal(err)
	}
	if s.RAMUsed() != 0 || s.RAMMaxBytes() != 0 || s.Used() != 120 {
		t.Fatalf("after RAM shrink: ram=%d max=%d disk=%d", s.RAMUsed(), s.RAMMaxBytes(), s.Used())
	}
}

func TestLiveSetMaxBytesEviction(t *testing.T) {
	s, err := Open(t.TempDir(), 200)
	if err != nil {
		t.Fatal(err)
	}
	for i := int64(0); i < 4; i++ {
		if err := s.Put(7, i, makeBlock(byte('a'+i), 40)); err != nil {
			t.Fatal(err)
		}
	}
	if s.Count() != 4 || s.Used() != 160 {
		t.Fatalf("pre-resize count=%d used=%d", s.Count(), s.Used())
	}
	if err := s.SetMaxBytes(90); err != nil {
		t.Fatal(err)
	}
	if s.Count() != 2 || s.Used() != 80 || s.MaxBytes() != 90 {
		t.Fatalf("post-resize count=%d used=%d max=%d", s.Count(), s.Used(), s.MaxBytes())
	}
	if st := s.Stats(); st.Evictions != 2 {
		t.Fatalf("evictions = %d, want 2", st.Evictions)
	}
}

func TestReadAtColdAndHot(t *testing.T) {
	dir := t.TempDir()
	// Cold ReadAt path (ramMax == 0) reads file directly with os.Open + ReadAt.
	sCold, err := OpenWithRAM(dir, 1024, 0)
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("0123456789abcdef")
	if err := sCold.Put(2, 0, payload); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	n, ok, err := sCold.ReadAt(2, 0, 4, buf)
	if err != nil || !ok || n != 4 || string(buf) != "4567" {
		t.Fatalf("cold ReadAt n=%d ok=%v err=%v buf=%q", n, ok, err, buf)
	}
	n, ok, err = sCold.ReadAt(2, 0, 14, buf)
	if err != nil || !ok || n != 2 || string(buf[:n]) != "ef" {
		t.Fatalf("cold tail ReadAt n=%d ok=%v err=%v buf=%q", n, ok, err, buf[:n])
	}
	_, ok, err = sCold.ReadAt(2, 0, 16, buf)
	if !ok || err != io.EOF {
		t.Fatalf("cold EOF ReadAt ok=%v err=%v", ok, err)
	}

	// Reopen with L1 RAM enabled: first ReadAt promotes from disk, second hits RAM.
	sHot, err := OpenWithRAM(dir, 1024, 1024)
	if err != nil {
		t.Fatal(err)
	}
	n, ok, err = sHot.ReadAt(2, 0, 2, buf)
	if err != nil || !ok || n != 4 || string(buf) != "2345" {
		t.Fatalf("hot promote ReadAt n=%d ok=%v err=%v buf=%q", n, ok, err, buf)
	}
	n, ok, err = sHot.ReadAt(2, 0, 8, buf)
	if err != nil || !ok || n != 4 || string(buf) != "89ab" {
		t.Fatalf("hot RAM ReadAt n=%d ok=%v err=%v buf=%q", n, ok, err, buf)
	}
	st := sHot.Stats()
	if st.DiskHits != 1 || st.RAMHits != 1 {
		t.Fatalf("expected 1 disk + 1 ram hit, got %+v", st)
	}
}

func TestConcurrentReadPutClearResizeRace(t *testing.T) {
	s, err := OpenWithRAM(t.TempDir(), 4096, 1024)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for g := range 16 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			buf := make([]byte, 32)
			for step := range 30 {
				block := int64((step + id) % 12)
				_ = s.Put(99, block, makeBlock(byte('a'+(id%20)), 128))
				_, _ = s.Get(99, block)
				_, _, _ = s.ReadAt(99, block, 16, buf)
				if step == 10 && id%5 == 0 {
					_ = s.SetMaxBytes(2048)
					_ = s.SetRAMMaxBytes(512)
				}
				if step == 20 && id == 0 {
					_ = s.Clear()
				}
				_ = s.Stats()
				_ = s.MaxBytes()
			}
		}(g)
	}
	wg.Wait()
}

func TestStatsAndDiskSpace(t *testing.T) {
	s, err := OpenWithRAM(t.TempDir(), 1024, 512)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = s.Get(1, 0) // miss
	avail, total, err := s.DiskSpace()
	if err != nil {
		t.Fatalf("DiskSpace failed: %v", err)
	}
	if total <= 0 || avail <= 0 || avail > total {
		t.Fatalf("unexpected DiskSpace avail=%d total=%d", avail, total)
	}
	st := s.Stats()
	if st.Misses != 1 || st.DiskMax != 1024 || st.RAMMax != 512 {
		t.Fatalf("unexpected stats: %+v", st)
	}
}
