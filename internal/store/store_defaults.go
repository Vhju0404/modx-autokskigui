package store

import (
	"hteam/modx-autokskigui/internal/model"
	"strings"
)

// DefaultOfficialServers nạp sẵn toàn bộ cụm Server NRO chính Teamobi theo NRlink2 chuẩn gốc (có thể thêm server lậu trong tab Cài Đặt).
func DefaultOfficialServers() []model.ServerConfig {
	return []model.ServerConfig{
		{ID: "sv1", Name: "Vũ trụ 1", Host: "dragon1.teamobi.com", Port: 14445},
		{ID: "sv2", Name: "Vũ trụ 2", Host: "dragon2.teamobi.com", Port: 14445},
		{ID: "sv3", Name: "Vũ trụ 3", Host: "dragon3.teamobi.com", Port: 14445},
		{ID: "sv4", Name: "Vũ trụ 4", Host: "dragon4.teamobi.com", Port: 14445},
		{ID: "sv5", Name: "Vũ trụ 5", Host: "dragon5.teamobi.com", Port: 14445},
		{ID: "sv6", Name: "Vũ trụ 6", Host: "dragon6.teamobi.com", Port: 14445},
		{ID: "sv7", Name: "Vũ trụ 7", Host: "dragon7.teamobi.com", Port: 14445},
		{ID: "sv8", Name: "Vũ trụ 8", Host: "dragon10.teamobi.com", Port: 14446},
		{ID: "sv9", Name: "Vũ trụ 9", Host: "dragon10.teamobi.com", Port: 14447},
		{ID: "sv10", Name: "Vũ trụ 10", Host: "dragon10.teamobi.com", Port: 14445},
		{ID: "sv11", Name: "Vũ trụ 11", Host: "dragon11.teamobi.com", Port: 14445},
		{ID: "sv12", Name: "Vũ trụ 12", Host: "dragon12.teamobi.com", Port: 14445},
		{ID: "sv13", Name: "Vũ trụ 13", Host: "dragon13.teamobi.com", Port: 14446},
		{ID: "sv14", Name: "Vũ trụ 14", Host: "dragon14.teamobi.com", Port: 18001},
		{ID: "sv15", Name: "Vũ trụ 15", Host: "dragon15.teamobi.com", Port: 14445},
		{ID: "super1", Name: "Super 1", Host: "dragon11.teamobi.com", Port: 14446},
		{ID: "super2", Name: "Super 2", Host: "dragonsuper.teamobi.com", Port: 17001},
		{ID: "super3", Name: "Super 3", Host: "dragonsuper3.teamobi.com", Port: 17001},
		{ID: "vip2", Name: "VIP 2", Host: "dragon11.teamobi.com", Port: 18001},
		{ID: "u1", Name: "Universe 1", Host: "dragon.indonaga.com", Port: 14445},
		{ID: "naga", Name: "Naga", Host: "dragon.indonaga.com", Port: 14446},
	}
}

func (s *Store) syncOfficialServersLocked() bool {
	defs := DefaultOfficialServers()
	defByID := make(map[string]model.ServerConfig, len(defs))
	for _, d := range defs {
		defByID[d.ID] = d
	}
	dirty := false
	seenID := make(map[string]bool, len(s.Servers))
	for i := range s.Servers {
		seenID[s.Servers[i].ID] = true
		if d, ok := defByID[s.Servers[i].ID]; ok && strings.TrimSpace(s.Servers[i].Host) == "" {
			s.Servers[i].Host = d.Host
			s.Servers[i].Port = d.Port
			dirty = true
		}
	}
	for _, d := range defs {
		if !seenID[d.ID] {
			s.Servers = append(s.Servers, d)
			seenID[d.ID] = true
			dirty = true
		}
	}
	return dirty
}

