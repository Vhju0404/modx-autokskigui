package model

import "time"

// ServerConfig lưu thông tin cụm máy chủ NRO chính hoặc server tùy chỉnh (IP:Port).
type ServerConfig struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Host string `json:"host"`
	Port int    `json:"port"`
}

// Account lưu cấu hình 1 tài khoản săn Ký Gửi (mật khẩu lưu mã hóa AES-GCM trong PasswordEnc).
type Account struct {
	ID          string `json:"id"`
	Tag         string `json:"tag"`
	Username    string `json:"username"`
	Password    string `json:"password,omitempty"`     // chỉ dùng khi giao tiếp UI/RAM
	PasswordEnc string `json:"password_enc,omitempty"` // lưu mã hóa trên đĩa
	ServerID    string `json:"server_id"`
	ProfileID   string `json:"profile_id"`
	MapID       int    `json:"map_id"`    // -1 = dùng SnipeMapID của Profile (mặc định 84 Siêu Thị)
	ZoneMode    string `json:"zone_mode"` // "profile" | "empty" | "fixed"
	ZoneID      int    `json:"zone_id"`   // khu cố định nếu zone_mode == "fixed"
	CoordX      int    `json:"coord_x"`
	CoordY      int    `json:"coord_y"`
	ProxyID     string `json:"proxy_id"`               // "auto" | "home" | "custom" | proxy.ID
	CustomProxy string `json:"custom_proxy,omitempty"` // Proxy riêng gắn trực tiếp cho acc
	Done        bool   `json:"done"`
	DoneReason  string `json:"done_reason"`
	Note        string `json:"note"`
	CreatedAt   int64  `json:"created_at"`
}

// SnipeRule định nghĩa 1 kèo săn vật phẩm trên Cửa Hàng Ký Gửi.
type SnipeRule struct {
	ID        string `json:"id"`
	Enabled   bool   `json:"enabled"`
	Name      string `json:"name"`       // Tên gợi nhớ (vd: "Khúc mía rẻ", "Đậu 7", "Giày Thần 3 sao")
	ItemIDs   string `json:"item_ids"`   // 1 hoặc nhiều Template ID ngăn cách ';' hoặc ',' (vd: "750;65;1612")
	Currency  string `json:"currency"`   // "gold" | "gem" | "any"
	PriceMode string `json:"price_mode"` // "unit" (đơn giá) | "total" (giá tổng)
	MaxPrice  int64  `json:"max_price"`  // Giá trần (<= MaxPrice thì mua ngay)
	MinQty    int    `json:"min_qty"`    // Số lượng tối thiểu (mặc định 1)
	MaxQty    int    `json:"max_qty"`    // Số lượng tối đa (0 = không giới hạn)
	Options   string `json:"options"`    // Lọc chỉ số tùy chọn: "id" hoặc "id:minParam" cách nhau ';' (vd: "107:3;50:15")
}

