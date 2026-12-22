package admin

import "fmt"

var adminFailpoint string

// SetAdminFailpoint 仅供测试在指定写点注入失败。空字符串表示关闭。
func SetAdminFailpoint(step string) {
	adminFailpoint = step
}

func hitAdminFailpoint(step string) error {
	if adminFailpoint == step {
		return fmt.Errorf("admin-fail:%s", step)
	}
	return nil
}
