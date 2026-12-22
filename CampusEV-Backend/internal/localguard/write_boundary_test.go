package localguard

import "testing"

func TestAllowWriteCampusEVRequiresAuthorize(t *testing.T) {
	if err := AllowWrite("mongodb://127.0.0.1:27017/?replicaSet=rs0", "campus_ev", false); err == nil {
		t.Fatal("默认库 campus_ev 不是专用测试库，未授权应拒绝")
	}
	if err := AllowWrite("mongodb://127.0.0.1:27017/?replicaSet=rs0", "campus_ev_it_demo", false); err != nil {
		t.Fatal(err)
	}
}

func TestMongoURIParseFailureRejected(t *testing.T) {
	if err := RequireLocalMongo("mongodb://%zz"); err == nil {
		t.Fatal("解析失败应拒绝，不能手拆主机")
	}
}

func TestDiscoveredRemoteMemberRejected(t *testing.T) {
	if err := CheckDiscoveredHosts([]string{"127.0.0.1:27017", "10.0.0.8:27017"}); err == nil {
		t.Fatal("发现到的非本机成员应拒绝")
	}
	if err := CheckDiscoveredHosts([]string{"127.0.0.1:27017"}); err != nil {
		t.Fatal(err)
	}
}

func TestAuthorizeDoesNotAcceptLooseTruthy(t *testing.T) {
	if AuthorizedValue("true") || AuthorizedValue("yes") || AuthorizedValue("TRUE") {
		t.Fatal("授权只接受显式 1")
	}
	if !AuthorizedValue("1") {
		t.Fatal("授权值 1 应接受")
	}
}
