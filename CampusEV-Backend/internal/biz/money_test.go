package biz

import (
	"math"
	"math/rand"
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestChargeFeeRoundingMatchesCurrentOrder(t *testing.T) {
	cases := []struct {
		qty, price                float64
		elecFen, svcFen, totalFen int64
		elec, svc, total          float64
	}{
		{1.50, 1.20, 180, 30, 210, 1.80, 0.30, 2.10},
		{1.50, 1.236, 185, 30, 215, 1.85, 0.30, 2.15},
		{1.00, 1.235, 124, 20, 144, 1.24, 0.20, 1.44},
		{1.15, 1.10, 126, 23, 149, 1.26, 0.23, 1.49},
	}
	for _, c := range cases {
		elec, svc, total := ChargeFee(c.qty, c.price)
		if elec != c.elec || svc != c.svc || total != c.total {
			t.Fatalf("qty=%v price=%v 得到 %v/%v/%v 期望 %v/%v/%v", c.qty, c.price, elec, svc, total, c.elec, c.svc, c.total)
		}
		ef, sf, tf := ChargeFeeFen(c.qty, c.price)
		if ef != c.elecFen || sf != c.svcFen || tf != c.totalFen {
			t.Fatalf("分值 qty=%v price=%v 得到 %d/%d/%d 期望 %d/%d/%d", c.qty, c.price, ef, sf, tf, c.elecFen, c.svcFen, c.totalFen)
		}
	}

	// 反证：若改用十进制精确乘法，1.15×1.10 会得到 1.27，而不是现有 1.26。
	if Round2(1.15*1.10) != 1.26 {
		t.Fatal("现有 float64 乘法的 round2 结果被改掉")
	}
	if math.Round(1.265*100)/100 == 1.26 {
		t.Fatal("对照失败：十进制 1.265 的半数进位不应等于 1.26")
	}

	rng := rand.New(rand.NewSource(20261222))
	const n = 20000
	for i := 0; i < n; i++ {
		qty := math.Round(rng.Float64()*80*100) / 100
		price := math.Round((0.5+rng.Float64()*2)*1000) / 1000
		beforeE, beforeS, beforeT := chargeFeeBeforeCutover(qty, price)
		elec, svc, total := ChargeFee(qty, price)
		if elec != beforeE || svc != beforeS || total != beforeT {
			t.Fatalf("随机对照失败 qty=%v price=%v 得到 %v/%v/%v 改造前 %v/%v/%v", qty, price, elec, svc, total, beforeE, beforeS, beforeT)
		}
		fromDec := PriceFloat(DecimalFromFloat(price))
		decE, decS, decT := ChargeFee(qty, fromDec)
		if decE != beforeE || decS != beforeS || decT != beforeT {
			t.Fatalf("Decimal128 电价计费与改造前不一致 qty=%v price=%v 得到 %v/%v/%v 改造前 %v/%v/%v", qty, price, decE, decS, decT, beforeE, beforeS, beforeT)
		}
		ef, sf, tf := ChargeFeeFen(qty, price)
		if FenToYuan(ef) != beforeE || FenToYuan(sf) != beforeS || FenToYuan(tf) != beforeT {
			t.Fatalf("分值还原后与改造前不一致 qty=%v price=%v", qty, price)
		}
	}
}

// chargeFeeBeforeCutover 复现改造前 order_handlers 的计费顺序：float64 乘法后依次 round2。
func chargeFeeBeforeCutover(qty, price float64) (elec, svc, total float64) {
	elec = math.Round(qty*price*100) / 100
	svc = math.Round(qty*0.2*100) / 100
	total = math.Round((elec+svc)*100) / 100
	return
}

func TestElectricityPriceKeepsThreeDecimals(t *testing.T) {
	d, err := DecimalFromText("1.236")
	if err != nil {
		t.Fatal(err)
	}
	if PriceText(d) != "1.236" && PriceFloat(d) != 1.236 {
		t.Fatalf("三位电价丢失: text=%s float=%v", PriceText(d), PriceFloat(d))
	}
	if PriceFloat(d) != 1.236 {
		t.Fatalf("Decimal128 转 float64 得到 %v", PriceFloat(d))
	}
	rounded, err := DecimalFromText("1.24")
	if err != nil {
		t.Fatal(err)
	}
	elec, _, total := ChargeFee(1.50, PriceFloat(d))
	badE, _, badT := ChargeFee(1.50, PriceFloat(rounded))
	if elec != 1.85 || total != 2.15 {
		t.Fatalf("三位电价计费得到 %v/%v", elec, total)
	}
	if badE == elec && badT == total {
		t.Fatal("反证失败：先把电价收成两位后结果仍相同，无法证明保留三位")
	}
	fromDouble := DecimalFromFloat(1.236)
	if PriceFloat(fromDouble) != 1.236 {
		t.Fatalf("旧 double 最短文本转换丢失三位: %v", PriceFloat(fromDouble))
	}
	var _ primitive.Decimal128 = d
}
