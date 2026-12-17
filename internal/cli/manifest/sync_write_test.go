package manifest

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestSyncExistingOutputMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires Unix permission bits")
	}

	for _, tc := range []struct {
		name        string
		incoming    string
		mode        string
		dryRun      bool
		wantOutcome string
		wantMode    os.FileMode
		wantBackup  bool
	}{
		{"mode only", "original", "0600", false, outcomeUpdated, 0o600, false},
		{"content and mode", "replacement", "0600", false, outcomeUpdated, 0o600, true},
		{"dry run", "original", "0600", true, outcomeUpdated, 0o644, false},
		{"already matches", "original", "0644", false, outcomeUnchanged, 0o644, false},
		{"omitted mode", "replacement", "", false, outcomeUpdated, 0o644, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, "output")
			if err := os.WriteFile(target, []byte("original"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(target, 0o644); err != nil {
				t.Fatal(err)
			}

			file := &processedFile{content: []byte(tc.incoming), mode: 0o755}
			rule := FileRule{Mode: tc.mode}
			opts := SyncOptions{DryRun: tc.dryRun, Now: time.Now}
			got, err := applySingleOutput(target, file, rule, opts)
			if err != nil || got != tc.wantOutcome {
				t.Fatalf("applySingleOutput = %q, %v, want %q", got, err, tc.wantOutcome)
			}

			info, err := os.Stat(target)
			if err != nil {
				t.Fatal(err)
			}
			if got := info.Mode().Perm(); got != tc.wantMode {
				t.Errorf("output mode = %04o, want %04o", got, tc.wantMode)
			}
			data, err := os.ReadFile(target)
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != tc.incoming {
				t.Errorf("output content = %q, want %q", data, tc.incoming)
			}
			backups, err := filepath.Glob(target + ".*.bak")
			if err != nil {
				t.Fatal(err)
			}
			if got := len(backups) != 0; got != tc.wantBackup {
				t.Errorf("backup present = %v, want %v", got, tc.wantBackup)
			}
		})
	}
}

func TestSyncOutputModeLeavesSymlinkTargetUnchanged(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires Unix permission bits")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	link := filepath.Join(dir, "output")
	if err := os.WriteFile(target, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	file := &processedFile{content: []byte("original")}
	got, err := applySingleOutput(link, file, FileRule{Mode: "0644"}, SyncOptions{})
	if err != nil || got != outcomeUnchanged {
		t.Fatalf("applySingleOutput = %q, %v, want %q", got, err, outcomeUnchanged)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Errorf("symlink target mode = %04o, want 0600", got)
	}
}

func TestSyncAtomicReplacement(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires Unix rename of a read-only file with an open reader")
	}
	target := filepath.Join(t.TempDir(), "output")
	if err := os.WriteFile(target, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target, 0o400); err != nil {
		t.Fatal(err)
	}
	reader, err := os.Open(target)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()

	file := &processedFile{content: []byte("replacement")}
	got, err := applySingleOutput(target, file, FileRule{Mode: "0600"}, SyncOptions{Overwrite: true})
	if err != nil || got != outcomeUpdated {
		t.Fatalf("applySingleOutput = %q, %v, want updated", got, err)
	}
	if data, err := io.ReadAll(reader); err != nil || string(data) != "original" {
		t.Fatalf("old open file contains %q, err = %v", data, err)
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "replacement" {
		t.Fatalf("published file contains %q, err = %v", data, err)
	}
}

func TestSyncBackupFailureLeavesOutputIntact(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "output")
	if err := os.WriteFile(target, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Mkdir(target+".20260102030405.bak", 0o700); err != nil {
		t.Fatal(err)
	}
	opts := SyncOptions{Now: func() time.Time { return now }}
	if _, err := applySingleOutput(target, &processedFile{content: []byte("replacement")}, FileRule{}, opts); err == nil {
		t.Fatal("expected backup failure")
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "original" {
		t.Fatalf("output contains %q, err = %v", data, err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 2 {
		t.Fatalf("unexpected directory entries after failure: %v, err = %v", files, err)
	}
}

func TestSyncRejectsSymbolicLinkReplacement(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	link := filepath.Join(dir, "output")
	if err := os.WriteFile(target, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symbolic links unavailable: %v", err)
		}
		t.Fatal(err)
	}
	file := &processedFile{content: []byte("replacement")}
	if _, err := applySingleOutput(link, file, FileRule{}, SyncOptions{Overwrite: true}); err == nil {
		t.Fatal("expected sync to reject replacing the symbolic link")
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "original" {
		t.Fatalf("symbolic link referent contains %q, err = %v", data, err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("output is no longer a symbolic link: %v, err = %v", info, err)
	}
}

func TestSyncRenameFailureCleansUpStaging(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "output")
	// Simulate a directory appearing after sync observed a missing output.
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := writeTarget(target, []byte("replacement"), nil, 0, false, "", false, SyncOptions{}); err == nil {
		t.Fatal("expected rename of staged output over directory to fail")
	}
	if info, err := os.Stat(target); err != nil || !info.IsDir() {
		t.Fatalf("destination directory lost: %v, err = %v", info, err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Fatalf("unexpected directory entries after failure: %v, err = %v", files, err)
	}
}
