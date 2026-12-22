// 课程库检测（文档模型 v6）：文档数量、嵌入子文档、校验器、索引、聚合与跨文档引用。
// 违规写入使用独立临时文档，并在失败后确认没有落库。

const dbName = "campus_ev";
const cdb = db.getSiblingDB(dbName);
const business = [
  "ev_school", "ev_campus", "sys_user", "ev_admin", "ev_station", "ev_vehicle",
  "ev_swap_cabinet", "ev_battery", "ev_battery_swap", "ev_charging_order",
  "ev_ride_order", "ev_wallet_txn", "ev_pass_product", "ev_user_pass",
  "ev_credit_log", "ev_credit_rule", "ev_learning_video", "ev_learning_record",
  "ev_rfid_pass", "ev_rfid_access_log", "ev_car_mileage", "ev_maintenance_station",
  "ev_maintenance_appointment", "ev_tire_pressure", "ev_weather", "ev_city",
  "ev_sms_code", "ev_home_pile", "ev_order_lock", "ev_fault_report"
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

print("== 集合文档数（文档模型集合已从 41 个减少到 30 个业务集合）==");
business.forEach(function (name) {
  const n = cdb.getCollection(name).countDocuments();
  check(name, n >= 20, "count=" + n);
});

print("== 嵌入子文档数量（关系被内嵌到父文档）==");
function embeddedCount(coll, expr) {
  const r = cdb.getCollection(coll).aggregate([
    { $project: { n: expr } },
    { $group: { _id: null, total: { $sum: "$n" } } }
  ]).toArray();
  return r.length ? r[0].total : 0;
}
check("sys_user.wallet", embeddedCount("sys_user", { $cond: [{ $ifNull: ["$wallet", null] }, 1, 0] }) >= 20);
check("sys_user.credit", embeddedCount("sys_user", { $cond: [{ $ifNull: ["$credit", null] }, 1, 0] }) >= 20);
check("sys_user.realname", embeddedCount("sys_user", { $cond: [{ $ifNull: ["$realname", null] }, 1, 0] }) >= 20);
check("sys_user.driver_license", embeddedCount("sys_user", { $cond: [{ $ifNull: ["$driver_license", null] }, 1, 0] }) >= 20);
check("ev_station.piles", embeddedCount("ev_station", { $size: { $ifNull: ["$piles", []] } }) >= 20);
check("ev_config.periods", cdb.ev_config.aggregate([
  { $match: { _id: "speed_periods" } },
  { $project: { n: { $size: { $ifNull: ["$periods", []] } } } }
]).toArray().every(function (r) { return r.n >= 20; }));
check("ev_rfid_pass.private_vehicle", embeddedCount("ev_rfid_pass", { $cond: [{ $ifNull: ["$private_vehicle", null] }, 1, 0] }) >= 20);
check("ev_user_pass.usages", embeddedCount("ev_user_pass", { $size: { $ifNull: ["$usages", []] } }) >= 20);
check("ev_home_pile.shares", embeddedCount("ev_home_pile", { $size: { $ifNull: ["$shares", []] } }) >= 20);
check("ev_maintenance_station.plans", embeddedCount("ev_maintenance_station", { $size: { $ifNull: ["$plans", []] } }) >= 20);
const rideRating = embeddedCount("ev_ride_order", { $cond: [{ $ifNull: ["$brake_rating", null] }, 1, 0] });
check("ev_ride_order.brake_rating", rideRating >= 20, "count=" + rideRating);

print("== 订单内嵌快照（读路径不再逐条 join）==");
const ridesTotal = cdb.ev_ride_order.countDocuments();
const ridesSnap = cdb.ev_ride_order.countDocuments({ car: { $exists: true }, user: { $exists: true }, campus: { $exists: true } });
check("ride orders carry vehicle/user/campus snapshots", ridesTotal > 0 && ridesSnap === ridesTotal, ridesSnap + "/" + ridesTotal);
const coTotal = cdb.ev_charging_order.countDocuments();
const coSnap = cdb.ev_charging_order.countDocuments({ car: { $exists: true }, user: { $exists: true }, station: { $exists: true }, pile: { $exists: true } });
check("charging orders carry car/station/pile snapshots", coTotal > 0 && coSnap === coTotal, coSnap + "/" + coTotal);

print("== JSON Schema 拒绝违规写入（含嵌套子文档）==");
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

mustReject("sys_user", { _id: -91001, user_id: -91001, phonenumber: "00000000901", wallet: { balance: -1 } }, "sys_user.wallet.balance>=0");
mustReject("sys_user", { _id: -91002, user_id: -91002, phonenumber: "00000000902", credit: { score: 120 } }, "sys_user.credit.score 0..100");
mustReject("sys_user", { _id: -91006, phonenumber: "123" }, "phone minLength 11");
mustReject("ev_ride_order", { _id: -91005, ride_no: "BAD-RIDE", user_id: 1, status: 9 }, "ride.status 1..4");
mustReject("ev_ride_order", { _id: -91008, ride_no: "BAD-RATE", user_id: 1, status: 3, brake_rating: { score: 9 } }, "ride.brake_rating.score 1..5");
mustReject("ev_charging_order", { _id: -91004, order_no: "BAD-ORDER", user_id: 1, order_type: 9 }, "charging.order_type 1..4");
mustReject("ev_station", { _id: -91009, station_id: -91009, station_name: "BAD", campus_id: 1, piles: [{ pile_id: -91009, pile_state: 0 }] }, "station.piles[].pile_state>=1");
mustReject("ev_user_pass", { _id: -91010, user_id: 1, remaining_count: -1 }, "user_pass.remaining_count>=0");

print("== 唯一索引与多键唯一索引 ==");
const phone = cdb.sys_user.findOne({ user_id: 1 }).phonenumber;
let dupRejected = false;
try {
  cdb.sys_user.insertOne({ _id: -91007, user_id: -91007, phonenumber: phone, user_name: phone });
} catch (e) {
  dupRejected = String(e.code) === "11000" || /duplicate key/i.test(String(e));
}
check("unique phone", dupRejected && cdb.sys_user.countDocuments({ phonenumber: phone }) === 1);

const somePile = cdb.ev_station.findOne({ "piles.0": { $exists: true } }).piles[0].pile_id;
let dupPileRejected = false;
try {
  cdb.ev_station.insertOne({ _id: -92001, station_id: -92001, station_name: "DUP", campus_id: 1, piles: [{ pile_id: somePile, pile_state: 3 }] });
} catch (e) {
  dupPileRejected = String(e.code) === "11000" || /duplicate key/i.test(String(e));
}
check("unique embedded piles.pile_id (multikey unique)", dupPileRejected && cdb.ev_station.countDocuments({ station_id: -92001 }) === 0);

print("== TTL / 多键 / 复合索引 ==");
function idx(coll, name) {
  return cdb.getCollection(coll).getIndexes().find(function (i) { return i.name === name; });
}
const smsTTL = idx("ev_sms_code", "ttl_sms_expire");
check("ev_sms_code TTL index", !!smsTTL && smsTTL.expireAfterSeconds === 0, JSON.stringify(smsTTL && smsTTL.expireAfterSeconds));
const weatherTTL = idx("ev_weather", "ttl_weather_expire");
check("ev_weather TTL index", !!weatherTTL && weatherTTL.expireAfterSeconds === 0);
const accessTTL = idx("ev_rfid_access_log", "ttl_access_time");
check("ev_rfid_access_log TTL index", !!accessTTL && accessTTL.expireAfterSeconds > 0);
const searchIdx = idx("ev_vehicle", "idx_search_terms");
check("ev_vehicle search_terms multikey index", !!searchIdx);
const pilesIdx = idx("ev_station", "uk_piles_pile_id");
check("ev_station piles.pile_id multikey index", !!pilesIdx && !!pilesIdx.unique);
const rideIdx = idx("ev_ride_order", "idx_user_status");
check("ev_ride_order user+status compound index", !!rideIdx);

const plans = [
  ["vehicle search_terms", cdb.ev_vehicle.find({ search_terms: { $all: ["雅迪"] } }).explain("executionStats"), "IXSCAN"],
  ["station piles.pile_id", cdb.ev_station.find({ "piles.pile_id": somePile }).explain("executionStats"), "IXSCAN"],
  ["ride user+status", cdb.ev_ride_order.find({ user_id: 1, status: 3 }).explain("executionStats"), "IXSCAN"],
  ["learning_record user+time", cdb.ev_learning_record.find({ user_id: 1 }).sort({ create_time: 1 }).explain("executionStats"), "IXSCAN"],
  ["weather city+date", cdb.ev_weather.find({ city: "福州" }).sort({ weather_date: -1 }).explain("executionStats"), "IXSCAN"]
];
plans.forEach(function (p) {
  const stage = JSON.stringify(p[1].queryPlanner.winningPlan);
  check(p[0] + " uses index", stage.indexOf(p[2]) >= 0, stage.slice(0, 160));
});

print("== 聚合管道样例（$facet / $group / $size）==");
const stationStats = cdb.ev_station.aggregate([
  { $project: { station_name: 1, pileCount: { $size: { $ifNull: ["$piles", []] } },
    freePiles: { $size: { $filter: { input: { $ifNull: ["$piles", []] }, as: "p", cond: { $eq: ["$$p.pile_state", 3] } } } } } },
  { $group: { _id: null, stations: { $sum: 1 }, piles: { $sum: "$pileCount" }, freePiles: { $sum: "$freePiles" } } }
]).toArray();
check("station $size/$filter aggregation", stationStats.length === 1 && stationStats[0].piles >= 42, JSON.stringify(stationStats[0]));
const rideFacet = cdb.ev_ride_order.aggregate([
  { $facet: {
    byStatus: [{ $group: { _id: "$status", n: { $sum: 1 } } }, { $sort: { _id: 1 } }],
    total: [{ $count: "n" }]
  } }
]).toArray();
check("ride $facet aggregation", rideFacet.length === 1 && rideFacet[0].total.length === 1, JSON.stringify(rideFacet[0]));

print("== 业务查询样例（单文档读取，无 join）==");
printjson(cdb.sys_user.find({ user_id: 1 }, { _id: 0, user_id: 1, wallet: 1, credit: 1 }).toArray());
printjson(cdb.ev_ride_order.find({ ride_id: 1 }, { _id: 0, ride_no: 1, user: 1, car: 1, start_station: 1, amount: 1 }).limit(1).toArray());
printjson(cdb.ev_station.find({ station_id: 1 }, { _id: 0, station_name: 1, campus: 1, pileCount: { $size: { $ifNull: ["$piles", []] } } }).limit(1).toArray());

print("== 跨文档引用完整性（嵌入关系不再需要逻辑外键）==");
const refs = [
  ["ev_campus", "school_id", "ev_school", "id", false],
  ["sys_user", "school_id", "ev_school", "id", false],
  ["sys_user", "campus_id", "ev_campus", "id", false],
  ["ev_station", "campus_id", "ev_campus", "id", false],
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
  ["ev_charging_order", "user_id", "sys_user", "user_id", false],
  ["ev_charging_order", "car_id", "ev_vehicle", "car_id", false],
  ["ev_charging_order", "station_id", "ev_station", "station_id", false],
  ["ev_ride_order", "user_id", "sys_user", "user_id", false],
  ["ev_ride_order", "car_id", "ev_vehicle", "car_id", false],
  ["ev_ride_order", "campus_id", "ev_campus", "id", false],
  ["ev_ride_order", "start_station_id", "ev_station", "station_id", true],
  ["ev_ride_order", "end_station_id", "ev_station", "station_id", true],
  ["ev_ride_order", "user_pass_id", "ev_user_pass", "id", true],
  ["ev_wallet_txn", "user_id", "sys_user", "user_id", false],
  ["ev_user_pass", "user_id", "sys_user", "user_id", false],
  ["ev_user_pass", "product_id", "ev_pass_product", "id", true],
  ["ev_user_pass", "vehicle_id", "ev_vehicle", "car_id", true],
  ["ev_credit_log", "user_id", "sys_user", "user_id", false],
  ["ev_learning_record", "user_id", "sys_user", "user_id", false],
  ["ev_learning_record", "video_id", "ev_learning_video", "id", false],
  ["ev_rfid_pass", "user_id", "sys_user", "user_id", false],
  ["ev_rfid_access_log", "pass_id", "ev_rfid_pass", "id", false],
  ["ev_rfid_access_log", "campus_id", "ev_campus", "id", false],
  ["ev_car_mileage", "car_id", "ev_vehicle", "car_id", false],
  ["ev_maintenance_appointment", "user_id", "sys_user", "user_id", false],
  ["ev_maintenance_appointment", "car_id", "ev_vehicle", "car_id", false],
  ["ev_maintenance_appointment", "station_id", "ev_maintenance_station", "id", false],
  ["ev_tire_pressure", "car_id", "ev_vehicle", "car_id", false],
  ["ev_home_pile", "user_id", "sys_user", "user_id", false],
  ["ev_order_lock", "user_id", "sys_user", "user_id", false],
  ["ev_order_lock", "vehicle_id", "ev_vehicle", "car_id", false],
  ["ev_fault_report", "user_id", "sys_user", "user_id", false],
  ["ev_fault_report", "car_id", "ev_vehicle", "car_id", false]
];
let orphans = 0;
refs.forEach(function (rule) {
  const parentIds = {};
  cdb.getCollection(rule[2]).distinct(rule[3]).forEach(function (id) { parentIds[String(id)] = true; });
  cdb.getCollection(rule[0]).find({}, { [rule[1]]: 1 }).forEach(function (doc) {
    const value = doc[rule[1]];
    if (rule[4] && (value === null || value === undefined || value === 0 || value === Long(0))) return;
    if (!parentIds[String(value)]) orphans += 1;
  });
});
check("cross-document references resolve", orphans === 0, "orphans=" + orphans);

const stationPileOwners = {};
cdb.ev_station.find({}, { station_id: 1, "piles.pile_id": 1 }).forEach(function (st) {
  (st.piles || []).forEach(function (p) { stationPileOwners[String(st.station_id) + ":" + String(p.pile_id)] = true; });
});
let pileOrphans = 0;
cdb.ev_charging_order.find({ pile_id: { $ne: null } }, { station_id: 1, pile_id: 1 }).forEach(function (o) {
  if (!stationPileOwners[String(o.station_id) + ":" + String(o.pile_id)]) pileOrphans += 1;
});
check("charging order pile_id exists inside station.piles", pileOrphans === 0, "orphans=" + pileOrphans);

print("== $lookup 兼容兜底（旧关系查询仍可聚合）==");
const joined = cdb.ev_ride_order.aggregate([
  { $match: { user_id: 1 } },
  { $lookup: { from: "sys_user", localField: "user_id", foreignField: "user_id", as: "user_doc" } },
  { $lookup: { from: "ev_vehicle", localField: "car_id", foreignField: "car_id", as: "car_doc" } },
  { $limit: 3 }
]).toArray();
const joinOK = joined.length > 0 && joined.every(function (row) {
  return row.user_doc.length === 1 && row.car_doc.length === 1;
});
check("$lookup still resolves fallback joins", joinOK, "rows=" + joined.length);

print("== Redis 付款锁键约定 ==");
print("pay:wallet:{uid}  pay:{kind}:{orderId}  lock:vehicle:{id}  sms:{phone}");

if (failed) {
  print("FAILED " + failed);
  quit(1);
}
print("ALL CHECKS PASSED");
