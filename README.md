# GoShip

<p align="center">
  <strong>Run Go tests and statement coverage, quality gates, and get the results where your team looks for them.</strong><br />
  One binary. Live test output, CI summaries, a statement coverage gate, repository checks, flaky-test reruns, and nine report formats.<br />
  Works as a CLI and as a GitHub Action, with GitLab CI support built in.
</p>

<p align="center">
  <a href="https://github.com/saintedlama/goship/actions/workflows/ci.yml"><img src="https://github.com/saintedlama/goship/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <a href="https://github.com/saintedlama/goship/releases"><img src="https://img.shields.io/github/v/release/saintedlama/goship" alt="Release" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="License: MIT" /></a>
  <a href="https://go.dev"><img src="https://img.shields.io/badge/Go-1.27-00ADD8?logo=go" alt="Go 1.27" /></a>
</p>

<p align="center">
  <a href="#-quickstart-in-5-minutes">⚡ Quickstart</a> •
  <a href="#-key-features">✨ Key Features</a> •
  <a href="#-quality-gates">🚦 Quality Gates</a> •
  <a href="#-ci-platforms">🔁 CI Platforms</a> •
  <a href="#-exported-reports">📦 Reports</a> •
  <a href="#-configuration-reference">⚙️ Reference</a> •
  <a href="#-how-goship-compares">🧭 Comparison</a>
</p>

---

```text
$ goship --min-coverage 75
Checks
  ✓ gofmt
  ✓ vet
  ✓ tidy

Tests
  ✓   0.008s   12 passed  .
  ✓   0.002s   17 passed  internal/action
  ✓   0.002s   12 passed  internal/check
  ✓   0.001s    9 passed  internal/coverage
  ✓   0.002s   12 passed  internal/export
  ✓   0.003s   49 passed  internal/report
  ✓   0.002s   14 passed  internal/tester

  Slowest Tests
      3.200s  TestRun_RerunFailsMarksFlaky (internal/action)
      2.650s  TestRun_CoverageGate (internal/action)

  Summary
    125 total, 125 passed, 0 failed, 0 skipped

Statement Coverage
  .                  ████░░░░░░░░   34.4%  32/93 stmts
  internal/action    █████████░░░   77.6%  118/152 stmts
  internal/check     ███████████░   90.8%  59/65 stmts
  internal/coverage  ██████████░░   83.8%  83/99 stmts
  internal/export    ██████████░░   83.9%  380/453 stmts
  internal/report    ██████████░░   84.5%  630/746 stmts
  internal/tester    ██████████░░   85.5%  159/186 stmts

  Summary
    7 package(s), 1461/1794 statements, 81.4%
    minimum 75.0% statements: passed
```

---

## Why GoShip?

A typical Go CI job stitches together `go test -json`, a formatter, a JUnit converter, a Cobertura converter, a statement coverage threshold script, and a summary action. GoShip does all of it in one step with sensible defaults.

- **Zero config:** `goship` runs `./...` with statement coverage and writes reports to `reports/`.
- **Right output for the right place:** a terminal reporter locally, a Markdown step summary with annotations on GitHub, collapsible log sections on GitLab. Detection is based on the environment, not on a generic `CI` flag.
- **Go-version independent:** the action uses your runner's own Go toolchain and never ships a pinned Go version.
- **Honest failures:** a missed statement coverage gate or a persistent test failure fails the run. Flaky tests are reported, not hidden.

---

## ⚡ Quickstart in 5 Minutes

Pick the GitHub Action or the CLI. Both take about five minutes.

### Option 1: GitHub Action

**1. Add a workflow** (about 1 minute). Create `.github/workflows/ci.yml`:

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
```

**2. Push and open the run** (about 1 minute). The job log shows live per-package results, and the run's **Summary** page shows the Checks, Tests, and Statement Coverage tables with status emoji and per-package coverage bars. Failed tests appear as error annotations with their output.

**3. Add a quality gate** (about 1 minute). Fail the build below 70% statement coverage and retry failed tests once to catch flaky ones:

```yaml
      - name: GoShip
        id: goship
        uses: saintedlama/goship@v2
        with:
          min-coverage: 70
          rerun-fails: 1
