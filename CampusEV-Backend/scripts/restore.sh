#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DB_NAME="${EV_MONGO_DB:-campus_ev}"
URI="${EV_MONGO_URI:-mongodb://127.0.0.1:27017/?replicaSet=rs0}"
ARCHIVE="${1:-}"
if [[ -z "$ARCHIVE" ]]; then
  ARCHIVE="$(ls -1t "$ROOT"/backups/${DB_NAME}_*.tar.gz 2>/dev/null | head -n 1 || true)"
fi
if [[ -z "$ARCHIVE" || ! -f "$ARCHIVE" ]]; then
  echo "用法: scripts/restore.sh backups/${DB_NAME}_YYYYmmdd_HHMMSS.tar.gz"
  exit 1
fi
TMP="$(mktemp -d)"
tar -C "$TMP" -xzf "$ARCHIVE"
DUMP="$(find "$TMP" -type d -name "$DB_NAME" | head -n 1)"
if [[ -z "$DUMP" ]]; then
  echo "备份里没有 $DB_NAME 目录"
  rm -rf "$TMP"
  exit 1
fi
mongorestore --uri="$URI" --drop --db="$DB_NAME" "$DUMP"
rm -rf "$TMP"
echo "已从 $ARCHIVE 恢复 $DB_NAME"
