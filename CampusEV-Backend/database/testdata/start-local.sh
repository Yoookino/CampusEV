#!/usr/bin/env bash
# 启动本地单成员副本集和 Redis。只绑定 127.0.0.1，不连接真实库。
set -euo pipefail

MONGO_PORT="${CAMPUS_EV_MONGO_PORT:-27017}"
REDIS_PORT="${CAMPUS_EV_REDIS_PORT:-6379}"
DATA_DIR="${CAMPUS_EV_MONGO_DATA:-/tmp/campus-ev-local-mongo}"
LOG_DIR="${CAMPUS_EV_MONGO_LOG:-/tmp/campus-ev-local-mongo-log}"
REDIS_DIR="${CAMPUS_EV_REDIS_DATA:-/tmp/campus-ev-local-redis}"

need() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "缺少命令: $1" >&2
    exit 1
  fi
}

need mongod
need mongosh
need redis-server
need redis-cli

mkdir -p "$DATA_DIR" "$LOG_DIR" "$REDIS_DIR"

mongo_ping() {
  mongosh --quiet --host 127.0.0.1 --port "$MONGO_PORT" --eval 'db.runCommand({ping:1}).ok' 2>/dev/null | grep -q 1
}

if ! mongo_ping; then
  mongod --replSet rs0 --bind_ip 127.0.0.1 --port "$MONGO_PORT" \
    --dbpath "$DATA_DIR" --logpath "$LOG_DIR/mongod.log" --fork
fi

for i in $(seq 1 40); do
  if mongo_ping; then
    break
  fi
  sleep 0.25
done
if ! mongo_ping; then
  echo "本地 MongoDB 未能在 127.0.0.1:${MONGO_PORT} 就绪" >&2
  exit 1
fi

mongosh --quiet --host 127.0.0.1 --port "$MONGO_PORT" --eval '
  try {
    const s = rs.status();
    if (!s.ok) { throw new Error("rs not ok"); }
  } catch (e) {
    rs.initiate({_id:"rs0", members:[{_id:0, host:"127.0.0.1:'"$MONGO_PORT"'"}]});
  }
' >/dev/null

for i in $(seq 1 40); do
  state="$(mongosh --quiet --host 127.0.0.1 --port "$MONGO_PORT" --eval 'try { rs.status().members[0].stateStr } catch (e) { "" }')"
  if [[ "$state" == "PRIMARY" ]]; then
    break
  fi
  sleep 0.25
done
state="$(mongosh --quiet --host 127.0.0.1 --port "$MONGO_PORT" --eval 'try { rs.status().members[0].stateStr } catch (e) { "" }')"
if [[ "$state" != "PRIMARY" ]]; then
  echo "本地副本集 rs0 还不是 PRIMARY" >&2
  exit 1
fi

if ! redis-cli -h 127.0.0.1 -p "$REDIS_PORT" ping 2>/dev/null | grep -q PONG; then
  redis-server --bind 127.0.0.1 --port "$REDIS_PORT" --dir "$REDIS_DIR" --daemonize yes --save "" --appendonly no
fi

for i in $(seq 1 20); do
  if redis-cli -h 127.0.0.1 -p "$REDIS_PORT" ping 2>/dev/null | grep -q PONG; then
    echo "本地副本集 rs0 与 Redis 已在 127.0.0.1 就绪"
    exit 0
  fi
  sleep 0.2
done

echo "本地 Redis 未能在 127.0.0.1:${REDIS_PORT} 就绪" >&2
exit 1
