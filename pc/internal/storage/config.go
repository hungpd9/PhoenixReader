package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	PortableDirName  = "PhoenixReaderData"
	PortableFlagName = "portable.flag"
	BootstrapFile    = "bootstrap.json"
)

// StorageInfo describes the active storage folder, mode, and disk usage breakdown.
type StorageInfo struct {
	DataDir       string `json:"dataDir"`
	Mode          string `json:"mode"` // "default", "custom", "portable"
	ExeDir        string `json:"exeDir"`
	DefaultDir    string `json:"defaultDir"`
	BooksBytes    int64  `json:"booksBytes"`
	BooksCount    int    `json:"booksCount"`
	CoversBytes   int64  `json:"coversBytes"`
	CoversCount   int    `json:"coversCount"`
	DatabaseBytes int64  `json:"databaseBytes"`
	TotalBytes    int64  `json:"totalBytes"`
}

type bootstrapConfig struct {
	DataDir string `json:"dataDir"`
}

// DefaultConfigDir returns the OS user config directory for PhoenixReader (e.g. %APPDATA%\PhoenixReader).
func DefaultConfigDir() string {
	cfgDir, err := os.UserConfigDir()
	if err != nil || cfgDir == "" {
		return "PhoenixReader"
	}
	return filepath.Join(cfgDir, "PhoenixReader")
}

// ExecutableDir returns the directory containing the running executable.
func ExecutableDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

// ResolveDataDir determines the active data directory and mode ("portable", "custom", "default").
func ResolveDataDir(exeDir, defaultDir string) (dataDir, mode string) {
	portableDir := filepath.Join(exeDir, PortableDirName)
	portableFlag := filepath.Join(exeDir, PortableFlagName)
	if dirExists(portableDir) || fileExists(portableFlag) {
		return portableDir, "portable"
	}

	if cfg, err := readBootstrap(defaultDir); err == nil && strings.TrimSpace(cfg.DataDir) != "" {
		clean := filepath.Clean(strings.TrimSpace(cfg.DataDir))
		if !samePath(clean, defaultDir) {
			return clean, "custom"
		}
	}
	return filepath.Clean(defaultDir), "default"
}

