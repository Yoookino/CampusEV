package biz

import "fmt"

var group5Failpoint string

// SetGroup5Failpoint 仅供测试在指定写点注入失败。空字符串表示关闭。
func SetGroup5Failpoint(step string) {
	group5Failpoint = step
}

func hitGroup5Failpoint(step string) error {
	if group5Failpoint == step {
		return fmt.Errorf("group5-fail:%s", step)
	}
	return nil
}
