package db

import (
	"fmt"
	"os"
	"time"

	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
)

const (
	controlColl     = "ev_migrate_control"
	controlStateID  = "state"
	statusIdle      = "idle"
	statusMigrating = "migrating"
	statusRestoring = "restoring"
)

// ControlState 是控制集合里唯一的权威状态。
type ControlState struct {
	Status        string
	RunID         string
	TargetVersion string
	BackupID      string
	Holder        string
	PID           int
	Heartbeat     time.Time
}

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

func loadControlState(db *store.DB) (ControlState, error) {
	exists, err := collectionExists(db.Ctx(), db, controlColl)
	if err != nil {
		return ControlState{}, err
	}
	if !exists {
		return ControlState{Status: statusIdle}, nil
	}
	doc, err := db.FindOne(controlColl, bson.M{"_id": controlStateID})
	if err == store.ErrNoDocuments {
		return ControlState{Status: statusIdle}, nil
	}
	if err != nil {
		return ControlState{}, err
	}
	st := ControlState{
		Status:        store.Str(doc, "status"),
		RunID:         store.Str(doc, "run_id"),
		TargetVersion: store.Str(doc, "target_version"),
		BackupID:      store.Str(doc, "backup_id"),
		Holder:        store.Str(doc, "holder"),
		PID:           int(store.Int64(doc, "pid")),
	}
	if st.Status == "" {
		st.Status = statusIdle
	}
	return st, nil
}

func controlIdle(st ControlState) bool {
	return st.Status == "" || st.Status == statusIdle
}

func holderAlive(st ControlState) bool {
	return pidAlive(st.PID)
}

func newRunID() string {
	return fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UnixNano())
}

func newHolder() string {
	return fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UnixNano())
}

func controlDoc(st ControlState) bson.M {
	return bson.M{
		"_id":            controlStateID,
		"status":         st.Status,
		"run_id":         st.RunID,
		"target_version": st.TargetVersion,
		"backup_id":      st.BackupID,
		"holder":         st.Holder,
		"pid":            st.PID,
		"heartbeat":      time.Now().UTC(),
	}
}

func insertControlState(db *store.DB, st ControlState) error {
	if err := ensureControlCollection(db); err != nil {
		return err
	}
	_, err := db.C(controlColl).InsertOne(db.Ctx(), controlDoc(st))
	return err
}

func casControlState(db *store.DB, oldStatus, oldRunID string, next ControlState) error {
	filter := bson.M{"_id": controlStateID, "status": oldStatus, "run_id": oldRunID}
	if oldStatus == statusIdle && oldRunID == "" {
		filter = bson.M{"_id": controlStateID, "status": statusIdle}
	}
	res, err := db.C(controlColl).UpdateOne(db.Ctx(), filter, bson.M{"$set": controlDoc(next)})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return fmt.Errorf("控制状态已变化，拒绝覆盖")
	}
	return nil
}

func beginControl(db *store.DB, status, version, backupID string) (ControlState, error) {
	cur, err := loadControlState(db)
	if err != nil {
		return ControlState{}, err
	}
	if !controlIdle(cur) {
		return ControlState{}, fmt.Errorf("当前状态为 %s，拒绝开始新任务", cur.Status)
	}
	next := ControlState{
		Status: status, RunID: newRunID(), TargetVersion: version, BackupID: backupID,
		Holder: newHolder(), PID: os.Getpid(), Heartbeat: time.Now().UTC(),
	}
	exists, err := collectionExists(db.Ctx(), db, controlColl)
	if err != nil {
		return ControlState{}, err
	}
	if !exists {
		if err := insertControlState(db, next); err != nil {
			if store.IsDup(err) {
				return ControlState{}, fmt.Errorf("控制状态已变化，拒绝覆盖")
			}
			return ControlState{}, err
		}
		return next, nil
	}
	doc, findErr := db.FindOne(controlColl, bson.M{"_id": controlStateID})
	if findErr == store.ErrNoDocuments {
		if err := insertControlState(db, next); err != nil {
			if store.IsDup(err) {
				return ControlState{}, fmt.Errorf("控制状态已变化，拒绝覆盖")
			}
			return ControlState{}, err
		}
		return next, nil
	}
	if findErr != nil {
		return ControlState{}, findErr
	}
	curStatus := store.Str(doc, "status")
	if curStatus != statusIdle && curStatus != "" {
		return ControlState{}, fmt.Errorf("当前状态为 %s，拒绝开始新任务", curStatus)
	}
	if curStatus == "" {
		curStatus = statusIdle
	}
	if err := casControlState(db, curStatus, store.Str(doc, "run_id"), next); err != nil {
		if err2 := casControlState(db, statusIdle, "", next); err2 != nil {
			return ControlState{}, err
		}
	}
	return next, nil
}

