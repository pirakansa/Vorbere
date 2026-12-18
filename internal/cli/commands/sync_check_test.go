package commands

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/pirakansa/vorbere/internal/cli/shared"
)

func TestSyncCheck(t *testing.T) {
	for _, tc := range []struct {
		name, current                                 string
		missing, failedArtifact, badConfig, modeDrift bool
		flags                                         []string
		exit                                          int
	}{
		{name: "current", current: "expected", flags: []string{"--check"}, exit: shared.ExitOK},
		{name: "missing", missing: true, flags: []string{"--check"}, exit: shared.ExitSyncDrift},
		{name: "content differs", current: "old", flags: []string{"--check"}, exit: shared.ExitSyncDrift},
		{name: "mode differs", current: "expected", modeDrift: true, flags: []string{"--check"}, exit: shared.ExitSyncDrift},
		{name: "dry run alone", current: "old", flags: []string{"--dry-run"}, exit: shared.ExitOK},
		{name: "check with dry run and overwrite", current: "old", flags: []string{"--check", "--dry-run", "--overwrite"}, exit: shared.ExitSyncDrift},
		{name: "artifact error wins over drift", current: "old", failedArtifact: true, flags: []string{"--check"}, exit: shared.ExitSyncFailed},
		{name: "configuration error", current: "old", badConfig: true, flags: []string{"--check"}, exit: shared.ExitConfigError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.modeDrift && runtime.GOOS == "windows" {
				t.Skip("requires Unix permission bits")
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/artifact" {
					http.NotFound(w, r)
					return
				}
				fmt.Fprint(w, "expected")
			}))
			defer server.Close()

			dir := t.TempDir()
			outDir := filepath.Join(dir, "outputs")
			target := filepath.Join(outDir, "artifact")
			var originalMode os.FileMode
			if !tc.missing {
				if err := os.Mkdir(outDir, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(target, []byte(tc.current), 0o600); err != nil {
					t.Fatal(err)
				}
				info, err := os.Stat(target)
				if err != nil {
					t.Fatal(err)
				}
				originalMode = info.Mode()
			}
			config := fmt.Sprintf("version: 1\nrepositories:\n  - url: %s/\n    files:\n      - file_name: artifact\n        out_dir: outputs\n", server.URL)
			if tc.modeDrift {
				config += "        mode: \"0644\"\n"
			}
			if tc.failedArtifact {
				config += "      - file_name: unavailable\n        out_dir: outputs\n"
			}
			if tc.badConfig {
				config += "unexpected_key: true\n"
			}
			configPath := filepath.Join(dir, "vorbere.yaml")
			if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
				t.Fatal(err)
			}

			cmd := NewRootCmd("test")
			cmd.SetArgs(append([]string{"--config", configPath, "sync"}, tc.flags...))
			err := cmd.Execute()
			var codeErr *exitCodeError
			if tc.exit == shared.ExitOK && err != nil {
				t.Fatalf("expected success, got %v", err)
			}
			if tc.exit != shared.ExitOK && (!errors.As(err, &codeErr) || codeErr.code != tc.exit) {
				t.Fatalf("expected exit code %d, got %v", tc.exit, err)
			}
			if tc.exit == shared.ExitSyncDrift && !strings.Contains(err.Error(), "sync would change files") {
				t.Fatalf("expected drift explanation, got %v", err)
			}

			if tc.missing {
				if _, err := os.Stat(outDir); !os.IsNotExist(err) {
					t.Fatalf("expected output directory to remain absent, got %v", err)
				}
				return
			}
			contents, err := os.ReadFile(target)
			if err != nil || string(contents) != tc.current {
				t.Fatalf("output changed to %q, err = %v", contents, err)
			}
			info, err := os.Stat(target)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode() != originalMode {
				t.Fatalf("output mode changed to %v, want %v", info.Mode(), originalMode)
			}
			entries, err := os.ReadDir(outDir)
			if err != nil || len(entries) != 1 {
				t.Fatalf("unexpected entries, including possible backups: %v, err = %v", entries, err)
			}
		})
	}
}
