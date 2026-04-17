package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunScanReportsRepositoriesWithoutCleanup(t *testing.T) {
	var out bytes.Buffer
	err := run([]string{"scan", filepath.Join("..", "..", "testdata", "repos")}, strings.NewReader(""), &out)
	if err != nil {
		t.Fatalf("run(scan) error = %v", err)
	}
	got := out.String()
	if !strings.Contains(got, "Detected repositories: 6") {
		t.Fatalf("scan output = %q, want repository count", got)
	}
	if !strings.Contains(got, "flutter_app") {
		t.Fatalf("scan output = %q, want flutter_app", got)
	}
	if !strings.Contains(got, "type=git") {
		t.Fatalf("scan output = %q, want repo type", got)
	}
	if !strings.Contains(got, "tech=[") || !strings.Contains(got, "flutter") || !strings.Contains(got, "apple") || !strings.Contains(got, "android") {
		t.Fatalf("scan output = %q, want tech stack summary", got)
	}
	if !strings.Contains(got, filepath.Join("testdata", "repos", "flutter_app")) {
		t.Fatalf("scan output = %q, want repo path", got)
	}
}

func TestRunDoctorReportsConfigPath(t *testing.T) {
	var out bytes.Buffer
	t.Setenv("HOME", t.TempDir())

	if err := run([]string{"doctor"}, strings.NewReader(""), &out); err != nil {
		t.Fatalf("run(doctor) error = %v", err)
	}
	if !strings.Contains(out.String(), ".buildcleaner/config.json") {
		t.Fatalf("doctor output = %q, want config path", out.String())
	}
}

func TestRunConfigRejectsInvalidMode(t *testing.T) {
	var out bytes.Buffer
	t.Setenv("HOME", t.TempDir())

	err := run([]string{"config", "--mode", "invalid_mode"}, strings.NewReader(""), &out)
	if err == nil {
		t.Fatal("run(config --mode invalid_mode) error = nil, want error")
	}
	if !strings.Contains(err.Error(), "invalid mode") {
		t.Fatalf("error = %v, want invalid mode", err)
	}
}

