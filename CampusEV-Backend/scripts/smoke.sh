#!/usr/bin/env bash
set -euo pipefail
export PATH="${HOME}/tools/go/bin:${PATH}"
export GOPROXY="https://goproxy.cn,direct"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
BASE="http://127.0.0.1:8088"
COOKIE="$(mktemp)"
MYSQL_OPTS=(-h127.0.0.1 -P3306 -uev_app -pEvApp@2026)

cleanup() {
  if [[ -n "${SERVER_PID:-}" ]] && kill -0 "$SERVER_PID" 2>/dev/null; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -f "$COOKIE"
}
trap cleanup EXIT

echo "== 重置数据库 campus_ev =="
mysql "${MYSQL_OPTS[@]}" -e "DROP DATABASE IF EXISTS campus_ev; CREATE DATABASE campus_ev CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;"

echo "== 启动服务 =="
go build -o /tmp/campus-ev-server ./cmd/server
/tmp/campus-ev-server &
SERVER_PID=$!
for i in {1..40}; do
  if curl -sf "$BASE/healthz" >/dev/null; then break; fi
  sleep 0.3
done
curl -sf "$BASE/healthz" | grep -q '"code":200'

PHONE="13812340721"
PASS="123456"

echo "== 认证 =="
CAP=$(curl -sG "$BASE/dev-api/sms/captcha" --data-urlencode "phoneNumber=$PHONE")
echo "$CAP" | grep -q '"code":200'
CODE=$(echo "$CAP" | python3 -c "import sys,json; print(json.load(sys.stdin)['data'])")
LOGIN=$(curl -s -X POST "$BASE/dev-api/sms/login" -H 'Content-Type: application/json' \
  -d "{\"mobile\":\"$PHONE\",\"smsCode\":\"$CODE\"}")
TOKEN=$(echo "$LOGIN" | python3 -c "import sys,json; print(json.load(sys.stdin)['token'])")
AUTH=(-H "Authorization: Bearer $TOKEN")

curl -sf "${AUTH[@]}" "$BASE/dev-api/getInfo" | grep -q '"creditScore"'
curl -sf "${AUTH[@]}" "$BASE/dev-api/getInfo" | grep -q '"balance"'

echo "== 校区 / 学校 =="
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

echo "== 车辆 / 充电站 =="
curl -sf "$BASE/dev-api/bs-car/car/list?pageNum=1&pageSize=100" | grep -q 'plateCity'
curl -sf "$BASE/dev-api/bs-smart-charger/station/alllist" | grep -q 'chargingStationId'
curl -sf "$BASE/dev-api/bs-smart-charger/pile/alllist" | grep -q 'chargingPileId'

echo "== 充电订单（钱包扣款） =="
for _ in 1 2 3; do
  curl -s -X PUT "${AUTH[@]}" "$BASE/dev-api/bs-smart-charger/orders" \
    -H 'Content-Type: application/json' -d '{}' | grep -q '"code":200' || break
done

eval "$(python3 <<PY
import json, urllib.request
base="$BASE"
req=urllib.request.Request(base+"/dev-api/bs-car/car/list?pageNum=1&pageSize=100")
cars=json.load(urllib.request.urlopen(req))
car=next(x for x in cars["rows"] if x.get("status")==1 and x.get("plateNature")==1 and x.get("campusId")==1)
piles=json.load(urllib.request.urlopen(base+"/dev-api/bs-smart-charger/pile/alllist"))
pile=next(x for x in piles["data"] if x.get("chargingPileState")==3)
print(f"CAR_ID={car['carId']}")
print(f"PILE_ID={pile['chargingPileId']}")
print(f"STATION_ID={pile['chargingStationId']}")
PY
)"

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
print(next(x['carId'] for x in cars))
")
RSTART=$(curl -s -X POST "${AUTH[@]}" "$BASE/dev-api/ride/start" -H 'Content-Type: application/json' \
  -d "{\"carId\":$RIDE_CAR,\"stationId\":$STATION_ID}")
echo "$RSTART" | grep -q '开锁成功'
echo "$RSTART" | grep -q 'feeMode'
RID=$(echo "$RSTART" | python3 -c "import sys,json; print(json.load(sys.stdin)['data']['rideId'])")
curl -sf "${AUTH[@]}" "$BASE/dev-api/ride/active" | grep -q 'powerCut'
curl -sf -X POST "${AUTH[@]}" "$BASE/dev-api/ride/end" -H 'Content-Type: application/json' \
  -d "{\"rideId\":$RID,\"stationId\":$STATION_ID}" | grep -q 'paymentMethodLabel'
curl -sf "${AUTH[@]}" "$BASE/dev-api/ride/orders" | grep -q 'feeModeLabel'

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

echo "== 附加接口 =="
curl -sf "$BASE/dev-api/bs-car/pressureDetection/list?carId=$CAR_ID" | grep -q '"code":200'
curl -sf "$BASE/dev-api/bs-weather-report/weather/getCurrentDayData/福州" | grep -q 'weather'
curl -sf "$BASE/dev-api/common/city/list" | grep -q '福州'

echo "== 管理后台 =="
curl -sf -c "$COOKIE" -b "$COOKIE" -X POST "$BASE/admin/login" \
  -d 'username=admin&password=admin123' -o /dev/null -w '%{http_code}' | grep -qE '302|303'
for path in /admin /admin/vehicles /admin/stations /admin/piles /admin/charging-orders \
  /admin/ride-orders /admin/users /admin/maintenance /admin/batteries /admin/tire-pressure \
  /admin/realname /admin/license /admin/wallet /admin/pass-products /admin/credit /admin/rfid \
  /admin/campuses /admin/speed-periods; do
  code=$(curl -s -o /dev/null -w '%{http_code}' -b "$COOKIE" "$BASE$path")
  [[ "$code" == "200" ]] || { echo "FAIL $path HTTP $code"; exit 1; }
done

echo ""
echo "全部冒烟测试通过 ✓"