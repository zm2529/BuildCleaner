package cleaners

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/zm/buildcleaner/internal/project"
)

type Candidate struct {
	Path     string
	Rule     string
	External bool
	Risk     string
}

func Plan(repo project.Repository) ([]Candidate, error) {
	candidates := make([]Candidate, 0)
	addPath := func(path, rule string, external bool) {
		if exists(path) {
			candidates = append(candidates, Candidate{Path: path, Rule: rule, External: external, Risk: "safe"})
		}
	}

	collectArchBuildRoots := func(path string) {
		filepath.WalkDir(path, func(current string, d os.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return nil
			}
			name := d.Name()
			if name == ".git" || name == ".hg" {
				return filepath.SkipDir
			}
			if isArchBuildDir(name) {
				candidates = append(candidates, Candidate{Path: current, Rule: "build:arch_root", External: false, Risk: "safe"})
				return filepath.SkipDir
			}
			return nil
		})
	}

	techs := map[project.TechStack]struct{}{}
	for _, tech := range repo.TechStacks {
		techs[tech] = struct{}{}
	}

	if _, ok := techs[project.TechApple]; ok {
		addPath(filepath.Join(repo.Path, "build"), "apple:build", false)
		addPath(filepath.Join(repo.Path, ".build"), "apple:swift_build", false)
		addPath(filepath.Join(repo.Path, "DerivedSources"), "apple:derived_sources", false)
		for _, derived := range findDerivedData(repo) {
			addPath(derived, "xcode:derived_data", true)
		}
	}
	if _, ok := techs[project.TechFlutter]; ok {
		addPath(filepath.Join(repo.Path, ".dart_tool"), "flutter:dart_tool", false)
		addPath(filepath.Join(repo.Path, "build"), "flutter:build", false)
		addPath(filepath.Join(repo.Path, ".flutter-plugins-dependencies"), "flutter:plugins_dependencies", false)
		addPath(filepath.Join(repo.Path, "ios", "Flutter", "ephemeral"), "flutter:ios_ephemeral", false)
		addPath(filepath.Join(repo.Path, "android", ".gradle"), "flutter:android_gradle", false)
		addPath(filepath.Join(repo.Path, "android", "app", "build"), "flutter:android_app_build", false)
		addPath(filepath.Join(repo.Path, "ios", "build"), "flutter:ios_build", false)
		addPath(filepath.Join(repo.Path, "macos", "Build"), "flutter:macos_build", false)
	}
	if _, ok := techs[project.TechAndroid]; ok {
		collectArchBuildRoots(repo.Path)
		addPath(filepath.Join(repo.Path, ".gradle"), "android:gradle", false)
		addPath(filepath.Join(repo.Path, "build"), "android:build", false)
		addPath(filepath.Join(repo.Path, "app", "build"), "android:app_build", false)
		addPath(filepath.Join(repo.Path, "out"), "android:out", false)
		filepath.WalkDir(repo.Path, func(path string, d os.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return nil
			}
			if path == repo.Path {
				return nil
			}
			base := filepath.Base(path)
			if base == ".git" || base == ".hg" {
				return filepath.SkipDir
			}
			if isArchBuildDir(base) {
				return filepath.SkipDir
			}
			if base == "build" && path != filepath.Join(repo.Path, "build") {
				candidates = append(candidates, Candidate{Path: path, Rule: "android:module_build", External: false, Risk: "safe"})
				return filepath.SkipDir
			}
			return nil
		})
	}
	if _, ok := techs[project.TechPython]; ok {
		for _, rel := range []string{"build", "dist", ".pytest_cache", ".mypy_cache", ".ruff_cache", ".tox", ".nox", "htmlcov", "site", ".eggs"} {
			addPath(filepath.Join(repo.Path, rel), "python:"+filepath.Base(rel), false)
		}
		filepath.WalkDir(repo.Path, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			name := d.Name()
			if d.IsDir() && (name == "__pycache__" || strings.HasSuffix(name, ".egg-info")) {
				candidates = append(candidates, Candidate{Path: path, Rule: "python:" + name, External: false, Risk: "safe"})
				return filepath.SkipDir
			}
			return nil
		})
	}
	if _, ok := techs[project.TechNode]; ok {
		for _, rel := range []string{"dist", "build", ".next", ".nuxt", ".output", ".turbo", ".cache", "coverage", ".parcel-cache", "storybook-static"} {
			addPath(filepath.Join(repo.Path, rel), "node:"+strings.TrimPrefix(filepath.Base(rel), "."), false)
		}
	}
	if _, ok := techs[project.TechRust]; ok {
		addPath(filepath.Join(repo.Path, "target"), "rust:target", false)
	}
	if _, ok := techs[project.TechGo]; ok {
		for _, rel := range []string{"bin", "dist"} {
			addPath(filepath.Join(repo.Path, rel), "go:"+rel, false)
		}
	}
	if _, ok := techs[project.TechCPP]; ok {
		collectArchBuildRoots(repo.Path)
		addPath(filepath.Join(repo.Path, "build"), "cpp:build", false)
		addPath(filepath.Join(repo.Path, "CMakeFiles"), "cpp:cmakefiles", false)
		addPath(filepath.Join(repo.Path, "CMakeCache.txt"), "cpp:cmakecache", false)
		addPath(filepath.Join(repo.Path, "compile_commands.json"), "cpp:compile_commands", false)
		addPath(filepath.Join(repo.Path, "Testing"), "cpp:testing", false)
		addPath(filepath.Join(repo.Path, "meson-out"), "cpp:meson_out", false)
		addPath(filepath.Join(repo.Path, "out"), "cpp:out", false)
		entries, _ := os.ReadDir(repo.Path)
		for _, entry := range entries {
			if entry.IsDir() && strings.HasPrefix(entry.Name(), "cmake-build-") {
				addPath(filepath.Join(repo.Path, entry.Name()), "cpp:cmake_build", false)
			}
		}
	}

	return dedupe(candidates), nil
}

