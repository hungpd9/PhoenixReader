package storage

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveAndMigrateStorage(t *testing.T) {
	root := t.TempDir()
	exeDir := filepath.Join(root, "app")
	defaultDir := filepath.Join(root, "appdata", "PhoenixReader")
	customDir := filepath.Join(root, "custom-books")
	_ = os.MkdirAll(exeDir, 0o755)
	_ = os.MkdirAll(filepath.Join(defaultDir, "books"), 0o755)
	_ = os.MkdirAll(filepath.Join(defaultDir, "covers"), 0o755)

	// 1. Default mode
	dir, mode := ResolveDataDir(exeDir, defaultDir)
	if mode != "default" || dir != defaultDir {
		t.Fatalf("expected default mode %s, got %s (%s)", defaultDir, mode, dir)
	}

	// Write mock files and migrate to customDir
	_ = os.WriteFile(filepath.Join(defaultDir, "phoenixreader.db"), []byte("dbdata"), 0o644)
	_ = os.WriteFile(filepath.Join(defaultDir, "books", "abc.epub"), []byte("epubbytes"), 0o644)
	_ = os.WriteFile(filepath.Join(defaultDir, "covers", "abc.jpg"), []byte("img"), 0o644)

	if err := MigrateData(defaultDir, customDir); err != nil {
		t.Fatalf("MigrateData failed: %v", err)
	}
	if err := SaveBootstrap(defaultDir, customDir); err != nil {
		t.Fatalf("SaveBootstrap failed: %v", err)
	}

	// 2. Custom mode resolves properly and stats reflect migrated bytes
	dir, mode = ResolveDataDir(exeDir, defaultDir)
	if mode != "custom" || dir != customDir {
		t.Fatalf("expected custom mode %s, got %s (%s)", customDir, mode, dir)
	}
	info := Inspect(customDir, mode, exeDir, defaultDir)
	if info.BooksCount != 1 || info.CoversCount != 1 || info.TotalBytes != int64(len("dbdata")+len("epubbytes")+len("img")) {
		t.Fatalf("unexpected inspect info: %+v", info)
	}

	// 3. Portable flag overrides custom mode cleanly
	if err := SetPortableFlag(exeDir, true); err != nil {
		t.Fatalf("SetPortableFlag failed: %v", err)
	}
	dir, mode = ResolveDataDir(exeDir, defaultDir)
	if mode != "portable" || dir != filepath.Join(exeDir, PortableDirName) {
		t.Fatalf("expected portable mode, got %s (%s)", mode, dir)
	}
}