```

Pick a threshold slightly below your current statement coverage so it only guards against regressions. Tests that fail and then pass on the retry do not fail the build; they appear under **Flaky Tests** with a warning annotation.

**4. Keep the reports** (about 1 minute). GoShip writes JUnit, Cobertura, and LCOV files to `reports/` by default. Upload them as a workflow artifact:

```yaml
      - name: Upload reports
        if: ${{ !cancelled() && steps.goship.outputs.export-dir != '' }}
        uses: actions/upload-artifact@v4
        with:
          name: goship-reports
          path: ${{ steps.goship.outputs.export-dir }}
```

**5. Use the outputs** (about 1 minute). Later steps can read `steps.goship.outputs.coverage` (for example `81.2`), test counts such as `tests-passed` and `tests-failed`, coverage counts such as `coverage-covered` and `coverage-total`, `passed`, `flaky`, and the path of each exported report. See [Action outputs](#action-outputs).

If you use **GitHub Code Quality**, you can also publish the Cobertura report natively. See [Upload Coverage to GitHub Code Quality](#upload-coverage-to-github-code-quality).

### Option 2: CLI

**1. Install** (about 1 minute). You need Go installed:

```bash
go install github.com/saintedlama/goship/v2@latest
```

Go 1.24+ can also pin GoShip as a module tool, so every developer and CI job uses the same version:

```bash
go get -tool github.com/saintedlama/goship/v2@latest
go tool goship
```

This adds a `tool` directive to `go.mod`. `go install tool` installs every tool in the module into `$GOBIN`, and `go get -u tool` updates them together. No global install and no `tools.go` file are needed.

Releases also attach prebuilt binaries for Linux, macOS, and Windows (`amd64` and `arm64`) with a `checksums.txt` file.

**2. Run it in any Go module** (about 1 minute):

```bash
cd your-go-project
goship
```

If you pinned GoShip with `go get -tool`, run `go tool goship` instead. GoShip runs `go test ./...` with statement coverage, prints live per-package results, then Checks, Tests, and Statement Coverage sections. Repository checks (`gofmt`, `go vet`, `go mod tidy -diff`) run by default; disable them with `--no-checks` or `--checks none`.

**3. Check the exit code** (about 30 seconds). GoShip exits `0` when everything passed and `1` on test failures, failed checks, build errors, a missed statement coverage gate, a runtime error, or invalid CLI usage. That makes it a drop-in for scripts and Git hooks:

```bash
goship && echo "ship it"
```

**4. Try the options** (about 1 minute):

```bash
goship --min-coverage 80              # fail below 80% total statement coverage
goship --rerun-fails 2                # retry failed tests twice, report flaky ones
goship --slowest 10                   # list the 10 slowest tests
goship -f testname                    # live output per test instead of per package
goship --checks gofmt,vet,tidy        # the default repository checks
goship --checks gofmt                 # run only the formatting check
goship --no-checks                    # disable repository checks
goship --gotest-race                  # pass -race to go test
goship --gotest-run=TestParse         # pass -run=TestParse to go test
goship --packages ./internal/...      # test only a package tree
goship -C ./subproject                # run in another directory
```

Prefix a `go test` flag with `--gotest-` to pass it through. Use `--packages` for package patterns; GoShip defaults to `./...` when it is omitted. See [Passing `go test` arguments](#passing-go-test-arguments).

**5. Look at the reports** (about 1 minute):

```bash
ls reports/
# cobertura.xml  junit.xml  lcov.info
goship -e all                   # export all nine formats instead
```

Point your editor's coverage plugin at `reports/lcov.info`, or feed `reports/junit.xml` to any CI that understands JUnit.

---

## ✨ Key Features

- **Live output:** per-package, per-test, or dots formats while tests run. GitHub runs print one line per package and expand only failed packages into collapsible groups.
- **Tests section:** per-package pass counts and durations, failed test output, and an always-visible `total, passed, failed, skipped` summary.
- **Repository checks:** `gofmt`, `go vet`, and `go mod tidy -diff` run by default; use `--checks` for a subset or `--no-checks` to disable.
- **Statement Coverage section:** per-package bars, percentages, and covered/total statement counts, plus the total.
- **Statement coverage gate:** `--min-coverage` fails the run below a threshold.
- **Per-package thresholds:** `goship.yaml` or `--package-threshold` enforces stricter floors for important packages.
- **Coverage ignore:** `--coverage-ignore` excludes packages from coverage while still running their tests.
- **Flaky detection:** `--rerun-fails` retries failed tests and reports the ones that recover.
- **Slowest tests:** `--slowest` lists where your test time goes (default 5).
- **CI integration:** GitHub step summary with status emoji, per-package coverage bars, error and warning annotations, and action outputs; GitLab collapsible sections and a statement coverage line.
- **Nine export formats:** JUnit, Open Test Reporting, CTRF, TAP, Cobertura, LCOV, Go coverprofile, JaCoCo, Clover.
- **Extensible reporters:** CI reporters are registered by capability, so new platforms are a small, isolated addition.

---

## 🚦 Quality Gates

### Repository Checks

GoShip runs these by default:

```bash
gofmt -l .              # formatting
go vet ./...            # static analysis
go mod tidy -diff       # module tidiness, without modifying go.mod/go.sum
```

Optional external checks are built in:

```bash
staticcheck ./...       # honnef.co/go/tools
deadcode -test ./...    # golang.org/x/tools
```

Enable them with `--checks` or `goship.yaml`:

```yaml
checks:
  gofmt: true
  vet: true
  tidy: true
  staticcheck:
    version: v0.8.2
    packages:
      - ./...
  deadcode:
    version: v0.50.0
    args:
      - -test
    packages:
      - ./...
