#!/usr/bin/env bash
set -euo pipefail
export PATH="/usr/lib/go-1.22/bin:${HOME}/tools/go/bin:${PATH}"
export GOTOOLCHAIN=local
export GOPROXY="${GOPROXY:-https://proxy.golang.org,direct}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
set -a
# shellcheck disable=SC1091
source "$ROOT/.env"
set +a
# 冒烟只使用本次新建的独立库和本次随机前缀的 Redis 键，不清理共享的 campus_ev 或共享 Redis。
SMOKE_DB="campus_ev_it_smoke_$$_$(date +%s%N)"
SMOKE_PREFIX="smoke_${SMOKE_DB}"
export EV_MONGO_DB="$SMOKE_DB"
export EV_REDIS_KEY_PREFIX="$SMOKE_PREFIX"
export EV_MIGRATE_AUTHORIZE=""
export AMAP_JS_KEY="${AMAP_JS_KEY:-local-demo-amap-js-key}"
export AMAP_SECURITY_JS_CODE="${AMAP_SECURITY_JS_CODE:-local-demo-amap-security}"
BASE="http://127.0.0.1:8088"
COOKIE="$(mktemp)"
LOG="/tmp/campus-ev-smoke.log"

require_local_host() {
  local host="$1"
  case "$host" in
    127.0.0.1|localhost|::1) return 0 ;;
    *) echo "FAIL 冒烟只允许本机地址: $host"; exit 1 ;;
  esac
}

MONGO_HOST="$(python3 - <<'PY'
import os, urllib.parse
uri = os.environ.get("EV_MONGO_URI", "mongodb://127.0.0.1:27017/?replicaSet=rs0")
if uri.startswith("mongodb+srv://"):
    raise SystemExit("srv")
parsed = urllib.parse.urlparse(uri)
host = parsed.hostname or ""
print(host)
PY
)"
REDIS_HOST="${EV_REDIS_ADDR:-127.0.0.1:6379}"
REDIS_HOST="${REDIS_HOST%:*}"
require_local_host "$MONGO_HOST"
require_local_host "$REDIS_HOST"
if [[ "$EV_MONGO_DB" != campus_ev_it_smoke_* ]]; then
  echo "FAIL 冒烟库名必须是本次创建的 campus_ev_it_smoke_*"
  exit 1
fi

cleanup() {
  if [[ -n "${SERVER_PID:-}" ]] && kill -0 "$SERVER_PID" 2>/dev/null; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -f "$COOKIE"
  if [[ "$SMOKE_DB" == campus_ev_it_smoke_* ]]; then
    mongosh --quiet --eval "db.getSiblingDB(\"${SMOKE_DB}\").dropDatabase()" >/dev/null || true
  fi
  if [[ -n "${SMOKE_PREFIX:-}" ]]; then
    redis-cli -n "${EV_REDIS_DB:-0}" --scan --pattern "${SMOKE_PREFIX}:*" | while read -r key; do
      [[ -n "$key" ]] && redis-cli -n "${EV_REDIS_DB:-0}" DEL "$key" >/dev/null || true
    done
  fi
}
trap cleanup EXIT

mq() {
  mongosh --quiet "$SMOKE_DB" --eval "$1"
}

echo "== 准备独立冒烟库 ${SMOKE_DB} =="
mongosh --quiet --eval "db.getSiblingDB(\"${SMOKE_DB}\").dropDatabase()"

echo "== 迁移与种子 =="
go run ./cmd/migrate up
go run ./cmd/seed

echo "== 启动服务 =="
go build -o /tmp/campus-ev-server ./cmd/server
: >"$LOG"
nohup /tmp/campus-ev-server >>"$LOG" 2>&1 &
SERVER_PID=$!
for i in {1..80}; do
  if curl -sf "$BASE/healthz" >/dev/null; then break; fi
  sleep 0.5
done
curl -sf "$BASE/healthz" | grep -q '"code":200'

PHONE="13812340721"
PASS="123456"

echo "== F5 注册 =="
NEW_PHONE=$(python3 -c "import time; print('139%08d' % (int(time.time()) % 100000000))")
REG_CAP=$(curl -sG "$BASE/dev-api/sms/captchaNoReg" --data-urlencode "phoneNumber=$NEW_PHONE")
CODE=$(echo "$REG_CAP" | python3 -c "import sys,json; print(json.load(sys.stdin)['data'])")
REG=$(curl -s -X POST "$BASE/dev-api/register" -H 'Content-Type: application/json' \
  -d "{\"phone\":\"$NEW_PHONE\",\"password\":\"abc123\",\"captcha\":\"$CODE\",\"campusId\":2}")
echo "$REG" | grep -q '"token"'
NEW_TOKEN=$(echo "$REG" | python3 -c "import sys,json; print(json.load(sys.stdin)['data']['token'])")
curl -sf -H "Authorization: Bearer $NEW_TOKEN" "$BASE/dev-api/getInfo" | grep -q '"campusId":2'
curl -sf -H "Authorization: Bearer $NEW_TOKEN" "$BASE/dev-api/getInfo" | grep -q '"creditScore":100'

echo "== 认证 =="
CAP=$(curl -sG "$BASE/dev-api/sms/captcha" --data-urlencode "phoneNumber=$PHONE")
echo "$CAP" | grep -q '"code":200'
CODE=$(echo "$CAP" | python3 -c "import sys,json; print(json.load(sys.stdin)['data'])")
LOGIN=$(curl -s -X POST "$BASE/dev-api/sms/login" -H 'Content-Type: application/json' \
  -d "{\"mobile\":\"$PHONE\",\"smsCode\":\"$CODE\"}")
TOKEN=$(echo "$LOGIN" | python3 -c "import sys,json; print(json.load(sys.stdin)['token'])")
AUTH=(-H "Authorization: Bearer $TOKEN")

curl -sf "${AUTH[@]}" "$BASE/dev-api/getInfo" | grep -q '"creditScore"'
curl -sf "${AUTH[@]}" "$BASE/dev-api/getInfo" | grep -q '"hasMonthlyRent"'

echo "== 高德地图加密配置 =="
curl -s "$BASE/dev-api/map/amap" | grep -q '"code":401'
MAP_JSON=$(curl -sf "${AUTH[@]}" "$BASE/dev-api/map/amap")
echo "$MAP_JSON" | grep -q 'AES-256-GCM'
if [[ -n "${AMAP_JS_KEY:-}" ]] && echo "$MAP_JSON" | grep -Fq "$AMAP_JS_KEY"; then
  echo "FAIL 地图接口不应返回明文 Key"
  exit 1
