// 课程库检测：文档数量、校验器、唯一索引、explain。
// 违规写入使用独立集合名之外的临时文档，并在失败后确认没有落库。

const dbName = "campus_ev";
const cdb = db.getSiblingDB(dbName);
const business = [
  "ev_school", "ev_campus", "sys_user", "ev_admin", "ev_station", "ev_pile", "ev_vehicle",
  "ev_swap_cabinet", "ev_battery", "ev_battery_swap", "ev_brake_rating", "ev_charging_order",
  "ev_ride_order", "ev_wallet", "ev_wallet_txn", "ev_pass_product", "ev_user_pass", "ev_pass_usage",
  "ev_credit_account", "ev_credit_log", "ev_credit_rule", "ev_learning_video", "ev_learning_record",
  "ev_realname", "ev_driver_license", "ev_rfid_pass", "ev_private_vehicle", "ev_rfid_access_log",
  "ev_speed_period", "ev_car_mileage", "ev_maintenance_station", "ev_maintenance_plan",
  "ev_maintenance_appointment", "ev_tire_pressure", "ev_weather", "ev_city", "ev_sms_code",
  "ev_home_pile", "ev_home_pile_share", "ev_order_lock", "ev_fault_report"
];

let failed = 0;
function check(name, ok, detail) {
  if (ok) {
    print("PASS " + name + (detail ? " " + detail : ""));
  } else {
    failed += 1;
    print("FAIL " + name + (detail ? " " + detail : ""));
  }
}

print("== 集合文档数 ==");
business.forEach(function (name) {
  const n = cdb.getCollection(name).countDocuments();
  check(name, n >= 20, "count=" + n);
});

print("== JSON Schema 拒绝违规写入 ==");
function mustReject(coll, doc, label) {
  const before = cdb.getCollection(coll).countDocuments();
  let rejected = false;
  let message = "";
  try {
    cdb.getCollection(coll).insertOne(doc);
  } catch (e) {
    rejected = true;
    message = String(e.message || e);
  }
  const after = cdb.getCollection(coll).countDocuments();
  check(label, rejected && after === before, rejected ? "rejected" : "accepted " + message);
}

mustReject("ev_wallet", { _id: -91001, user_id: -91001, balance: -1 }, "wallet.balance>=0");
mustReject("ev_credit_account", { _id: -91002, user_id: -91002, score: 120 }, "credit.score 0..100");
mustReject("ev_brake_rating", { _id: -91003, ride_id: -91003, score: 9 }, "brake.score 1..5");
mustReject("ev_charging_order", { _id: -91004, order_no: "BAD-ORDER", user_id: 1, order_type: 9 }, "charging.order_type 1..4");
mustReject("ev_ride_order", { _id: -91005, ride_no: "BAD-RIDE", user_id: 1, status: 9 }, "ride.status 1..4");
mustReject("sys_user", { _id: -91006, phonenumber: "123" }, "phone minLength 11");

print("== 唯一索引 ==");
const phone = cdb.sys_user.findOne({ user_id: 1 }).phonenumber;
let dupRejected = false;
try {
  cdb.sys_user.insertOne({ _id: -91007, user_id: -91007, phonenumber: phone, user_name: phone });
} catch (e) {
  dupRejected = String(e.code) === "11000" || /duplicate key/i.test(String(e));
}
check("unique phone", dupRejected && cdb.sys_user.countDocuments({ phonenumber: phone }) === 1);

print("== 索引与 explain ==");
const indexes = cdb.ev_order_lock.getIndexes().map(function (idx) { return idx.name; });
check("order_lock compound indexes", indexes.indexOf("idx_vehicle_status") >= 0 && indexes.indexOf("idx_user_status") >= 0 && indexes.indexOf("idx_status_expire") >= 0, indexes.join(","));
const plan = cdb.ev_order_lock.find({ vehicle_id: 1, status: 1 }).explain("executionStats");
const stage = JSON.stringify(plan.queryPlanner.winningPlan);
check("order_lock uses index", stage.indexOf("IXSCAN") >= 0 || stage.indexOf("idx_vehicle_status") >= 0, stage.slice(0, 240));
const learn = JSON.stringify(cdb.ev_learning_record.find({ user_id: 1 }).sort({ create_time: 1 }).explain("executionStats").queryPlanner.winningPlan);
check("learning_record uses index", learn.indexOf("IXSCAN") >= 0 || learn.indexOf("idx_user_time") >= 0);
const weather = JSON.stringify(cdb.ev_weather.find({ city: "福州", weather_date: "2026-12-16" }).explain("executionStats").queryPlanner.winningPlan);
check("weather uses city+date index", weather.indexOf("IXSCAN") >= 0 || weather.indexOf("idx_city_date") >= 0);

print("== 业务查询样例 ==");
printjson(cdb.ev_wallet.find({ user_id: 1 }, { _id: 0, user_id: 1, balance: 1 }).toArray());
printjson(cdb.ev_order_lock.find({ status: 1 }, { _id: 0, vehicle_id: 1, user_id: 1, expire_at: 1 }).limit(3).toArray());
printjson(cdb.ev_vehicle.aggregate([
  { $match: { status: 1 } },
  { $group: { _id: "$campus_id", cars: { $sum: 1 } } },
  { $sort: { _id: 1 } }
]).toArray());

print("== Redis 付款锁键约定 ==");
print("pay:wallet:{uid}  pay:{kind}:{orderId}  lock:vehicle:{id}  sms:{phone}");

if (failed) {
  print("FAILED " + failed);
  quit(1);
}
print("ALL CHECKS PASSED");