```

- `--checks gofmt,vet,tidy` chooses the checks.
- `--checks default` is shorthand for `gofmt,vet,tidy`.
- `--checks all` enables every built-in check: `gofmt,vet,tidy,staticcheck,deadcode`.
- `--checks gofmt` runs only formatting.
- `--checks staticcheck,deadcode` uses GoShip's pinned default tool versions.
- `--checks none` or `--no-checks` disables all checks.
- Per-check `packages` override the global package patterns.
- GoShip pins default tool versions (`staticcheck v0.8.2`, `deadcode v0.50.0`); override them with `version`.
- Lint findings are emitted as file/line/column annotations where the tool output provides a source location.
- Any failed check fails the run and appears in the Checks section, GitHub summary, annotations, and GitLab log section.

```yaml
- uses: saintedlama/goship@v2
  with:
    checks: gofmt,vet,tidy,staticcheck,deadcode
```

### Minimum Statement Coverage

```bash
goship --min-coverage 80
```

When total statement coverage is below the threshold:

- the run exits with status `1` (and the action output `passed` is `false`)
- the summary shows `minimum 80.0% statements: failed (74.5% measured)` and a `Statement coverage below minimum` footer
- on GitHub, an error annotation is added to the run

GoShip measures statement coverage across all tested packages. `--min-coverage` cannot be combined with `--no-coverage`.

### Per-Package Coverage Thresholds

Set stricter floors for important packages in `goship.yaml`:

```yaml
coverage:
  min: 80
  packages:
    example.com/m/internal/report: 95
    example.com/m/internal/action: 90
```

The same setting is available on the CLI:

```bash
goship --package-threshold 'example.com/m/internal/report=95' --package-threshold 'example.com/m/internal/action=90'
```

Package keys support the same patterns as `--coverage-ignore`. A threshold pattern that matches no covered package fails the gate, which catches typos and packages removed by `--coverage-ignore`. Package failures appear in the terminal, GitHub step summary, and GitHub annotations.

### Ignoring Packages

Exclude generated code, mocks, or test helpers from coverage while still running their tests:

```bash
goship --coverage-ignore 'example.com/m/internal/mocks,*/testdata'
```

Patterns match package import paths:

- exact: `example.com/m/mocks`
- base name: `mocks`
- glob: `example.com/*/mocks` or `*/mocks`
- prefix: `example.com/m/internal/...`

Ignored packages are removed from the terminal, GitHub, and GitLab coverage views, the coverage gate, and the exported coverage files. Tests still run.

```yaml
- uses: saintedlama/goship@v2
  with:
    coverage-ignore: 'example.com/m/internal/mocks,*/testdata'
