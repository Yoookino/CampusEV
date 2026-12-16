// CampusEV 课程账号。可重复执行。
// 本机 mongod 若未开启 --auth，账号仍会创建，权限拒绝要等 mongod 以 --auth 启动后才会生效。
// 独立鉴权演示见 scripts/mongo_perm_demo.sh。

const dbName = "campus_ev";
const adminDb = db.getSiblingDB("admin");
const appDb = db.getSiblingDB(dbName);

function upsertUser(database, user, pwd, roles) {
  const existing = database.getUser(user);
  if (existing) {
    database.updateUser(user, { pwd: pwd, roles: roles });
    print("updated " + database.getName() + "." + user);
    return;
  }
  database.createUser({ user: user, pwd: pwd, roles: roles });
  print("created " + database.getName() + "." + user);
}

upsertUser(appDb, "ev_app", "EvApp@2026", [{ role: "readWrite", db: dbName }]);
upsertUser(appDb, "ev_migrator", "EvMigrate@2026", [{ role: "dbOwner", db: dbName }]);
upsertUser(appDb, "ev_reader", "EvReader@2026", [{ role: "read", db: dbName }]);

print("users:");
printjson(appDb.getUsers().users.map(function (u) {
  return { user: u.user, roles: u.roles };
}));
print("admin users present: " + adminDb.getUsers().users.length);
