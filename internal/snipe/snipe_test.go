package snipe

import (
	"hteam/modx-autokskigui/internal/model"
	"reflect"
	"testing"
)

func TestMatchItem_UnitVsTotalAndOptions(t *testing.T) {
	rules := []model.SnipeRule{
		{
			ID:        "r1",
			Enabled:   true,
			Name:      "Khúc mía rẻ",
			ItemIDs:   "750;65;1612",
			Currency:  "gold",
			PriceMode: "unit",
			MaxPrice:  500000,
			MinQty:    1,
			MaxQty:    99,
		},
		{
			ID:        "r2",
			Enabled:   true,
			Name:      "Giày thần 3 sao",
			ItemIDs:   "565",
			Currency:  "gold",
			PriceMode: "total",
			MaxPrice:  50000000,
			MinQty:    1,
			MaxQty:    1,
			Options:   "107:3;50:10",
		},
		{
			ID:        "r3",
			Enabled:   true,
			Name:      "Đồ ngọc",
			ItemIDs:   "457",
			Currency:  "gem",
			PriceMode: "total",
			MaxPrice:  20,
			MinQty:    1,
			MaxQty:    10,
		},
	}

	// 1. Khúc mía bán 300k tổng x12 -> đơn giá 25k <= 500k -> MATCH
	res := MatchItem(ShopItem{
		TemplateID: 1612,
		ItemID:     9001,
		BuyCoin:    300000,
		Quantity:   12,
		IsMe:       false,
	}, rules, true, 8000000, 10, 5)
	if !res.Matched || res.Rule.ID != "r1" || res.MoneyType != 0 || res.UnitPrice != 25000 {
		t.Fatalf("expected match r1, got %+v", res)
	}

	// 2. Đồ của chính mình -> bị chặn khi skipOwn=true
	resOwn := MatchItem(ShopItem{
		TemplateID: 1612,
		ItemID:     9002,
		BuyCoin:    100000,
		Quantity:   1,
		IsMe:       true,
	}, rules, true, 8000000, 10, 5)
	if resOwn.Matched {
		t.Fatalf("expected own item to be skipped")
	}

	// 3. Hành trang đầy -> không mua
	resFull := MatchItem(ShopItem{
		TemplateID: 1612,
		ItemID:     9003,
		BuyCoin:    100000,
		Quantity:   1,
	}, rules, true, 8000000, 10, 0)
	if resFull.Matched {
		t.Fatalf("expected full bag to skip buying")
	}

	// 4. Giày thần 2 sao (thiếu 3 sao) -> không khớp r2
	resLowStar := MatchItem(ShopItem{
		TemplateID: 565,
		ItemID:     9004,
		BuyCoin:    20000000,
		Quantity:   1,
		Options:    map[int]int{107: 2, 50: 15},
	}, rules, true, 100000000, 10, 5)
	if resLowStar.Matched {
		t.Fatalf("expected 2-star item not to match 3-star option cond")
	}

	// 5. Giày thần 3 sao + 12% SD -> khớp r2
	resGoodStar := MatchItem(ShopItem{
		TemplateID: 565,
		ItemID:     9005,
		BuyCoin:    45000000,
		Quantity:   1,
		Options:    map[int]int{107: 3, 50: 12},
	}, rules, true, 100000000, 10, 5)
	if !resGoodStar.Matched || resGoodStar.Rule.ID != "r2" {
		t.Fatalf("expected match r2, got %+v", resGoodStar)
	}

	// 6. Mua bằng ngọc
	resGem := MatchItem(ShopItem{
		TemplateID: 457,
		ItemID:     9006,
		BuyGold:    15,
		Quantity:   1,
	}, rules, true, 0, 50, 2)
	if !resGem.Matched || resGem.Currency != "gem" || resGem.MoneyType != 1 {
		t.Fatalf("expected gem match r3, got %+v", resGem)
	}
}

func TestComputeDispatch_StaggerAndSplitTabs(t *testing.T) {
	// Stagger 3 acc cùng server/profile với delay 150ms -> 0ms, 50ms, 100ms
	staggerRes := ComputeDispatch([]AccountInput{
		{AccountID: "a3", ServerID: "sv1", ProfileID: "p1", MultiMode: "stagger", ScanDelayMs: 150, Tabs: []int{0, 1, 2, 3}},
		{AccountID: "a1", ServerID: "sv1", ProfileID: "p1", MultiMode: "stagger", ScanDelayMs: 150, Tabs: []int{0, 1, 2, 3}},
		{AccountID: "a2", ServerID: "sv1", ProfileID: "p1", MultiMode: "stagger", ScanDelayMs: 150, Tabs: []int{0, 1, 2, 3}},
	})
	if staggerRes["a1"].StaggerOffsetMs != 0 || staggerRes["a2"].StaggerOffsetMs != 50 || staggerRes["a3"].StaggerOffsetMs != 100 {
		t.Fatalf("unexpected stagger offsets: %+v", staggerRes)
	}

	// Split tabs 2 acc -> [0,2] và [1,3]
	splitRes := ComputeDispatch([]AccountInput{
		{AccountID: "b1", ServerID: "sv2", ProfileID: "p2", MultiMode: "split_tabs", ScanDelayMs: 120, Tabs: []int{0, 1, 2, 3}},
		{AccountID: "b2", ServerID: "sv2", ProfileID: "p2", MultiMode: "split_tabs", ScanDelayMs: 120, Tabs: []int{0, 1, 2, 3}},
	})
	if !reflect.DeepEqual(splitRes["b1"].AssignedTabs, []int{0, 2}) || !reflect.DeepEqual(splitRes["b2"].AssignedTabs, []int{1, 3}) {
		t.Fatalf("unexpected split tabs: %+v", splitRes)
	}
}
