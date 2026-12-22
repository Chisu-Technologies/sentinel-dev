#!/usr/bin/env bash
# Known vulnerabilities in the code the command reaches, from the Go vulnerability
# database. Runs in CI and before every release.
#
# 0.15.31 was built with Go 1.26.11, the version the runner had cached: go.mod named
# only the language version, so the build took whatever 1.26 it found. Go 1.26.12 then
# fixed three net/http vulnerabilities that the command reaches, and nothing in the
# build would have said so. go.mod now names the toolchain, and this check fails the
# day a new advisory reaches the command, whichever toolchain or module brings it.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
# Pinned like the actions: a newer govulncheck is a change to review.
go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
