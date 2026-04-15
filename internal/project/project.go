package project

import (
	"crypto/sha1"
	"encoding/hex"
	"os"
	"path/filepath"
	"time"
)

type RepoType string

const (
	RepoTypeGit RepoType = "git"
	RepoTypeHg  RepoType = "hg"
)

type TechStack string

const (
	TechApple   TechStack = "apple"
	TechFlutter TechStack = "flutter"
	TechAndroid TechStack = "android"
	TechNode    TechStack = "node"
	TechPython  TechStack = "python"
	TechRust    TechStack = "rust"
	TechGo      TechStack = "go"
	TechCPP     TechStack = "cpp"
	TechDart    TechStack = "dart"
)

type Repository struct {
	ID         string
	Name       string
	Path       string
	RepoType   RepoType
	TechStacks []TechStack
	ModifiedAt time.Time
}

func NormalizePath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}

func IDForPath(path string) (string, error) {
	normalized, err := NormalizePath(path)
	if err != nil {
		return "", err
	}
	sum := sha1.Sum([]byte(normalized))
	return "repo:" + hex.EncodeToString(sum[:])[:10], nil
}

func NewRepository(path string, repoType RepoType) (Repository, error) {
	normalized, err := NormalizePath(path)
	if err != nil {
		return Repository{}, err
	}
	id, err := IDForPath(normalized)
	if err != nil {
		return Repository{}, err
	}
	modifiedAt := time.Time{}
	if info, err := os.Stat(normalized); err == nil {
		modifiedAt = info.ModTime()
	}
	return Repository{
		ID:         id,
		Name:       filepath.Base(normalized),
		Path:       normalized,
		RepoType:   repoType,
		ModifiedAt: modifiedAt,
	}, nil
}
