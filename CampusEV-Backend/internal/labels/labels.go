package labels

func PileState(st int) string {
	switch st {
	case 1:
		return "报警"
	case 2:
		return "运行中"
	case 3:
		return "空闲"
	case 5:
		return "连接中"
	default:
		return "未知"
	}
}

func PileRate(r int) string {
	if r == 1 {
		return "快充"
	}
	return "慢充"
}

func PileVoltage(v int) string {
	if v == 2 {
		return "60V"
	}
	return "48V"
}

func ChargingOrderType(t int) string {
	switch t {
	case 1:
		return "进行中"
	case 2:
		return "待支付"
	case 3:
		return "已完成"
	case 4:
		return "已取消"
	default:
		return ""
	}
}

func PlateNature(n int) string {
	if n == 2 {
		return "私人"
	}
	return "营运"
}

func WalletTxnType(t int) string {
	switch t {
	case 1:
		return "充值"
	case 2:
		return "消费"
	case 3:
		return "退款"
	case 4:
		return "调整"
	default:
		return ""
	}
}

func WalletChannel(ch string) string {
	switch ch {
	case "WECHAT":
		return "微信支付"
	case "ALIPAY":
		return "支付宝"
	case "CAMPUS_CARD":
		return "校园卡"
	case "SYSTEM":
		return "系统"
	default:
		return ch
	}
}

func PassKind(k int) string {
	if k == 2 {
		return "月租"
	}
	return "次卡"
}

func PassStatus(s int) string {
	switch s {
	case 1:
		return "生效中"
	case 2:
		return "已用完"
	case 3:
		return "已过期"
	default:
		return ""
	}
}

func CreditLogType(t int) string {
	switch t {
	case 1:
		return "扣分"
	case 2:
		return "学习加分"
	case 3:
		return "学年重置"
	case 4:
		return "管理员调整"
	default:
		return ""
	}
}

func CreditCategory(c int) string {
	if c == 1 {
		return "危险行为"
	}
	return "违约行为"
}

func FeeModeLabel(m string) string {
	switch m {
	case "BALANCE":
		return "余额"
	case "CARD":
		return "次卡"
	case "RENT":
		return "月租"
	default:
		return m
	}
}

func PaymentMethodLabel(m string) string {
	switch m {
	case "BALANCE":
		return "余额"
	case "CARD":
		return "次卡"
	case "RENT":
		return "月租"
	case "WECHAT":
		return "微信支付"
	default:
		if m == "" {
			return "未支付"
		}
		return m
	}
}

func RealNameStatus(s int) string {
	switch s {
	case 0:
		return "待审核"
	case 1:
		return "已通过"
	case 2:
		return "已驳回"
	default:
		return ""
	}
}

func LicenseStatus(s int) string {
	switch s {
	case 0:
		return "待审核"
	case 1:
		return "已通过"
	case 2:
		return "已驳回"
	case 3:
		return "已过期"
	default:
		return ""
	}
}

func RFIDPassStatus(s int) string {
	switch s {
	case 0:
		return "待审核"
	case 1:
		return "生效"
	case 2:
		return "已挂失"
	case 3:
		return "已注销"
	default:
		return ""
	}
}

func RFIDDirection(d int) string {
	if d == 2 {
		return "出"
	}
	return "进"
}

func FaultType(t int) string {
	switch t {
	case 1:
		return "刹车"
	case 2:
		return "车灯"
	case 3:
		return "轮胎"
	case 4:
		return "电池"
	case 5:
		return "车架"
	case 6:
		return "其他"
	default:
		return ""
	}
}

func MaintStatus(s int) string {
	switch s {
	case 0:
		return "已预约"
	case 1:
		return "维修中"
	case 2:
		return "待支付"
	case 3:
		return "已完成"
	case 4:
		return "已取消"
	default:
		return ""
	}
}

func FaultStatus(s int) string {
	switch s {
	case 0:
		return "待处理"
	case 1:
		return "处理中"
	case 2:
		return "已完成"
	case 3:
		return "已驳回"
	default:
		return ""
	}
}

func RideStatus(t int) string {
	switch t {
	case 1:
		return "骑行中"
	case 2:
		return "待支付"
	case 3:
		return "已完成"
	case 4:
		return "已取消"
	default:
		return ""
	}
}