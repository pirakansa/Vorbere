package commands

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pirakansa/vorbere/internal/cli/shared"
)

func TestValidateRejectsConfigurationErrors(t *testing.T) {
	repository := "repositories:\n  - url: https://example.invalid/\n    files:\n"
	file := "      - file_name: example\n        out_dir: output\n"
	for _, tc := range []struct {
		name, body, want string
	}{
		{"malformed YAML", "tasks: [\n", ""},
		{"unknown key", "unknown: true\n", "field unknown"},
		{"multiple documents", "---\nversion: 1\n", "exactly one YAML document"},
		{"variable", "tasks:\n  build:\n    run: 'echo ${{ .vars.MISSING }}'\n", "MISSING"},
		{"dependency", "tasks:\n  build:\n    depends_on: [prepare]\n", "undefined task \"prepare\""},
		{"cycle", "tasks:\n  build:\n    depends_on: [prepare]\n  prepare:\n    depends_on: [build]\n", "dependency cycle"},
		{"repository scheme", strings.Replace(repository, "https://", "ftp://", 1) + file, "repositories[0].url"},
		{"repository host", strings.Replace(repository, "https://example.invalid/", "https://:443/", 1) + file, "repositories[0].url"},
		{"source syntax", repository + strings.Replace(file, "file_name: example", "file_name: 'bad%escape'", 1), "files[0].file_name"},
		{"digest syntax", repository + file + "        download_digest: sha256:zz\n", "download_digest"},
		{"digest length", repository + file + "        output_digest: sha256:abcd\n", "64 hexadecimal digits"},
		{"mode", repository + file + "        mode: '0999'\n", "files[0].mode"},
		{"duplicate output", repository + file + "      - file_name: example\n        out_dir: foo/../output\n", "same output path"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "vorbere.yaml")
			if err := os.WriteFile(path, []byte("version: 1\n"+tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			cmd := NewRootCmd("test")
			cmd.SetArgs([]string{"validate", "--config", path})
			err := cmd.Execute()
			if err == nil || mapExitCode(err) != shared.ExitConfigError || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected config error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestValidateOnlyFetchesRemoteManifest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/vorbere.yaml" {
			t.Errorf("unexpected artifact request for %s", req.URL.Path)
			http.NotFound(w, req)
			return
		}
		fmt.Fprintf(w, `version: 1
tasks:
  all:
    depends_on: [left, right]
  left:
    depends_on: [base]
  right:
    depends_on: [base]
  base:
    run: "exit 1"
repositories:
  - url: http://%s/
    headers:
      Authorization: "Bearer ${VORBERE_VALIDATE_MISSING_TOKEN}"
    files:
      - file_name: artifact
        out_dir: .
`, req.Host)
	}))
	defer server.Close()

	cmd := NewRootCmd("test")
	cmd.SetArgs([]string{"validate", "--config", server.URL + "/vorbere.yaml"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "Manifest is valid.\n" {
		t.Fatalf("unexpected command output %q", got)
	}
}

func TestValidateRemoteErrorsDoNotExposeURL(t *testing.T) {
	const userSecret, querySecret = "fictional-password", "fictional-token"
	for _, tc := range []struct {
		name, want string
		handler    http.HandlerFunc
	}{
		{"status", "status=403", func(w http.ResponseWriter, req *http.Request) {
			w.WriteHeader(http.StatusForbidden)
		}},
		{"redirect error", "remote request failed", func(w http.ResponseWriter, req *http.Request) {
			w.Header().Set("Location", "http://[invalid/"+querySecret)
			w.WriteHeader(http.StatusFound)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(tc.handler)
			defer server.Close()
			configURL := "http://example:" + userSecret + "@" + strings.TrimPrefix(server.URL, "http://") + "/vorbere.yaml?token=" + querySecret
			cmd := NewRootCmd("test")
			cmd.SetArgs([]string{"validate", "--config", configURL})
			err := cmd.Execute()
			if err == nil || mapExitCode(err) != shared.ExitConfigError || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected configuration error containing %q, got %v", tc.want, err)
			}
			if strings.Contains(err.Error(), userSecret) || strings.Contains(err.Error(), querySecret) {
				t.Fatal("remote configuration error exposed URL credentials")
			}
		})
	}
}
