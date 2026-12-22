package biz

import (
	"testing"

	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
)

func TestDeductCreditRejectsNegative(t *testing.T) {
	database := openBiz(t)
	_, err := database.C("sys_user").UpdateOne(database.Ctx(), bson.M{"user_id": int64(1)}, bson.M{"$set": bson.M{
		"credit": bson.M{"score": int64(95), "academic_year": CurrentAcademicYear(shanghaiNow())},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := DeductCredit(database, 1, -10, "负分", "测试"); err == nil {
		t.Fatal("扣负分应拒绝")
	}
	doc, _ := database.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if store.SubInt(doc, "credit", "score") != 95 {
		t.Fatalf("拒绝后分数应保持 95, got %d", store.SubInt(doc, "credit", "score"))
	}
	n, _ := database.Count("ev_credit_log", bson.M{"user_id": int64(1)})
	if n != 0 {
		t.Fatalf("拒绝后不得写扣分日志, n=%d", n)
	}
}

func TestCreditResetMissingAcademicYear(t *testing.T) {
	database := openBiz(t)
	_, err := database.C("sys_user").UpdateOne(database.Ctx(), bson.M{"user_id": int64(1)}, bson.M{"$set": bson.M{
		"credit": bson.M{"score": int64(70)},
	}})
	if err != nil {
		t.Fatal(err)
	}
	score, err := EnsureCreditAccount(database, 1)
	if err != nil {
		t.Fatal(err)
	}
	if score != 100 {
		t.Fatalf("缺学年字段重置后应为 100, got %d", score)
	}
	doc, _ := database.FindOne("sys_user", bson.M{"user_id": int64(1)})
	if store.SubStr(doc, "credit", "academic_year") != CurrentAcademicYear(shanghaiNow()) {
		t.Fatalf("应写入当前学年, got %v", store.Sub(doc, "credit"))
	}
	n, _ := database.Count("ev_credit_log", bson.M{"user_id": int64(1), "type": 3})
	if n != 1 {
		t.Fatalf("缺学年字段重置应写一条日志, n=%d", n)
	}
}
