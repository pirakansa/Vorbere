package manifest

import (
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
		{"content and mode", "replacement", "0600", false, outcomeUpdated, 0o644, true},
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