```

### Flaky Tests

```bash
goship --rerun-fails 2
```

Failed top-level tests (including their failing subtests) are re-run up to 2 times, one `go test` per package. Tests that eventually pass:

- do not fail the build
- are listed under **Flaky Tests** and counted as `N flaky` in the summary
- get a warning annotation on GitHub

Tests that keep failing still fail the build. Statement coverage is taken from the first run only.

### Slowest Tests

```bash
goship --slowest 10     # show 10; use 0 to hide the section
```

Parent tests that only add up their subtests, skipped tests, and tests with no measurable duration are left out.

---

## 🔁 CI Platforms

GoShip picks its reporter from the environment. Force one with `--reporter` (or the `reporter` action input).

| Platform | Detected via | What you get |
|---|---|---|
| GitHub Actions | `GITHUB_ACTIONS=true` (or `GITHUB_STEP_SUMMARY`) | Markdown step summary, error and warning annotations, compact live package lines, collapsible failure groups, one-line log summary, action outputs |
| GitLab CI | `GITLAB_CI=true` | Collapsible Tests and Statement Coverage log sections, a `Total statement coverage: N%` line, ANSI colors |
| Anything else | fallback | Terminal output, colored when attached to a TTY |

### Upload Coverage to GitHub Code Quality

For repositories with **GitHub Code Quality** (Team / Enterprise Cloud), upload the Cobertura report natively:

```yaml
    permissions:
      contents: read
      code-quality: write

    steps:
      - uses: actions/checkout@v7

      - uses: actions/setup-go@v6
        with:
          go-version-file: go.mod
          cache: true

      - name: GoShip
        id: goship
        uses: saintedlama/goship@v2

      - name: Upload coverage to GitHub Code Quality
        if: ${{ !cancelled() && steps.goship.outputs.cobertura-report != '' }}
        uses: actions/upload-code-coverage@v1
        with:
          file: ${{ steps.goship.outputs.cobertura-report }}
          language: Go
```

### GitLab CI

GoShip detects GitLab CI (`GITLAB_CI=true`) and prints collapsible job log sections for tests and statement coverage. Sections for passing runs are collapsed and titled with the result (for example `Tests: 62 total, 62 passed, 0 failed, 0 skipped`); sections with failures or a missed statement coverage gate stay expanded. A `Total statement coverage: 74.5%` line is printed for GitLab's coverage parsing.

```yaml
test:
  image: golang:1.27
  variables:
    GOSHIP_MIN_COVERAGE: "80"
    GOSHIP_RERUN_FAILS: "1"
  script:
    - go install github.com/saintedlama/goship/v2@latest
    - goship
  coverage: '/Total statement coverage: (\d+(?:\.\d+)?)%/'
  artifacts:
    when: always
    reports:
      junit: reports/junit.xml
      coverage_report:
        coverage_format: cobertura
        path: reports/cobertura.xml
```

The default exports (`junit`, `cobertura`, `lcov`) already produce the files GitLab consumes for the test report and coverage visualization in merge requests.

---

## 📦 Exported Reports

By default GoShip writes `junit`, `cobertura`, and `lcov` to `reports/`. Choose formats with `-e` / `--export` (comma-separated, or `all` / `none`) and the directory with `--export-dir`.

| Exporter | File | Content | Typical consumer |
|---|---|---|---|
| `junit` | `junit.xml` | Tests | GitLab, Jenkins, most CI test report UIs |
| `opentest` | `open-test-report.xml` | Tests | Open Test Reporting tooling |
| `ctrf` | `ctrf-report.json` | Tests | CTRF reporters |
| `tap` | `results.tap` | Tests | TAP consumers |
| `cobertura` | `cobertura.xml` | Coverage | GitHub Code Quality, GitLab, Codecov |
| `lcov` | `lcov.info` | Coverage | Editors, Codecov, Coveralls |
| `coverprofile` | `coverage.out` | Coverage | `go tool cover` |
| `jacoco` | `jacoco.xml` | Coverage | JaCoCo consumers |
| `clover` | `clover.xml` | Coverage | Clover consumers |

---

## ⚙️ Configuration Reference

### `goship.yaml`

GoShip reads `goship.yaml` (or `.goship.yaml`, `goship.yml`, `.goship.yml`) from the working directory (`-C` / `WORKING_DIRECTORY`) and the current directory. The working-directory file wins for duplicate keys. CLI flags override environment variables, which override the file.

```yaml
packages:
  - ./...
