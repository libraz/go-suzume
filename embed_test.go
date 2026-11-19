package suzume

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteIfChanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dict.bin")

	// New file: written from scratch.
	if err := writeIfChanged(path, []byte("abc")); err != nil {
		t.Fatalf("write new: %v", err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "abc" {
		t.Fatalf("after new write got %q, %v", b, err)
	}

	// Unchanged content: no-op, file preserved.
	if err := writeIfChanged(path, []byte("abc")); err != nil {
		t.Fatalf("write unchanged: %v", err)
	}
	if b, _ := os.ReadFile(path); string(b) != "abc" {
		t.Errorf("after unchanged write got %q", b)
	}

	// Changed content: overwritten.
	if err := writeIfChanged(path, []byte("xyz")); err != nil {
		t.Fatalf("write changed: %v", err)
	}
	if b, _ := os.ReadFile(path); string(b) != "xyz" {
		t.Errorf("after changed write got %q", b)
	}
}

func TestMaterializeDicts(t *testing.T) {
	dir, err := materializeDicts()
	if err != nil {
		t.Fatalf("materializeDicts: %v", err)
	}

	for _, name := range embeddedDicts {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Errorf("expected %s in %s: %v", name, dir, err)
			continue
		}
		if info.Size() == 0 {
			t.Errorf("%s was written empty", name)
		}
	}
}

// unsetDataDirEnv clears SUZUME_DATA_DIR for the test and restores it after.
func unsetDataDirEnv(t *testing.T) {
	t.Helper()
	if old, ok := os.LookupEnv("SUZUME_DATA_DIR"); ok {
		t.Cleanup(func() { _ = os.Setenv("SUZUME_DATA_DIR", old) })
	}
	_ = os.Unsetenv("SUZUME_DATA_DIR")
}

func TestEmbeddedDictionariesLoadWithoutWarnings(t *testing.T) {
	unsetDataDirEnv(t)

	for name, create := range map[string]func() (*Suzume, error){
		"New":            New,
		"NewWithOptions": func() (*Suzume, error) { return NewWithOptions(DefaultOptions()) },
	} {
		s, err := create()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !s.HasCoreDictionary() {
			t.Errorf("%s: the embedded core dictionary should load", name)
		}
		if w := s.DictionaryWarnings(); w != nil {
			t.Errorf("%s: a default instance should have no warnings, got %q", name, w)
		}
		s.Close()
	}
	if _, ok := os.LookupEnv("SUZUME_DATA_DIR"); ok {
		t.Error("creating an instance must not set SUZUME_DATA_DIR")
	}
}

func TestExplicitDataDirEnvIsHonoured(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUZUME_DATA_DIR", dir)

	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	// An empty directory chosen by the caller wins over the embedded copy.
	if s.HasCoreDictionary() {
		t.Error("an explicit SUZUME_DATA_DIR should replace the embedded dictionaries")
	}
	found := false
	for _, w := range s.DictionaryWarnings() {
		if strings.Contains(w, "SUZUME_DATA_DIR: "+dir) {
			found = true
		}
	}
	if !found {
		t.Errorf("expected the library to report the caller's SUZUME_DATA_DIR, got %q", s.DictionaryWarnings())
	}
}
