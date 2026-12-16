#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
mkdir -p "$ROOT/backups"
STAMP="$(date +%Y%m%d_%H%M%S)"
OUT="$ROOT/backups/campus_ev_${STAMP}.sql.gz"
mysqldump --single-transaction --routines --triggers --defaults-file="${HOME}/.my.cnf" campus_ev | gzip > "$OUT"
echo "备份已写入: $OUT"