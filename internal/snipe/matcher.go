package snipe

import (
	"hteam/modx-autokskigui/internal/model"
	"sort"
	"strconv"
	"strings"
)

// ShopItem đại diện 1 món đồ đọc được từ gói tin Cửa Hàng Ký Gửi (-44 / -100) để đối chiếu với SnipeRule.
type ShopItem struct {
	TemplateID int
	ItemID     int
	Name       string
	BuyCoin    int64 // Giá vàng (>0 là bán bằng vàng)
	BuyGold    int64 // Giá ngọc (>0 là bán bằng ngọc)
	Quantity   int
	IsMe       bool
	Options    map[int]int // optionID -> max param trên món đồ
}

// MatchResult kết quả khớp kèo giữa ShopItem và SnipeRule.
type MatchResult struct {
	Matched    bool
	Rule       model.SnipeRule
	Currency   string // "gold" | "gem"
	MoneyType  int    // 0 = vàng, 1 = ngọc (khớp Service.kigui action=3)
	TotalPrice int64
	UnitPrice  int64
}

// ParseIDList tách danh sách số nguyên cách nhau bởi ';', ',' hoặc khoảng trắng (bỏ qua phần tử rỗng/thừa).
func ParseIDList(raw string) []int {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ';' || r == ',' || r == ' ' || r == '\t' || r == '\n'
	})
	seen := make(map[int]bool, len(parts))
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		v, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || v < 0 || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

// OptionCond điều kiện chỉ số tùy chọn trên món đồ (id bắt buộc, minParam >= 0 là ngưỡng tối thiểu).
type OptionCond struct {
	ID       int
	MinParam int
}

// ParseOptionConds parse chuỗi lọc Options: "107:3;50:15;73" -> [{107,3},{50,15},{73,0}].
func ParseOptionConds(raw string) []OptionCond {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ';' || r == ','
	})
	out := make([]OptionCond, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if idx := strings.IndexAny(p, ":="); idx >= 0 {
			idStr := strings.TrimSpace(p[:idx])
			valStr := strings.TrimSpace(p[idx+1:])
			id, err1 := strconv.Atoi(idStr)
			val, err2 := strconv.Atoi(valStr)
			if err1 == nil && id >= 0 {
				if err2 != nil || val < 0 {
					val = 0
				}
				out = append(out, OptionCond{ID: id, MinParam: val})
			}
		} else if id, err := strconv.Atoi(p); err == nil && id >= 0 {
			out = append(out, OptionCond{ID: id, MinParam: 0})
		}
	}
	return out
}

