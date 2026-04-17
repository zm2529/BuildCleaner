# BuildCleaner Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the v1 BuildCleaner Go CLI described in `docs/superpowers/specs/2026-04-15-buildcleaner-design.md`, including config persistence, repository discovery, cleanup planning, interactive selection, execution, and reporting.

**Architecture:** Implement a standard-library-first Go CLI with small internal packages for config, project identity, discovery, cleaners, planner, executor, UI, and report generation. Keep scan/planning/execution UI-agnostic so command handlers can reuse them across `scan`, default cleanup, `config`, and `doctor`.

**Tech Stack:** Go 1.26, standard library only, `go test`, `go build`

---

### Task 1: Bootstrap module and project model
- [ ] Create `go.mod`
- [ ] Add failing tests for stable project path normalization and ID generation
- [ ] Implement `internal/project` with repository and tech-stack models
- [ ] Run focused tests and make them pass

### Task 2: Config persistence and mode semantics
- [ ] Add failing tests for default config, read/write, and `default_clean` / `default_skip` selection semantics
- [ ] Implement `internal/config`
- [ ] Run focused tests and make them pass

### Task 3: Repository discovery and tech detection
- [ ] Create fixture repositories under `testdata/repos/`
- [ ] Add failing tests for explicit repo discovery, ignore rules, and tech stack detection
- [ ] Implement `internal/discovery`
- [ ] Run focused tests and make them pass

### Task 4: Cleanup planning rules
- [ ] Add failing tests for per-stack cleanup candidate generation, derived data association, and path deduplication
- [ ] Implement `internal/cleaners` and `internal/planner`
- [ ] Run focused tests and make them pass

### Task 5: Execution and reporting
- [ ] Add failing tests for deletion success, failure classification, and external ownership mismatch
- [ ] Implement `internal/executor` and `internal/report`
- [ ] Run focused tests and make them pass

### Task 6: CLI commands and interactive flow
- [ ] Add integration-style tests for `scan`, config printing, and doctor readiness helpers where practical
- [ ] Implement `internal/ui` and `cmd/buildcleaner`
- [ ] Run package tests and build the binary

### Task 7: Full verification
- [ ] Run `go test ./...`
- [ ] Run `go build ./cmd/buildcleaner`
- [ ] Smoke test `go run ./cmd/buildcleaner scan ./testdata/repos`
- [ ] Summarize remaining risks and gaps against the spec
