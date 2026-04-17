# BuildCleaner Design

Date: 2026-04-15
Status: Draft approved in chat, written for review

## Summary

BuildCleaner is an interactive CLI tool for macOS and Linux that helps developers reclaim local storage by identifying code repositories and deleting reproducible build artifacts. The tool supports scanning explicit directories or, when no directory is provided, recursively scanning the user's home directory. It persists user cleanup policy in `~/.buildcleaner/`, lets the user choose projects interactively, previews what will be deleted, then deletes only after explicit confirmation.

The first release is intentionally narrow:

- Repository discovery only recognizes explicit repository roots such as `.git` and `.hg`
- Cleanup targets are limited to reproducible build artifacts
- Cleanup covers repository-local outputs plus strongly associated external artifacts, such as Xcode DerivedData entries tied to a selected project
- The product is a Go CLI distributed primarily as a native binary, with Homebrew as a natural distribution channel and npm as a thin binary-distribution wrapper

## Goals

- Free developer device storage by removing reproducible build outputs
- Support scanning either user-provided directories or the user's home directory
- Show detected repositories before cleanup
- Persist user policy in `~/.buildcleaner/`
- Let users select projects interactively with a first-row select-all control
- Support two explicit policy modes with clear language:
  - `default_clean`: all detected repositories are included by default, list entries are skipped by default
  - `default_skip`: all detected repositories are skipped by default, list entries are included by default
- Preview deletion targets and estimated reclaimed space before deletion
- Show per-project cleanup progress during execution
- Keep the initial release conservative and safe

## Non-Goals

- Windows support in v1
- General system cleanup outside code repositories and strongly associated external artifacts
- Deleting global dependency caches
- Deleting Docker images, simulator data, VM images, SDKs, or package-manager caches
- Custom cleanup-rule DSL in v1
- GUI application in v1
- Background monitoring or scheduled cleanup in v1

## User Experience

### Primary command shape

Recommended commands:

- `buildcleaner [paths...]`
  - Default entrypoint
  - If paths are provided, scan only under those paths
  - If no paths are provided, recursively scan the user's home directory
- `buildcleaner scan [paths...]`
  - Scan and report detected repositories and estimated reclaimable space without cleanup
- `buildcleaner config`
  - View and manage current persisted configuration
- `buildcleaner doctor`
  - Validate configuration, path access, and common cleanup-rule readiness

### Main cleanup flow

1. Scan repositories
2. Show detected repositories with name, absolute path, repo type, detected tech stacks, and estimated reclaimable size
3. Open interactive selector
4. Let the user:
   - Use a first-row select-all toggle, selected by default
   - Toggle per-project inclusion
   - Switch between `default_clean` and `default_skip`
   - Edit the persisted list associated with the active mode
   - Inspect a selected project's cleanup detail preview
5. Persist mode and list to `~/.buildcleaner/config.json`
6. Show final preview of deletion targets and estimated reclaimed space
7. Ask for explicit confirmation
8. Execute cleanup with overall and per-project progress
9. Show final results, reclaimed space, and failures

### Mode wording

The user-facing wording should avoid "whitelist" and "blacklist". The CLI should use explicit language:

- `default_clean`: "Default clean: repositories in the list are skipped by default"
- `default_skip`: "Default skip: repositories in the list are included by default"

## System Architecture

The design separates repository discovery, cleanup planning, execution, and UI.

### Modules

- `cmd/buildcleaner`
  - CLI entrypoint and command wiring
- `internal/config`
  - Configuration read/write and defaults for `~/.buildcleaner/`
- `internal/discovery`
  - Directory traversal, repository-root detection, and tech-stack detection
- `internal/project`
  - Repository and project data model
- `internal/cleaners`
  - Tech-stack-specific cleanup planners
- `internal/planner`
  - Merge, deduplicate, and estimate cleanup candidates
- `internal/ui`
  - Interactive terminal views for selection, mode switching, preview, confirmation, and progress
