package commands

import (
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

func TestArtifactCacheWorkflow(t *testing.T) {
	cacheBase := t.TempDir()
	t.Setenv("HOME", cacheBase)
	t.Setenv("XDG_CACHE_HOME", cacheBase)
	t.Setenv("LOCALAPPDATA", cacheBase)
	base, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	content := []byte("artifact")
	cache := filepath.Join(base, "vorbere", "artifacts", shared.SHA256Hex(content))
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_, _ = w.Write(content)
	}))
	defer server.Close()

	dir := t.TempDir()
	config := filepath.Join(dir, "vorbere.yaml")
	configText := fmt.Sprintf("version: 1\nrepositories:\n  - url: %s/\n    files:\n      - file_name: artifact\n        out_dir: output\n", server.URL)
	writeLockTestFile(t, config, []byte(configText))
	run := func(want int, args ...string) {
		t.Helper()
		runLockTestCLI(t, config, want, args...)
	}
	run(shared.ExitConfigError, "sync", "--cache")
	run(shared.ExitConfigError, "sync", "--offline")
	run(shared.ExitOK, "lock")
	run(shared.ExitOK, "sync", "--locked")
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Fatalf("default sync created a cache entry: %v", err)
	}
	run(shared.ExitSyncFailed, "sync", "--locked", "--offline")
	if got := requests.Load(); got != 2 {
		t.Fatalf("offline miss made a request: total %d, want 2", got)
	}
	run(shared.ExitOK, "sync", "--locked", "--cache", "--check")
	if _, err := os.Stat(filepath.Dir(cache)); !os.IsNotExist(err) {
		t.Fatalf("check created cache directory: %v", err)
	}
	run(shared.ExitOK, "sync", "--locked", "--cache")
	if got := string(readLockTestFile(t, cache)); got != "artifact" {
		t.Fatalf("cached bytes = %q", got)
	}
	run(shared.ExitOK, "sync", "--locked", "--cache")
	run(shared.ExitOK, "sync", "--locked", "--offline", "--check")
	if got := requests.Load(); got != 4 {
		t.Fatalf("cache hit made a request: total %d, want 4", got)
	}
	writeLockTestFile(t, config, []byte(configText+"        download_digest: sha256:"+strings.Repeat("0", 64)+"\n"))
	run(shared.ExitSyncFailed, "sync", "--locked", "--cache")
	if got := requests.Load(); got != 4 {
		t.Fatalf("configured digest mismatch made a request: total %d, want 4", got)
	}
	writeLockTestFile(t, config, []byte(configText))
	writeLockTestFile(t, cache, []byte("corruption"))
	run(shared.ExitSyncFailed, "sync", "--locked", "--offline")
	if got := requests.Load(); got != 4 {
		t.Fatalf("offline corrupt cache made a request: total %d, want 4", got)
	}
	run(shared.ExitOK, "sync", "--locked", "--cache", "--dry-run")
	if got := string(readLockTestFile(t, cache)); got != "corruption" {
		t.Fatalf("dry run changed cache to %q", got)
	}
	run(shared.ExitOK, "sync", "--locked", "--cache")
	if got := string(readLockTestFile(t, cache)); got != "artifact" {
		t.Fatalf("cache repair yielded %q", got)
	}
}

func TestArtifactCacheRejectsSymlinkEntry(t *testing.T) {
	cacheBase := t.TempDir()
	t.Setenv("HOME", cacheBase)
	t.Setenv("XDG_CACHE_HOME", cacheBase)
	t.Setenv("LOCALAPPDATA", cacheBase)
	base, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	content := []byte("artifact")
	cacheDir := filepath.Join(base, "vorbere", "artifacts")
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_, _ = w.Write(content)
	}))
	defer server.Close()

	dir := t.TempDir()
	config := filepath.Join(dir, "vorbere.yaml")
	writeLockTestFile(t, config, []byte(fmt.Sprintf("version: 1\nrepositories:\n  - url: %s/\n    files:\n      - file_name: artifact\n        out_dir: output\n", server.URL)))
	target := filepath.Join(dir, "external")
	writeLockTestFile(t, target, content)
	if err := os.Symlink(target, filepath.Join(cacheDir, shared.SHA256Hex(content))); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
	runLockTestCLI(t, config, shared.ExitOK, "lock")
	runLockTestCLI(t, config, shared.ExitSyncFailed, "sync", "--locked", "--offline")
	if _, err := os.Stat(filepath.Join(dir, "output")); !os.IsNotExist(err) {
		t.Fatalf("offline sync created an output: %v", err)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("offline sync made a request: total %d, want 1", got)
	}
}
