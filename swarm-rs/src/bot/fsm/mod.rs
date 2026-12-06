use std::collections::HashMap;
use std::sync::Arc;

use crate::bot::matcher::{
    compile_rules, has_any_affordable_rule, try_match_item, CompiledRule, SnipeHit,
};
use crate::bot::profile::FarmProfile;
use crate::proto::codec::Packet;
use crate::proto::tx;
use crate::state::SessionState;
use crate::text::{classify_maintenance, MaintenanceKind};
use crate::world::graph::MapGraph;
use crate::world::shared::SharedWorld;
use crate::world::xmap::Navigator;

mod actions;
pub use actions::compute_next_scan_time;

#[derive(Debug, Clone)]
pub enum BotEvent {
    SnipeBought { message: String, hit: SnipeHit },
    SnipeLimit(String),
    SnipeLog(String),
    MaintNotice(String),
    ServerMaintenance(String),
    StuckRestart(String),
    RequestExit,
}

#[derive(Clone, Debug)]
struct PendingBuy {
    hit: SnipeHit,
    sent_at: i64,
    gold_before: i64,
    gem_before: i32,
    bag_before: usize,
}

pub struct BotFsm {
    pub profile: FarmProfile,
    pub compiled_rules: Vec<CompiledRule>,
    pub assigned_tabs: Vec<usize>,
    pub assigned_tabs_label: String,
    pub stagger_offset_ms: i64,
    pub group_size: usize,
    pub slot_index: usize,

    pub override_map_id: Option<u16>,
    pub override_zone_mode: String,
    pub override_zone_id: i8,
    pub pending_zone_switch: Option<i8>,
    pub paused: bool,
    pub fsm_state: String,
    pub status_text: String,

    pub scan_count: i64,
    pub bought_count: i32,
    pub spent_gold: i64,
    pub spent_gem: i32,
    pub last_bought_summary: String,
    pub last_scan_latency_ms: i64,
    pub cooldown_remain_sec: i32,

    nav: Navigator,
    shop_initialized: bool,
    last_scan_sent_at: i64,
    last_shop_packet_at: i64,
    next_scan_at: i64,
    scan_cursor: usize,
    force_reopen_once: bool,
    pending_buy: Option<PendingBuy>,
    bought_blacklist: HashMap<i16, i64>,
    cooldown_until: i64,
    last_limit_check_at: i64,
    limit_notified: bool,
    limit_reason: String,

    last_dead_req_ms: i64,
    last_bean_ms: i64,
    last_zone_req_ms: i64,
    last_npc_move_ms: i64,
    npc_open_stage: u8,
    npc_menu_sent_at: i64,
    npc_fail_streak: u32,
    menu_keywords: Vec<String>,
    last_nudge_at: i64,
    nudge_dir: i16,
    last_jump_at: i64,
    jump_anchor_y: i16,
    jump_anchor_map: u16,
}

impl BotFsm {
    pub fn new(profile: FarmProfile) -> Self {
        let mut f = Self {
            compiled_rules: Vec::new(),
            assigned_tabs: vec![0, 1, 2, 3],
            assigned_tabs_label: "1,2,3,4".to_string(),
            stagger_offset_ms: 0,
            group_size: 1,
            slot_index: 0,
            override_map_id: None,
            override_zone_mode: "profile".to_string(),
            override_zone_id: 0,
            pending_zone_switch: None,
            paused: false,
            fsm_state: "LOGIN".to_string(),
            status_text: "Đang đăng nhập...".to_string(),
            scan_count: 0,
            bought_count: 0,
            spent_gold: 0,
            spent_gem: 0,
            last_bought_summary: String::new(),
            last_scan_latency_ms: 0,
            cooldown_remain_sec: 0,
            nav: Navigator::default(),
            shop_initialized: false,
            last_scan_sent_at: 0,
            last_shop_packet_at: 0,
            next_scan_at: 0,
            scan_cursor: 0,
            force_reopen_once: false,
            pending_buy: None,
            bought_blacklist: HashMap::new(),
            cooldown_until: 0,
            last_limit_check_at: 0,
            limit_notified: false,
            limit_reason: String::new(),
            last_dead_req_ms: 0,
            last_bean_ms: 0,
            last_zone_req_ms: 0,
            last_npc_move_ms: 0,
            npc_open_stage: 0,
            npc_menu_sent_at: 0,
            npc_fail_streak: 0,
            menu_keywords: Vec::new(),
            last_nudge_at: 0,
            nudge_dir: 1,
            last_jump_at: 0,
            jump_anchor_y: -1,
            jump_anchor_map: u16::MAX,
            profile: FarmProfile::default(),
        };
        f.apply_profile(profile);
        f
    }

