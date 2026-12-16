#!/usr/bin/env bash
set -euo pipefail
# 另起一个带 --auth 的临时 mongod，演示账号权限差异。不改正在运行的 rs0。
PORT="${EV_AUTH_DEMO_PORT:-27018}"
DATA="/tmp/campus-ev-auth-demo"
LOG="/tmp/campus-ev-auth-demo.log"
PIDFILE="/tmp/campus-ev-auth-demo.pid"

cleanup() {
  if [[ -f "$PIDFILE" ]]; then
    kill "$(cat "$PIDFILE")" 2>/dev/null || true
    rm -f "$PIDFILE"
  fi
}
trap cleanup EXIT

rm -rf "$DATA"
mkdir -p "$DATA"
mongod --auth --dbpath "$DATA" --port "$PORT" --bind_ip 127.0.0.1 --logpath "$LOG" --fork --pidfilepath "$PIDFILE"

# localhost exception：先建管理员，再开鉴权用户。
mongosh --quiet --port "$PORT" --eval '
db.getSiblingDB("admin").createUser({user:"root", pwd:"Root@2026", roles:[{role:"root", db:"admin"}]});
'
mongosh --quiet --port "$PORT" -u root -p 'Root@2026' --authenticationDatabase admin --eval '
const app = db.getSiblingDB("campus_ev");
app.createUser({user:"ev_app", pwd:"EvApp@2026", roles:[{role:"readWrite", db:"campus_ev"}]});
app.createUser({user:"ev_migrator", pwd:"EvMigrate@2026", roles:[{role:"dbOwner", db:"campus_ev"}]});
app.createUser({user:"ev_reader", pwd:"EvReader@2026", roles:[{role:"read", db:"campus_ev"}]});
app.ev_wallet.insertOne({user_id:1, balance:200});
'

echo "== ev_reader 可以查询 =="
mongosh --quiet --port "$PORT" campus_ev -u ev_reader -p 'EvReader@2026' --authenticationDatabase campus_ev --eval 'const doc=db.ev_wallet.findOne({user_id:1}); if (!doc || doc.balance !== 200) { quit(2) } printjson(doc)'

echo "== ev_reader 写入应被拒绝 =="
if mongosh --quiet --port "$PORT" campus_ev -u ev_reader -p 'EvReader@2026' --authenticationDatabase campus_ev --eval 'db.ev_wallet.insertOne({user_id:2, balance:1})' >/tmp/campus-ev-mongo-deny.txt 2>&1; then
  echo "FAIL ev_reader insert succeeded"
  cat /tmp/campus-ev-mongo-deny.txt
  exit 1
fi
cat /tmp/campus-ev-mongo-deny.txt

echo "== ev_app 可以写入，不能 createUser =="
mongosh --quiet --port "$PORT" campus_ev -u ev_app -p 'EvApp@2026' --authenticationDatabase campus_ev --eval 'db.ev_wallet.insertOne({user_id:3, balance:10}); print("app insert ok")'
if mongosh --quiet --port "$PORT" campus_ev -u ev_app -p 'EvApp@2026' --authenticationDatabase campus_ev --eval 'db.createUser({user:"x", pwd:"x", roles:[]})' >/tmp/campus-ev-mongo-app.txt 2>&1; then
  echo "FAIL ev_app created a user"
  cat /tmp/campus-ev-mongo-app.txt
  exit 1
fi
cat /tmp/campus-ev-mongo-app.txt

echo "== ev_migrator 可以建索引 =="
mongosh --quiet --port "$PORT" campus_ev -u ev_migrator -p 'EvMigrate@2026' --authenticationDatabase campus_ev --eval 'print(db.ev_wallet.createIndex({user_id:1},{unique:true, name:"uk_wallet_user"}))'

echo "MongoDB 权限演示通过"