// FarmProfile định nghĩa 1 bộ cấu hình KS Ký Gửi & tối ưu client độc lập.
type FarmProfile struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`

	// Cấu hình KS Ký Gửi cốt lõi
	SnipeEnabled     bool        `json:"snipe_enabled"`       // Bật/tắt tự săn ký gửi
	SnipeMapID       int         `json:"snipe_map_id"`        // Mặc định 84 (Siêu Thị)
	SnipeNpcID       int         `json:"snipe_npc_id"`        // -1 = tự dò theo tên NPC; >=0 = ưu tiên đúng NPC Template ID (vd 28)
	SnipeNpcName     string      `json:"snipe_npc_name"`      // Từ khóa tên NPC cách nhau ';' (vd: "ký gửi;kí gửi;king furry")
	SnipeMenuKeyword string      `json:"snipe_menu_keyword"`  // Từ khóa dòng menu (vd: "ký gửi;kí gửi;mua bán")
	SnipeMenuIndex   int         `json:"snipe_menu_index"`    // -1 = tự dò theo từ khóa; >=0 = ép chọn đúng index dòng menu
	SnipeScanMode    string      `json:"snipe_scan_mode"`     // "fast_packet" (kigui 4 + tự fallback NPC) | "reopen_npc"
	SnipeTabs        []int       `json:"snipe_tabs"`          // Danh sách tab cần quét 0..3 (mặc định [0,1,2,3])
	SnipePageMode    string      `json:"snipe_page_mode"`     // "first" | "last" | "both"
	SnipeScanDelayMs int         `json:"snipe_scan_delay_ms"` // Delay mở/làm mới shop (ms), mặc định 120ms, min 50ms
	SnipePostBuySec  int         `json:"snipe_post_buy_sec"`  // Dừng X giây sau khi mua thành công (mặc định 10s)
	SnipeSkipOwnItem bool        `json:"snipe_skip_own_item"` // Chặn mua lại đồ của chính acc mình (item.isMe != 0)
	SnipeMultiMode   string      `json:"snipe_multi_mode"`    // "stagger" (lệch pha) | "split_tabs" (chia tab) | "independent"
	SnipeAntiAfkMode string      `json:"snipe_anti_afk_mode"` // "nudge" (nhích 1px mỗi 10s) | "jump" (nhảy tại chỗ KOK) | "off"
	SnipeAutoSkill   bool        `json:"snipe_auto_skill"`    // Bật Auto Skill giữ kết nối / bật khiên
	SnipeSkillMode   string      `json:"snipe_skill_mode"`    // "ids" (theo ID) | "all" (tất cả)
	SnipeSkillIDs    string      `json:"snipe_skill_ids"`     // Danh sách Skill ID ngăn cách ';' (vd: "24;0")
	SnipeRules       []SnipeRule `json:"snipe_rules"`         // Danh sách kèo săn theo từng món

	// Khu & Sinh tồn cơ bản
	ZoneStrategy    string `json:"zone_strategy"` // "empty" | "fixed" | "stay"
	FixedZoneID     int    `json:"fixed_zone_id"`
	AutoBeanHP      int    `json:"auto_bean_hp"`
	AutoBeanMP      int    `json:"auto_bean_mp"`
	AutoAskClanBean bool   `json:"auto_ask_clan_bean"`

	// Tối ưu hiệu năng client & VPS
	GameSpeed           float64 `json:"game_speed"`           // Time.timeScale (1.0 - 5.0, giống Cheat)
	CharSpeed           int     `json:"char_speed"`           // Tốc độ chạy (mặc định 9)
	TargetFPS           int     `json:"target_fps"`           // Mặc định 15 cho VPS
	BlackScreenVPS      bool    `json:"black_screen_vps"`     // Chế độ màn đen siêu nhẹ
	ShowMobGraphics     bool    `json:"show_mob_graphics"`    // Hiện/ẩn quái
	ShowCharGraphics    bool    `json:"show_char_graphics"`   // Hiện/ẩn nhân vật & NPC
	HorizontalInventory bool    `json:"horizontal_inventory"` // Hành trang ngang 5 cột
	HeadlessMode        bool    `json:"headless_mode"`        // Chế độ ẩn tab Rust IOCP (không cửa sổ)
}

// ProxyItem lưu thông tin 1 proxy HTTP hoặc SOCKS5.
type ProxyItem struct {
	ID          string `json:"id"`
	Raw         string `json:"raw"`
	Type        string `json:"type"` // "http" | "socks5"
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	Status      string `json:"status"` // "unknown" | "live" | "die"
	PingMs      int64  `json:"ping_ms"`
	LastCheckAt int64  `json:"last_check_at"`
}

// SnipeHistoryEntry ghi nhận lịch sử mỗi món đồ đã húp thành công trên Cửa Hàng Ký Gửi.
type SnipeHistoryEntry struct {
	ID         string `json:"id"`
	AccountID  string `json:"account_id"`
	Username   string `json:"username"`
	ServerName string `json:"server_name"`
	RuleName   string `json:"rule_name"`
	TemplateID int    `json:"template_id"`
	ItemName   string `json:"item_name"`
	ItemID     int    `json:"item_id"`
	Quantity   int    `json:"quantity"`
	Currency   string `json:"currency"` // "gold" | "gem"
	TotalPrice int64  `json:"total_price"`
	UnitPrice  int64  `json:"unit_price"`
	Options    string `json:"options,omitempty"`
	BoughtAt   int64  `json:"bought_at"`
}

// AccountRuntime là trạng thái live nhận từ client game qua TCP NDJSON.
type AccountRuntime struct {
	AccountID         string   `json:"account_id"`
	Running           bool     `json:"running"`
	Connected         bool     `json:"connected"`
	Paused            bool     `json:"paused"`
	PID               int      `json:"pid"`
	HWND              uintptr  `json:"hwnd"`
	CharID            int      `json:"char_id"`
	CharName          string   `json:"char_name"`
	Planet            string   `json:"planet"` // "TĐ" | "NM" | "XD"
	Gender            int      `json:"gender"` // 0=TĐ, 1=NM, 2=XD
	MapID             int      `json:"map_id"`
	MapName           string   `json:"map_name"`
	ZoneID            int      `json:"zone_id"`
	ZonePlayers       int      `json:"zone_players"`
	ZoneMax           int      `json:"zone_max"`
	CX                int      `json:"cx"`
	CY                int      `json:"cy"`
	HP                int64    `json:"hp"`
	HPMax             int64    `json:"hp_max"`
	MP                int64    `json:"mp"`
	MPMax             int64    `json:"mp_max"`
	Power             int64    `json:"power"`
	Gold              int64    `json:"gold"`
	Gem               int      `json:"gem"`
	GemLock           int      `json:"gem_lock"`
	BagUsed           int      `json:"bag_used"`
	BagMax            int      `json:"bag_max"`
	BoxUsed           int      `json:"box_used"`
	BoxMax            int      `json:"box_max"`
	FSMState          string   `json:"fsm_state"` // IDLE | LOGIN | TRAVEL | OPEN_NPC | SCANNING | BUY_PENDING | COOLDOWN | PAUSED_LIMIT | DEAD | PAUSED | ERROR
	StatusText        string   `json:"status_text"`
	ActiveProxy       string   `json:"active_proxy"`
	BlackScreen       bool     `json:"black_screen"`
	Headless          bool     `json:"headless"`
	StartedAt         int64    `json:"started_at"`
	LastHeartbeat     int64    `json:"last_heartbeat"`
	RestartCount      int      `json:"restart_count"`
	RamMB             int      `json:"ram_mb"`
	LastError         string   `json:"last_error"`
	SnipeScanCount    int64    `json:"snipe_scan_count"`
	SnipeBoughtCount  int      `json:"snipe_bought_count"`
	SnipeSpentGold    int64    `json:"snipe_spent_gold"`
	SnipeSpentGem     int      `json:"snipe_spent_gem"`
	SnipeLastItem     string   `json:"snipe_last_item"`
	SnipeLastScanMs   int64    `json:"snipe_last_scan_ms"`
	SnipeAssignedTabs string   `json:"snipe_assigned_tabs"`
	SnipeStaggerMs    int      `json:"snipe_stagger_ms"`
	SnipeCooldownSec  int      `json:"snipe_cooldown_sec"`
	RecentEvents      []string `json:"recent_events,omitempty"`
}

// TimeWindow mô tả 1 ca chạy tự chọn trong ngày (HH:MM -> HH:MM).
type TimeWindow struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// AccountRow ghép Account + AccountRuntime + label cho bảng QLTK.
type AccountRow struct {
	Account     Account        `json:"account"`
	Runtime     AccountRuntime `json:"runtime"`
	ServerName  string         `json:"server_name"`
	ProfileName string         `json:"profile_name"`
	ProxyLabel  string         `json:"proxy_label"`
	ProxyStatus string         `json:"proxy_status"`
}

// AppSettings lưu cài đặt toàn cục (VPS, Socket, Lịch ca, Bảo trì, Xả RAM, Telegram).
type AppSettings struct {
	SocketPort        int    `json:"socket_port"`
	UIPort            int    `json:"ui_port"`
	GameExePath       string `json:"game_exe_path"`
	MaxTabs           int    `json:"max_tabs"`
	WindowWidth       int    `json:"window_width"`
	WindowHeight      int    `json:"window_height"`
	AutoArrangeGrid   bool   `json:"auto_arrange_grid"`
	LoginDelayMinMs   int    `json:"login_delay_min_ms"`
	LoginDelayMaxMs   int    `json:"login_delay_max_ms"`
	MaxAccPerProxy    int    `json:"max_acc_per_proxy"`
	AutoRotateProxy   bool   `json:"auto_rotate_proxy"`
	StartupTimeoutSec int    `json:"startup_timeout_sec"`
	MaxRestarts10Min  int    `json:"max_restarts_10min"`
	MaxTabRamMB       int    `json:"max_tab_ram_mb"`

	ScheduleEnabled bool         `json:"schedule_enabled"`
	ScheduleWindows []TimeWindow `json:"schedule_windows"`

	MaintenanceEnabled bool   `json:"maintenance_enabled"`
	MaintenanceStart   string `json:"maintenance_start"`
	MaintenanceEnd     string `json:"maintenance_end"`

	TelegramEnabled  bool   `json:"telegram_enabled"`
	TelegramBotToken string `json:"telegram_bot_token"`
	TelegramChatID   string `json:"telegram_chat_id"`
	NotifyOnSnipeBuy bool   `json:"notify_on_snipe_buy"`
	NotifyOnLimit    bool   `json:"notify_on_limit"`
	NotifyOnProxyDie bool   `json:"notify_on_proxy_die"`
	PrivacyMode      bool   `json:"privacy_mode"`

	CaptchaAutoSolve bool   `json:"captcha_auto_solve"`
	CaptchaURL       string `json:"captcha_url"`
	CaptchaAPIKey    string `json:"captcha_api_key"`
}

// LogEntry 1 dòng log sự kiện cho UI.
type LogEntry struct {
	Time      string `json:"time"`
	Level     string `json:"level"` // INFO | WARN | ERROR | LOOT
	Account   string `json:"account"`
	Message   string `json:"message"`
	Timestamp int64  `json:"timestamp"`
}

// DashboardSummary thống kê KPI trên thanh đầu trang.
type DashboardSummary struct {
	AutoRunning     bool   `json:"auto_running"`
	AutoRunMode     string `json:"auto_run_mode,omitempty"`
	InMaintenance   bool   `json:"in_maintenance"`
	OutsideSchedule bool   `json:"outside_schedule"`
	MaintReason     string `json:"maint_reason"`
	UIPort          int    `json:"ui_port"`
	SyncLocked      bool   `json:"sync_locked,omitempty"`
	PrivacyMode     bool   `json:"privacy_mode"`
	TotalAccounts   int    `json:"total_accounts"`
	RunningTabs     int    `json:"running_tabs"`
	MaxTabs         int    `json:"max_tabs"`
	ScanningTabs    int    `json:"scanning_tabs"`
	WarningAccounts int    `json:"warning_accounts"`
	LiveProxies     int    `json:"live_proxies"`
	TotalProxies    int    `json:"total_proxies"`
	TotalScans      int64  `json:"total_scans"`
	TotalBought     int    `json:"total_bought"`
	TotalSpentGold  int64  `json:"total_spent_gold"`
	TotalSpentGem   int    `json:"total_spent_gem"`
	ServerTimestamp int64  `json:"server_timestamp"`
}

// NowUnixMs trả Unix millisecond hiện tại.
func NowUnixMs() int64 {
	return time.Now().UnixMilli()
}