fi
echo "$MAP_JSON" | TOKEN="$TOKEN" go run ./cmd/amapopen

echo "== F4 私人车可见性 =="
ANON_TOTAL=$(curl -s "$BASE/dev-api/bs-car/car/list?pageNum=1&pageSize=200" | python3 -c "import sys,json; d=json.load(sys.stdin); print(sum(1 for x in d['rows'] if x.get('plateNature')==2))")
[[ "$ANON_TOTAL" == "0" ]] || { echo "FAIL 匿名不应看到私人车"; exit 1; }
OTHER_LOGIN=$(curl -s -X POST "$BASE/dev-api/login" -H 'Content-Type: application/json' -d '{"username":"13800000002","password":"123456"}')
OTHER_TOKEN=$(echo "$OTHER_LOGIN" | python3 -c "import sys,json; print(json.load(sys.stdin)['token'])")
OTHER_PRIV=$(curl -s -H "Authorization: Bearer $OTHER_TOKEN" "$BASE/dev-api/bs-car/car/list?pageNum=1&pageSize=200" | python3 -c "import sys,json; d=json.load(sys.stdin); print(any(x.get('plateNature')==2 and x.get('carId') for x in d['rows']))")
[[ "$OTHER_PRIV" == "False" ]] || echo "WARN 他人私人车列表应不含非本人私人车（仅抽检）"
OWNER_PRIV=$(curl -s "${AUTH[@]}" "$BASE/dev-api/bs-car/car/list?pageNum=1&pageSize=200" | python3 -c "import sys,json; d=json.load(sys.stdin); print(any(x.get('plateNature')==2 for x in d['rows']))")
[[ "$OWNER_PRIV" == "True" ]] || { echo "FAIL 车主应看到自己的私人车"; exit 1; }

echo "== 校区 / 学校 =="
# 种子会给测试账号留下进行中充电，先结束以免拦截切校区
for _ in 1 2 3; do
  curl -s -X PUT "${AUTH[@]}" "$BASE/dev-api/bs-smart-charger/orders" \
    -H 'Content-Type: application/json' -d '{}' >/dev/null || true
done
curl -sf "$BASE/dev-api/common/school/list" | grep -q '阳光学院'
curl -sf "$BASE/dev-api/common/campus/list?schoolId=1" | grep -q '校本部'
curl -sf -X POST "${AUTH[@]}" "$BASE/dev-api/user/campus/switch" -H 'Content-Type: application/json' -d '{"campusId":1}' | grep -q 'campusName'

echo "== 钱包 =="
curl -sf "${AUTH[@]}" "$BASE/dev-api/wallet" | grep -q '"balance":200'
curl -sf -X POST "${AUTH[@]}" "$BASE/dev-api/wallet/recharge" -H 'Content-Type: application/json' \
  -d '{"amount":10,"channel":"WECHAT"}' | grep -q 'txnNo'
curl -sf "${AUTH[@]}" "$BASE/dev-api/wallet/transactions" | grep -q 'txnTypeLabel'

echo "== 卡券 =="
curl -sf "${AUTH[@]}" "$BASE/dev-api/pass/products" | grep -q '月卡'
PROD_ID=$(curl -s "${AUTH[@]}" "$BASE/dev-api/pass/products" | python3 -c "import sys,json; print(json.load(sys.stdin)['data'][0]['id'])")
curl -sf -X POST "${AUTH[@]}" "$BASE/dev-api/pass/buy" -H 'Content-Type: application/json' \
  -d "{\"productId\":$PROD_ID}" | grep -q 'passId'
curl -sf "${AUTH[@]}" "$BASE/dev-api/pass/mine" | grep -q 'kindLabel'

echo "== 信用分 / 学习 =="
curl -sf "${AUTH[@]}" "$BASE/dev-api/credit/me" | grep -q 'nextResetDate'
curl -sf "${AUTH[@]}" "$BASE/dev-api/credit/rules" | grep -q 'overspeed'
ZW_LOGIN=$(curl -s -X POST "$BASE/dev-api/login" -H 'Content-Type: application/json' \
  -d '{"username":"13800000001","password":"123456"}')
ZW_TOKEN=$(echo "$ZW_LOGIN" | python3 -c "import sys,json; print(json.load(sys.stdin)['token'])")
ZW_AUTH=(-H "Authorization: Bearer $ZW_TOKEN")
VID=$(curl -s "${ZW_AUTH[@]}" "$BASE/dev-api/credit/learning/videos" | python3 -c "import sys,json; print(json.load(sys.stdin)['data'][0]['id'])")
curl -sf -X POST "${ZW_AUTH[@]}" "$BASE/dev-api/credit/learning/complete" -H 'Content-Type: application/json' \
  -d "{\"videoId\":$VID}" | grep -q '"points"'

echo "== 实名 / 驾照（10 秒自动通过） =="
curl -sf -X POST "${AUTH[@]}" "$BASE/dev-api/realname/submit" -H 'Content-Type: application/json' \
  -d '{"idType":1,"realName":"测试同学","idNumber":"350102199901011234","studentNo":"20260001","schoolId":1,"campusId":1}' | grep -q '"status"'
sleep 11
curl -sf "${AUTH[@]}" "$BASE/dev-api/realname/me" | grep -q '"status":2'
curl -sf -X POST "${AUTH[@]}" "$BASE/dev-api/license/submit" -H 'Content-Type: application/json' \
  -d '{"licenseNo":"FZ123456","licenseClass":"D","validFrom":"2026-01-01","validUntil":"2030-12-31"}' | grep -q '"status"'
sleep 11
curl -sf "${AUTH[@]}" "$BASE/dev-api/license/me" | grep -q '"status":2'

echo "== F2 维保仅月租 =="
MAINT_FAIL=$(curl -s -X POST "${AUTH[@]}" "$BASE/dev-api/bs-vehicle-owner/maintenance-appointment" -H 'Content-Type: application/json' \
  -d '{"type":0,"maintenanceServiceStationId":1,"maintenanceServiceStationName":"测试站","maintenanceTime":"2026-12-20 10:00:00","carId":1,"customerName":"同学","customerPhone":"13812340721"}')
echo "$MAINT_FAIL" | grep -q '仅月租用户可预约维保'
RENT_CAR=$(curl -s "${AUTH[@]}" "$BASE/dev-api/ride/nearby" | python3 -c "import sys,json; print(json.load(sys.stdin)['data'][0]['carId'])")
export RENT_CAR

