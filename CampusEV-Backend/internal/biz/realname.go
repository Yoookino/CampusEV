package biz

import (
	"campus-ev/internal/store"
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

const licenseHistoryMax = 20

// RealnameIDOccupiedFilter 是证件号占用查询，条件与部分唯一索引一致。
func RealnameIDOccupiedFilter(uid int64, idNumber string) bson.M {
	return bson.M{
		"user_id":            bson.M{"$ne": uid},
		"realname.status":    bson.M{"$in": []int{0, 1}},
		"realname.id_number": bson.M{"$gt": "", "$eq": idNumber},
	}
}

// RealnameStudentOccupiedFilter 是学号占用查询，条件与部分唯一索引一致。
func RealnameStudentOccupiedFilter(uid int64, studentNo string) bson.M {
	return bson.M{
		"user_id":             bson.M{"$ne": uid},
		"realname.status":     bson.M{"$in": []int{0, 1}},
		"realname.student_no": bson.M{"$gt": "", "$eq": studentNo},
	}
}

func RealnameOccupied(db *store.DB, uid int64, idNumber, studentNo string) (bool, error) {
	return RealnameOccupiedCtx(db.Ctx(), db, uid, idNumber, studentNo)
}

func RealnameOccupiedCtx(ctx context.Context, db *store.DB, uid int64, idNumber, studentNo string) (bool, error) {
	if idNumber == "" || studentNo == "" {
		return false, fmt.Errorf("请填写必填信息")
	}
	n, err := db.CountCtx(ctx, "sys_user", RealnameIDOccupiedFilter(uid, idNumber))
	if err != nil {
		return false, err
	}
	if n > 0 {
		return true, nil
	}
	n, err = db.CountCtx(ctx, "sys_user", RealnameStudentOccupiedFilter(uid, studentNo))
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func realnamePointFields(sub bson.M) bson.M {
	out := bson.M{}
	for _, k := range []string{
		"id", "id_type", "real_name", "id_number", "id_front_img", "id_back_img",
		"student_no", "school_id", "campus_id", "student_card_img", "status",
		"reject_reason", "reviewer", "reviewed_at", "create_time", "update_time",
	} {
		if v, ok := sub[k]; ok {
			out["realname."+k] = v
		}
	}
	return out
}

// SubmitRealname 首次提交要求 realname 不存在，驳回后重提要求旧状态为 2。
func SubmitRealname(db *store.DB, uid int64, sub bson.M, resubmit bool) error {
	filter := bson.M{"user_id": uid}
	fields := bson.M{"realname": sub}
	if resubmit {
		filter["realname.status"] = 2
		fields = realnamePointFields(sub)
	} else {
		filter["realname"] = bson.M{"$exists": false}
	}
	n, err := db.SetCtx(db.Ctx(), "sys_user", filter, fields)
	if err != nil {
		if store.IsDup(err) {
			return fmt.Errorf("该证件或学号已被其他账号绑定")
		}
		return err
	}
	if n == 0 {
		return fmt.Errorf("提交失败")
	}
	return hitGroup5Failpoint("after_realname_submit")
}

func ReviewRealname(db *store.DB, recordID int64, approve bool, reason string) (int64, error) {
	now := time.Now().In(time.Local)
	fields := bson.M{
		"realname.reviewer": "管理员", "realname.reviewed_at": now, "realname.update_time": now,
	}
	if approve {
		fields["realname.status"] = 1
	} else {
		fields["realname.status"] = 2
		fields["realname.reject_reason"] = reason
	}
	return db.SetCtx(db.Ctx(), "sys_user", bson.M{"realname.id": recordID, "realname.status": 0}, fields)
}

func ReviewLicense(db *store.DB, recordID int64, approve bool) (int64, error) {
	now := time.Now().In(time.Local)
	fields := bson.M{
		"driver_license.reviewer": "管理员", "driver_license.reviewed_at": now, "driver_license.update_time": now,
	}
	if approve {
		fields["driver_license.status"] = 1
	} else {
		fields["driver_license.status"] = 2
	}
	return db.SetCtx(db.Ctx(), "sys_user", bson.M{"driver_license.id": recordID, "driver_license.status": 0}, fields)
}

func cloneDoc(doc bson.M) bson.M {
	if doc == nil {
		return nil
	}
	out := bson.M{}
	for k, v := range doc {
		out[k] = v
	}
	return out
}

// SubmitLicense 首次写入当前驾照；重提时按旧 id 和状态把当前记录推进历史，最多保留 20 条。
func SubmitLicense(db *store.DB, uid int64, sub bson.M) error {
	return db.WithTxn(func(ctx mongo.SessionContext) error {
		user, err := db.FindOneCtx(ctx, "sys_user", bson.M{"user_id": uid})
		if err != nil {
			return err
		}
		current := store.Sub(user, "driver_license")
		if current == nil {
			n, err := db.SetCtx(ctx, "sys_user", bson.M{
				"user_id": uid, "driver_license": bson.M{"$exists": false},
			}, bson.M{"driver_license": sub})
			if err != nil {
				return err
			}
			if n == 0 {
				return fmt.Errorf("提交失败")
			}
			return hitGroup5Failpoint("after_license_write")
		}
		status := store.Int64(current, "status")
		if status == 0 {
			return fmt.Errorf("审核中，请稍候")
		}
		oldID := store.Int64(current, "id")
		n, err := db.PushArrayCtxN(ctx, "sys_user", bson.M{
			"user_id": uid, "driver_license.id": oldID, "driver_license.status": status,
		}, "driver_license_history", cloneDoc(current), -licenseHistoryMax)
		if err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("提交失败")
		}
		if err := hitGroup5Failpoint("after_license_history"); err != nil {
			return err
		}
		n, err = db.SetCtx(ctx, "sys_user", bson.M{
			"user_id": uid, "driver_license.id": oldID, "driver_license.status": status,
		}, bson.M{"driver_license": sub})
		if err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("提交失败")
		}
		return hitGroup5Failpoint("after_license_write")
	})
}
