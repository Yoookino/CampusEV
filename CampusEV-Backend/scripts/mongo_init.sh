#!/usr/bin/env bash
set -euo pipefail
# 副本集由 mongod --replSet rs0 提供。本脚本只确认主节点和库名。集合、校验器和索引由 go run ./cmd/migrate up 创建，服务启动不再迁移。
STATE="$(mongosh --quiet --eval 'try { rs.status().members.filter(m => m.stateStr==="PRIMARY").length } catch (e) { 0 }')"
if [[ "$STATE" != "1" ]]; then
  echo "MongoDB 副本集 rs0 还不是 PRIMARY。请先启动："
  echo "mongod --replSet rs0 --bind_ip 127.0.0.1 --port 27017 --dbpath /tmp/mongo-data --fork --logpath /tmp/mongo-log/mongod.log"
  echo "mongosh --eval 'rs.initiate({_id:\"rs0\", members:[{_id:0, host:\"127.0.0.1:27017\"}]})'"
  exit 1
fi
redis-cli ping | grep -q PONG
echo "MongoDB PRIMARY 与 Redis 已就绪。接着执行: go run ./cmd/migrate up && go run ./cmd/seed"
echo "然后可启动服务，并执行 scripts/mongo_users.sh 与 scripts/mongo_tests.sh。"
