package discovery

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/zm/buildcleaner/internal/config"
	"github.com/zm/buildcleaner/internal/project"
)

type ProgressFunc func(path string)

func Discover(paths []string, scan config.ScanConfig) ([]project.Repository, error) {
	return DiscoverWithProgress(paths, scan, nil)
}

func DiscoverWithProgress(paths []string, scan config.ScanConfig, progress ProgressFunc) ([]project.Repository, error) {
	if len(paths) == 0 {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		paths = []string{home}
	}

	repos := make([]project.Repository, 0)
	seen := map[string]struct{}{}
	for _, root := range paths {
		normalized, err := project.NormalizePath(root)
		if err != nil {
			return nil, err
		}
		if err := walk(normalized, normalized, 0, scan, &repos, seen, progress); err != nil {
			return nil, err
		}
	}

	slices.SortFunc(repos, func(a, b project.Repository) int {
		switch {
		case a.Path < b.Path:
			return -1
		case a.Path > b.Path:
			return 1
		default:
			return 0
		}
	})
	return repos, nil
}

func walk(root, current string, depth int, scan config.ScanConfig, repos *[]project.Repository, seen map[string]struct{}, progress ProgressFunc) error {
	if depth > scan.MaxDepth {
		return nil
	}
	if progress != nil {
		progress(current)
	}
	info, err := os.Lstat(current)
	if err != nil {
		return nil
	}
	if !info.IsDir() {
		return nil
	}
	if info.Mode()&os.ModeSymlink != 0 && !scan.FollowSymlinks {
		return nil
	}

	repoType, isRepo, err := detectRepoRoot(current)
	if err != nil {
		return err
	}
	if isRepo {
		repo, err := project.NewRepository(current, repoType)
		if err != nil {
			return err
		}
		if _, ok := seen[repo.ID]; !ok {
			repo.TechStacks = detectTechStacks(current)
			*repos = append(*repos, repo)
			seen[repo.ID] = struct{}{}
		}
		return nil
	}

	entries, err := os.ReadDir(current)
	if err != nil {
		return nil
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if shouldIgnore(name, scan.IgnoreDirNames) {
			continue
		}
		child := filepath.Join(current, name)
		if err := walk(root, child, depth+1, scan, repos, seen, progress); err != nil {
			return err
		}
	}
	return nil
}

func detectRepoRoot(path string) (project.RepoType, bool, error) {
	gitInfo, err := os.Stat(filepath.Join(path, ".git"))
	if err == nil && gitInfo.IsDir() {
		return project.RepoTypeGit, true, nil
	}
	if err != nil && !os.IsNotExist(err) {
		return "", false, err
	}
	hgInfo, err := os.Stat(filepath.Join(path, ".hg"))
	if err == nil && hgInfo.IsDir() {
		return project.RepoTypeHg, true, nil
	}
	if err != nil && !os.IsNotExist(err) {
		return "", false, err
	}
	return "", false, nil
}

func detectTechStacks(root string) []project.TechStack {
	found := map[project.TechStack]struct{}{}
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if path != root {
			rel, relErr := filepath.Rel(root, path)
			if relErr == nil && depth(rel) > 4 {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
		}
		name := d.Name()
		if d.IsDir() && shouldIgnore(name, config.Default().Scan.IgnoreDirNames) {
			return filepath.SkipDir
		}
		lower := strings.ToLower(name)
		switch {
		case strings.HasSuffix(name, ".xcodeproj"), strings.HasSuffix(name, ".xcworkspace"), name == "Package.swift":
			found[project.TechApple] = struct{}{}
		case name == "pubspec.yaml":
			content, _ := os.ReadFile(path)
			if bytesContainsAny(content, []string{"flutter:", "sdk: flutter"}) {
				found[project.TechFlutter] = struct{}{}
			} else {
				found[project.TechDart] = struct{}{}
			}
		case name == "build.gradle", name == "build.gradle.kts", name == "settings.gradle", name == "settings.gradle.kts", name == "gradlew":
			found[project.TechAndroid] = struct{}{}
		case name == "package.json", name == "pnpm-lock.yaml", name == "yarn.lock":
			found[project.TechNode] = struct{}{}
		case name == "pyproject.toml", name == "requirements.txt", name == "setup.py":
			found[project.TechPython] = struct{}{}
		case name == "Cargo.toml", name == "Cargo.lock":
			found[project.TechRust] = struct{}{}
		case name == "go.mod":
			found[project.TechGo] = struct{}{}
		case name == "CMakeLists.txt", name == "Makefile", name == "configure.ac", name == "meson.build":
			found[project.TechCPP] = struct{}{}
		case lower == "derivedsources":
			found[project.TechApple] = struct{}{}
		}
		return nil
	})

	techs := make([]project.TechStack, 0, len(found))
	for tech := range found {
		techs = append(techs, tech)
	}
	slices.Sort(techs)
	return techs
}

func shouldIgnore(name string, ignores []string) bool {
	for _, ignore := range ignores {
		if name == ignore {
			return true
		}
	}
	return false
}

func depth(rel string) int {
	if rel == "." || rel == "" {
		return 0
	}
	return strings.Count(filepath.Clean(rel), string(filepath.Separator)) + 1
}

func bytesContainsAny(raw []byte, needles []string) bool {
	text := string(raw)
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}
