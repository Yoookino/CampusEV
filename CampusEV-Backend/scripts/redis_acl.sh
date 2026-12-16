#!/usr/bin/env bash
set -euo pipefail
# 默认用户保持无密码，应用继续用 127.0.0.1:6379。
# ev_reader 只能读；写入会被 Redis ACL 拒绝。
redis-cli ACL SETUSER ev_reader on '>EvReader@2026' '~*' '&*' '+@read' '+ping' '+auth' '-@write' '-@admin' '-@dangerous' >/dev/null
echo "redis user ev_reader ready"
redis-cli --user ev_reader --pass 'EvReader@2026' --no-auth-warning SET course:denied 1 >/tmp/campus-ev-redis-deny.txt 2>&1 || true
if ! grep -q 'NOPERM' /tmp/campus-ev-redis-deny.txt; then
  echo "FAIL ev_reader 不应能写入 Redis"
  cat /tmp/campus-ev-redis-deny.txt
  exit 1
fi
echo "ev_reader SET denied:"
cat /tmp/campus-ev-redis-deny.txt
redis-cli --user ev_reader --pass 'EvReader@2026' --no-auth-warning PING | grep -q PONG
echo "ev_reader PING ok"