checks:
  gofmt: true
  vet: true
  tidy: true
  staticcheck:
    version: v0.8.2
    packages:
      - ./...
  deadcode:
    version: v0.50.0
    args:
      - -test
    packages:
      - ./...
format: github
rerun-fails: 1

coverage:
  min: 90
  ignore:
    - "*/mocks"
  packages:
    example.com/m/internal/report: 95
    example.com/m/internal/action: 90
```

Top-level keys use flag names (`min-coverage`, `coverage-ignore`, and so on). Under `coverage`, GoShip accepts `min`, `packages`, `ignore`, and `enabled`. `checks` accepts either a list of names or a mapping with per-check options, plus the `default` and `all` aliases. `coverage.packages` uses the same pattern matching as `--coverage-ignore`; a pattern that matches no package fails the gate. The GitHub Action reads the file from its `working-directory` automatically.

### Passing `go test` arguments

Prefix a `go test` flag with `--gotest-`:

| GoShip argument | Passed to `go test` |
|---|---|
| `--gotest-race` | `-race` |
| `--gotest-run=TestParse` | `-run=TestParse` |
| `--gotest-tags='integration linux'` | `-tags=integration linux` |
| `--gotest-coverpkg=./...` | `-coverpkg=./...` |
| `--gotest-count=1` | `-count=1` |
| `--gotest-args` | `-args` |
| `--gotest-arg=ARG` | `ARG` unchanged |

Use `=` for flags that take a value. Package patterns go in `--packages`; when omitted, GoShip uses `./...`. Packages are inserted before `-args`; everything after `-args` is passed to the test binary.

```bash
goship --packages ./... --gotest-race --gotest-run=TestParse
goship --packages ./internal/... --gotest-tags=integration --gotest-count=1
```

For the GitHub Action, use `packages` and one `go test` argument per line in `test-args`:

```yaml
- uses: saintedlama/goship@v2
  with:
    packages: ./...
    test-args: |
      -race
      -run
      ^TestParse$
