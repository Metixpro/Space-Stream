// Package blockstore keeps 1 MiB video blocks on disk in a size-capped LRU cache
// fronted by an optional shared immutable L1 RAM LRU cache for hot blocks.
//
// Derived from github.com/Aryan-mor/jellyfin-telegram (GPL-3.0) and modified for
// Movra Stream Bot (2026-12-06).
package blockstore

import (
	"container/list"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type key struct {
	doc   int64
	block int64
}

type entry struct {
	key  key
	size int64
	elem *list.Element
}

type ramEntry struct {
	key  key
	data []byte // immutable once stored; safe for lock-free shared reads
	elem *list.Element
}

// Stats captures a point-in-time snapshot of disk/RAM cache usage and hit telemetry.
type Stats struct {
	DiskUsed   int64
	DiskMax    int64
	DiskBlocks int
	RAMUsed    int64
	RAMMax     int64
	RAMBlocks  int
	Hits       int64
	RAMHits    int64
	DiskHits   int64
	Misses     int64
	Evictions  int64
}

// Store is a concurrency-safe two-tier (L1 RAM + L2 disk) LRU block cache.
// All disk I/O executes outside the internal mutex so concurrent readers never stall each other.
type Store struct {
	mu       sync.Mutex
	dir      string
	maxBytes int64
	used     int64
	index    map[key]*entry
	lru      *list.List // front is most recently used

	ramMax   int64
	ramUsed  int64
	ramIndex map[key]*ramEntry
	ramLRU   *list.List // front is most recently used

	clearGen  uint64
	hits      int64
	ramHits   int64
	diskHits  int64
	misses    int64
	evictions int64
}

// Open loads any existing cached blocks under dir and enforces maxBytes immediately.
// A maxBytes of 0 disables disk caching cleanly.
func Open(dir string, maxBytes int64) (*Store, error) {
	return OpenWithRAM(dir, maxBytes, 0)
}

// OpenWithRAM opens a disk cache bounded by maxDiskBytes and an L1 RAM cache bounded by maxRAMBytes.
func OpenWithRAM(dir string, maxDiskBytes, maxRAMBytes int64) (*Store, error) {
	if maxDiskBytes < 0 {
		return nil, fmt.Errorf("cache maxDiskBytes must not be negative: %d", maxDiskBytes)
	}
	if maxRAMBytes < 0 {
		return nil, fmt.Errorf("cache maxRAMBytes must not be negative: %d", maxRAMBytes)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	cleanTrashDirs(dir)

	s := &Store{
		dir:      dir,
		maxBytes: maxDiskBytes,
		index:    map[key]*entry{},
		lru:      list.New(),
		ramMax:   maxRAMBytes,
		ramIndex: map[key]*ramEntry{},
		ramLRU:   list.New(),
	}
	lruDir := filepath.Join(dir, "lru")
	if err := os.MkdirAll(lruDir, 0o700); err != nil {
		return nil, err
	}
	if err := s.load(lruDir); err != nil {
		return nil, err
	}
	victims := s.collectEvictionsLocked()
	removeFiles(victims)
	return s, nil
}

// Has reports whether a block is cached in RAM or on disk without promoting it in the LRU.
func (s *Store) Has(doc, block int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := key{doc, block}
	if _, ok := s.ramIndex[k]; ok {
		return true
	}
	_, ok := s.index[k]
	return ok
}

// Get returns a cached block (from L1 RAM or L2 disk) and marks it as most recently used.
// Returned slices must be treated as read-only.
func (s *Store) Get(doc, block int64) ([]byte, bool) {
	k := key{doc, block}

	s.mu.Lock()
	if re, ok := s.ramIndex[k]; ok {
		if re.elem != nil {
			s.ramLRU.MoveToFront(re.elem)
		}
		s.hits++
		s.ramHits++
		data := re.data
		s.mu.Unlock()
		return data, true
	}
	e, ok := s.index[k]
	if !ok {
		s.misses++
		s.mu.Unlock()
		return nil, false
	}
	ent := e
	path := s.path(k)
	gen := s.clearGen
	if e.elem != nil {
		s.lru.MoveToFront(e.elem)
	}
	s.mu.Unlock()

	data, err := os.ReadFile(path)

	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		if s.clearGen == gen {
			if cur, exists := s.index[k]; exists && cur == ent {
				s.forget(ent)
			}
		}
		s.misses++
		return nil, false
	}
	s.hits++
	s.diskHits++
	if s.clearGen == gen {
		s.putRAMLocked(k, data)
	}
	return data, true
}

// ReadAt reads len(p) bytes from a cached block starting at offset without holding s.mu during I/O.
// When the L1 RAM cache is enabled, hot blocks are promoted once and shared across all viewers.
func (s *Store) ReadAt(doc, block int64, offset int64, p []byte) (int, bool, error) {
	if offset < 0 {
		return 0, false, errors.New("negative offset")
	}
	k := key{doc, block}

	s.mu.Lock()
	if re, ok := s.ramIndex[k]; ok {
		if re.elem != nil {
			s.ramLRU.MoveToFront(re.elem)
		}
		s.hits++
		s.ramHits++
		data := re.data
		s.mu.Unlock()
		return copyAt(data, offset, p)
	}
	ramMax := s.ramMax
	if ramMax > 0 {
		s.mu.Unlock()
		data, ok := s.Get(doc, block)
		if !ok {
			return 0, false, nil
		}
		return copyAt(data, offset, p)
	}
	e, ok := s.index[k]
	if !ok {
		s.misses++
		s.mu.Unlock()
		return 0, false, nil
	}
	ent := e
	path := s.path(k)
	gen := s.clearGen
	if e.elem != nil {
		s.lru.MoveToFront(e.elem)
	}
	s.mu.Unlock()

	f, err := os.Open(path)
	if err != nil {
		s.mu.Lock()
		if s.clearGen == gen {
			if cur, exists := s.index[k]; exists && cur == ent {
				s.forget(ent)
			}
		}
		s.misses++
		s.mu.Unlock()
		return 0, false, nil
	}
	defer f.Close()

	n, rerr := f.ReadAt(p, offset)

	s.mu.Lock()
	s.hits++
	s.diskHits++
	s.mu.Unlock()

	if rerr == io.EOF && n > 0 {
		return n, true, nil
	}
	return n, true, rerr
}

func copyAt(data []byte, offset int64, p []byte) (int, bool, error) {
	if offset >= int64(len(data)) {
		return 0, true, io.EOF
	}
	n := copy(p, data[offset:])
	return n, true, nil
}

// Put stores a block in the L1 RAM and L2 disk caches unless disabled or oversized.
// All filesystem writes and evictions occur outside s.mu.
func (s *Store) Put(doc, block int64, data []byte) error {
	k := key{doc, block}
	cloned := make([]byte, len(data))
	copy(cloned, data)

	s.mu.Lock()
	s.putRAMLocked(k, cloned)
	maxBytes := s.maxBytes
	if maxBytes <= 0 || int64(len(cloned)) > maxBytes {
		s.mu.Unlock()
		return nil
	}
	if e, ok := s.index[k]; ok {
		if e.elem != nil {
			s.lru.MoveToFront(e.elem)
		}
		s.mu.Unlock()
		return nil
	}
	final := s.path(k)
	gen := s.clearGen
	s.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(final), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(final), "*.tmp")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(cloned); err != nil {
		tmp.Close()
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o600); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), final); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}

	var victims []string
	var removeFinal bool

	s.mu.Lock()
	if s.clearGen != gen || s.maxBytes <= 0 || int64(len(cloned)) > s.maxBytes {
		removeFinal = true
	} else if e, ok := s.index[k]; ok {
		if e.elem != nil {
			s.lru.MoveToFront(e.elem)
		}
	} else {
		e := &entry{key: k, size: int64(len(cloned))}
		e.elem = s.lru.PushFront(e)
		s.index[k] = e
		s.used += e.size
		victims = s.collectEvictionsLocked()
	}
	s.mu.Unlock()

	if removeFinal {
		_ = os.Remove(final)
	}
	removeFiles(victims)
	return nil
}

