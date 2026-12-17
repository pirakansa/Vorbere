package shared

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

func TestBackupFilePreservesPermissions(t *testing.T) {
	modeMask := os.ModePerm
	if runtime.GOOS == "windows" {
		modeMask = 0o200
	}

	for _, name := range []string{"new", "existing"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "source")
			content := []byte("original contents")
			now := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
			backup := path + ".20260102030405.bak"
			if name == "existing" {
				if err := os.WriteFile(backup, []byte("stale backup"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			originalBackup := backup
			if name == "existing" {
				backup = path + ".20260102030405.1.bak"
			}

			if err := BackupFile(path, content, 0o440, BackupTimestamp, now); err != nil {
				t.Fatal(err)
			}
			if name == "existing" {
				got, err := os.ReadFile(originalBackup)
				if err != nil || string(got) != "stale backup" {
					t.Fatalf("original backup = %q, err = %v", got, err)
				}
			}

			if runtime.GOOS == "windows" {
				t.Cleanup(func() {
					os.Chmod(backup, 0o600)
				})
			}
			got, err := os.ReadFile(backup)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != string(content) {
				t.Errorf("backup content = %q, want %q", got, content)
			}
			info, err := os.Stat(backup)
			if err != nil {
				t.Fatal(err)
			}
			if mode := info.Mode() & modeMask; mode != 0o440&modeMask {
				t.Errorf("backup mode = %04o, want %04o", mode, 0o440&modeMask)
			}
		})
	}
}

func TestConcurrentBackupsKeepEveryVersion(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "source")
	now := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	const count = 12
	var workers sync.WaitGroup
	for version := range count {
		workers.Go(func() {
			if err := BackupFile(path, []byte(fmt.Sprint(version)), 0o600, BackupTimestamp, now); err != nil {
				t.Errorf("backup version %d: %v", version, err)
			}
		})
	}
	workers.Wait()

	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != count {
		t.Fatalf("got %d directory entries, want %d", len(files), count)
	}
	contents := make(map[string]bool)
	for suffix := range count {
		name := path + ".20260102030405.bak"
		if suffix > 0 {
			name = fmt.Sprintf("%s.20260102030405.%d.bak", path, suffix)
		}
		content, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		contents[string(content)] = true
	}
	for version := range count {
		if !contents[fmt.Sprint(version)] {
			t.Errorf("missing backup version %d", version)
		}
	}
}

func TestExclusiveBackupDoesNotReplaceExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "backup")
	if err := writeExclusiveBackup(path, []byte("first"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeExclusiveBackup(path, []byte("second"), 0o600); !os.IsExist(err) {
		t.Fatalf("expected an existing-file error, got %v", err)
	}
	if content, err := os.ReadFile(path); err != nil || string(content) != "first" {
		t.Fatalf("backup content = %q, err = %v", content, err)
	}
}
