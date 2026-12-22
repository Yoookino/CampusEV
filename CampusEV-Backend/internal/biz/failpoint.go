package biz

import "fmt"

var txnFailpoint string

// SetTxnFailpoint 仅供测试在指定写点注入失败。空字符串表示关闭。
func SetTxnFailpoint(step string) {
	txnFailpoint = step
}

func hitTxnFailpoint(step string) error {
	if txnFailpoint == step {
		return fmt.Errorf("txn-fail:%s", step)
	}
	return nil
}