// SetMaxBytes updates the L2 disk cache cap at runtime and immediately evicts surplus blocks.
func (s *Store) SetMaxBytes(maxBytes int64) error {
	if maxBytes < 0 {
		return fmt.Errorf("cache maxBytes must not be negative: %d", maxBytes)
	}
	s.mu.Lock()
	s.maxBytes = maxBytes
	victims := s.collectEvictionsLocked()
	s.mu.Unlock()

	removeFiles(victims)
	return nil
}

// SetRAMMaxBytes updates the L1 RAM cache cap at runtime and immediately trims surplus blocks.
func (s *Store) SetRAMMaxBytes(ramMax int64) error {
	if ramMax < 0 {
		return fmt.Errorf("cache ramMax must not be negative: %d", ramMax)
	}
	s.mu.Lock()
	s.ramMax = ramMax
	s.evictRAMLocked()
	s.mu.Unlock()
	return nil
}

// RemoveDoc deletes all cached blocks belonging to doc from both RAM and disk.
func (s *Store) RemoveDoc(doc int64) error {
	s.mu.Lock()
	for k, e := range s.index {
		if k.doc == doc {
			s.forget(e)
		}
	}
	for k, re := range s.ramIndex {
		if k.doc == doc {
			s.forgetRAMLocked(re)
		}
	}
	s.mu.Unlock()

	return os.RemoveAll(filepath.Join(s.dir, "lru", strconv.FormatInt(doc, 10)))
}

// Used returns the total bytes currently held in the disk cache.
func (s *Store) Used() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.used
}

// MaxBytes returns the configured disk cache byte cap.
func (s *Store) MaxBytes() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.maxBytes
}

// RAMUsed returns the total bytes currently held in the L1 RAM cache.
func (s *Store) RAMUsed() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ramUsed
}

