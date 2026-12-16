#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DB_NAME="${EV_MONGO_DB:-campus_ev}"
URI="${EV_MONGO_URI:-mongodb://127.0.0.1:27017/?replicaSet=rs0}"
mkdir -p "$ROOT/backups"
STAMP="$(date +%Y%m%d_%H%M%S)"
OUT="$ROOT/backups/${DB_NAME}_${STAMP}"
mongodump --uri="$URI" --db="$DB_NAME" --out="$OUT"
tar -C "$ROOT/backups" -czf "${OUT}.tar.gz" "$(basename "$OUT")"
rm -rf "$OUT"
echo "备份已写入: ${OUT}.tar.gz"