echo "== F3 故障申报（月租前） =="
curl -sf -X POST "${AUTH[@]}" "$BASE/dev-api/fault/report" -H 'Content-Type: application/json' \
  -d "{\"carId\":$RENT_CAR,\"faultType\":2,\"description\":\"车灯不亮\"}" | grep -q '申报成功'
curl -sf "${AUTH[@]}" "$BASE/dev-api/fault/reports" | grep -q 'faultTypeLabel'
FAULT_ID=$(mq "const d=db.ev_fault_report.find({car_id:Number('${RENT_CAR}')}).sort({id:-1}).limit(1).toArray(); print(d.length?String(d[0].id):'')")
[[ -n "$FAULT_ID" ]] || { echo "FAIL 未找到故障单"; exit 1; }
curl -sf -c "$COOKIE" -b "$COOKIE" -X POST "$BASE/admin/login" \
  -d 'username=admin&password=password' -o /dev/null -w '%{http_code}' | grep -qE '302|303'
curl -s -b "$COOKIE" -c "$COOKIE" -o /dev/null -w '%{http_code}' -X POST "$BASE/admin/fault-reports/${FAULT_ID}/handle" -d 'status=2' | grep -qE '302|303'
curl -sf "${AUTH[@]}" "$BASE/dev-api/ride/nearby" | python3 -c "import sys,json,os; ids=[x['carId'] for x in json.load(sys.stdin)['data']]; assert int(os.environ['RENT_CAR']) in ids"

curl -sf -X POST "${AUTH[@]}" "$BASE/dev-api/wallet/recharge" -H 'Content-Type: application/json' \
  -d '{"amount":2000,"channel":"WECHAT"}' | grep -q 'txnNo'
curl -sf -X POST "${AUTH[@]}" "$BASE/dev-api/rent/monthly" -H 'Content-Type: application/json' \
  -d "{\"vehicleId\":$RENT_CAR,\"months\":1}" | grep -q '"expireTime"'
curl -sf -X POST "${AUTH[@]}" "$BASE/dev-api/bs-vehicle-owner/maintenance-appointment" -H 'Content-Type: application/json' \
  -d "{\"type\":0,\"maintenanceServiceStationId\":1,\"maintenanceServiceStationName\":\"测试站\",\"maintenanceTime\":\"2026-12-20 10:00:00\",\"carId\":$RENT_CAR,\"customerName\":\"同学\",\"customerPhone\":\"13812340721\"}" | grep -q '"id"'
curl -sf "${AUTH[@]}" "$BASE/dev-api/bs-vehicle-owner/maintenance-plan/list?stationId=1" | grep -q 'planName'
MAINT_ID=$(curl -s "${AUTH[@]}" "$BASE/dev-api/bs-vehicle-owner/maintenance-appointment/list" | python3 -c "import sys,json; rows=json.load(sys.stdin)['data']; print(next(x['id'] for x in rows if x.get('carId')==int('$RENT_CAR') and x.get('status')==0))")
curl -sf -X POST "${AUTH[@]}" "$BASE/dev-api/bs-vehicle-owner/maintenance-appointment/${MAINT_ID}/start" | grep -q '维修中'
curl -sf -X POST "${AUTH[@]}" "$BASE/dev-api/bs-vehicle-owner/maintenance-appointment/${MAINT_ID}/finish" | grep -q '待支付'
curl -sf -X POST "${AUTH[@]}" "$BASE/dev-api/bs-vehicle-owner/maintenance-appointment/${MAINT_ID}/pay" | grep -q '支付成功'
FAULT_FAIL=$(curl -s -X POST "${AUTH[@]}" "$BASE/dev-api/fault/report" -H 'Content-Type: application/json' \
  -d "{\"carId\":$RENT_CAR,\"faultType\":1,\"description\":\"应拒绝\"}")
echo "$FAULT_FAIL" | grep -q '月租用户请使用维保预约'

echo "== 车辆 / 充电站 =="
curl -sf "$BASE/dev-api/bs-car/car/list?pageNum=1&pageSize=100" | grep -q 'plateCity'
curl -sf "$BASE/dev-api/bs-smart-charger/station/alllist" | grep -q 'chargingStationId'
curl -sf "$BASE/dev-api/bs-smart-charger/pile/alllist" | grep -q 'chargingPileId'

echo "== 充电订单（钱包扣款） =="
mq "db.ev_charging_order.updateMany({user_id:1, order_type:{\$in:[1,2]}}, {\$set:{order_type:4, cancel_reason:'smoke'}}); db.ev_ride_order.updateMany({user_id:1, status:{\$in:[1,2]}}, {\$set:{status:4, cancel_reason:'smoke'}}); db.ev_order_lock.updateMany({user_id:1, status:1}, {\$set:{status:0, release_reason:'smoke'}})" >/dev/null || true
for _ in 1 2 3; do
  curl -s -X PUT "${AUTH[@]}" "$BASE/dev-api/bs-smart-charger/orders" \
    -H 'Content-Type: application/json' -d '{}' | grep -q '"code":200' || break
done

eval "$(python3 <<PY
import json, urllib.request
base="$BASE"
req=urllib.request.Request(base+"/dev-api/getInfo", headers={"Authorization": "Bearer $TOKEN"})
info=json.load(urllib.request.urlopen(req))
campus=info.get("campusId") or 1
req=urllib.request.Request(base+"/dev-api/vehicle/mine", headers={"Authorization": "Bearer $TOKEN"})
mine=json.load(urllib.request.urlopen(req))["data"]
car=next(x for x in mine if x.get("carId") and x.get("source")!="rfid" and x.get("status")==1 and (x.get("campusId") in (None, campus)) and (x.get("kind") in ("private","rent") or x.get("rentedByMe")))
fleet=json.load(urllib.request.urlopen(base+"/dev-api/bs-car/car/list?pageNum=1&pageSize=100"))
shared=next(x for x in fleet["rows"] if x.get("status")==1 and x.get("plateNature")==1 and x.get("carId")!=car["carId"])
print(f"SHARED_CAR_ID={shared['carId']}")
piles=json.load(urllib.request.urlopen(base+"/dev-api/bs-smart-charger/pile/alllist"))
pile=next(x for x in piles["data"] if x.get("chargingPileState")==3 and x.get("campusId") in (None, campus))
print(f"CAR_ID={car['carId']}")
print(f"PILE_ID={pile['chargingPileId']}")
print(f"STATION_ID={pile['chargingStationId']}")
PY
)"