```

`-json` and `-coverprofile` are managed by GoShip and are rejected before `-args`. `--` remains a legacy raw pass-through for the complete remaining argument list and cannot be combined with `--packages`.

<details>
<summary><b>CLI flags and environment variables</b></summary>
<br />

GoShip flags have matching environment variables, except `--verbose`, `--help`, and `--version`. The `--gotest-*` pass-through arguments have no environment variable.

| Flag | Environment variable | Default | Description |
|---|---|---|---|
| `-C`, `--dir` | `WORKING_DIRECTORY` | `.` | Working directory to run tests in |
| `-f`, `--format` | `GOSHIP_FORMAT` | `auto` | Live output: `auto`, `pkgname`, `testname`, `dots`, `github`, `quiet` |
| `-o`, `--reporter` | `GOSHIP_REPORTER` | `auto` | End-of-run reporter: `auto`, `terminal`, `github`, `gitlab` |
| `-e`, `--export` | `GOSHIP_EXPORTS` | `junit,cobertura,lcov` | Exporters: `junit`, `opentest`, `ctrf`, `tap`, `cobertura`, `lcov`, `coverprofile`, `jacoco`, `clover`, `all`, `none` |
| `--export-dir` | `GOSHIP_EXPORT_DIR` | `reports` | Directory for exported report files |
| `--[no-]coverage` | `COVERAGE` | `true` | Collect and report statement coverage |
| `--min-coverage` | `GOSHIP_MIN_COVERAGE` | `0` | Fail below this total statement coverage percentage (`0` disables) |
| `--coverage-ignore` | `GOSHIP_COVERAGE_IGNORE` | | Package patterns to exclude from coverage (repeatable or comma-separated) |
| `--package-threshold` | `GOSHIP_PACKAGE_THRESHOLD` | | Minimum statement coverage per package pattern (repeatable `pkg=95`) |
| `--rerun-fails` | `GOSHIP_RERUN_FAILS` | `0` | Re-run failed tests up to N times (`0` disables) |
| `--slowest` | `GOSHIP_SLOWEST` | `5` | Number of slowest tests to list (`0` disables) |
| `--checks` | `GOSHIP_CHECKS` | `gofmt,vet,tidy` | Repository checks: `default`, `all`, `gofmt`, `vet`, `tidy`, `staticcheck`, `deadcode`, `none` |
| `--no-checks` | | off | Disable repository checks |
| `--no-color` | `NO_COLOR` | off | Disable ANSI colors |
| `-v`, `--verbose` | | off | Verbose diagnostic logging to stderr |
| `--packages` | `GOSHIP_PACKAGES` | `./...` | Package patterns to test (comma-separated) |
| `--gotest-FLAG` | | | Pass `-FLAG` to `go test`; use `--gotest-FLAG=VALUE` for values |
| `--gotest-arg=ARG` | | | Pass `ARG` to `go test` unchanged |
| `-- <args>` | | | Legacy raw pass-through for the complete argument list |

Exit codes: `0` success, `1` test failures, failed checks, build errors, a missed statement coverage gate, a runtime error, or invalid CLI usage.

</details>

<details>
<summary><b>Action inputs</b></summary>
<br />

| Input | Default | Description |
|---|---|---|
| `working-directory` | `.` | Working directory to run tests in |
| `coverage` | GoShip default (`true`) | Collect and report statement coverage |
| `min-coverage` | GoShip default (`0`) | Fail when total statement coverage is below this percentage (`0` disables) |
| `coverage-ignore` | empty | Package patterns to exclude from coverage (comma-separated) |
| `rerun-fails` | GoShip default (`0`) | Re-run failed tests up to N times; tests that then pass are reported as flaky (`0` disables) |
| `slowest` | GoShip default (`5`) | Number of slowest tests to list in the summary (`0` disables) |
| `checks` | GoShip default (`gofmt,vet,tidy`) | Repository checks (`default`, `all`, `gofmt`, `vet`, `tidy`, `staticcheck`, `deadcode`; comma-separated; `none` disables) |
| `format` | GoShip default (`auto`) | Live output format (`auto`, `pkgname`, `testname`, `dots`, `github`, `quiet`) |
| `reporter` | GoShip default (`auto`) | End-of-run reporter (`auto`, `terminal`, `github`, `gitlab`) |
| `export` | GoShip default (`junit,cobertura,lcov`) | File exporters (see [Exported Reports](#-exported-reports)) |
| `export-dir` | GoShip default (`reports`) | Directory for exported report files |
| `packages` | GoShip default (`./...`) | Package patterns to test (comma-separated) |
| `test-args` | empty | Extra `go test` arguments, one per line |

Empty action inputs fall through to `goship.yaml` and then GoShip's built-in defaults. The action also reads `goship.yaml` from `working-directory`.

</details>

<details id="action-outputs">
<summary><b>Action outputs</b></summary>
<br />

| Output | Description |
|---|---|
| `passed` | Whether tests, repository checks, and the statement coverage gate passed (`true` or `false`) |
| `tests-passed` | Number of passing test cases |
| `tests-failed` | Number of failing test cases |
| `tests-skipped` | Number of skipped test cases |
| `coverage` | Total statement coverage percentage with one decimal (empty when statement coverage is disabled) |
| `coverage-covered` | Number of covered statements (empty when statement coverage is disabled) |
| `coverage-total` | Number of total statements (empty when statement coverage is disabled) |
| `flaky` | Number of tests that failed initially but passed on rerun |
| `export-dir` | Workspace-relative directory containing exported report files |
| `reports` | Comma-separated list of exported report file paths |
| `junit-report` | Path to `junit.xml` (if exported) |
| `opentest-report` | Path to `open-test-report.xml` (if exported) |
| `ctrf-report` | Path to `ctrf-report.json` (if exported) |
| `tap-report` | Path to `results.tap` (if exported) |
| `cobertura-report` | Path to `cobertura.xml` (if exported) |
| `lcov-report` | Path to `lcov.info` (if exported) |
| `coverprofile-report` | Path to `coverage.out` (if exported) |
| `jacoco-report` | Path to `jacoco.xml` (if exported) |
| `clover-report` | Path to `clover.xml` (if exported) |

</details>

<details>
<summary><b>How the action gets its binary</b></summary>
<br />

On tagged releases (`@v2`, `@v2.0.0`) the action downloads the prebuilt binary for the runner's OS and architecture (Linux, macOS, Windows; `amd64` and `arm64`) from the GitHub release and verifies it against `checksums.txt`. For local (`./`), branch, or commit references, or if the download fails, it builds from source using the Go toolchain on the runner's `PATH` (add `actions/setup-go` first). The module's `go` directive can make Go download a newer toolchain for that source build.

</details>

---

## 🧭 How GoShip Compares

GoShip focuses on one job: run Go tests, measure statement coverage, and report both wherever your CI can show them. Most alternatives cover a single slice of that, so teams usually combine several of them.

| Tool | Runs tests | Live output | CI summary | Statement coverage | Exports | Gate / reruns |
|---|---|---|---|---|---|---|
| **GoShip** | yes | yes | GitHub step summary and annotations, GitLab sections | yes, with per-package breakdown | 9 formats (JUnit, Cobertura, LCOV, CTRF, ...) | min statement coverage, rerun-fails |
| [gotestsum](https://github.com/gotestyourself/gotestsum) | yes | yes, several formats | GitHub groups and annotations | no | JUnit, JSON | rerun-fails |
| [gotestfmt](https://github.com/GoTestTools/gotestfmt) | no (pipe) | yes | collapsible groups | no | no | no |
| [go-junit-report](https://github.com/jstemmer/go-junit-report) | no (pipe) | no | no | no | JUnit | no |
| [gocover-cobertura](https://github.com/boumenot/gocover-cobertura) | no | no | no | converts only | Cobertura | no |
| [go-test-action](https://github.com/robherley/go-test-action) | yes | partial | step summary and annotations | optional | no | no |
| [go-test-coverage](https://github.com/vladopajic/go-test-coverage) | no | no | yes | thresholds and badges | no | min coverage |
| JUnit report actions ([mikepenz](https://github.com/mikepenz/action-junit-report), [dorny](https://github.com/dorny/test-reporter), [EnricoMi](https://github.com/EnricoMi/publish-unit-test-result-action)) | no | no | check runs and PR comments | no | consume JUnit | no |

Feature details of other tools reflect their public documentation at the time of writing and may change. GoShip pairs well with them: for example, upload GoShip's JUnit output to a report action, or keep using `gotestsum` locally.

---

## 🛠️ Development

Prerequisite: [Go](https://go.dev) (see `go.mod` for the version).

```bash
make build                    # compiles to bin/goship
make test                     # runs the tests with goship itself, enforcing the statement coverage gate
make test MIN_COVERAGE=80     # override the minimum statement coverage (default 75)
make run WORKING_DIRECTORY=.  # build and run against a directory
```

Before finishing a change, also run `go vet ./...` and `gofmt -l .`. CI runs the same gate on every push and pull request (`min-coverage: 75`, `rerun-fails: 1`).

---

## Contributing & Community

Contributions, feature ideas, and bug reports are welcome.

- Read [CONTRIBUTING.md](CONTRIBUTING.md) for the workflow, local checks, and commit conventions.
- Please review the [Code of Conduct](CODE_OF_CONDUCT.md) and the [Security Policy](SECURITY.md).
- See [CHANGELOG.md](CHANGELOG.md) for release history.

---

## License

GoShip is open-source software licensed under the [MIT License](LICENSE).
