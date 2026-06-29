# FlakeHunter

> Detect and quarantine flaky tests in any CI pipeline.
> One binary. No config. Language-agnostic.

**FlakeHunter** finds tests that sometimes pass and sometimes fail on the same
commit — the definition of a flaky test. It ingests standard JUnit XML (Go,
Java, Python, Ruby, JS — any test runner that emits XML), stores history
locally, scores each test by how often it flips, and lets you quarantine
known-flaky tests so they stop breaking your build without being forgotten.

## How it works

A test that both passes and fails on the same git commit SHA is flaky by
definition — the code didn't change. FlakeHunter keys on the commit SHA across
retries and reruns. No guessing, no heuristics.

## Install

```bash
# Homebrew (macOS/Linux)
brew install krishnakanthdev5/flakehunter

# Go install
go install github.com/krishnakanthdev5/flakehunter@latest

# Download binary
# https://github.com/krishnakanthdev5/flakehunter/releases
```

## Quickstart

```bash
# After your test run, ingest results
flakehunter ingest results.xml --commit $GIT_SHA --branch main

# See which tests are flaky
flakehunter report

# Gate your CI — exits 1 only on real (non-quarantined) failures
flakehunter check results.xml
```

## GitHub Actions example

```yaml
- name: Run tests
  run: go test -v ./... 2>&1 | go-junit-report > results.xml

- name: Ingest results
  run: flakehunter ingest results.xml --commit ${{ github.sha }} --branch ${{ github.ref_name }}

- name: Gate on real failures only
  run: flakehunter check results.xml
```

## Commands

| Command | What it does |
|---|---|
| `ingest <file.xml>` | Parse and store test results |
| `report` | Show ranked flaky tests |
| `quarantine add/remove/list` | Manage quarantine |
| `check <file.xml>` | Smart CI gate (exits 1 on real failures only) |
| `serve` | Web dashboard |

## Why not just re-run the pipeline?

Re-running hides flakiness. FlakeHunter surfaces it, scores it, and tracks
it until it's fixed. The `check` command means flaky tests never silently
block a merge again — but they're never ignored either.
