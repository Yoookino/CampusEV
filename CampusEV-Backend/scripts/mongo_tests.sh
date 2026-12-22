#!/usr/bin/env bash
set -euo pipefail
export PATH="/usr/lib/go-1.22/bin:${HOME}/tools/go/bin:${PATH}"
export GOTOOLCHAIN=local
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
mongosh --quiet --file "$ROOT/scripts/mongo_tests.js"
go run ./cmd/refcheck