- `internal/executor`
  - Controlled deletion engine and progress reporting
- `internal/report`
  - Final result summaries

### Layer responsibilities

- Discovery finds repositories and tags them
- Cleaners decide which artifact paths are safe cleanup candidates
- Planner deduplicates and estimates the cleanup plan
- Executor performs deletion
- UI orchestrates user input and progress display

This split keeps risky behavior centralized in the executor and makes detectors and cleaners individually testable.

## Configuration Design

### Config directory

The config directory is user-scoped:

- `~/.buildcleaner/`

### Initial config file

- `~/.buildcleaner/config.json`

### Example config

```json
{
  "version": 1,
  "mode": "default_clean",
  "list": [
    {
      "id": "repo:8f2c1f5e",
      "name": "MyApp",
      "path": "/Users/example/code/MyApp"
    }
  ],
  "scan": {
    "max_depth": 8,
    "follow_symlinks": false,
    "ignore_dir_names": [
      ".git",
      ".hg",
      "node_modules",
      ".cache",
      ".Trash"
    ]
  }
}
```

### Config semantics

- `version`
  - Reserved for future config migrations
- `mode`
  - One of `default_clean` or `default_skip`
- `list`
  - Stable project references associated with the active mode semantics
- `scan`
  - Default scan behavior

### Stable project identity

Project names are not stable enough for persisted matching. Matching should use a stable ID derived from the normalized absolute repository path.

Recommended identity strategy:

- Normalize absolute path
- Hash the normalized path
- Persist `repo:<hash>` as the primary identity
- Retain `name` and `path` in config for user readability and migration debugging

Matching priority:

1. Match by stable `id`
2. Fallback to normalized path for older configs
3. Never match by project name alone during execution

## Repository Discovery

### Discovery scope

- With explicit paths: scan only those directories
- Without explicit paths: recursively scan from `~`

### Repository recognition

v1 recognizes only explicit repository roots:

- `.git`
- `.hg`

Project-like directories without explicit repository markers are not treated as cleanup candidates in v1.

### Traversal behavior

- Default recursive scan
- Default max depth: `8`
- Do not follow symlinks by default
- When a repository root is found, stop descending into that repository for nested-repository discovery in v1

### Default ignored directory names

The scanner should skip high-noise or low-value directory names during traversal where reasonable:

- `.git`
- `.hg`
- `node_modules`
- `.cache`
- `.Trash`
- `.local`
- `Library`
- `Pictures`
- `Movies`
- `Music`
- `Downloads`

The scanner still starts from `~` when no explicit path is provided. Ignore rules exist to keep recursive scanning practical rather than to redefine the entry scope.

## Tech-Stack Detection

Tech-stack detection runs only after repository roots are identified. A repository can have multiple tech-stack labels.

### Initial detection rules

- Apple / Xcode
  - `*.xcodeproj`
  - `*.xcworkspace`
  - `Package.swift`
- Flutter
  - `pubspec.yaml` with Flutter indicators
- Android / Gradle
  - `build.gradle`
  - `build.gradle.kts`
  - `settings.gradle`
  - `settings.gradle.kts`
  - `gradlew`
- Node.js / Web
  - `package.json`
  - `pnpm-lock.yaml`
  - `yarn.lock`
- Python
  - `pyproject.toml`
  - `requirements.txt`
  - `setup.py`
- Rust
  - `Cargo.toml`
  - `Cargo.lock`
- Go
  - `go.mod`
- C / C++
  - `CMakeLists.txt`
  - `Makefile`
  - `configure.ac`
  - `meson.build`
- Dart non-Flutter
  - `pubspec.yaml` without Flutter indicators

The detector should be conservative. Cleaner `Match()` checks act as a second layer before generating actual deletion targets.

## Cleanup Rules

v1 deletes only reproducible build artifacts. It does not delete source code, repository metadata, or global dependency caches.

### Global rules

