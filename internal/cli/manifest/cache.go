package manifest

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/pirakansa/vorbere/internal/cli/shared"
)

type artifactCache struct {
	dir     string
	offline bool
	dryRun  bool
}

func openArtifactCache(opts SyncOptions) (*artifactCache, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return nil, fmt.Errorf("resolve artifact cache: %w", err)
	}
	return &artifactCache{dir: filepath.Join(base, "vorbere", "artifacts"), offline: opts.Offline, dryRun: opts.DryRun}, nil
}

func (c *artifactCache) get(src Source, rule FileRule, lock *artifactLock, index int) ([]byte, error) {
	digest := lock.Artifacts[index].SHA256
	content, err := c.read(digest)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read cached artifact %d: %w", index+1, err)
	}
	if err == nil && shared.SHA256Hex(content) == digest {
		return content, verifyChecksum(content, rule.DownloadChecksum)
	}
	if c.offline {
		return nil, fmt.Errorf("artifact %d is missing or corrupt in the offline cache", index+1)
	}

	content, err = downloadForLock(src)
	if err != nil {
		return nil, fmt.Errorf("artifact %d: %w", index+1, err)
	}
	if err := verifyChecksum(content, rule.DownloadChecksum); err != nil {
		return nil, err
	}
	if err := verifyLockedArtifact(lock, index, content); err != nil {
		return nil, err
	}
	if !c.dryRun {
		if err := c.write(digest, content); err != nil {
			return nil, fmt.Errorf("store cached artifact %d: %w", index+1, err)
		}
	}
	return content, nil
}

func (c *artifactCache) read(digest string) ([]byte, error) {
	for _, dir := range []string{filepath.Dir(c.dir), c.dir} {
		if err := checkCacheDir(dir); err != nil {
			return nil, err
		}
	}
	path := filepath.Join(c.dir, digest)
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || !privateCacheMode(info.Mode()) {
		return nil, errors.New("cache entry must be a private regular file")
	}
	return os.ReadFile(path)
}

func (c *artifactCache) write(digest string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(filepath.Dir(c.dir)), 0o700); err != nil {
		return err
	}
	for _, dir := range []string{filepath.Dir(c.dir), c.dir} {
		if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
		if err := checkCacheDir(dir); err != nil {
			return err
		}
	}
	staging, err := os.MkdirTemp(c.dir, ".staging-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	path := filepath.Join(staging, "artifact")
	if err := stageOutput(path, content, 0o600, true); err != nil {
		return err
	}
	return os.Rename(path, filepath.Join(c.dir, digest))
}

func checkCacheDir(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || !privateCacheMode(info.Mode()) {
		return errors.New("artifact cache directory must be private")
	}
	return nil
}

func privateCacheMode(mode os.FileMode) bool {
	return runtime.GOOS == "windows" || mode.Perm()&0o077 == 0
}