// DefaultFarmProfiles nạp sẵn 3 bộ kịch bản KS Ký Gửi thực chiến.
func DefaultFarmProfiles() []model.FarmProfile {
	base := func(id, name, desc string) model.FarmProfile {
		return model.FarmProfile{
			ID:                  id,
			Name:                name,
			Description:         desc,
			SnipeEnabled:        true,
			SnipeMapID:          84,
			SnipeNpcID:          -1,
			SnipeNpcName:        "ký gửi;kí gửi;king furry;santa",
			SnipeMenuKeyword:    "ký gửi;kí gửi;mua bán",
			SnipeMenuIndex:      -1,
			SnipeScanMode:       "fast_packet",
			SnipeTabs:           []int{0, 1, 2, 3},
			SnipePageMode:       "first",
			SnipeScanDelayMs:    120,
			SnipePostBuySec:     10,
			SnipeSkipOwnItem:    true,
			SnipeMultiMode:      "stagger",
			SnipeAntiAfkMode:    "nudge",
			SnipeAutoSkill:      false,
			SnipeSkillMode:      "ids",
			SnipeSkillIDs:       "24;0",
			ZoneStrategy:        "stay",
			FixedZoneID:         0,
			AutoBeanHP:          25,
			AutoBeanMP:          20,
			AutoAskClanBean:     false,
			GameSpeed:           1.0,
			CharSpeed:           9,
			TargetFPS:           20,
			BlackScreenVPS:      false,
			ShowMobGraphics:     false,
			ShowCharGraphics:    true,
			HorizontalInventory: true,
			HeadlessMode:        false,
			SnipeRules: []model.SnipeRule{
				{
					ID:        "rule_demo_item",
					Enabled:   true,
					Name:      "Vật phẩm sự kiện / Đậu 7 giá rẻ",
					ItemIDs:   "750;65;1612",
					Currency:  "gold",
					PriceMode: "unit",
					MaxPrice:  500000,
					MinQty:    1,
					MaxQty:    99,
					Options:   "",
				},
			},
		}
	}

	pFast := base("prof_ks_fast", "⚡ KS Siêu Tốc (Quét 100ms — Siêu Thị)", "Tự chạy tới Siêu Thị mở Ký Gửi, quét Tab 1–4 liên tục mỗi 100ms, thấy giá rẻ là mua ngay rồi nghỉ 10s.")
	pFast.SnipeScanDelayMs = 100
	pFast.SnipePageMode = "first"

	pMulti := base("prof_ks_multi", "🛡️ KS Nhiều Acc 24/7 (Chia Nhịp + Chống AFK)", "Treo nhiều acc cùng 1 server: tự chia nhịp quét luân phiên, quét cả trang đầu & cuối, nhích chống mất kết nối.")
	pMulti.SnipeScanDelayMs = 180
	pMulti.SnipePageMode = "both"
	pMulti.SnipeMultiMode = "stagger"
	pMulti.SnipeAntiAfkMode = "nudge"

	pVps := base("prof_ks_vps", "👻 KS Treo Ngầm VPS (Siêu Nhẹ + Chia Tab)", "Treo ẩn không cửa sổ cho VPS: mỗi acc canh riêng 1 Tab, màn đen, nhảy chống mất kết nối 24/7.")
	pVps.SnipeScanDelayMs = 150
	pVps.SnipeMultiMode = "split_tabs"
	pVps.SnipeAntiAfkMode = "nudge"
	pVps.TargetFPS = 12
	pVps.BlackScreenVPS = true
	pVps.ShowCharGraphics = false
	pVps.HeadlessMode = true

	return []model.FarmProfile{pFast, pMulti, pVps}
}

func DefaultScheduleWindows() []model.TimeWindow {
	return []model.TimeWindow{
		{Start: "06:00", End: "23:55"},
	}
}

func DefaultAppSettings() model.AppSettings {
	return model.AppSettings{
		SocketPort:         20296,
		UIPort:             20297,
		GameExePath:        `game\NroClient250.exe`,
		MaxTabs:            50,
		WindowWidth:        300,
		WindowHeight:       240,
		AutoArrangeGrid:    true,
		LoginDelayMinMs:    2000,
		LoginDelayMaxMs:    4000,
		MaxAccPerProxy:     2,
		AutoRotateProxy:    true,
		StartupTimeoutSec:  45,
		MaxRestarts10Min:   5,
		MaxTabRamMB:        380,
		ScheduleEnabled:    false,
		ScheduleWindows:    DefaultScheduleWindows(),
		MaintenanceEnabled: false,
		MaintenanceStart:   "02:55",
		MaintenanceEnd:     "04:05",
		TelegramEnabled:    false,
		NotifyOnSnipeBuy:   true,
		NotifyOnLimit:      true,
		NotifyOnProxyDie:   true,
		CaptchaAutoSolve:   true,
	}
}

// MapPreset danh sách map Ký Gửi phổ biến (có thể nhập tự do bất kỳ Map ID nào cho server lậu).
type MapPreset struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Planet string `json:"planet"`
}

func PresetSnipeMaps() []MapPreset {
	return []MapPreset{
		{ID: -1, Name: "Tự động theo Profile (mặc định 84 Siêu Thị)", Planet: "ALL"},
		{ID: 84, Name: "84 — Siêu Thị (Cửa hàng Ký gửi chuẩn NRO)", Planet: "ALL"},
		{ID: 5, Name: "5 — Đảo Kame (Santa / Ký gửi 1 số SV)", Planet: "TĐ"},
		{ID: 48, Name: "48 — Hành tinh Kaio / Map sự kiện SV", Planet: "ALL"},
		{ID: 0, Name: "0 — Làng Aru (Trái Đất)", Planet: "TĐ"},
		{ID: 7, Name: "7 — Làng Mori (Namek)", Planet: "NM"},
		{ID: 14, Name: "14 — Làng Kakarot (Xayda)", Planet: "XD"},
	}
}