// RAMMaxBytes returns the configured L1 RAM cache byte cap.
func (s *Store) RAMMaxBytes() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ramMax
}

// Count returns the number of disk-cached blocks.
func (s *Store) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.index)
}

// Stats returns a point-in-time snapshot of disk and RAM cache sizes and telemetry.
func (s *Store) Stats() Stats {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Stats{
		DiskUsed:   s.used,
		DiskMax:    s.maxBytes,
		DiskBlocks: len(s.index),
		RAMUsed:    s.ramUsed,
		RAMMax:     s.ramMax,
		RAMBlocks:  len(s.ramIndex),
		Hits:       s.hits,
		RAMHits:    s.ramHits,
		DiskHits:   s.diskHits,
		Misses:     s.misses,
		Evictions:  s.evictions,
	}
}

// DiskSpace reports free and total bytes on the partition containing the cache directory.
func (s *Store) DiskSpace() (availBytes, totalBytes int64, err error) {
	return diskSpace(s.dir)
}

// Clear deletes all cached blocks in RAM and on disk atomically by swapping the lru directory.
func (s *Store) Clear() error {
	s.mu.Lock()
	s.clearGen++
	gen := s.clearGen
	s.index = map[key]*entry{}
	s.lru.Init()
	s.used = 0
	s.ramIndex = map[key]*ramEntry{}
	s.ramLRU.Init()
	s.ramUsed = 0

	lruDir := filepath.Join(s.dir, "lru")
	trashDir := filepath.Join(s.dir, fmt.Sprintf("lru-trash-%d-%d", time.Now().UnixNano(), gen))
	renameErr := os.Rename(lruDir, trashDir)
	if errors.Is(renameErr, os.ErrNotExist) {
		renameErr = nil
		trashDir = ""
	}
	mkdirErr := os.MkdirAll(lruDir, 0o700)
	s.mu.Unlock()

	if trashDir != "" {
		_ = os.RemoveAll(trashDir)
	}
	if renameErr != nil {
		return renameErr
	}
	return mkdirErr
}

func (s *Store) putRAMLocked(k key, data []byte) {
	if s.ramMax <= 0 || int64(len(data)) > s.ramMax {
		return
	}
	if re, ok := s.ramIndex[k]; ok {
		if re.elem != nil {
			s.ramLRU.MoveToFront(re.elem)
		}
		return
	}
	re := &ramEntry{key: k, data: data}
	re.elem = s.ramLRU.PushFront(re)
	s.ramIndex[k] = re
	s.ramUsed += int64(len(data))
	s.evictRAMLocked()
}

func (s *Store) evictRAMLocked() {
	for s.ramUsed > s.ramMax {
		back := s.ramLRU.Back()
		if back == nil {
			return
		}
		re := back.Value.(*ramEntry)
		s.forgetRAMLocked(re)
	}
}

func (s *Store) forgetRAMLocked(re *ramEntry) {
	if re.elem != nil {
		s.ramLRU.Remove(re.elem)
		re.elem = nil
		s.ramUsed -= int64(len(re.data))
	}
	delete(s.ramIndex, re.key)
}

func (s *Store) collectEvictionsLocked() []string {
	var victims []string
	for s.used > s.maxBytes {
		back := s.lru.Back()
		if back == nil {
			break
		}
		e := back.Value.(*entry)
		victims = append(victims, s.path(e.key))
		s.forget(e)
		s.evictions++
	}
	return victims
}

func (s *Store) forget(e *entry) {
	if e.elem != nil {
		s.lru.Remove(e.elem)
		e.elem = nil
		s.used -= e.size
	}
	delete(s.index, e.key)
}

func (s *Store) path(k key) string {
	return filepath.Join(s.dir, "lru", strconv.FormatInt(k.doc, 10), strconv.FormatInt(k.block, 10))
}

func (s *Store) load(root string) error {
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if d.IsDir() {
			return nil
		}
		if strings.HasSuffix(p, ".tmp") {
			return os.Remove(p)
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		parts := strings.Split(filepath.ToSlash(rel), "/")
		if len(parts) != 2 {
			return fmt.Errorf("unexpected cache file %s", p)
		}
		doc, err1 := strconv.ParseInt(parts[0], 10, 64)
		block, err2 := strconv.ParseInt(parts[1], 10, 64)
		if err1 != nil || err2 != nil {
			return fmt.Errorf("unexpected cache file %s", p)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		e := &entry{key: key{doc, block}, size: info.Size()}
		if _, dup := s.index[e.key]; dup {
			return os.Remove(p)
		}
		e.elem = s.lru.PushBack(e)
		s.used += e.size
		s.index[e.key] = e
		return nil
	})
}

func removeFiles(paths []string) {
	for _, p := range paths {
		_ = os.Remove(p)
	}
}

func cleanTrashDirs(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, ent := range entries {
		if ent.IsDir() && strings.HasPrefix(ent.Name(), "lru-trash-") {
			_ = os.RemoveAll(filepath.Join(dir, ent.Name()))
		}
	}
}