- Only delete reproducible artifacts
- Prefer repository-local artifacts
- Allow external artifact deletion only when repository association is strong and verifiable
- Do not delete dependency caches, SDKs, simulator data, or package-manager stores

### Apple / Xcode / Swift

Repository-local candidates:

- `build/`
- `.build/`
- `DerivedSources/`

External strongly associated candidates:

- `~/Library/Developer/Xcode/DerivedData/<project-related>`

Not in v1:

- `Archives`
- CoreSimulator data
- device support files

### Flutter

Repository-local candidates:

- `.dart_tool/`
- `build/`
- `.flutter-plugins-dependencies`
- `ios/Flutter/ephemeral/`
- `android/.gradle/`
- `android/app/build/`
- `ios/build/`
- platform-specific local build output directories such as `macos/Build/`

External strongly associated candidates:

- Matching Xcode DerivedData entries when the repository includes Apple project structure

Not in v1:

- `~/.pub-cache`
- Flutter SDK caches

### Android / Gradle

Repository-local candidates:

- `.gradle/`
- `build/`
- `app/build/`
- per-module `build/`
- `out/` when Android/Gradle structure makes it safe

Not in v1:

- `~/.gradle/caches`
- Android SDK
- emulator or AVD data

### Python

Repository-local candidates:

- `build/`
- `dist/`
- `.pytest_cache/`
- `.mypy_cache/`
- `.ruff_cache/`
- `.tox/`
- `.nox/`
- `htmlcov/`
- `site/`
- recursive `__pycache__/`
- `*.egg-info/`
- `.eggs/`

Not in v1:

- `.venv/`
- `venv/`
- `env/`
- global pip or tool caches

Local virtual environments are intentionally excluded in v1 because they are developer environments rather than simple build outputs.

### Node.js / Web

Repository-local candidates:

- `dist/`
- `build/`
- `.next/`
- `.nuxt/`
- `.output/`
- `.turbo/`
- `.cache/`
- `coverage/`
- `.parcel-cache/`
- `storybook-static/`

Not in v1:

- `node_modules/`
- package-manager global stores

### Rust

Repository-local candidates:

- `target/`

Not in v1:

- `~/.cargo/registry`
- `~/.cargo/git`

### Go

Repository-local candidates:

- conservative matching for obvious generated output directories such as `bin/` or `dist/` only when repository structure makes them likely build outputs

Not in v1:

- `~/go/pkg/mod`
- `~/.cache/go-build`

Go support should remain intentionally conservative in v1 to avoid deleting user-managed tool directories.

### C / C++ / CMake / Meson / Make

Repository-local candidates:

- `build/`
- `cmake-build-*`
- `CMakeFiles/`
- `CMakeCache.txt`
- `compile_commands.json`
- `Testing/`
- `meson-out/`
- `out/`

Not in v1:

- broad recursive deletion of object files, static libraries, or binaries by filename pattern alone

### Shared repository-local candidates

Where supported by matched tech-stack rules:

- `coverage/`
- `.cache/` inside the repository only

Not in v1:

- generic `tmp/` or `temp/` deletion across repositories

## Planning and Preview

Before deletion, the tool builds a cleanup plan. Each candidate includes:

- owning project
- absolute path
- cleanup rule source, such as `flutter:dart_tool` or `xcode:derived_data`
- estimated size
- risk level

v1 should treat all enabled rules as effectively `safe`.

### Preview stages

- Scan stage
  - Quick estimate per project for list display
- Final preview stage
  - More accurate size estimate before confirmation

This keeps scanning responsive while preserving trust before deletion.

## Execution Model

### Execution order

Cleanup runs per project, not as a flat global list.

Per project:

1. Delete repository-local artifacts
2. Delete strongly associated external artifacts
3. Update per-project progress after each logical group

### Safety checks

Before deleting any candidate:

