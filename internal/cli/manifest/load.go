package manifest

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"

	pkgmanifest "github.com/pirakansa/vorbere/pkg/manifest"
	"gopkg.in/yaml.v3"
)

func LoadTaskConfig(path string) (*TaskConfig, error) {
	return loadTaskConfig(path, false)
}

// LoadTaskConfigForValidation requires a single YAML document.
func LoadTaskConfigForValidation(path string) (*TaskConfig, error) {
	return loadTaskConfig(path, true)
}

func loadTaskConfig(path string, singleDocument bool) (*TaskConfig, error) {
	content, err := readConfig(path)
	if err != nil {
		return nil, err
	}

	var cfg TaskConfig
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil {
		return nil, err
	}
	if singleDocument {
		var extra yaml.Node
		switch err := decoder.Decode(&extra); {
		case err == nil:
			return nil, errors.New("configuration must contain exactly one YAML document")
		case !errors.Is(err, io.EOF):
			return nil, err
		}
	}
	pkgmanifest.NormalizeTaskConfig(&cfg)
	if err := pkgmanifest.ExpandTaskConfigTemplates(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func IsRemoteConfigLocation(value string) bool {
	return pkgmanifest.IsRemoteConfigLocation(value)
}

func ResolveSyncConfig(taskCfg *TaskConfig, taskConfigPath string) (*SyncConfig, error) {
	if err := pkgmanifest.ValidateTaskConfig(taskCfg); err != nil {
		return nil, err
	}
	return pkgmanifest.BuildSyncConfigWithOptions(taskCfg, pkgmanifest.BuildSyncConfigOptions{
		ExpandRepositoryHeaderEnv: !IsRemoteConfigLocation(taskConfigPath),
	})
}

func ValidateSyncConfig(cfg *SyncConfig) error {
	return pkgmanifest.ValidateSyncConfig(cfg)
}

func readConfig(path string) ([]byte, error) {
	if IsRemoteConfigLocation(path) {
		return readRemoteConfig(path)
	}
	return os.ReadFile(path)
}

func readRemoteConfig(location string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, location, nil)
	if err != nil {
		return nil, errors.New("load config failed: invalid remote URL")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		// Transport errors can include the request or redirect URL, including credentials.
		return nil, errors.New("load config failed: remote request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("load config failed: status=%d", resp.StatusCode)
	}
	content, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, errors.New("load config failed: reading remote response failed")
	}
	return content, nil
}