    pub fn apply_profile(&mut self, prof: FarmProfile) {
        self.compiled_rules = compile_rules(&prof.snipe_rules);
        if self.group_size <= 1 {
            self.set_tabs(&prof.snipe_tabs);
        }
        self.menu_keywords = actions::split_keywords(&prof.snipe_menu_keyword, &["kygui", "kigui", "muaban"]);
        self.limit_notified = false;
        self.limit_reason.clear();
        self.scan_cursor = 0;
        self.profile = prof;
    }

    pub fn apply_dispatch(&mut self, tabs: Option<&[i32]>, stagger_ms: i64, slot_idx: usize, grp_size: usize) {
        self.stagger_offset_ms = stagger_ms.max(0);
        self.slot_index = slot_idx;
        self.group_size = grp_size.max(1);
        if let Some(t) = tabs {
            if !t.is_empty() {
                self.set_tabs(t);
            } else {
                let pt = self.profile.snipe_tabs.clone();
                self.set_tabs(&pt);
            }
        }
        self.scan_cursor = 0;
    }

    fn set_tabs(&mut self, raw: &[i32]) {
        let mut clean: Vec<usize> = raw
            .iter()
            .copied()
            .filter(|&t| (0..=3).contains(&t))
            .map(|t| t as usize)
            .collect();
        clean.sort_unstable();
        clean.dedup();
        if clean.is_empty() {
            clean = vec![0, 1, 2, 3];
        }
        self.assigned_tabs_label = clean.iter().map(|t| (t + 1).to_string()).collect::<Vec<_>>().join(",");
        self.assigned_tabs = clean;
    }

    pub fn set_state(&mut self, st: &str, msg: &str) {
        self.fsm_state = st.to_string();
        self.status_text = msg.to_string();
    }

    pub fn on_reconnect(&mut self) {
        self.shop_initialized = false;
        self.pending_buy = None;
        self.npc_open_stage = 0;
        self.npc_menu_sent_at = 0;
        self.force_reopen_once = false;
        self.jump_anchor_y = -1;
        self.jump_anchor_map = u16::MAX;
        self.nav.cancel();
    }

    pub fn on_map_loaded(&mut self, map_id: u16, _now_ms: i64) {
        if map_id != self.resolve_snipe_map_id() {
            self.shop_initialized = false;
            self.npc_open_stage = 0;
        }
        self.jump_anchor_y = -1;
        self.jump_anchor_map = u16::MAX;
    }

    pub fn resolve_snipe_map_id(&self) -> u16 {
        if let Some(m) = self.override_map_id {
            return m;
        }
        if self.profile.snipe_map_id >= 0 {
            return self.profile.snipe_map_id as u16;
        }
        84
    }

    /// 0ms immediate-buy check fired right after `rx::handle_packet` parses `-44` (shopType=2) or `-100`.
    pub fn on_kigui_received(&mut self, st: &mut SessionState, world: &Arc<SharedWorld>, now_ms: i64) -> Vec<Packet> {
        let mask = st.kigui_dirty_mask;
        if mask == 0 {
            return Vec::new();
        }
        st.kigui_dirty_mask = 0;
        self.shop_initialized = true;
        self.last_shop_packet_at = now_ms;
        self.force_reopen_once = false;
        self.npc_open_stage = 0;
        if self.last_scan_sent_at > 0 && now_ms >= self.last_scan_sent_at && now_ms - self.last_scan_sent_at < 10_000 {
            self.last_scan_latency_ms = now_ms - self.last_scan_sent_at;
        }
        self.scan_count += 1;

        if self.paused || !self.profile.snipe_enabled || self.compiled_rules.is_empty() {
            return Vec::new();
        }
        if self.pending_buy.is_some() || now_ms < self.cooldown_until {
            return Vec::new();
        }
        let bag_free = st.free_bag_slots();
        if bag_free == 0 {
            return Vec::new();
        }
        self.bought_blacklist.retain(|_, &mut until| now_ms < until);

        let tabs = self.assigned_tabs.clone();
        for tab in tabs {
            if tab >= 4 || (mask & (1u8 << tab)) == 0 {
                continue;
            }
            for it in &st.kigui_tabs[tab] {
                if let Some(&until) = self.bought_blacklist.get(&it.item_id) {
                    if now_ms < until {
                        continue;
                    }
                }
                if let Some(hit) = try_match_item(
                    it,
                    &self.compiled_rules,
                    self.profile.snipe_skip_own_item,
                    st.xu,
                    st.luong,
                    bag_free,
                    world,
                ) {
                    self.bought_blacklist.insert(hit.item_id, now_ms + 15_000);
                    let buy_pkt = tx::kigui_buy(hit.item_id, hit.money_type, hit.total_price);
                    let status = format!("⚡ Đang chốt mua [{}] {} x{}...", hit.template_id, hit.item_name, hit.quantity);
                    self.pending_buy = Some(PendingBuy {
                        hit,
                        sent_at: now_ms,
                        gold_before: st.xu,
                        gem_before: st.luong,
                        bag_before: st.bag.iter().filter(|s| s.is_some()).count(),
                    });
                    self.set_state("BUY_PENDING", &status);
                    return vec![buy_pkt];
                }
            }
        }
        Vec::new()
    }