func findDerivedData(repo project.Repository) []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	root := filepath.Join(home, "Library", "Developer", "Xcode", "DerivedData")
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	names := associatedNames(repo)
	candidates := make([]string, 0)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		for _, name := range names {
			if strings.HasPrefix(entry.Name(), name+"-") || entry.Name() == name {
				candidates = append(candidates, filepath.Join(root, entry.Name()))
				break
			}
		}
	}
	return candidates
}

func associatedNames(repo project.Repository) []string {
	names := []string{repo.Name}
	entries, err := os.ReadDir(repo.Path)
	if err != nil {
		return names
	}
	for _, entry := range entries {
		if entry.IsDir() && (strings.HasSuffix(entry.Name(), ".xcodeproj") || strings.HasSuffix(entry.Name(), ".xcworkspace")) {
			names = append(names, strings.TrimSuffix(strings.TrimSuffix(entry.Name(), ".xcodeproj"), ".xcworkspace"))
		}
	}
	slices.Sort(names)
	names = slices.Compact(names)
	return names
}

func dedupe(candidates []Candidate) []Candidate {
	slices.SortFunc(candidates, func(a, b Candidate) int {
		if len(a.Path) != len(b.Path) {
			return len(a.Path) - len(b.Path)
		}
		switch {
		case a.Path < b.Path:
			return -1
		case a.Path > b.Path:
			return 1
		default:
			return 0
		}
	})
	deduped := make([]Candidate, 0, len(candidates))
	seen := map[string]struct{}{}
	for _, candidate := range candidates {
		if _, ok := seen[candidate.Path]; ok {
			continue
		}
		nested := false
		for _, existing := range deduped {
			if isNested(candidate.Path, existing.Path) {
				nested = true
				break
			}
		}
		if nested {
			continue
		}
		deduped = append(deduped, candidate)
		seen[candidate.Path] = struct{}{}
	}
	slices.SortFunc(deduped, func(a, b Candidate) int {
		switch {
		case a.Path < b.Path:
			return -1
		case a.Path > b.Path:
			return 1
		default:
			return 0
		}
	})
	return deduped
}

func isNested(path, parent string) bool {
	if path == parent {
		return false
	}
	rel, err := filepath.Rel(parent, path)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func isArchBuildDir(name string) bool {
	return strings.HasSuffix(name, "-build")
}
