# Contributing to Airport Data Go

Thank you for your interest in contributing to Airport Data Go! This document explains the branching strategy, CI/CD setup, and how to make a release.

## Getting Started

1. Fork the repository
2. Clone your fork:
   ```bash
   git clone https://github.com/<your-username>/airport-data-go.git
   cd airport-data-go
   ```
3. Make sure tests pass:
   ```bash
   go test -v -race ./...
   ```

## Development Workflow

### Branch Structure

| Branch | Purpose |
|---|---|
| `main` | Active development. All new work goes here. |
| `release` | Production releases only. Merging into this branch triggers a release. |

### Making Changes

1. Create a feature branch from `main`:
   ```bash
   git checkout main
   git pull origin main
   git checkout -b feature/your-feature-name
   ```
2. Make your changes
3. Run tests locally:
   ```bash
   go test -v -race ./...
   go vet ./...
   ```
4. Commit your changes:
   ```bash
   git add .
   git commit -m "feat: description of your change"
   ```
5. Push and open a Pull Request against `main`:
   ```bash
   git push origin feature/your-feature-name
   ```

### Commit Message Convention

Use conventional commit prefixes:

- `feat:` — New feature
- `fix:` — Bug fix
- `docs:` — Documentation only
- `test:` — Adding or updating tests
- `ci:` — CI/CD changes
- `refactor:` — Code refactoring (no feature or fix)
- `chore:` — Maintenance tasks

## CI/CD

### CI (Continuous Integration)

Triggered on every push or pull request to `main`.

**What it does:**
- Runs `go mod verify`
- Runs `go vet ./...`
- Runs tests with race detection and coverage (`go test -v -race -coverprofile=coverage.out ./...`), including the dataset validation
- Tests the lite build (`go test -tags airportdata_lite ./...`)
- Tests on Go 1.21 (minimum version required by `go.mod`) and the two latest Go releases
- Checks formatting with `gofmt` and runs `staticcheck` and `govulncheck`

CodeQL and OpenSSF Scorecard run in their own workflows. A weekly workflow fails when
`data/airports.json` differs from airport-data-js.

### Updating the Dataset

`data/airports.json` is a copy of the file in airport-data-js; fix data there. After replacing it,
rebuild the compressed files that the library embeds, and commit all three:

```bash
go generate ./...
go test ./...
```

### Release Workflow

Triggered when code is pushed to the `release` branch.

**What it does:**
1. Runs the full test suite across all Go versions
2. Reads the version from the `VERSION` file
3. Checks if a git tag for that version already exists
4. If the tag is new:
   - Creates an annotated git tag `vX.Y.Z`
   - Indexes the module on the Go module proxy (`proxy.golang.org`)
   - Creates a GitHub Release with the version's section of `CHANGELOG.md` (the release stops before tagging if there is none)

## Making a Release

Only maintainers with push access to the `release` branch can make releases.

### Steps

1. **Ensure `main` is stable.** All tests should be passing on CI.

2. **Prepare the release** in a pull request into `main`:
   - Write the new version to `VERSION`, for example `1.2.0`.
   - In `CHANGELOG.md`, add a `## [1.2.0] - YYYY-MM-DD` heading below `## [Unreleased]`, so the
     collected notes belong to the version and `[Unreleased]` is empty for the next changes. The
     release stops if the version has no notes.
   - From v2 on, the module path in `go.mod` must end in the major version (`/v2`). The release
     stops if the two do not agree.

   ```bash
   git checkout -b chore/release-1.2.0
   ./scripts/release_notes.sh 1.2.0   # preview the notes
   git add VERSION CHANGELOG.md
   git commit -m "chore: release 1.2.0"
   git push -u origin HEAD
   gh pr create --base main --fill
   ```

3. **Open a pull request from `main` into `release`** and merge it with a merge commit:
   ```bash
   gh pr create --base release --head main --title "Release 1.2.0"
   ```

The release workflow will automatically create the tag, GitHub Release, and index the new version on the Go module proxy. After a few minutes, users can install it with:

```bash
go get github.com/aashishvanand/airport-data-go@v1.2.0
```

### Versioning

This project follows [Semantic Versioning](https://semver.org/):

- **MAJOR** (X.0.0) — Breaking API changes
- **MINOR** (0.X.0) — New features, backward compatible
- **PATCH** (0.0.X) — Bug fixes, backward compatible

The current version is tracked in the `VERSION` file at the repository root.

## Project Structure

```
airport-data-go/
├── .github/workflows/          # CI, CodeQL, Scorecard, data sync check, release
├── data/
│   ├── airports.json           # Airport database, copied from airport-data-js
│   └── *.columns.gz            # Generated from it and embedded (full and lite)
├── internal/gendata/           # Generator for the embedded files (go generate)
├── scripts/release_notes.sh    # Release notes from CHANGELOG.md
├── testdata/js_tools.json      # Tool definitions of airport-data-js, for comparison
├── airport_data.go             # Types, lookups, statistics, bulk operations
├── dataset*.go                 # Embedding and decoding of the dataset
├── errors.go                   # ErrNotFound and ErrInvalidInput
├── filter.go                   # FindAirportsFilter
├── geo.go                      # Distances and the latitude index
├── search.go                   # Ranked search and city lookups
├── timezone.go, tz_data.go     # Local time helpers and time zone names
├── tools.go, tools.json        # LLM tool definitions and ExecuteTool
├── *_test.go                   # Tests, fuzz tests and benchmarks
├── go.mod                      # Go module definition
├── CHANGELOG.md                # Release notes
├── VERSION                     # Current release version
├── SECURITY.md                 # How to report vulnerabilities
├── LICENSE                     # CC BY 4.0
├── README.md                   # Documentation and API reference
└── CONTRIBUTING.md             # This file
```

## Running Tests

```bash
# Run all tests
go test ./...

# Run with verbose output and race detection
go test -v -race ./...

# Run with coverage
go test -v -race -coverprofile=coverage.out ./...
go tool cover -func=coverage.out

# Run a specific test
go test -run TestGetAirportByIata ./...

# Run the benchmarks
go test -run '^$' -bench . .

# Fuzz the search
go test -run '^$' -fuzz FuzzSearch -fuzztime 30s .
```

## Code Guidelines

- All exported functions and types must have godoc comments
- Keep zero external dependencies unless absolutely necessary
- Maintain backward compatibility within a major version
- Aim for test coverage above 85%

## Reporting Issues

If you find a bug or have a feature request, please [open an issue](https://github.com/aashishvanand/airport-data-go/issues).

## License

By contributing to this project, you agree that your contributions will be licensed under the [Creative Commons Attribution 4.0 International (CC BY 4.0)](LICENSE).
