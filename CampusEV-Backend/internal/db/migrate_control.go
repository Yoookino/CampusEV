package db

import (
	"fmt"
	"os"
	"strings"
	"time"

	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	controlColl     = "ev_migrate_control"
	restoreMarkerID = "restore"
	controlLockID   = "lock"
)

func isControlName(name string) bool {
	return name == controlColl
}

func ensureControlCollection(db *store.DB) error {
	exists, err := collectionExists(db.Ctx(), db, controlColl)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	return db.MDB.CreateCollection(db.Ctx(), controlColl)
}

func setRestoreState(db *store.DB, state string) error {
	if err := ensureControlCollection(db); err != nil {
		return err
	}
	if state == "" {
		_, err := db.C(controlColl).DeleteOne(db.Ctx(), bson.M{"_id": restoreMarkerID})
		return err
	}
	_, err := db.C(controlColl).UpdateOne(db.Ctx(), bson.M{"_id": restoreMarkerID}, bson.M{
		"$set": bson.M{"state": state, "updated_at": time.Now().UTC()},
	}, options.Update().SetUpsert(true))
	return err
}

func restoreState(db *store.DB) (string, error) {
	doc, err := db.FindOne(controlColl, bson.M{"_id": restoreMarkerID})
	if err == nil {
		return store.Str(doc, "state"), nil
	}
	if err != store.ErrNoDocuments {
		exists, existErr := collectionExists(db.Ctx(), db, controlColl)
		if existErr != nil {
			return "", err
		}
		if exists {
			return "", err
		}
	}
	// 兼容上一版把标记写在 ev_schema_flag 的库；新恢复不再写入该位置。
	flag, flagErr := db.FindOne("ev_schema_flag", bson.M{"k": restoreStateKey})
	if flagErr == store.ErrNoDocuments {
		return "", nil
	}
	if flagErr != nil {
		names, listErr := db.MDB.ListCollectionNames(db.Ctx(), bson.M{"name": "ev_schema_flag"})
		if listErr != nil {
			return "", flagErr
		}
		if len(names) == 0 {
			return "", nil
		}
		return "", flagErr
	}
	return store.Str(flag, "v"), nil
}

func liveVersionLocks(db *store.DB) ([]bson.M, error) {
	exists, err := collectionExists(db.Ctx(), db, migrationColl)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, nil
	}
	docs, err := db.Find(migrationColl, bson.M{}, nil, 0, 0)
	if err != nil && err != store.ErrNoDocuments {
		return nil, err
	}
	var live []bson.M
	for _, doc := range docs {
		id := store.Str(doc, "_id")
		if !strings.HasSuffix(id, ":lock") {
			continue
		}
		if pidAlive(int(store.Int64(doc, "pid"))) {
			live = append(live, doc)
		}
	}
	return live, nil
}

func loadControlLock(db *store.DB) (bson.M, error) {
	doc, err := db.FindOne(controlColl, bson.M{"_id": controlLockID})
	if err == store.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		exists, existErr := collectionExists(db.Ctx(), db, controlColl)
		if existErr != nil {
			return nil, err
		}
		if !exists {
			return nil, nil
		}
		return nil, err
	}
	return doc, nil
}

func refuseLiveMigrateLock(db *store.DB) error {
	live, err := liveVersionLocks(db)
	if err != nil {
		return err
	}
	if len(live) > 0 {
		return fmt.Errorf("有活动的迁移锁，拒绝恢复")
	}
	lock, err := loadControlLock(db)
	if err != nil {
		return err
	}
	if lock == nil {
		return nil
	}
	kind := store.Str(lock, "kind")
	if kind == "migrate" && pidAlive(int(store.Int64(lock, "pid"))) {
		return fmt.Errorf("有活动的迁移锁，拒绝恢复")
	}
	return nil
}

func acquireControlLock(db *store.DB, kind string, allowRestoreTakeover bool) (string, error) {
	if err := ensureControlCollection(db); err != nil {
		return "", err
	}
	owner := fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UnixNano())
	doc := bson.M{
		"_id": controlLockID, "kind": kind, "owner": owner,
		"pid": os.Getpid(), "locked_at": time.Now().UTC(),
	}
	_, err := db.C(controlColl).InsertOne(db.Ctx(), doc)
	if err == nil {
		return owner, nil
	}
	if !store.IsDup(err) {
		return "", err
	}
	cur, findErr := loadControlLock(db)
	if findErr != nil {
		return "", findErr
	}
	if cur == nil {
		if _, err := db.C(controlColl).InsertOne(db.Ctx(), doc); err != nil {
			if store.IsDup(err) {
				return "", fmt.Errorf("迁移控制锁被占用，拒绝并发")
			}
			return "", err
		}
		return owner, nil
	}
	curKind := store.Str(cur, "kind")
	alive := pidAlive(int(store.Int64(cur, "pid")))
	if alive && !(allowRestoreTakeover && curKind == "restore") {
		if kind == "restore" && curKind == "migrate" {
			return "", fmt.Errorf("有活动的迁移锁，拒绝恢复")
		}
		return "", fmt.Errorf("迁移控制锁被占用，拒绝并发")
	}
	res, delErr := db.C(controlColl).DeleteOne(db.Ctx(), bson.M{"_id": controlLockID, "owner": store.Str(cur, "owner")})
	if delErr != nil {
		return "", delErr
	}
	if res.DeletedCount == 0 {
		return "", fmt.Errorf("迁移控制锁被占用，拒绝并发")
	}
	if _, err := db.C(controlColl).InsertOne(db.Ctx(), doc); err != nil {
		if store.IsDup(err) {
			return "", fmt.Errorf("迁移控制锁被占用，拒绝并发")
		}
		return "", err
	}
	return owner, nil
}

func releaseControlLock(db *store.DB, owner string) {
	if owner == "" {
		return
	}
	_, _ = db.C(controlColl).DeleteOne(db.Ctx(), bson.M{"_id": controlLockID, "owner": owner})
}

func refuseIfRestoring(db *store.DB, action string) error {
	state, err := restoreState(db)
	if err != nil {
		return err
	}
	if state != "" {
		return fmt.Errorf("上次恢复未完成（%s），拒绝%s。请重试 restore", state, action)
	}
	return nil
}
