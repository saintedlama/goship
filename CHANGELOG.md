# Changelog

## [2.4.0](https://github.com/saintedlama/goship/compare/v2.3.1...v2.4.0) (2026-12-13)


### Features

* add cross-platform CI and richer action outputs ([#21](https://github.com/saintedlama/goship/issues/21)) ([e23b6d9](https://github.com/saintedlama/goship/commit/e23b6d9c9f13689e151ea31c2547d75d4c4f7d16))
* add goship.yaml and per-package coverage thresholds ([#24](https://github.com/saintedlama/goship/issues/24)) ([1eed75c](https://github.com/saintedlama/goship/commit/1eed75c1037b2a36bc9f1b12347c0cc1f0aa74a0))
* add opt in quality tools with better gh check output ([#25](https://github.com/saintedlama/goship/issues/25)) ([80866c6](https://github.com/saintedlama/goship/commit/80866c68668e55ee780d945bd75361aa3e14d94d))

## [2.3.1](https://github.com/saintedlama/goship/compare/v2.3.0...v2.3.1) (2026-12-12)


### Bug Fixes

* remove gh action output bloat ([#19](https://github.com/saintedlama/goship/issues/19)) ([1aed9fb](https://github.com/saintedlama/goship/commit/1aed9fb20d0ed012fbbe7661f8bb2ca2ac0c697d))

## [2.3.0](https://github.com/saintedlama/goship/compare/v2.2.0...v2.3.0) (2026-12-12)


### Features

* add coverage ignore patterns ([#17](https://github.com/saintedlama/goship/issues/17)) ([4810bd8](https://github.com/saintedlama/goship/commit/4810bd80961ecabc9ff954dbcc51e931883e512b))

## [2.2.0](https://github.com/saintedlama/goship/compare/v2.1.0...v2.2.0) (2026-12-12)


### Features

* add statement count to output ([#15](https://github.com/saintedlama/goship/issues/15)) ([8abd2bc](https://github.com/saintedlama/goship/commit/8abd2bc14f3c33e77772e961531c0ce62e2614aa))

## [2.1.0](https://github.com/saintedlama/goship/compare/v2.0.1...v2.1.0) (2026-12-12)


### Features

* add checks to include vet, mod tidy and fmt into checks ([#12](https://github.com/saintedlama/goship/issues/12)) ([e567b29](https://github.com/saintedlama/goship/commit/e567b29787d9f3ba88b23f016ded9af3c3040fa5))

## [2.0.1](https://github.com/saintedlama/goship/compare/v2.0.0...v2.0.1) (2026-12-12)


### Bug Fixes

* go module major adjustments ([#11](https://github.com/saintedlama/goship/issues/11)) ([57f70c0](https://github.com/saintedlama/goship/commit/57f70c09ed3b6ff980eba4dd74f90118a397baa9))

## [2.0.0](https://github.com/saintedlama/goship/compare/v1.1.0...v2.0.0) (2026-12-12)


### ⚠ BREAKING CHANGES

* GoShip v2 replaces the v1 Docker action. The `test`, `vet`, `fmt`, and `github-token` inputs are removed. Test execution and reporting are now configured with `coverage`, `min-coverage`, `rerun-fails`, `slowest`, `format`, `reporter`, `export`, and `export-dir`. Users must switch to `saintedlama/goship@v2` and add `actions/setup-go` when the action builds from source.

### Features

* add improve logging ([1663d8a](https://github.com/saintedlama/goship/commit/1663d8ad6898312c8ac4aa1e25e0597e7fa03323))
* rewrite with test and coverage focus ([#10](https://github.com/saintedlama/goship/issues/10)) ([36b5f71](https://github.com/saintedlama/goship/commit/36b5f710e3d5a6f6cdd0a72bf1ce2d41f1c4d46f))

## [1.1.0](https://github.com/saintedlama/goship/compare/v1.0.0...v1.1.0) (2026-03-15)


### Features

* add summary, log output ([97d2c2a](https://github.com/saintedlama/goship/commit/97d2c2aa3a7d39e07154fbda75be9df6f41f8296))

## 1.0.0 (2026-03-14)


### Features

* initial functionality for action ([5078aad](https://github.com/saintedlama/goship/commit/5078aad0355560c7c5bc6d12a310ce3c1eb58e4f))


### Bug Fixes

* fix docker file and remove multi stage build ([59bd129](https://github.com/saintedlama/goship/commit/59bd129b3dbb281a807fdc30441ee6c3861ffeab))
* remove strange char ([41432b9](https://github.com/saintedlama/goship/commit/41432b9aa791f3c440dc1e1ee93fa0e41822d765))
