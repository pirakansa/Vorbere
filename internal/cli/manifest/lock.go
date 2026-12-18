package manifest

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/pirakansa/vorbere/internal/cli/shared"
	"gopkg.in/yaml.v3"
)

const (
	LockFilename = "vorbere.lock"
	lockVersion  = 1
)

type artifactLock struct {
	Version   int                 `yaml:"version"`
	Artifacts []artifactLockEntry `yaml:"artifacts"`
}

type artifactLockEntry struct {
	SourceSHA256 string `yaml:"source_sha256"`
	SHA256       string `yaml:"sha256"`
}

// WriteLock fetches and pins configured artifacts, then replaces the lock file.
func WriteLock(cfg *SyncConfig, rootDir string) error {
	if err := ValidateSyncConfig(cfg); err != nil {
		return err
	}
	lock := artifactLock{Version: lockVersion, Artifacts: make([]artifactLockEntry, 0, len(cfg.Files))}
	for index, rule := range cfg.Files {
		src := cfg.Sources[rule.Source]
		artifact, err := downloadForLock(src)
		if err != nil {
			return fmt.Errorf("artifact %d: %w", index+1, err)
		}
		if err := verifyChecksum(artifact, rule.DownloadChecksum); err != nil {
			return fmt.Errorf("artifact %d: %w", index+1, err)
		}
		lock.Artifacts = append(lock.Artifacts, artifactLockEntry{
			SourceSHA256: shared.SHA256Hex([]byte(src.URL)),
			SHA256:       shared.SHA256Hex(artifact),
		})
	}
	content, err := yaml.Marshal(lock)
	if err != nil {
		return err
	}
	return replaceLock(filepath.Join(rootDir, LockFilename), content)
}

func replaceLock(path string, content []byte) error {
	info, err := os.Lstat(path)
	if err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("%s must be a regular file", LockFilename)
	}
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	dir, err := os.MkdirTemp(filepath.Dir(path), ".vorbere-lock-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	staged := filepath.Join(dir, LockFilename)
	if err := stageOutput(staged, content, 0o644, false); err != nil {
		return err
	}
	return os.Rename(staged, path)
}

func readLock(cfg *SyncConfig, rootDir string) (*artifactLock, error) {
	path := filepath.Join(rootDir, LockFilename)
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s must be a regular file", LockFilename)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	decoder.KnownFields(true)
	var lock artifactLock
	if err := decoder.Decode(&lock); err != nil {
		return nil, errors.New("invalid lock YAML or fields")
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, errors.New("lock file must contain exactly one YAML document")
	}
	if lock.Version != lockVersion {
		return nil, fmt.Errorf("unsupported lock version %d", lock.Version)
	}
	if lock.Artifacts == nil || len(lock.Artifacts) != len(cfg.Files) {
		return nil, errors.New("lock artifact count does not match the manifest")
	}
	for index, entry := range lock.Artifacts {
		src := cfg.Sources[cfg.Files[index].Source]
		if entry.SourceSHA256 != shared.SHA256Hex([]byte(src.URL)) {
			return nil, fmt.Errorf("lock source for artifact %d does not match the manifest", index+1)
		}
		if len(entry.SHA256) != 2*sha256.Size || entry.SHA256 != strings.ToLower(entry.SHA256) {
			return nil, invalidLockDigest(index)
		}
		if _, err := hex.DecodeString(entry.SHA256); err != nil {
			return nil, invalidLockDigest(index)
		}
	}
	return &lock, nil
}

func invalidLockDigest(index int) error {
	return fmt.Errorf("invalid SHA-256 in lock entry %d", index+1)
}

func verifyLockedArtifact(lock *artifactLock, index int, artifact []byte) error {
	if shared.SHA256Hex(artifact) != lock.Artifacts[index].SHA256 {
		return fmt.Errorf("artifact %d does not match its locked SHA-256", index+1)
	}
	return nil
}

// IsLockPath reports whether path is the lock file or an alias of an existing lock file.
func IsLockPath(rootDir, path string) bool {
	lockPath := filepath.Join(rootDir, LockFilename)
	if filepath.Clean(path) == lockPath {
		return true
	}
	lockInfo, err := os.Stat(lockPath)
	if err != nil {
		return false
	}
	fileInfo, err := os.Stat(path)
	return err == nil && os.SameFile(lockInfo, fileInfo)
}