    pub fn tick(
        &mut self,
        st: &mut SessionState,
        graph: &Arc<MapGraph>,
        world: &Arc<SharedWorld>,
        now_ms: i64,
    ) -> (Vec<Packet>, Vec<BotEvent>) {
        let mut pkts = Vec::new();
        let mut evs = Vec::new();

        // Drain server dialogs & info notices
        let notices: Vec<String> = st.pending_dialog_queue.drain(..).chain(st.pending_info_queue.drain(..)).collect();
        for raw in notices {
            match classify_maintenance(&raw) {
                MaintenanceKind::Imminent | MaintenanceKind::Active => {
                    evs.push(BotEvent::ServerMaintenance(format!("imminent|{}", raw.trim())));
                    return (pkts, evs);
                }
                MaintenanceKind::AdvanceWarning => evs.push(BotEvent::MaintNotice(raw.trim().to_string())),
                MaintenanceKind::None => {}
            }
            self.handle_server_notice(&raw, now_ms, &mut evs);
        }

        if self.paused {
            self.npc_open_stage = 0;
            self.pending_buy = None;
            self.cooldown_remain_sec = 0;
            self.set_state("PAUSED", "Tạm dừng theo lệnh QLTK");
            return (pkts, evs);
        }
        if !self.profile.snipe_enabled {
            self.set_state("IDLE", "Chưa bật KS Ký Gửi trong Profile");
            return (pkts, evs);
        }
        if self.compiled_rules.is_empty() {
            self.set_state("IDLE", "Chưa có Rule săn đồ nào được bật");
            return (pkts, evs);
        }

        if let Some(req_z) = self.pending_zone_switch.take() {
            if req_z >= 0 && req_z != st.zone_id {
                self.shop_initialized = false;
                pkts.push(tx::request_change_zone(req_z));
                self.set_state("TRAVEL", &format!("Chuyển sang Khu {}...", req_z));
                return (pkts, evs);
            }
        }

        // P1: Dead / Bean
        if st.is_die || st.hp <= 0 {
            self.shop_initialized = false;
            self.pending_buy = None;
            self.set_state("DEAD", "Nhân vật chết — đang hồi sinh về nhà");
            if self.last_dead_req_ms == 0 || now_ms - self.last_dead_req_ms >= 2000 {
                self.last_dead_req_ms = now_ms;
                pkts.push(tx::return_town_from_dead());
            }
            return (pkts, evs);
        }

        if (st.hp_percent() <= self.profile.auto_bean_hp || st.mp_percent() <= self.profile.auto_bean_mp)
            && (self.last_bean_ms == 0 || now_ms - self.last_bean_ms >= 2500)
        {
            if let Some(bt) = st.find_bean_template_id(world) {
                self.last_bean_ms = now_ms;
                pkts.push(tx::use_item(0, 1, -1, bt));
            }
        }

        // P2: PendingBuy confirmation via wallet/bag delta
        if let Some(pb) = self.pending_buy.clone() {
            let money_dropped = (pb.hit.money_type == 0 && st.xu <= pb.gold_before - pb.hit.total_price as i64)
                || (pb.hit.money_type == 1 && st.luong <= pb.gem_before - pb.hit.total_price);
            let bag_grew = st.bag.iter().filter(|s| s.is_some()).count() > pb.bag_before;
            if money_dropped || bag_grew {
                self.confirm_buy_success(now_ms, &mut evs);
                return (pkts, evs);
            }
            if now_ms - pb.sent_at >= 2500 {
                self.pending_buy = None;
                self.set_state("SCANNING", "Hết chờ xác nhận mua — quét tiếp...");
            }
            return (pkts, evs);
        }

        // P3: Bag / Budget limit check
        if self.last_limit_check_at == 0 || now_ms - self.last_limit_check_at >= 2000 {
            self.last_limit_check_at = now_ms;
            if st.free_bag_slots() == 0 && !st.bag.is_empty() {
                self.enter_limit_paused(format!("Hành trang đã đầy ({}/{})", st.bag.len(), st.bag.len()), &mut evs);
                return (pkts, evs);
            }
            if !has_any_affordable_rule(&self.compiled_rules, st.xu, st.luong) {
                self.enter_limit_paused("Hết Vàng/Ngọc để mua các Rule đang bật".to_string(), &mut evs);
                return (pkts, evs);
            }
            if self.limit_notified {
                self.limit_notified = false;
                self.limit_reason.clear();
            }
        }
        if self.limit_notified {
            let r = self.limit_reason.clone();
            self.set_state("PAUSED_LIMIT", &r);
            return (pkts, evs);
        }

        // P4: Cooldown after buy
        if now_ms < self.cooldown_until {
            self.step_anti_afk(st, now_ms, &mut pkts);
            self.cooldown_remain_sec = ((self.cooldown_until - now_ms + 999) / 1000) as i32;
            let msg = format!("🎯 Nghỉ sau mua còn {}s · {}", self.cooldown_remain_sec, self.last_bought_summary);
            self.set_state("COOLDOWN", &msg);
            return (pkts, evs);
        }
        self.cooldown_remain_sec = 0;

        // P5: Travel to KyGui Map + optional fixed zone
        let dst_map = self.resolve_snipe_map_id();
        if st.map_id != dst_map {
            self.shop_initialized = false;
            self.npc_open_stage = 0;
            self.set_state("TRAVEL", &format!("Đang Xmap tới Map Ký Gửi ({})", dst_map));
            self.nav.goto(dst_map, st.map_id);
            let np = self.nav.tick(st, graph, world, now_ms);
            pkts.extend(np);
            return (pkts, evs);
        }
        self.nav.cancel();

        let is_fixed = self.override_zone_mode == "fixed"
            || (self.override_zone_mode == "profile" && self.profile.zone_strategy == "fixed");
        let target_zone = if self.override_zone_mode == "fixed" {
            self.override_zone_id
        } else {
            self.profile.fixed_zone_id as i8
        };
        if is_fixed && target_zone >= 0 && st.zone_id != target_zone {
            if self.last_zone_req_ms == 0 || now_ms - self.last_zone_req_ms >= 5000 {
                self.last_zone_req_ms = now_ms;
                self.shop_initialized = false;
                pkts.push(tx::request_change_zone(target_zone));
                self.set_state("TRAVEL", &format!("Chuyển sang Khu {}...", target_zone));
            }
            return (pkts, evs);
        }

        // P6: Anti-AFK
        self.step_anti_afk(st, now_ms, &mut pkts);

        // P7: Open NPC Shop (-44)
        let use_reopen_npc = self.profile.snipe_scan_mode.eq_ignore_ascii_case("reopen_npc");
        if !self.shop_initialized || self.force_reopen_once {
            self.step_open_npc_shop(st, now_ms, &mut pkts, &mut evs);
            return (pkts, evs);
        }

        if !use_reopen_npc && self.last_scan_sent_at > self.last_shop_packet_at && now_ms - self.last_scan_sent_at >= 2500 {
            self.force_reopen_once = true;
            self.shop_initialized = false;
            self.npc_open_stage = 0;
            self.set_state("OPEN_NPC", "Làm mới phiên Ký Gửi (mở lại NPC)...");
            return (pkts, evs);
        }

        // P8: Next scan according to ScanDelayMs + StaggerOffsetMs
        if now_ms < self.next_scan_at {
            return (pkts, evs);
        }
        let delay = self.profile.snipe_scan_delay_ms.max(50) as i64;
        self.next_scan_at = compute_next_scan_time(now_ms, delay, self.stagger_offset_ms, self.group_size);

        if use_reopen_npc {
            self.force_reopen_once = true;
            self.npc_open_stage = 0;
            self.step_open_npc_shop(st, now_ms, &mut pkts, &mut evs);
            return (pkts, evs);
        }

        self.send_next_fast_scan(st, now_ms, &mut pkts);
        (pkts, evs)
    }
}