- verify the path still exists
- verify path ownership and repository association for external paths
- avoid symlink-following deletion behavior
- classify and report failures rather than aborting the full run

### Failure classes

- `not_found`
- `permission_denied`
- `delete_failed`
- `ownership_mismatch` for external artifacts that no longer verify cleanly

A failure on one candidate should not terminate cleanup for other candidates or other projects.

## Progress Reporting

The CLI should show both overall and per-project progress.

### Overall progress

- current project index over total projects
- total reclaimed space so far
- count of successful, skipped, and failed projects

### Per-project progress

- current project name
- current rule or path group being processed
- current project step index over total steps
- reclaimed space for the current project so far

Representative structure:

- Overall: `3/12 projects`
- Current project: `MyApp`
- Current rule: `flutter:.dart_tool`
- Current project progress: `2/7`
- Current project reclaimed: `1.3 GB`
- Total reclaimed: `4.8 GB`

## Reporting

At the end of a run, the CLI should report:

- number of repositories scanned
- number of repositories selected
- number of repositories actually cleaned
- number of paths deleted
- estimated versus actual reclaimed space
- per-project result summary
- failed items with reasons

## Testing Strategy

### Unit tests

- config read/write
- project ID generation and matching
- mode semantics
- cleaner `Match()` and `Plan()`
- path ownership and external-association validation
- executor error classification

### Fixture tests

Create `testdata/` repositories for:

- Flutter with iOS and Android
- Xcode app
- Python project
- Rust crate
- CMake project
- Node.js project

Use these to verify:

- repository discovery
- tech-stack detection
- cleanup planning

### Integration tests

- `buildcleaner scan`
- non-UI core flow for selection and planning
- preview generation
- executor behavior against temporary directories

### Manual validation

- macOS: Xcode, Flutter, Python, CMake
- Linux: Flutter, Python, Rust, CMake, Node.js
- performance and ignore-rule checks when scanning from `~`

## Distribution Strategy

### Core distribution model

The product is implemented in Go and distributed as a native binary.

### Homebrew

Homebrew is a first-class distribution channel for v1 and later releases.

### npm

npm should be a thin distribution wrapper around the native binary rather than a Node.js reimplementation.

Expected npm user experience:

- `npm install -g buildcleaner`
- `buildcleaner`

This implies a small npm wrapper package that installs or downloads the correct prebuilt binary for the current platform.

## v1 Scope Boundary

### Included

- macOS and Linux support
- interactive repository selection
- persisted `default_clean` / `default_skip` policy
- explicit-path scanning and `~` scanning
- safe cleanup rules for common tech stacks
- preview and confirmation
- per-project cleanup progress
- final summarized results

### Excluded

- Windows
- custom rule DSL
- global dependency-cache cleanup
- Docker, simulator, or VM cleanup
- GUI
- background mode
- telemetry
- high-concurrency deletion optimization

## Recommended Product Positioning

BuildCleaner should be positioned as:

> An interactive CLI for developers that reclaims disk space by detecting code repositories and safely deleting reproducible build artifacts, with explicit preview and confirmation before cleanup.

This keeps the product focused. It is not a general-purpose system cleaner.

## Open Decisions Resolved During Design

- Config is user-scoped at `~/.buildcleaner/`
- v1 targets macOS and Linux
- Interaction is terminal-first and interactive
- Default command is `buildcleaner [paths...]`
- If no paths are provided, scan from `~`
- Repository recognition uses explicit repository roots only
- User policy uses explicit names `default_clean` and `default_skip`
- The initial architecture uses built-in detectors and cleaners rather than config-defined cleanup rules
- Per-project cleanup progress is required

## Implementation Guidance

- Prefer keeping scanners, planners, and executors UI-agnostic
- Keep deletion logic centralized
- Prefer adding new cleaners over expanding generic wildcard deletion
- Bias toward false negatives over false positives in cleanup detection
- Preserve room to evolve later toward extensible user-defined cleanup rules without shipping that complexity in v1
