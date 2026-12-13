# GoShip

Run Go tests and statement coverage with live console output, CI summaries, quality gates, repository checks, and test and statement coverage report exports. GoShip is a Go CLI and a composite GitHub Action built on top of it.

GoShip is scoped to **test execution, statement coverage, and repository hygiene checks** (`gofmt`, `go vet`, `go mod tidy`, `staticcheck`, `deadcode`). Checks are enabled by default and can be disabled with `--no-checks` or `--checks none`.

## What It Does

- Runs `go test -json` (default package pattern `./...`), streams live output, and ends with Checks, Tests, and Statement Coverage sections (header, details, summary). Coverage rows include covered/total statement counts.
- Repository checks (`--checks`, default `gofmt,vet,tidy`; `default` and `all` aliases; `--checks none` or `--no-checks` disables): formatting, vet, module tidiness, and optional staticcheck/deadcode tool checks. Tool output is cleaned of `go run` noise and parsed into file/line diagnostics for GitHub annotations.
- Statement coverage gate (`--min-coverage`), per-package thresholds (`--package-threshold` and `goship.yaml`), package coverage exclusions (`--coverage-ignore`), flaky-test reruns (`--rerun-fails`), and a slowest-tests list (`--slowest`, default 5).
- End-of-run reporters chosen from environment capabilities: `terminal` (fallback), `github` (step summary, annotations, compact log summary), `gitlab` (collapsible log sections and a `Total statement coverage: N%` line).
- File exporters: `junit`, `opentest`, `ctrf`, `tap`, `cobertura`, `lcov`, `coverprofile`, `jacoco`, `clover`. Default: `junit,cobertura,lcov` into `reports/`.
- Output style: no emojis in terminal and GitLab output; GitHub summaries, package lines, and failure groups use emoji for status clarity. Aligned columns, summaries always print `total, passed, failed, skipped`.

## Layout

| Path | Purpose |
|---|---|
| `main.go` | Kong CLI definition, flag validation, wiring |
| `action.yml` | Composite GitHub Action (downloads a checksummed release binary on tagged refs, otherwise builds from source with the runner's Go) |
| `internal/action` | `Run` orchestration, statement coverage gate, checks, reruns, `$GITHUB_OUTPUT` writer |
| `internal/config` | `goship.yaml` discovery and Kong configuration loader |
| `internal/check` | `gofmt`, `go vet`, `go mod tidy -diff`, plus staticcheck and deadcode tool checks |
| `internal/tester` | `go test -json` runner/parser, slowest tests, flaky rerun logic |
| `internal/coverage` | Statement coverage profile parsing, per-package aggregation, and package exclusion |
| `internal/report` | Live formatters and end-of-run reporters (terminal, github, gitlab) selected through a registry |
| `internal/export` | File exporters |
| `.github/workflows` | `ci.yml` (dogfoods the action on Linux, macOS, and Windows), `release.yml` (release-please, cross-platform binaries, checksums, floating major tag) |
| `scripts/run-action.sh` | Composite action runner (downloads or builds the binary, forwards inputs, execs GoShip) |

## Usage

```yaml
name: ci

on:
  push:
    branches: [main]
  pull_request:

permissions:
  contents: read

jobs:
  ci:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7

      - uses: actions/setup-go@v6
        with:
          go-version-file: go.mod
          cache: true

      - name: GoShip
        id: goship
        uses: saintedlama/goship@v2
        with:
          packages: ./...    # Default: ./...
          coverage: true     # Default: true
          min-coverage: 70   # Default: 0 (disabled)
          coverage-ignore: '*/mocks'  # Default: empty
          rerun-fails: 1     # Default: 0 (disabled)
          slowest: 5         # Default: 5
          checks: gofmt,vet,tidy  # Default: all; use none to disable
          test-args: |       # One go test argument per line
            -race
```

Pass `go test` flags on the CLI with the `--gotest-` prefix (for example `--gotest-race`, `--gotest-run=TestFoo`) and package patterns with `--packages`. In the action, use `test-args` (one argument per line) and `packages`.

See [README.md](README.md) for all inputs, outputs, and CLI flags.

## Development Conventions

- Run `make test` (runs goship itself with `--checks all --min-coverage 75 --rerun-fails 1`, enforcing statement coverage and all repository checks including staticcheck/deadcode), `go vet ./...`, and `gofmt -l .` before finishing a change.
- Keep documentation in sync: when a flag, action input/output, reporter, or exporter changes, update `main.go` help text, `action.yml`, `README.md`, and this file together.
- Use Conventional Commits; release-please derives versions and the changelog from them. Mark breaking changes with `!` (for example `feat!:`).
- Files use LF line endings.

## References

- Use https://docs.github.com/en/actions/reference/workflows-and-actions/variables to learn about GitHub Actions variables.
- Use https://docs.github.com/en/actions/how-tos/create-and-publish-actions to learn about creating and publishing GitHub Actions.