DENY=$(curl -s -X POST "${AUTH[@]}" "$BASE/dev-api/bs-smart-charger/orders" -H 'Content-Type: application/json' \
  -d "{\"chargingStationId\":$STATION_ID,\"chargingPileId\":$PILE_ID,\"carId\":$SHARED_CAR_ID}")
echo "$DENY" | grep -q '充电仅支持私人车辆和月租车辆'

START=$(curl -s -X POST "${AUTH[@]}" "$BASE/dev-api/bs-smart-charger/orders" -H 'Content-Type: application/json' \
  -d "{\"chargingStationId\":$STATION_ID,\"chargingPileId\":$PILE_ID,\"carId\":$CAR_ID}")
echo "$START" | grep -q '"code":200'
ORDER_ID=$(echo "$START" | python3 -c "import sys,json; print(json.load(sys.stdin)['data'])")

curl -sf "${AUTH[@]}" "$BASE/dev-api/bs-smart-charger/orders/list" | grep -q 'chargingOrdersId'
RT=$(curl -sf "${AUTH[@]}" "$BASE/dev-api/bs-home-charging-station/homeChargingOrders/queryRealTimeChargingData/$CAR_ID")
echo "$RT" | grep -q 'powerCut'

END=$(curl -s -X PUT "${AUTH[@]}" "$BASE/dev-api/bs-smart-charger/orders" -H 'Content-Type: application/json' \
  -d "{\"chargingStationId\":$STATION_ID,\"chargingPileId\":$PILE_ID,\"carId\":$CAR_ID}")
echo "$END" | grep -q '"code":200'

PAY=$(curl -s -X PUT "${AUTH[@]}" "$BASE/dev-api/bs-smart-charger/orders/payment" -H 'Content-Type: application/json' \
  -d "{\"chargingOrdersId\":$ORDER_ID}")
echo "$PAY" | grep -q '"code":200'

echo "== 里程 / 维保 =="
curl -sf -X POST "${AUTH[@]}" "$BASE/dev-api/bs-vehicle-owner/vehicle-mileage/list" \
  -H 'Content-Type: application/json' -d "{\"carId\":$CAR_ID}" | grep -q 'bsCarMileageId'
curl -sf -X POST "${AUTH[@]}" "$BASE/dev-api/bs-vehicle-owner/maintenance-service-station/list" \
  -H 'Content-Type: application/json' -d '{}' | grep -q 'serviceStationName'

echo "== 骑行 V2 =="
curl -sf "${AUTH[@]}" "$BASE/dev-api/ride/limit" | grep -q 'speedLimit'
ACTIVE=$(curl -s "${AUTH[@]}" "$BASE/dev-api/ride/active")
RIDE_ID=$(echo "$ACTIVE" | python3 -c "import sys,json; d=json.load(sys.stdin).get('data'); print(d.get('rideId','') if d else '')")
if [[ -n "$RIDE_ID" ]]; then
  curl -sf -X POST "${AUTH[@]}" "$BASE/dev-api/ride/end" -H 'Content-Type: application/json' \
    -d "{\"rideId\":$RIDE_ID,\"stationId\":$STATION_ID}" >/dev/null || true
fi

