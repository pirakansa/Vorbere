package commands

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/pirakansa/vorbere/internal/cli/shared"
)

func TestArtifactLockWorkflow(t *testing.T) {
	var downloads atomic.Int32
	var response atomic.Value
	response.Store("original")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		downloads.Add(1)
		fmt.Fprint(w, response.Load())
	}))
	defer server.Close()
	dir := t.TempDir()
	config := filepath.Join(dir, "custom.yaml")
	configText := fmt.Sprintf("version: 1\nrepositories:\n  - url: %s/\n    files:\n      - file_name: artifact\n        out_dir: output\n", strings.Replace(server.URL, "://", "://test-user:test-secret@", 1))
	writeLockTestFile(t, config, []byte(configText))
	lockPath := filepath.Join(dir, "vorbere.lock")
	output := filepath.Join(dir, "output", "artifact")

	run := func(expect int, args ...string) {
		t.Helper()
		runLockTestCLI(t, config, expect, args...)
	}
	run(shared.ExitSyncFailed, "sync", "--locked")
	if downloads.Load() != 0 {
		t.Fatal("missing lock did not prevent artifact fetch")
	}
	run(shared.ExitOK, "lock")
	pin := readLockTestFile(t, lockPath)
	if strings.Contains(string(pin), "test-user") || strings.Contains(string(pin), "test-secret") || strings.Contains(string(pin), server.URL) {
		t.Fatal("lock exposes source URL or credentials")
	}
	run(shared.ExitOK, "lock")
	if !bytes.Equal(pin, readLockTestFile(t, lockPath)) {
		t.Fatal("lock generation is not deterministic")
	}
	if _, err := os.Stat(filepath.Dir(output)); !os.IsNotExist(err) {
		t.Fatalf("lock generation created an output directory: %v", err)
	}
	run(shared.ExitSyncDrift, "sync", "--locked", "--check")
	run(shared.ExitOK, "sync", "--locked")
	response.Store("changed")
	run(shared.ExitSyncFailed, "sync", "--locked")
	run(shared.ExitSyncFailed, "sync", "--locked", "--dry-run")
	if got := string(readLockTestFile(t, output)); got != "original" {
		t.Fatalf("mismatch changed output to %q", got)
	}
	writeLockTestFile(t, config, []byte(strings.Replace(configText, "file_name: artifact", "file_name: other", 1)))
	prior := downloads.Load()
	run(shared.ExitSyncFailed, "sync", "--locked")
	writeLockTestFile(t, lockPath, append(append([]byte(nil), pin...), []byte("\n---\nversion: 1\n")...))
	run(shared.ExitSyncFailed, "sync", "--locked")
	if downloads.Load() != prior {
		t.Fatal("invalid lock did not prevent artifact fetch")
	}
	writeLockTestFile(t, lockPath, pin)
	digest := "        download_digest: sha256:" + strings.Repeat("0", 64) + "\n"
	writeLockTestFile(t, config, []byte(configText+digest))
	run(shared.ExitSyncFailed, "lock")
	if !bytes.Equal(pin, readLockTestFile(t, lockPath)) {
		t.Fatal("failed generation changed lock")
	}
}

func TestLockRejectsRemoteConfig(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
	}))
	defer server.Close()
	runLockTestCLI(t, server.URL, shared.ExitConfigError, "lock")
	runLockTestCLI(t, server.URL, shared.ExitConfigError, "sync", "--locked")
	if requests.Load() != 0 {
		t.Fatal("unsupported config was fetched")
	}
}

func runLockTestCLI(t *testing.T, config string, want int, args ...string) {
	t.Helper()
	cmd := NewRootCmd("test")
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetArgs(append([]string{"--config", config}, args...))
	err := cmd.Execute()
	if err == nil {
		if want != shared.ExitOK {
			t.Fatalf("%v succeeded, want exit code %d", args, want)
		}
		return
	}
	if code := mapExitCode(err); code != want {
		t.Fatalf("%v returned %v (exit %d), want exit %d", args, err, code, want)
	}
	if strings.Contains(err.Error(), "test-user") || strings.Contains(err.Error(), "test-secret") {
		t.Fatal("diagnostic exposes URL credentials")
	}
}

func writeLockTestFile(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
}

func readLockTestFile(t *testing.T, path string) []byte {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func TestArtifactLockEmptyManifest(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "vorbere.yaml")
	writeLockTestFile(t, config, []byte("version: 1\n"))
	runLockTestCLI(t, config, shared.ExitOK, "lock")
	runLockTestCLI(t, config, shared.ExitOK, "sync", "--locked")
	writeLockTestFile(t, filepath.Join(dir, "vorbere.lock"), []byte("version: 1\n"))
	runLockTestCLI(t, config, shared.ExitSyncFailed, "sync", "--locked")
}

func TestLockedSyncCannotReplaceLock(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "replacement")
	}))
	defer server.Close()
	dir := t.TempDir()
	config := filepath.Join(dir, "vorbere.yaml")
	configText := fmt.Sprintf("version: 1\nrepositories:\n  - url: %s/\n    files:\n      - file_name: artifact\n        out_dir: .\n        rename: vorbere.lock\n", server.URL)
	writeLockTestFile(t, config, []byte(configText))
	runLockTestCLI(t, config, shared.ExitOK, "lock")
	path := filepath.Join(dir, "vorbere.lock")
	pin := readLockTestFile(t, path)
	runLockTestCLI(t, config, shared.ExitSyncFailed, "sync", "--locked")
	if !bytes.Equal(pin, readLockTestFile(t, path)) {
		t.Fatal("locked sync modified its lock file")
	}
}

func TestLockedSyncAppliesEarlierMatchingArtifacts(t *testing.T) {
	var secondChanged atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/second" && secondChanged.Load() {
			fmt.Fprint(w, "changed")
			return
		}
		fmt.Fprint(w, "original")
	}))
	defer server.Close()
	dir := t.TempDir()
	config := filepath.Join(dir, "vorbere.yaml")
	configText := fmt.Sprintf("version: 1\nrepositories:\n  - url: %s/\n    files:\n      - file_name: first\n        out_dir: output\n      - file_name: second\n        out_dir: output\n", server.URL)
	writeLockTestFile(t, config, []byte(configText))
	runLockTestCLI(t, config, shared.ExitOK, "lock")
	secondChanged.Store(true)
	runLockTestCLI(t, config, shared.ExitSyncFailed, "sync", "--locked")
	if got := string(readLockTestFile(t, filepath.Join(dir, "output", "first"))); got != "original" {
		t.Fatalf("earlier matching artifact contains %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "output", "second")); !os.IsNotExist(err) {
		t.Fatalf("mismatching artifact was applied: %v", err)
	}
}
