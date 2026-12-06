use serde::Deserialize;

#[derive(Clone, Debug, Deserialize)]
#[serde(default)]
pub struct SnipeRule {
    pub id: String,
    pub enabled: bool,
    pub name: String,
    pub item_ids: String,
    pub currency: String,
    pub price_mode: String,
    pub max_price: i64,
    pub min_qty: i32,
    pub max_qty: i32,
    pub options: String,
}

impl Default for SnipeRule {
    fn default() -> Self {
        Self {
            id: String::new(),
            enabled: true,
            name: String::new(),
            item_ids: String::new(),
            currency: "gold".to_string(),
            price_mode: "unit".to_string(),
            max_price: 0,
            min_qty: 1,
            max_qty: 0,
            options: String::new(),
        }
    }
}

#[derive(Clone, Debug, Deserialize)]
#[serde(default)]
pub struct FarmProfile {
    pub id: String,
    pub name: String,

    pub snipe_enabled: bool,
    pub snipe_map_id: i32,
    pub snipe_npc_id: i32,
    pub snipe_npc_name: String,
    pub snipe_menu_keyword: String,
    pub snipe_menu_index: i32,
    pub snipe_scan_mode: String,
    pub snipe_tabs: Vec<i32>,
    pub snipe_page_mode: String,
    pub snipe_scan_delay_ms: i32,
    pub snipe_post_buy_sec: i32,
    pub snipe_skip_own_item: bool,
    pub snipe_multi_mode: String,
    pub snipe_anti_afk_mode: String,
    pub snipe_auto_skill: bool,
    pub snipe_skill_mode: String,
    pub snipe_skill_ids: String,
    pub snipe_rules: Vec<SnipeRule>,

    pub zone_strategy: String,
    pub fixed_zone_id: i32,
    pub auto_bean_hp: i32,
    pub auto_bean_mp: i32,
    pub auto_ask_clan_bean: bool,
    pub preferred_gender: i8,
    pub char_name_prefix: String,
}

impl Default for FarmProfile {
    fn default() -> Self {
        Self {
            id: "prof_ks_fast".to_string(),
            name: "Mặc định".to_string(),
            snipe_enabled: true,
            snipe_map_id: 84,
            snipe_npc_id: -1,
            snipe_npc_name: "ký gửi;kí gửi;king furry;santa".to_string(),
            snipe_menu_keyword: "ký gửi;kí gửi;mua bán".to_string(),
            snipe_menu_index: -1,
            snipe_scan_mode: "fast_packet".to_string(),
            snipe_tabs: vec![0, 1, 2, 3],
            snipe_page_mode: "first".to_string(),
            snipe_scan_delay_ms: 120,
            snipe_post_buy_sec: 10,
            snipe_skip_own_item: true,
            snipe_multi_mode: "stagger".to_string(),
            snipe_anti_afk_mode: "nudge".to_string(),
            snipe_auto_skill: false,
            snipe_skill_mode: "ids".to_string(),
            snipe_skill_ids: "24;0".to_string(),
            snipe_rules: Vec::new(),
            zone_strategy: "stay".to_string(),
            fixed_zone_id: 0,
            auto_bean_hp: 25,
            auto_bean_mp: 20,
            auto_ask_clan_bean: false,
            preferred_gender: -1,
            char_name_prefix: "mx".to_string(),
        }
    }
}
