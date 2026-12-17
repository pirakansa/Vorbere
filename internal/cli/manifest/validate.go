package manifest

import (
	"crypto/md5"
	"crypto/sha256"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// ValidateSyncRules checks configuration and output rules without retrieving artifacts.
func ValidateSyncRules(taskCfg *TaskConfig, configPath, rootDir string) error {
	cfg, err := ResolveSyncConfig(taskCfg, configPath)
	if err != nil {
		return err
	}
	if err := ValidateSyncConfig(cfg); err != nil {
		return err
	}

	targets := make(map[string]string)
	index := 0
	for repoIndex, repo := range taskCfg.Repositories {
		if !isHTTPSourceURL(strings.TrimSpace(repo.URL)) {
			return fmt.Errorf("repositories[%d].url must be an HTTP or HTTPS URL with a host", repoIndex)
		}
		for fileIndex := range repo.Files {
			field := fmt.Sprintf("repositories[%d].files[%d]", repoIndex, fileIndex)
			rule := cfg.Files[index]
			index++
			if !isHTTPSourceURL(cfg.Sources[rule.Source].URL) {
				return fmt.Errorf("%s.file_name does not resolve to a valid HTTP or HTTPS source URL", field)
			}
			if err := validateStaticFileRule(rule, field); err != nil {
				return err
			}
			if rule.Encoding == "" || rule.Encoding == EncodingZstd {
				target := filepath.Clean(resolveTargetPath(rootDir, rule.Path))
				if previous, exists := targets[target]; exists {
					return fmt.Errorf("%s and %s resolve to the same output path %q", previous, field, target)
				}
				targets[target] = field
			}
		}
	}
	return nil
}

func isHTTPSourceURL(value string) bool {
	parsed, err := url.Parse(value)
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Hostname() != ""
}

func validateStaticFileRule(rule FileRule, field string) error {
	mode, err := resolveOutputMode(rule.Mode)
	if err != nil || mode&^os.ModePerm != 0 {
		return fmt.Errorf("%s.mode must be an octal file permission between 0000 and 0777", field)
	}
	if err := validateDigestSize(rule.DownloadChecksum); err != nil {
		return fmt.Errorf("%s.download_digest %w", field, err)
	}
	if err := validateDigestSize(rule.OutputChecksum); err != nil {
		return fmt.Errorf("%s.output_digest %w", field, err)
	}
	return nil
}

func validateDigestSize(checksum string) error {
	algorithm, digest, err := parseChecksumSpec(checksum)
	if err != nil {
		return err
	}
	var size int
	switch algorithm {
	case DigestAlgorithmBLAKE3:
		const blake3Size = 32
		size = blake3Size
	case DigestAlgorithmSHA256:
		size = sha256.Size
	case DigestAlgorithmMD5:
		size = md5.Size
	default:
		return nil
	}
	if len(digest) != 2*size {
		return fmt.Errorf("must contain %d hexadecimal digits for %s", 2*size, algorithm)
	}
	return nil
}