func TestRunConfigPersistsModeAndPrintsListEntries(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cfgDir := filepath.Join(home, ".buildcleaner")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatalf("MkdirAll(cfgDir) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "config.json"), []byte(`{
  "version": 1,
  "mode": "default_clean",
  "list": [
    {"id": "repo:abc", "name": "MyApp", "path": "/tmp/MyApp"}
  ],
  "scan": {"max_depth": 8, "follow_symlinks": false, "ignore_dir_names": [".git"]}
}`), 0o644); err != nil {
		t.Fatalf("WriteFile(config.json) error = %v", err)
	}

	var out bytes.Buffer
	if err := run([]string{"config", "--mode", "default_skip"}, strings.NewReader(""), &out); err != nil {
		t.Fatalf("run(config --mode default_skip) error = %v", err)
	}
	got := out.String()
	if !strings.Contains(got, "Mode: default_skip") {
		t.Fatalf("config output = %q, want updated mode", got)
	}
	if !strings.Contains(got, "repo:abc") || !strings.Contains(got, "/tmp/MyApp") {
		t.Fatalf("config output = %q, want list entries", got)
	}
}

func TestRunDefaultCleanupConsumesConfirmationAfterSelection(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "MyApp")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatalf("MkdirAll(.git) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(repo, "package.json"), []byte(`{"name":"myapp"}`), 0o644); err != nil {
		t.Fatalf("WriteFile(package.json) error = %v", err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "dist"), 0o755); err != nil {
		t.Fatalf("MkdirAll(dist) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(repo, "dist", "file.txt"), []byte("abc"), 0o644); err != nil {
		t.Fatalf("WriteFile(dist/file.txt) error = %v", err)
	}

	var out bytes.Buffer
	t.Setenv("HOME", filepath.Join(root, "home"))
	err := run([]string{root}, strings.NewReader("c\nyes\n"), &out)
	if err != nil {
		t.Fatalf("run(default cleanup) error = %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(repo, "dist")); !os.IsNotExist(statErr) {
		t.Fatalf("dist should be deleted, stat err = %v, output = %s", statErr, out.String())
	}
	got := out.String()
	if !strings.Contains(got, "Repositories scanned: 1") {
		t.Fatalf("output = %q, want scanned count", got)
	}
	if !strings.Contains(got, "Repositories selected: 1") {
		t.Fatalf("output = %q, want selected count", got)
	}
	if !strings.Contains(got, "Repositories cleaned: 1") {
		t.Fatalf("output = %q, want cleaned count", got)
	}
	if !strings.Contains(got, "Paths deleted: 1") {
		t.Fatalf("output = %q, want deletion summary", got)
	}
}

func TestRunDefaultCleanupCanForceTUI(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "MyApp")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatalf("MkdirAll(.git) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(repo, "package.json"), []byte(`{"name":"myapp"}`), 0o644); err != nil {
		t.Fatalf("WriteFile(package.json) error = %v", err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "dist"), 0o755); err != nil {
		t.Fatalf("MkdirAll(dist) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(repo, "dist", "file.txt"), []byte("abc"), 0o644); err != nil {
		t.Fatalf("WriteFile(dist/file.txt) error = %v", err)
	}

	prev := forceTUI
	forceTUI = true
	defer func() { forceTUI = prev }()

	var out bytes.Buffer
	t.Setenv("HOME", filepath.Join(root, "home"))
	err := run([]string{root}, strings.NewReader("p\nc\nyes\n"), &out)
	if err != nil {
		t.Fatalf("run(default cleanup TUI) error = %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(repo, "dist")); !os.IsNotExist(statErr) {
		t.Fatalf("dist should be deleted, stat err = %v, output = %s", statErr, out.String())
	}
	if !strings.Contains(out.String(), "\x1b[2J") {
		t.Fatalf("output = %q, want TUI ANSI rendering", out.String())
	}
}

func TestRunDefaultCleanupCanForceTUIProgressAndConfirm(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "MyApp")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatalf("MkdirAll(.git) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(repo, "package.json"), []byte(`{"name":"myapp"}`), 0o644); err != nil {
		t.Fatalf("WriteFile(package.json) error = %v", err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "dist"), 0o755); err != nil {
		t.Fatalf("MkdirAll(dist) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(repo, "dist", "file.txt"), []byte("abc"), 0o644); err != nil {
		t.Fatalf("WriteFile(dist/file.txt) error = %v", err)
	}

	prev := forceTUI
	forceTUI = true
	defer func() { forceTUI = prev }()

	var out bytes.Buffer
	t.Setenv("HOME", filepath.Join(root, "home"))
	err := run([]string{root}, strings.NewReader("c\ny\n"), &out)
	if err != nil {
		t.Fatalf("run(default cleanup TUI progress) error = %v", err)
	}
	got := out.String()
	if !strings.Contains(got, "Confirm cleanup") {
		t.Fatalf("output = %q, want TUI confirm screen", got)
	}
	if !strings.Contains(got, "Cleaning repositories") {
		t.Fatalf("output = %q, want TUI progress screen", got)
	}
	if !strings.Contains(got, "Cleanup complete") {
		t.Fatalf("output = %q, want TUI result screen", got)
	}
	if _, statErr := os.Stat(filepath.Join(repo, "dist")); !os.IsNotExist(statErr) {
		t.Fatalf("dist should be deleted, stat err = %v, output = %s", statErr, got)
	}
}

func TestRunScanShowsProgressWhenForceTUI(t *testing.T) {
	prev := forceTUI
	forceTUI = true
	defer func() { forceTUI = prev }()
	var out bytes.Buffer
	err := run([]string{"scan", filepath.Join("..", "..", "testdata", "repos")}, strings.NewReader(""), &out)
	if err != nil {
		t.Fatalf("run(scan) error = %v", err)
	}
	if !strings.Contains(out.String(), "Scanning repositories") {
		t.Fatalf("scan output = %q, want scanning progress", out.String())
	}
}
