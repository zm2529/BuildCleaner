package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/zm/buildcleaner/internal/project"
)

type Mode string

const (
	ModeDefaultClean Mode = "default_clean"
	ModeDefaultSkip  Mode = "default_skip"
)

type ProjectRef struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
	Path string `json:"path,omitempty"`
}

type ScanConfig struct {
	MaxDepth       int      `json:"max_depth"`
	FollowSymlinks bool     `json:"follow_symlinks"`
	IgnoreDirNames []string `json:"ignore_dir_names"`
}

type Config struct {
	Version int          `json:"version"`
	Mode    Mode         `json:"mode"`
	List    []ProjectRef `json:"list"`
	Scan    ScanConfig   `json:"scan"`
}

func Default() Config {
	return Config{
		Version: 1,
		Mode:    ModeDefaultClean,
		List:    []ProjectRef{},
		Scan: ScanConfig{
			MaxDepth:       8,
			FollowSymlinks: false,
			IgnoreDirNames: []string{".git", ".hg", "node_modules", ".cache", ".Trash", ".local", "Library", "Pictures", "Movies", "Music", "Downloads"},
		},
	}
}

func Load(path string) (Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Default(), nil
		}
		return Config{}, err
	}
	cfg := Default()
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return Config{}, err
	}
	cfg.applyDefaults()
	if err := ValidateMode(cfg.Mode); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func Save(path string, cfg Config) error {
	cfg.applyDefaults()
	if err := ValidateMode(cfg.Mode); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return os.WriteFile(path, raw, 0o644)
}

func ConfigDir(home string) string {
	return filepath.Join(home, ".buildcleaner")
}

func ConfigPath(home string) string {
	return filepath.Join(ConfigDir(home), "config.json")
}

func ValidateMode(mode Mode) error {
	switch mode {
	case ModeDefaultClean, ModeDefaultSkip:
		return nil
	default:
		return fmt.Errorf("invalid mode: %q", mode)
	}
}

func (c Config) ShouldInclude(repo project.Repository) bool {
	matched := c.matches(repo)
	switch c.Mode {
	case ModeDefaultSkip:
		return matched
	case ModeDefaultClean:
		fallthrough
	default:
		return !matched
	}
}

func (c *Config) SetPolicyForSelection(repos []project.Repository, selected map[string]bool) {
	refs := make([]ProjectRef, 0, len(repos))
	switch c.Mode {
	case ModeDefaultSkip:
		for _, repo := range repos {
			if selected[repo.ID] {
				refs = append(refs, ProjectRef{ID: repo.ID, Name: repo.Name, Path: repo.Path})
			}
		}
	default:
		for _, repo := range repos {
			if !selected[repo.ID] {
				refs = append(refs, ProjectRef{ID: repo.ID, Name: repo.Name, Path: repo.Path})
			}
		}
	}
	slices.SortFunc(refs, func(a, b ProjectRef) int { return compareStrings(a.Path, b.Path) })
	c.List = refs
}

func (c Config) matches(repo project.Repository) bool {
	normalizedRepoPath, err := project.NormalizePath(repo.Path)
	if err != nil {
		normalizedRepoPath = filepath.Clean(repo.Path)
	}
	for _, ref := range c.List {
		if ref.ID != "" && ref.ID == repo.ID {
			return true
		}
		if ref.Path == "" {
			continue
		}
		normalizedRefPath, err := project.NormalizePath(ref.Path)
		if err == nil && normalizedRefPath == normalizedRepoPath {
			return true
		}
	}
	return false
}

func (c *Config) applyDefaults() {
	defaults := Default()
	if c.Version == 0 {
		c.Version = defaults.Version
	}
	if c.Mode == "" {
		c.Mode = defaults.Mode
	}
	if c.Scan.MaxDepth == 0 {
		c.Scan.MaxDepth = defaults.Scan.MaxDepth
	}
	if c.Scan.IgnoreDirNames == nil {
		c.Scan.IgnoreDirNames = defaults.Scan.IgnoreDirNames
	}
}

func compareStrings(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}