func takeoverControl(db *store.DB, wantStatus, wantRunID, wantBackupID string) (ControlState, error) {
	cur, err := loadControlState(db)
	if err != nil {
		return ControlState{}, err
	}
	if cur.Status != wantStatus {
		return ControlState{}, fmt.Errorf("当前状态为 %s，不能按 %s 接管", cur.Status, wantStatus)
	}
	if cur.RunID != wantRunID {
		return ControlState{}, fmt.Errorf("运行编号不一致，拒绝接管")
	}
	if wantBackupID != "" && cur.BackupID != "" && cur.BackupID != wantBackupID {
		return ControlState{}, fmt.Errorf("恢复中的状态只能由同一备份编号接续")
	}
	if holderAlive(cur) {
		return ControlState{}, fmt.Errorf("持有者仍在运行，拒绝抢占")
	}
	next := cur
	next.Holder = newHolder()
	next.PID = os.Getpid()
	next.Heartbeat = time.Now().UTC()
	if wantBackupID != "" {
		next.BackupID = wantBackupID
	}
	filter := bson.M{"_id": controlStateID, "status": wantStatus, "run_id": wantRunID, "holder": cur.Holder}
	res, err := db.C(controlColl).UpdateOne(db.Ctx(), filter, bson.M{"$set": controlDoc(next)})
	if err != nil {
		return ControlState{}, err
	}
	if res.MatchedCount == 0 {
		return ControlState{}, fmt.Errorf("接管前运行编号已变化，拒绝接管")
	}
	after, err := loadControlState(db)
	if err != nil {
		return ControlState{}, err
	}
	if after.RunID != wantRunID || after.Status != wantStatus {
		return ControlState{}, fmt.Errorf("接管后运行编号不一致，拒绝继续")
	}
	return after, nil
}

func updateControlBackup(db *store.DB, st ControlState, backupID string) (ControlState, error) {
	next := st
	next.BackupID = backupID
	next.Heartbeat = time.Now().UTC()
	if err := casControlState(db, st.Status, st.RunID, next); err != nil {
		return ControlState{}, err
	}
	return next, nil
}

func touchControl(db *store.DB, st ControlState) error {
	_, err := db.C(controlColl).UpdateOne(db.Ctx(), bson.M{
		"_id": controlStateID, "status": st.Status, "run_id": st.RunID, "holder": st.Holder,
	}, bson.M{"$set": bson.M{"heartbeat": time.Now().UTC()}})
	return err
}

func finishControl(db *store.DB, st ControlState) error {
	idle := ControlState{Status: statusIdle, RunID: st.RunID, Holder: st.Holder, PID: os.Getpid()}
	return casControlState(db, st.Status, st.RunID, idle)
}

func markHolderStopped(db *store.DB, st ControlState) {
	if st.RunID == "" || controlIdle(st) {
		return
	}
	_, _ = db.C(controlColl).UpdateOne(db.Ctx(), bson.M{
		"_id": controlStateID, "status": st.Status, "run_id": st.RunID, "holder": st.Holder,
	}, bson.M{"$set": bson.M{"pid": 0, "heartbeat": time.Now().UTC()}})
}

func requireIdleControl(db *store.DB, action string) error {
	st, err := loadControlState(db)
	if err != nil {
		return err
	}
	if !controlIdle(st) {
		return fmt.Errorf("当前状态为 %s，拒绝%s", st.Status, action)
	}
	return nil
}
