package kwal

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func mustOpen(t *testing.T, path string) *Database {
	t.Helper()
	db, err := Open(path, false)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func mustPut(t *testing.T, db *Database, key, value string) {
	t.Helper()
	if err := db.Put(key, []byte(value)); err != nil {
		t.Fatalf("Put(%q): %v", key, err)
	}
}

func wantValue(t *testing.T, db *Database, key, want string) {
	t.Helper()
	got, err := db.Get(key)
	if err != nil || string(got) != want {
		t.Errorf("Get(%q) = %q, %v; want %q", key, got, err, want)
	}
}

func wantMissing(t *testing.T, db *Database, key string) {
	t.Helper()
	if _, err := db.Get(key); !errors.Is(err, ErrInvalidKey) {
		t.Errorf("Get(%q) error = %v; want ErrInvalidKey", key, err)
	}
}

func fileSize(t *testing.T, path string) int64 {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Size()
}

func TestPutDelSurviveReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.klog")
	db := mustOpen(t, path)
	mustPut(t, db, "a", "hello")
	mustPut(t, db, "b", "world")
	if err := db.Del("a"); err != nil {
		t.Fatalf("Del: %v", err)
	}
	db.Close()

	db = mustOpen(t, path)
	wantMissing(t, db, "a")
	wantValue(t, db, "b", "world")
}

func TestRecoversFromTornWrite(t *testing.T) {
	const lastRecord = recHeaderSize + 1 + 5 // header + "b" + "world"

	for cut := int64(1); cut < lastRecord; cut++ {
		path := filepath.Join(t.TempDir(), "test.klog")
		db := mustOpen(t, path)
		mustPut(t, db, "a", "hello")
		mustPut(t, db, "b", "world")
		db.Close()

		// Pretend we crashed before the last few bytes were written.
		if err := os.Truncate(path, fileSize(t, path)-cut); err != nil {
			t.Fatal(err)
		}

		db = mustOpen(t, path)
		wantValue(t, db, "a", "hello")
		wantMissing(t, db, "b")
		mustPut(t, db, "c", "new")
		db.Close()

		db = mustOpen(t, path)
		wantValue(t, db, "a", "hello")
		wantValue(t, db, "c", "new")
		db.Close()
	}
}

func TestDetectsCorruption(t *testing.T) {
	const firstRecord = recHeaderSize + 1 + 5 // header + "a" + "hello"

	path := filepath.Join(t.TempDir(), "test.klog")
	db := mustOpen(t, path)
	mustPut(t, db, "a", "hello")
	mustPut(t, db, "b", "world")
	db.Close()
	healthy, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < firstRecord; i++ {
		damaged := append([]byte(nil), healthy...)
		damaged[len(magic)+i] ^= 0xFF
		if err := os.WriteFile(path, damaged, 0600); err != nil {
			t.Fatal(err)
		}

		db, err := Open(path, false)
		if err == nil {
			db.Close()
		}
		if !errors.Is(err, ErrChecksum) {
			t.Errorf("byte %d damaged: Open error = %v; want ErrChecksum", i, err)
		}
		if got := fileSize(t, path); got != int64(len(healthy)) {
			t.Errorf("byte %d damaged: file went from %d to %d bytes", i, len(healthy), got)
		}
	}
}