// SaveBootstrap persists the selected custom data directory (empty resets to default).
func SaveBootstrap(defaultDir, targetDataDir string) error {
	if err := os.MkdirAll(defaultDir, 0o755); err != nil {
		return err
	}
	bootPath := filepath.Join(defaultDir, BootstrapFile)
	if targetDataDir == "" || samePath(targetDataDir, defaultDir) {
		_ = os.Remove(bootPath)
		return nil
	}
	raw, err := json.MarshalIndent(bootstrapConfig{DataDir: filepath.Clean(targetDataDir)}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(bootPath, raw, 0o644)
}

// SetPortableFlag creates or removes portable.flag beside the executable.
func SetPortableFlag(exeDir string, enabled bool) error {
	flagPath := filepath.Join(exeDir, PortableFlagName)
	if enabled {
		return os.WriteFile(flagPath, []byte("PhoenixReader Portable Mode\n"), 0o644)
	}
	err := os.Remove(flagPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Inspect computes disk usage breakdown for dataDir.
func Inspect(dataDir, mode, exeDir, defaultDir string) StorageInfo {
	info := StorageInfo{
		DataDir:    filepath.Clean(dataDir),
		Mode:       mode,
		ExeDir:     filepath.Clean(exeDir),
		DefaultDir: filepath.Clean(defaultDir),
	}
	info.BooksBytes, info.BooksCount = dirSizeAndCount(filepath.Join(dataDir, "books"))
	info.CoversBytes, info.CoversCount = dirSizeAndCount(filepath.Join(dataDir, "covers"))
	for _, dbFile := range []string{
		"phoenixreader.db", "phoenixreader.db-wal", "phoenixreader.db-shm",
		"ebooksync.db", "ebooksync.db-wal", "ebooksync.db-shm",
	} {
		if st, err := os.Stat(filepath.Join(dataDir, dbFile)); err == nil && !st.IsDir() {
			info.DatabaseBytes += st.Size()
		}
	}
	info.TotalBytes = info.BooksBytes + info.CoversBytes + info.DatabaseBytes
	return info
}

// MigrateData copies ebooksync.db, books/, and covers/ from oldDir to newDir safely.
// Caller must close SQLite before invoking MigrateData.
func MigrateData(oldDir, newDir string) error {
	oldClean := filepath.Clean(oldDir)
	newClean := filepath.Clean(newDir)
	if samePath(oldClean, newClean) {
		return nil
	}
	if isSubPath(oldClean, newClean) || isSubPath(newClean, oldClean) {
		return errors.New("thư mục mới không được nằm lồng bên trong thư mục lưu trữ hiện tại")
	}

	if err := os.MkdirAll(filepath.Join(newClean, "books"), 0o755); err != nil {
		return fmt.Errorf("tạo thư mục mới: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(newClean, "covers"), 0o755); err != nil {
		return fmt.Errorf("tạo thư mục ảnh bìa mới: %w", err)
	}

	// Copy SQLite database files if present
	for _, name := range []string{
		"phoenixreader.db", "phoenixreader.db-wal", "phoenixreader.db-shm",
		"ebooksync.db", "ebooksync.db-wal", "ebooksync.db-shm",
	} {
		src := filepath.Join(oldClean, name)
		if fileExists(src) {
			if err := copyFile(src, filepath.Join(newClean, name)); err != nil {
				return fmt.Errorf("sao chép %s: %w", name, err)
			}
		}
	}

	// Copy books and covers folders
	for _, sub := range []string{"books", "covers"} {
		if err := copyDirFiles(filepath.Join(oldClean, sub), filepath.Join(newClean, sub)); err != nil {
			return fmt.Errorf("sao chép thư mục %s: %w", sub, err)
		}
	}
	return nil
}

// CleanupOldData removes migrated DB, books/, and covers/ from oldDir (preserving bootstrap.json).
func CleanupOldData(oldDir string) {
	for _, name := range []string{
		"phoenixreader.db", "phoenixreader.db-wal", "phoenixreader.db-shm",
		"ebooksync.db", "ebooksync.db-wal", "ebooksync.db-shm",
	} {
		_ = os.Remove(filepath.Join(oldDir, name))
	}
	_ = os.RemoveAll(filepath.Join(oldDir, "books"))
	_ = os.RemoveAll(filepath.Join(oldDir, "covers"))
	// Remove oldDir itself only if it became completely empty (e.g., old Portable folder)
	entries, err := os.ReadDir(oldDir)
	if err == nil && len(entries) == 0 {
		_ = os.Remove(oldDir)
	}
}

// OpenInFileManager opens dir in the OS file explorer.
func OpenInFileManager(dir string) error {
	clean := filepath.Clean(dir)
	if err := os.MkdirAll(clean, 0o755); err != nil {
		return err
	}
	switch runtime.GOOS {
	case "windows":
		return exec.Command("explorer", clean).Start()
	case "darwin":
		return exec.Command("open", clean).Start()
	default:
		return exec.Command("xdg-open", clean).Start()
	}
}

// --- Helpers ---

func readBootstrap(defaultDir string) (*bootstrapConfig, error) {
	raw, err := os.ReadFile(filepath.Join(defaultDir, BootstrapFile))
	if err != nil {
		return nil, err
	}
	var cfg bootstrapConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func dirSizeAndCount(dir string) (int64, int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, 0
	}
	var total int64
	count := 0
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if info, err := e.Info(); err == nil {
			total += info.Size()
			count++
		}
	}
	return total, count
}

func copyDirFiles(srcDir, dstDir string) error {
	entries, err := os.ReadDir(srcDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if err := copyFile(filepath.Join(srcDir, e.Name()), filepath.Join(dstDir, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()

	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Sync()
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func samePath(a, b string) bool {
	ca := filepath.Clean(a)
	cb := filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}

func isSubPath(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	return rel != "." && !strings.HasPrefix(rel, "..")
}