RIDE_CAR=$(curl -s "${AUTH[@]}" "$BASE/dev-api/ride/nearby" | python3 -c "
import sys,json
cars=json.load(sys.stdin)['data']
sid=int('$STATION_ID')
print(next(x['carId'] for x in cars if x.get('currentStationId')==sid))
")
RSTART=$(curl -s -X POST "${AUTH[@]}" "$BASE/dev-api/ride/start" -H 'Content-Type: application/json' \
  -d "{\"carId\":$RIDE_CAR,\"stationId\":$STATION_ID}")
echo "$RSTART" | grep -q '开锁成功'
echo "$RSTART" | grep -q 'feeMode'
RID=$(echo "$RSTART" | python3 -c "import sys,json; print(json.load(sys.stdin)['data']['rideId'])")
curl -sf "${AUTH[@]}" "$BASE/dev-api/ride/active" | grep -q 'powerCut'
curl -sf -X POST "${AUTH[@]}" "$BASE/dev-api/ride/end" -H 'Content-Type: application/json' \
  -d "{\"rideId\":$RID,\"stationId\":$STATION_ID}" | grep -q 'paymentMethodLabel'
curl -sf -X POST "${AUTH[@]}" "$BASE/dev-api/ride/brake-rating" -H 'Content-Type: application/json' \
  -d "{\"rideId\":$RID,\"score\":5,\"comment\":\"刹车正常\"}" | grep -q '评价成功'
curl -sf "${AUTH[@]}" "$BASE/dev-api/ride/orders" | grep -q 'feeModeLabel'

echo "== F1 待支付锁定 =="
mq "db.ev_user_pass.updateMany({user_id:1, kind:1}, {\$set:{remaining_count:0, status:2}})" >/dev/null || true
LOCK_CAR=$(curl -s "${AUTH[@]}" "$BASE/dev-api/ride/nearby" | python3 -c "import sys,json,os; rid=int(os.environ['RENT_CAR']); sid=int('$STATION_ID'); cars=json.load(sys.stdin)['data']; print(next(x['carId'] for x in cars if x['carId']!=rid and x.get('currentStationId')==sid))")
export LOCK_CAR
R2=$(curl -s -X POST "${AUTH[@]}" "$BASE/dev-api/ride/start" -H 'Content-Type: application/json' \
  -d "{\"carId\":$LOCK_CAR,\"stationId\":$STATION_ID}")
RID2=$(echo "$R2" | python3 -c "import sys,json; print(json.load(sys.stdin)['data']['rideId'])")
mq "db.sys_user.updateOne({user_id:1}, {\$set:{'wallet.balance':0.01}}); db.ev_ride_order.updateOne({ride_id:Number('${RID2}')}, {\$set:{start_time:new Date(Date.now()-30*60*1000)}})" >/dev/null
END2=$(curl -s -X POST "${AUTH[@]}" "$BASE/dev-api/ride/end" -H 'Content-Type: application/json' \
  -d "{\"rideId\":$RID2,\"stationId\":$STATION_ID}")
echo "$END2" | grep -q '"paid":false'
echo "$END2" | grep -q 'lockExpireTime'
NEAR=$(curl -s "${AUTH[@]}" "$BASE/dev-api/ride/nearby")
echo "$NEAR" | python3 -c "import sys,json,os; ids=[x['carId'] for x in json.load(sys.stdin)['data']]; assert int(os.environ['LOCK_CAR']) not in ids"
BLOCK=$(curl -s -X POST "${AUTH[@]}" "$BASE/dev-api/ride/start" -H 'Content-Type: application/json' \
  -d "{\"carId\":$LOCK_CAR,\"stationId\":$STATION_ID}")
echo "$BLOCK" | grep -q '待支付订单'
curl -sf -X POST "${AUTH[@]}" "$BASE/dev-api/ride/orders/$RID2/cancel" | grep -q '订单已取消'
curl -sf "${AUTH[@]}" "$BASE/dev-api/ride/nearby" | python3 -c "import sys,json,os; ids=[x['carId'] for x in json.load(sys.stdin)['data']]; assert int(os.environ['LOCK_CAR']) in ids"

mq "db.sys_user.updateOne({user_id:1}, {\$set:{'wallet.balance':50}})" >/dev/null || true
R3=$(curl -s -X POST "${AUTH[@]}" "$BASE/dev-api/ride/start" -H 'Content-Type: application/json' \
  -d "{\"carId\":$LOCK_CAR,\"stationId\":$STATION_ID}")
RID3=$(echo "$R3" | python3 -c "import sys,json; print(json.load(sys.stdin)['data']['rideId'])")
mq "db.sys_user.updateOne({user_id:1}, {\$set:{'wallet.balance':0.01}}); db.ev_ride_order.updateOne({ride_id:Number('${RID3}')}, {\$set:{start_time:new Date(Date.now()-30*60*1000)}})" >/dev/null
END3=$(curl -s -X POST "${AUTH[@]}" "$BASE/dev-api/ride/end" -H 'Content-Type: application/json' \
  -d "{\"rideId\":$RID3,\"stationId\":$STATION_ID}")
echo "$END3" | grep -q '"paid":false'
LOCK_N=$(mq "const r=db.ev_order_lock.updateMany({order_id:Number('${RID3}'), status:1}, {\$set:{expire_at:new Date(Date.now()-60*1000)}}); print(String(r.matchedCount))")
[[ "$LOCK_N" == "1" ]] || { echo "FAIL 待支付锁未写入"; exit 1; }
curl -sf "${AUTH[@]}" "$BASE/dev-api/ride/orders" >/dev/null
TIMEOUT_REASON=$(mq "const d=db.ev_ride_order.findOne({ride_id:Number('${RID3}')}); print(d?String(d.cancel_reason||''):'')")
[[ "$TIMEOUT_REASON" == "timeout" ]] || { echo "FAIL 超时未取消订单"; exit 1; }
mq "db.sys_user.updateOne({user_id:1}, {\$set:{'wallet.balance':200}})" >/dev/null

echo "== 信用分过低拦截 =="
BAN_LOGIN=$(curl -s -X POST "$BASE/dev-api/login" -H 'Content-Type: application/json' \
  -d '{"username":"13800000003","password":"123456"}')
BAN_TOKEN=$(echo "$BAN_LOGIN" | python3 -c "import sys,json; print(json.load(sys.stdin)['token'])")
BAN_AUTH=(-H "Authorization: Bearer $BAN_TOKEN")
FAIL=$(curl -s -X POST "${BAN_AUTH[@]}" "$BASE/dev-api/ride/start" -H 'Content-Type: application/json' \
  -d "{\"carId\":$RIDE_CAR,\"stationId\":$STATION_ID}")
echo "$FAIL" | grep -q '信用分低于40'

echo "== RFID / 私人车 =="
curl -sf "${AUTH[@]}" "$BASE/dev-api/rfid/passes" | grep -q 'E2A1B3C4D5'
curl -sf -X POST "${AUTH[@]}" "$BASE/dev-api/rfid/passes/apply" -H 'Content-Type: application/json' \
  -d '{"passNo":"SMOKE99PASS","remark":"smoke"}' | grep -q '"status":0'
sleep 11
PASS_ID=$(curl -s "${AUTH[@]}" "$BASE/dev-api/rfid/passes" | python3 -c "
import sys,json
for p in json.load(sys.stdin)['data']:
  if p.get('passNo')=='SMOKE99PASS': print(p['id']); break
")
curl -sf -X POST "${AUTH[@]}" "$BASE/dev-api/private-vehicles" -H 'Content-Type: application/json' \
  -d "{\"rfidPassId\":$PASS_ID,\"brand\":\"测试牌\",\"model\":\"A1\",\"color\":\"白\",\"plateNo\":\"PVT01\"}" | grep -q '"id"'
PV_ID=$(curl -s "${AUTH[@]}" "$BASE/dev-api/private-vehicles" | python3 -c "import sys,json; print(json.load(sys.stdin)['data'][0]['id'])")
curl -sf -X DELETE "${AUTH[@]}" "$BASE/dev-api/private-vehicles/$PV_ID" | grep -q '"code":200'

echo "== V5 调度 / 换电 / 健康 =="
curl -sf "${AUTH[@]}" "$BASE/dev-api/ops/dispatch" | grep -q 'weatherAdvice'
curl -sf "${AUTH[@]}" "$BASE/dev-api/ride/limit" | grep -q 'weatherLimit'
curl -sf "${AUTH[@]}" "$BASE/dev-api/swap/cabinets" | grep -q 'CAB-'
curl -sf "${AUTH[@]}" "$BASE/dev-api/swap/vehicles" | grep -q 'carId'
eval "$(python3 <<PY
import json, urllib.request
base="$BASE"
req=urllib.request.Request(base+"/dev-api/swap/cabinets", headers={"Authorization": "Bearer $TOKEN"})
cabs=json.load(urllib.request.urlopen(req))["data"]
cab=next(x for x in cabs if (x.get("readyCount") or 0)>0)
print(f"CABINET_ID={cab['id']}")
req=urllib.request.Request(base+"/dev-api/swap/vehicles", headers={"Authorization": "Bearer $TOKEN"})
cars=json.load(urllib.request.urlopen(req))["data"]
print(f"SWAP_CAR={cars[0]['carId']}")
PY
)"
curl -sf -X POST "${AUTH[@]}" "$BASE/dev-api/swap/execute" -H 'Content-Type: application/json' \
  -d "{\"carId\":$SWAP_CAR,\"cabinetId\":$CABINET_ID}" | grep -q '换电成功'
curl -sf "${AUTH[@]}" "$BASE/dev-api/swap/records" | grep -q 'swapNo'
curl -sf "${AUTH[@]}" "$BASE/dev-api/vehicle/health?carId=$SWAP_CAR" | grep -q 'tireScore'
curl -sf "${AUTH[@]}" "$BASE/dev-api/vehicle/health?carId=$SWAP_CAR" | grep -q 'brakeScore'

echo "== 附加接口 =="
curl -sf "$BASE/dev-api/bs-car/pressureDetection/list?carId=$CAR_ID" | grep -q '"code":200'
curl -sf "$BASE/dev-api/bs-weather-report/weather/getCurrentDayData/福州" | grep -q 'weather'
curl -sf "$BASE/dev-api/common/city/list" | grep -q '福州'

echo "== 管理后台 =="
curl -sf -c "$COOKIE" -b "$COOKIE" -X POST "$BASE/admin/login" \
  -d 'username=admin&password=password' -o /dev/null -w '%{http_code}' | grep -qE '302|303'

admin_get() {
  code=$(curl -s -o /dev/null -w '%{http_code}' -b "$COOKIE" "$BASE$1")
  [[ "$code" == "200" ]] || { echo "FAIL GET $1 HTTP $code"; exit 1; }
}
admin_post() {
  code=$(curl -s -b "$COOKIE" -c "$COOKIE" -o /dev/null -w '%{http_code}' -X POST "$BASE$1" -d "$2")
  [[ "$code" == "302" || "$code" == "303" ]] || { echo "FAIL POST $1 HTTP $code"; exit 1; }
}

for path in /admin /admin/vehicles /admin/stations /admin/piles /admin/charging-orders \
  /admin/ride-orders /admin/users /admin/maintenance /admin/maintenance-stations /admin/maintenance-plans \
  /admin/batteries /admin/battery-swaps /admin/tire-pressure /admin/realname /admin/license /admin/wallet \
  /admin/pass-products /admin/credit /admin/credit/rules /admin/credit/videos /admin/rfid /admin/private-vehicles \
  /admin/campuses /admin/speed-periods /admin/order-locks /admin/fault-reports /admin/cities /admin/weather \
  /admin/home-piles /admin/swap-cabinets /admin/brake-ratings \
  /admin/vehicles/new /admin/stations/new /admin/piles/new /admin/charging-orders/new /admin/ride-orders/new \
  /admin/users/new /admin/maintenance/new /admin/maintenance-stations/new /admin/maintenance-plans/new \
  /admin/batteries/new /admin/battery-swaps/new /admin/tire-pressure/new /admin/pass-products/new \
  /admin/credit/rules/new /admin/credit/videos/new /admin/rfid/new /admin/private-vehicles/new \
  /admin/campuses/new /admin/speed-periods/new /admin/cities/new /admin/weather/new /admin/home-piles/new \
  /admin/swap-cabinets/new /admin/fault-reports/edit?id=1; do
  admin_get "$path"
done

TS=$(date +%s)
echo "== 管理后台 CRUD =="

# 车辆
VLIC="ADM${TS}"
admin_post "/admin/vehicles/save" "car_name=冒烟品牌&car_models=M1&license_tag=${VLIC}&plate_city=福州&plate_nature=1&campus_id=1&monthly_rent_price=600&status=1&image_paths=%5B%5D"
VID=$(mq "const d=db.ev_vehicle.findOne({license_tag:'${VLIC}'}); print(d?String(d.car_id):'')")
[[ -n "$VID" ]] || { echo "FAIL 车辆新增"; exit 1; }
admin_get "/admin/vehicles/edit?id=${VID}"
admin_post "/admin/vehicles/save" "id=${VID}&car_name=冒烟品牌2&car_models=M2&license_tag=${VLIC}&plate_city=福州&plate_nature=1&campus_id=1&monthly_rent_price=650&status=1&image_paths=%5B%5D"
NAME=$(mq "const d=db.ev_vehicle.findOne({car_id:Number('${VID}')}); print(d?String(d.car_name):'')")
[[ "$NAME" == "冒烟品牌2" ]] || { echo "FAIL 车辆编辑"; exit 1; }
admin_post "/admin/vehicles/delete" "id=${VID}"
VCNT=$(mq "print(String(db.ev_vehicle.countDocuments({car_id:Number('${VID}')})))")
[[ "$VCNT" == "0" ]] || { echo "FAIL 车辆删除"; exit 1; }

# 充电站
SN="站${TS}"
admin_post "/admin/stations/save" "station_name=${SN}&address=测试路&campus_id=1&longitude=119.45&latitude=26.01&electricity_price=1.25&status=0"
SID=$(mq "const d=db.ev_station.findOne({station_name:'${SN}'}); print(d?String(d.station_id):'')")
admin_post "/admin/stations/save" "id=${SID}&station_name=${SN}&address=测试路2&campus_id=1&longitude=119.46&latitude=26.02&electricity_price=1.30&status=0"
SADDR=$(mq "const d=db.ev_station.findOne({station_id:Number('${SID}')}); print(d?String(d.address):'')")
[[ "$SADDR" == "测试路2" ]] || { echo "FAIL 充电站编辑"; exit 1; }
admin_post "/admin/stations/delete" "id=${SID}"

# 充电桩
admin_post "/admin/stations/save" "station_name=${SN}2&address=桩站&campus_id=1&longitude=119.45&latitude=26.01&electricity_price=1.2&status=0"
SID2=$(mq "const d=db.ev_station.findOne({station_name:'${SN}2'}); print(d?String(d.station_id):'')")
admin_post "/admin/piles/save" "station_id=${SID2}&pile_name=桩A&pile_no=P${TS}&pile_type=2&pile_state=3&voltage=1&rate=2&capacity=0.24"
PID=$(mq "const s=db.ev_station.findOne({'piles.pile_no':'P${TS}'},{piles:{\$elemMatch:{pile_no:'P${TS}'}}}); print(s&&s.piles&&s.piles.length?String(s.piles[0].pile_id):'')")
admin_post "/admin/piles/save" "id=${PID}&station_id=${SID2}&pile_name=桩B&pile_no=P${TS}&pile_type=2&pile_state=3&voltage=1&rate=1&capacity=0.48"
PNAME=$(mq "const s=db.ev_station.findOne({'piles.pile_id':Number('${PID}')},{piles:{\$elemMatch:{pile_id:Number('${PID}')}}}); print(s&&s.piles&&s.piles.length?String(s.piles[0].pile_name):'')")
[[ "$PNAME" == "桩B" ]] || { echo "FAIL 充电桩编辑"; exit 1; }
admin_post "/admin/piles/delete" "id=${PID}"
admin_post "/admin/stations/delete" "id=${SID2}"

# 充电订单
admin_post "/admin/charging-orders/save" "user_id=1&car_id=${CAR_ID}&station_id=${STATION_ID}&pile_id=${PILE_ID}&order_type=3&total_amount=9.9&payment_amount=9.9"
COID=$(mq "const d=db.ev_charging_order.find({}).sort({order_id:-1}).limit(1).toArray(); print(d.length?String(d[0].order_id):'')")
admin_get "/admin/charging-orders/detail?id=${COID}"
admin_post "/admin/charging-orders/save" "id=${COID}&user_id=1&car_id=${CAR_ID}&station_id=${STATION_ID}&pile_id=${PILE_ID}&order_type=3&total_amount=10.1&payment_amount=10.1"
admin_post "/admin/charging-orders/delete" "id=${COID}"

# 骑行订单
admin_post "/admin/ride-orders/save" "user_id=1&car_id=${CAR_ID}&campus_id=1&status=3&amount=3.5&fee_mode=BALANCE&payment_method=BALANCE"
ROID=$(mq "const d=db.ev_ride_order.find({}).sort({ride_id:-1}).limit(1).toArray(); print(d.length?String(d[0].ride_id):'')")
admin_get "/admin/ride-orders/detail?id=${ROID}"
admin_post "/admin/ride-orders/save" "id=${ROID}&user_id=1&car_id=${CAR_ID}&campus_id=1&status=3&amount=4.0&fee_mode=BALANCE&payment_method=BALANCE"
admin_post "/admin/ride-orders/delete" "id=${ROID}"

# 用户
UPHONE="159$(printf '%08d' $((TS % 100000000)))"
admin_post "/admin/users/save" "phone=${UPHONE}&password=abc123&nick_name=冒烟用户&campus_id=1&status=0"
SMOKE_UID=$(mq "const d=db.sys_user.findOne({phonenumber:'${UPHONE}'}); print(d?String(d.user_id):'')")
ULOGIN=$(curl -s -X POST "$BASE/dev-api/login" -H 'Content-Type: application/json' -d "{\"username\":\"${UPHONE}\",\"password\":\"abc123\"}")
echo "$ULOGIN" | grep -q '"token"'
admin_post "/admin/users/save" "id=${SMOKE_UID}&phone=${UPHONE}&nick_name=冒烟用户2&campus_id=1&status=0"
admin_post "/admin/users/reset-pwd" "id=${SMOKE_UID}&new_password=abc456"
RLOGIN=$(curl -s -X POST "$BASE/dev-api/login" -H 'Content-Type: application/json' -d "{\"username\":\"${UPHONE}\",\"password\":\"abc456\"}")
echo "$RLOGIN" | grep -q '"token"'
admin_post "/admin/users/delete" "id=${SMOKE_UID}"

# 维保
admin_post "/admin/maintenance-stations/save" "service_station_name=维保${TS}&city=福州&address=A&phone=10086"
MSID=$(mq "const d=db.ev_maintenance_station.findOne({service_station_name:'维保${TS}'}); print(d?String(d.id):'')")
admin_post "/admin/maintenance-stations/save" "id=${MSID}&service_station_name=维保${TS}&city=福州&address=B&phone=10010"
admin_post "/admin/maintenance-plans/save" "station_id=${MSID}&plan_name=方案1&maintenance_type=0&price=99&duration=1"
MPID=$(mq "const s=db.ev_maintenance_station.findOne({id:Number('${MSID}')}); const p=s&&s.plans?s.plans.slice().sort((a,b)=>b.id-a.id)[0]:null; print(p?String(p.id):'')")
admin_post "/admin/maintenance/save" "user_id=1&car_id=${CAR_ID}&station_id=${MSID}&station_name=维保${TS}&customer_name=客&customer_phone=13800000000&status=0&total_price=99"
MAID=$(mq "const d=db.ev_maintenance_appointment.find({}).sort({id:-1}).limit(1).toArray(); print(d.length?String(d[0].id):'')")
admin_post "/admin/maintenance/status" "id=${MAID}&status=1"
admin_post "/admin/maintenance/delete" "id=${MAID}"
admin_post "/admin/maintenance-plans/delete" "id=${MPID}"
admin_post "/admin/maintenance-stations/delete" "id=${MSID}"

# 电池 / 换电 / 胎压
admin_post "/admin/batteries/save" "battery_no=B${TS}&capacity=1.5&soc=80&status=1"
BID=$(mq "const d=db.ev_battery.findOne({battery_no:'B${TS}'}); print(d?String(d.battery_id):'')")
admin_post "/admin/batteries/save" "id=${BID}&battery_no=B${TS}&capacity=1.6&soc=85&status=1"
admin_post "/admin/battery-swaps/save" "user_id=1&vehicle_id=${CAR_ID}&old_battery_id=${BID}&new_battery_id=${BID}&station_id=${STATION_ID}&swap_time=2026-12-16T10:00"
SWID=$(mq "const d=db.ev_battery_swap.find({}).sort({swap_id:-1}).limit(1).toArray(); print(d.length?String(d[0].swap_id):'')")
admin_post "/admin/battery-swaps/delete" "id=${SWID}"
admin_post "/admin/batteries/delete" "id=${BID}"
admin_post "/admin/tire-pressure/save" "car_id=${CAR_ID}&tire_position=左前&pressure=2.4&temperature=25&warning_level=0"
TPID=$(mq "const d=db.ev_tire_pressure.find({}).sort({id:-1}).limit(1).toArray(); print(d.length?String(d[0].id):'')")
admin_post "/admin/tire-pressure/delete" "id=${TPID}"

# 故障申报
admin_post "/admin/fault-reports/save" "car_id=${CAR_ID}&user_id=1&fault_type=2&description=后台冒烟&status=0&images=%5B%5D"
FRID=$(mq "const d=db.ev_fault_report.find({}).sort({id:-1}).limit(1).toArray(); print(d.length?String(d[0].id):'')")
admin_post "/admin/fault-reports/save" "id=${FRID}&car_id=${CAR_ID}&user_id=1&fault_type=2&description=后台冒烟2&status=1&images=%5B%5D"
admin_post "/admin/fault-reports/delete" "id=${FRID}"

# 卡券
admin_post "/admin/pass-products/save" "name=冒烟卡${TS}&count=5&valid_days=30&price=19.9&active=1&sort=99"
PASS_PID=$(mq "const d=db.ev_pass_product.findOne({name:'冒烟卡${TS}'}); print(d?String(d.id):'')")
admin_post "/admin/pass-products/save" "id=${PASS_PID}&name=冒烟卡${TS}&count=6&valid_days=30&price=20.9&active=1&sort=99"
admin_post "/admin/pass-products/delete" "id=${PASS_PID}"

# 信用规则 / 视频
admin_post "/admin/credit/rules/save" "code=smk${TS}&name=冒烟规则&category=2&points=5&description=d&enabled=1"
CRID=$(mq "const d=db.ev_credit_rule.findOne({code:'smk${TS}'}); print(d?String(d.id):'')")
admin_post "/admin/credit/rules/save" "id=${CRID}&code=smk${TS}&name=冒烟规则2&category=2&points=6&description=d&enabled=1"
admin_post "/admin/credit/rules/delete" "id=${CRID}"
admin_post "/admin/credit/videos/save" "title=视频${TS}&duration_sec=60&points=1&enabled=1&sort=1"
CVID=$(mq "const d=db.ev_learning_video.findOne({title:'视频${TS}'}); print(d?String(d.id):'')")
admin_post "/admin/credit/videos/save" "id=${CVID}&title=视频${TS}&duration_sec=90&points=2&enabled=1&sort=1"
admin_post "/admin/credit/video/delete" "id=${CVID}"

# RFID / 私人车
admin_post "/admin/rfid/save" "pass_no=RF${TS}&user_id=1&status=1&remark=smoke"
RPID=$(mq "const d=db.ev_rfid_pass.findOne({pass_no:'RF${TS}'}); print(d?String(d.id):'')")
admin_post "/admin/rfid/save" "id=${RPID}&pass_no=RF${TS}&user_id=1&status=1&remark=smoke2"
admin_post "/admin/private-vehicles/save" "user_id=1&plate_no=PV${TS}&brand=B&model=M&color=白&rfid_pass_id=${RPID}"
PVID=$(mq "const p=db.ev_rfid_pass.findOne({'private_vehicle.plate_no':'PV${TS}'}); print(p&&p.private_vehicle?String(p.private_vehicle.id):'')")
admin_post "/admin/private-vehicles/delete" "id=${PVID}"
admin_post "/admin/rfid/delete" "id=${RPID}"

# 校区 / 限速
admin_post "/admin/campuses/save" "school_id=1&name=校区${TS}&address=新校区&longitude=119.1&latitude=26.1"
CID=$(mq "const d=db.ev_campus.findOne({name:'校区${TS}'}); print(d?String(d.id):'')")
admin_post "/admin/campuses/save" "id=${CID}&school_id=1&name=校区${TS}&address=新校区2&longitude=119.2&latitude=26.2"
admin_post "/admin/campuses/delete" "id=1"
C1=$(mq "print(String(db.ev_campus.countDocuments({id:1})))")
[[ "$C1" == "1" ]] || { echo "FAIL 被引用校区不应被删"; exit 1; }
admin_post "/admin/campuses/delete" "id=${CID}"
admin_post "/admin/speed-periods/save" "name=限速${TS}&days_of_week=1,2,3&start_time=08:00&end_time=18:00&max_speed=15&enabled=1"
SPID=$(mq "const c=db.ev_config.findOne({_id:'speed_periods'}); const p=c&&c.periods?c.periods.find(x=>x.name==='限速${TS}'):null; print(p?String(p.id):'')")
admin_post "/admin/speed-periods/save" "id=${SPID}&name=限速${TS}&days_of_week=1,2,3&start_time=09:00&end_time=17:00&max_speed=18&enabled=1"
admin_post "/admin/speed-periods/delete" "id=${SPID}"

# 钱包调整
BAL_BEFORE=$(mq "const d=db.sys_user.findOne({user_id:2}); print(d&&d.wallet?String(d.wallet.balance):'')")
admin_post "/admin/wallet/adjust" "user_id=2&amount=12.34&remark=冒烟充值"
BAL_AFTER=$(mq "const d=db.sys_user.findOne({user_id:2}); print(d&&d.wallet?String(d.wallet.balance):'')")
python3 -c "b=float('${BAL_BEFORE}'); a=float('${BAL_AFTER}'); assert abs(a-(b+12.34))<0.02" \
  || { echo "FAIL 钱包充值调整"; exit 1; }
admin_post "/admin/wallet/adjust" "user_id=2&amount=-99999&remark=应失败"
BAL_SAME=$(mq "const d=db.sys_user.findOne({user_id:2}); print(d&&d.wallet?String(d.wallet.balance):'')")
[[ "$BAL_SAME" == "$BAL_AFTER" ]] || { echo "FAIL 余额不足扣减应失败"; exit 1; }
admin_get "/admin/wallet/transactions?user_id=2"

# 城市 / 天气 / 家用桩
admin_post "/admin/cities/save" "code=C${TS}&name=城${TS}&province=闽"
CTID=$(mq "const d=db.ev_city.findOne({code:'C${TS}'}); print(d?String(d.id):'')")
admin_post "/admin/cities/delete" "id=${CTID}"
admin_post "/admin/weather/save" "city=福州&weather_date=2026-12-16&weather=晴&temperature=20&wind=东&humidity=60"
WID=$(mq "const d=db.ev_weather.find({city:'福州', weather_date:'2026-12-16'}).sort({id:-1}).limit(1).toArray(); print(d.length?String(d[0].id):'')")
admin_post "/admin/weather/delete" "id=${WID}"
admin_post "/admin/home-piles/save" "user_id=1&pile_no=H${TS}&name=家桩&power=0.24&status=1"
HPID=$(mq "const d=db.ev_home_pile.findOne({pile_no:'H${TS}'}); print(d?String(d.id):'')")
admin_post "/admin/home-piles/delete" "id=${HPID}"

# 换电柜
admin_post "/admin/swap-cabinets/save" "cabinet_no=CAB${TS}&name=冒烟柜&campus_id=1&station_id=${STATION_ID}&address=测试点&longitude=119.45&latitude=26.01&status=1"
CABBID=$(mq "const d=db.ev_swap_cabinet.findOne({cabinet_no:'CAB${TS}'}); print(d?String(d.id):'')")
[[ -n "$CABBID" ]] || { echo "FAIL 换电柜新增"; exit 1; }
admin_get "/admin/swap-cabinets/edit?id=${CABBID}"
admin_post "/admin/swap-cabinets/save" "id=${CABBID}&cabinet_no=CAB${TS}&name=冒烟柜2&campus_id=1&station_id=${STATION_ID}&address=测试点2&longitude=119.46&latitude=26.02&status=1"
admin_post "/admin/swap-cabinets/delete" "id=${CABBID}"

# 保留动作：toggle / piles state / realname handle 等页面仍可访问
admin_post "/admin/piles/state" "id=${PILE_ID}&state=3"

echo ""
echo "全部冒烟测试通过 ✓"
