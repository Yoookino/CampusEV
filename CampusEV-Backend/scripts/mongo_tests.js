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

print("== 参照完整性：逻辑外键都能连上 ==");
const refs = [
  ["ev_campus", "school_id", "ev_school", "id", false],
  ["sys_user", "school_id", "ev_school", "id", false],
  ["sys_user", "campus_id", "ev_campus", "id", false],
  ["ev_station", "campus_id", "ev_campus", "id", false],
  ["ev_pile", "station_id", "ev_station", "station_id", false],
  ["ev_vehicle", "campus_id", "ev_campus", "id", false],
  ["ev_vehicle", "current_station_id", "ev_station", "station_id", true],
  ["ev_vehicle", "rent_user_id", "sys_user", "user_id", true],
  ["ev_vehicle", "owner_user_id", "sys_user", "user_id", true],
  ["ev_swap_cabinet", "campus_id", "ev_campus", "id", false],
  ["ev_swap_cabinet", "station_id", "ev_station", "station_id", true],
  ["ev_battery", "vehicle_id", "ev_vehicle", "car_id", true],
  ["ev_battery", "station_id", "ev_station", "station_id", true],
  ["ev_battery", "cabinet_id", "ev_swap_cabinet", "id", true],
  ["ev_battery_swap", "user_id", "sys_user", "user_id", false],
  ["ev_battery_swap", "vehicle_id", "ev_vehicle", "car_id", false],
  ["ev_battery_swap", "old_battery_id", "ev_battery", "battery_id", false],
  ["ev_battery_swap", "new_battery_id", "ev_battery", "battery_id", false],
  ["ev_battery_swap", "station_id", "ev_station", "station_id", false],
  ["ev_battery_swap", "cabinet_id", "ev_swap_cabinet", "id", true],
  ["ev_brake_rating", "user_id", "sys_user", "user_id", false],
  ["ev_brake_rating", "car_id", "ev_vehicle", "car_id", false],
  ["ev_brake_rating", "ride_id", "ev_ride_order", "ride_id", false],
  ["ev_charging_order", "user_id", "sys_user", "user_id", false],
  ["ev_charging_order", "car_id", "ev_vehicle", "car_id", false],
  ["ev_charging_order", "station_id", "ev_station", "station_id", false],
  ["ev_charging_order", "pile_id", "ev_pile", "pile_id", false],
  ["ev_ride_order", "user_id", "sys_user", "user_id", false],
  ["ev_ride_order", "car_id", "ev_vehicle", "car_id", false],
  ["ev_ride_order", "campus_id", "ev_campus", "id", false],
  ["ev_ride_order", "start_station_id", "ev_station", "station_id", true],
  ["ev_ride_order", "end_station_id", "ev_station", "station_id", true],
  ["ev_ride_order", "user_pass_id", "ev_user_pass", "id", true],
  ["ev_wallet", "user_id", "sys_user", "user_id", false],
  ["ev_wallet_txn", "user_id", "sys_user", "user_id", false],
  ["ev_user_pass", "user_id", "sys_user", "user_id", false],
  ["ev_user_pass", "product_id", "ev_pass_product", "id", true],
  ["ev_user_pass", "vehicle_id", "ev_vehicle", "car_id", true],
  ["ev_pass_usage", "user_id", "sys_user", "user_id", false],
  ["ev_pass_usage", "user_pass_id", "ev_user_pass", "id", false],
  ["ev_pass_usage", "ride_id", "ev_ride_order", "ride_id", false],
  ["ev_credit_account", "user_id", "sys_user", "user_id", false],
  ["ev_credit_log", "user_id", "sys_user", "user_id", false],
  ["ev_learning_record", "user_id", "sys_user", "user_id", false],
  ["ev_learning_record", "video_id", "ev_learning_video", "id", false],
  ["ev_realname", "user_id", "sys_user", "user_id", false],
  ["ev_realname", "school_id", "ev_school", "id", false],
  ["ev_realname", "campus_id", "ev_campus", "id", false],
  ["ev_driver_license", "user_id", "sys_user", "user_id", false],
  ["ev_rfid_pass", "user_id", "sys_user", "user_id", false],
  ["ev_private_vehicle", "user_id", "sys_user", "user_id", false],
  ["ev_private_vehicle", "rfid_pass_id", "ev_rfid_pass", "id", false],
  ["ev_rfid_access_log", "pass_id", "ev_rfid_pass", "id", false],
  ["ev_rfid_access_log", "campus_id", "ev_campus", "id", false],
  ["ev_speed_period", "campus_id", "ev_campus", "id", true],
  ["ev_car_mileage", "car_id", "ev_vehicle", "car_id", false],
  ["ev_maintenance_plan", "station_id", "ev_maintenance_station", "id", false],
  ["ev_maintenance_appointment", "user_id", "sys_user", "user_id", false],
  ["ev_maintenance_appointment", "car_id", "ev_vehicle", "car_id", false],
  ["ev_maintenance_appointment", "station_id", "ev_maintenance_station", "id", false],
  ["ev_maintenance_appointment", "plan_id", "ev_maintenance_plan", "id", true],
  ["ev_tire_pressure", "car_id", "ev_vehicle", "car_id", false],
  ["ev_home_pile", "user_id", "sys_user", "user_id", false],
  ["ev_home_pile_share", "home_pile_id", "ev_home_pile", "id", false],
  ["ev_home_pile_share", "owner_user_id", "sys_user", "user_id", false],
  ["ev_order_lock", "user_id", "sys_user", "user_id", false],
  ["ev_order_lock", "vehicle_id", "ev_vehicle", "car_id", false],
  ["ev_fault_report", "user_id", "sys_user", "user_id", false],
  ["ev_fault_report", "car_id", "ev_vehicle", "car_id", false]
];
let orphans = 0;
refs.forEach(function (rule) {
  const parentIds = {};
  cdb.getCollection(rule[2]).distinct(rule[3]).forEach(function (id) { parentIds[String(id)] = true; });
  cdb.getCollection(rule[0]).find({}, {[rule[1]]: 1}).forEach(function (doc) {
    const value = doc[rule[1]];
    if (rule[4] && (value === null || value === undefined || value === 0 || value === Long(0))) return;
    if (!parentIds[String(value)]) orphans += 1;
  });
});
check("logical references resolve", orphans === 0, "orphans=" + orphans);

print("== 连接查询 ==");
const joined = cdb.ev_ride_order.aggregate([
  { $match: { user_id: 1 } },
  { $lookup: { from: "sys_user", localField: "user_id", foreignField: "user_id", as: "user" } },
  { $lookup: { from: "ev_vehicle", localField: "car_id", foreignField: "car_id", as: "car" } },
  { $lookup: { from: "ev_campus", localField: "campus_id", foreignField: "id", as: "campus" } },
  { $limit: 3 }
]).toArray();
const joinOK = joined.length > 0 && joined.every(function (row) {
  return row.user.length === 1 && row.car.length === 1 && row.campus.length === 1;
});
check("ride joins user vehicle campus", joinOK, "rows=" + joined.length);
printjson(joined.map(function (row) {
  return {
    ride_id: row.ride_id,
    user: row.user[0] && row.user[0].phonenumber,
    car: row.car[0] && row.car[0].license_tag,
    campus: row.campus[0] && row.campus[0].name
  };
}));

print("== Redis 付款锁键约定 ==");
print("pay:wallet:{uid}  pay:{kind}:{orderId}  lock:vehicle:{id}  sms:{phone}");

if (failed) {
  print("FAILED " + failed);
  quit(1);
}
print("ALL CHECKS PASSED");