// MatchItem kiểm tra 1 ShopItem theo danh sách SnipeRule (trả về rule đầu tiên khớp).
// Logic này đồng bộ 1-1 với KyGuiSnipeEngine.TryMatchRule bên C#.
func MatchItem(item ShopItem, rules []model.SnipeRule, skipOwn bool, myGold int64, myGem int64, bagFree int) MatchResult {
	if bagFree <= 0 {
		return MatchResult{}
	}
	if skipOwn && item.IsMe {
		return MatchResult{}
	}
	qty := item.Quantity
	if qty <= 0 {
		qty = 1
	}

	for _, rule := range rules {
		if !rule.Enabled || rule.MaxPrice <= 0 {
			continue
		}
		ids := ParseIDList(rule.ItemIDs)
		if len(ids) > 0 {
			found := false
			for _, id := range ids {
				if id == item.TemplateID {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		minQ := rule.MinQty
		if minQ <= 0 {
			minQ = 1
		}
		if qty < minQ {
			continue
		}
		if rule.MaxQty > 0 && qty > rule.MaxQty {
			continue
		}

		// Xác định loại tiền & kiểm tra đủ tiền trong túi
		curMode := strings.ToLower(strings.TrimSpace(rule.Currency))
		if curMode == "" {
			curMode = "gold"
		}
		var chosenCur string
		var moneyType int
		var totalPrice int64

		checkGold := (curMode == "gold" || curMode == "any") && item.BuyCoin > 0 && myGold >= item.BuyCoin
		checkGem := (curMode == "gem" || curMode == "any") && item.BuyGold > 0 && myGem >= item.BuyGold

		priceMode := strings.ToLower(strings.TrimSpace(rule.PriceMode))
		if priceMode == "" {
			priceMode = "unit"
		}

		if checkGold {
			unit := item.BuyCoin / int64(qty)
			comparePrice := item.BuyCoin
			if priceMode == "unit" {
				comparePrice = unit
			}
			if comparePrice <= rule.MaxPrice {
				chosenCur = "gold"
				moneyType = 0
				totalPrice = item.BuyCoin
			}
		}
		if chosenCur == "" && checkGem {
			unit := item.BuyGold / int64(qty)
			comparePrice := item.BuyGold
			if priceMode == "unit" {
				comparePrice = unit
			}
			if comparePrice <= rule.MaxPrice {
				chosenCur = "gem"
				moneyType = 1
				totalPrice = item.BuyGold
			}
		}
		if chosenCur == "" {
			continue
		}

		// Kiểm tra Options nếu có
		conds := ParseOptionConds(rule.Options)
		optOK := true
		for _, c := range conds {
			val, exists := item.Options[c.ID]
			if !exists || val < c.MinParam {
				optOK = false
				break
			}
		}
		if !optOK {
			continue
		}

		return MatchResult{
			Matched:    true,
			Rule:       rule,
			Currency:   chosenCur,
			MoneyType:  moneyType,
			TotalPrice: totalPrice,
			UnitPrice:  totalPrice / int64(qty),
		}
	}
	return MatchResult{}
}

// ItemStat thống kê nhanh theo từng món đồ đã húp.
type ItemStat struct {
	TemplateID int    `json:"template_id"`
	ItemName   string `json:"item_name"`
	Count      int    `json:"count"`
	TotalQty   int    `json:"total_qty"`
	SpentGold  int64  `json:"spent_gold"`
	SpentGem   int    `json:"spent_gem"`
}

// SnipeReport tổng hợp kết quả săn Ký Gửi hiển thị trên bảng giám sát.
type SnipeReport struct {
	TotalOrders int        `json:"total_orders"`
	TotalQty    int        `json:"total_qty"`
	TotalGold   int64      `json:"total_gold"`
	TotalGem    int        `json:"total_gem"`
	TopItems    []ItemStat `json:"top_items"`
}

// BuildReport tổng hợp báo cáo từ lịch sử húp hàng.
func BuildReport(history []model.SnipeHistoryEntry) SnipeReport {
	rep := SnipeReport{
		TopItems: []ItemStat{},
	}
	byTpl := make(map[int]*ItemStat)
	for _, h := range history {
		rep.TotalOrders++
		q := h.Quantity
		if q <= 0 {
			q = 1
		}
		rep.TotalQty += q
		if h.Currency == "gem" {
			rep.TotalGem += int(h.TotalPrice)
		} else {
			rep.TotalGold += h.TotalPrice
		}
		st, ok := byTpl[h.TemplateID]
		if !ok {
			name := h.ItemName
			if name == "" {
				name = "Item #" + strconv.Itoa(h.TemplateID)
			}
			st = &ItemStat{TemplateID: h.TemplateID, ItemName: name}
			byTpl[h.TemplateID] = st
		}
		st.Count++
		st.TotalQty += q
		if h.Currency == "gem" {
			st.SpentGem += int(h.TotalPrice)
		} else {
			st.SpentGold += h.TotalPrice
		}
	}
	for _, st := range byTpl {
		rep.TopItems = append(rep.TopItems, *st)
	}
	sort.Slice(rep.TopItems, func(i, j int) bool {
		if rep.TopItems[i].Count != rep.TopItems[j].Count {
			return rep.TopItems[i].Count > rep.TopItems[j].Count
		}
		return rep.TopItems[i].TemplateID < rep.TopItems[j].TemplateID
	})
	return rep
}
