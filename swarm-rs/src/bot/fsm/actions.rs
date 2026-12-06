use super::{BotEvent, BotFsm};
use crate::proto::codec::Packet;
use crate::proto::tx;
use crate::state::SessionState;
use crate::text::fold_vi;

impl BotFsm {
    pub(super) fn handle_server_notice(&mut self, raw: &str, now_ms: i64, evs: &mut Vec<BotEvent>) {
        let low = fold_vi(raw);
        if let Some(pb) = self.pending_buy.clone() {
            if low.contains("muathanhcong")
                || low.contains("bandamua")
                || low.contains("damuavatpham")
                || (low.contains("nhanduoc") && !low.contains("tubanvatpham"))
            {
                self.confirm_buy_success(now_ms, evs);
                return;
            }
            if low.contains("khongtontai")
                || low.contains("daduocmua")
                || low.contains("daban")
                || low.contains("khongtimthay")
                || low.contains("hethang")
                || low.contains("dabihuy")
            {
                self.pending_buy = None;
                evs.push(BotEvent::SnipeLog(format!(
                    "Trượt kèo [{}] {} ({})",
                    pb.hit.template_id,
                    pb.hit.item_name,
                    raw.trim()
                )));
                self.set_state("SCANNING", "Trượt kèo (người khác mua trước) — quét tiếp...");
                return;
            }
        }
        if low.contains("hanhtrangday") || low.contains("khongduotrong") || low.contains("itnhat1otrong") {
            self.pending_buy = None;
            self.enter_limit_paused("Hành trang đã đầy — cần dọn túi".to_string(), evs);
        } else if self.pending_buy.is_some() && (low.contains("khongduvang") || low.contains("khongdungoc")) {
            self.pending_buy = None;
            self.enter_limit_paused(raw.trim().to_string(), evs);
        }
    }

    pub(super) fn confirm_buy_success(&mut self, now_ms: i64, evs: &mut Vec<BotEvent>) {
        let Some(pb) = self.pending_buy.take() else {
            return;
        };
        let hit = pb.hit;
        self.bought_count += 1;
        if hit.money_type == 1 {
            self.spent_gem += hit.total_price;
        } else {
            self.spent_gold += hit.total_price as i64;
        }
        let cur_txt = if hit.money_type == 1 { "ngọc" } else { "vàng" };
        self.last_bought_summary = format!(
            "[{}] {} x{} · {} {}",
            hit.template_id,
            hit.item_name,
            hit.quantity,
            fmt_money_short(hit.total_price as i64),
            cur_txt
        );
        evs.push(BotEvent::SnipeBought {
            message: self.last_bought_summary.clone(),
            hit,
        });
        let pause_sec = self.profile.snipe_post_buy_sec.max(0);
        if pause_sec > 0 {
            self.cooldown_until = now_ms + pause_sec as i64 * 1000;
            self.cooldown_remain_sec = pause_sec;
            let msg = format!("🎯 Đã húp {} · nghỉ {}s", self.last_bought_summary, pause_sec);
            self.set_state("COOLDOWN", &msg);
        } else {
            self.cooldown_until = 0;
            self.cooldown_remain_sec = 0;
            let msg = format!("🎯 Đã húp {} · quét tiếp!", self.last_bought_summary);
            self.set_state("SCANNING", &msg);
        }
    }

    pub(super) fn enter_limit_paused(&mut self, reason: String, evs: &mut Vec<BotEvent>) {
        self.limit_reason = reason.clone();
        self.set_state("PAUSED_LIMIT", &reason);
        if !self.limit_notified {
            self.limit_notified = true;
            evs.push(BotEvent::SnipeLimit(reason));
        }
    }

    pub(super) fn step_open_npc_shop(
        &mut self,
        st: &mut SessionState,
        now_ms: i64,
        pkts: &mut Vec<Packet>,
        evs: &mut Vec<BotEvent>,
    ) {
        let npc = self.find_kigui_npc(st);
        let Some((npc_id, nx, ny)) = npc else {
            self.set_state("OPEN_NPC", &format!("Không thấy NPC Ký Gửi tại Map {}...", st.map_id));
            return;
        };
        if (st.cx - nx).abs() > 50 || (st.cy - ny).abs() > 80 {
            if self.last_npc_move_ms == 0 || now_ms - self.last_npc_move_ms >= 600 {
                self.last_npc_move_ms = now_ms;
                st.cx = nx;
                st.cy = ny;
                self.jump_anchor_y = ny;
                self.jump_anchor_map = st.map_id;
                pkts.push(tx::char_move(false, nx, Some(ny)));
            }
            self.set_state("OPEN_NPC", &format!("Đang áp sát NPC #{}...", npc_id));
            return;
        }

        if self.npc_open_stage == 0 {
            if st.menu.is_some() {
                self.npc_open_stage = 1;
            } else {
                if self.npc_menu_sent_at > 0 && now_ms - self.npc_menu_sent_at < 250 {
                    return;
                }
                self.npc_menu_sent_at = now_ms;
                self.last_scan_sent_at = now_ms;
                pkts.push(tx::open_menu(npc_id));
                self.npc_open_stage = 1;
                self.set_state("OPEN_NPC", &format!("Mở menu NPC #{}...", npc_id));
                return;
            }
        }

        if self.npc_open_stage == 1 {
            if let Some(menu) = st.menu.take() {
                let pick = self.pick_menu_index(&menu.options);
                if let Some(idx) = pick {
                    self.npc_menu_sent_at = now_ms;
                    self.last_scan_sent_at = now_ms;
                    pkts.push(tx::confirm_menu(npc_id, idx as i8));
                    self.npc_open_stage = 2;
                    self.set_state("OPEN_NPC", "Đang mở Cửa Hàng Ký Gửi...");
                    return;
                }
                self.npc_open_stage = 0;
                self.npc_fail_streak += 1;
                return;
            }
            if now_ms - self.npc_menu_sent_at >= 2000 {
                self.npc_open_stage = 0;
                self.npc_fail_streak += 1;
            }
            return;
        }

        if self.npc_open_stage == 2 && now_ms - self.npc_menu_sent_at >= 3000 {
            self.npc_open_stage = 0;
            self.npc_fail_streak += 1;
            if self.npc_fail_streak >= 5 {
                self.npc_fail_streak = 0;
                evs.push(BotEvent::SnipeLog(
                    "Mở shop Ký Gửi quá 5 lần chưa có gói -44 — kiểm tra lại Map/NPC/Menu!".to_string(),
                ));
            }
        }
    }

    fn find_kigui_npc(&self, st: &SessionState) -> Option<(i16, i16, i16)> {
        if self.profile.snipe_npc_id >= 0 {
            if let Some(n) = st.npcs.iter().find(|n| n.template_id as i32 == self.profile.snipe_npc_id) {
                return Some((n.template_id as i16, n.x, n.y));
            }
        }
        // Standard NRO KyGui NPC = 28 (Map 84), fallback Santa = 39 / King Furry = 36 / first NPC
        for &preferred in &[28i8, 39i8, 36i8] {
            if let Some(n) = st.npcs.iter().find(|n| n.template_id == preferred) {
                return Some((n.template_id as i16, n.x, n.y));
            }
        }
        st.npcs.first().map(|n| (n.template_id as i16, n.x, n.y))
    }

    fn pick_menu_index(&self, opts: &[String]) -> Option<usize> {
        if opts.is_empty() {
            return None;
        }
        if self.profile.snipe_menu_index >= 0 && (self.profile.snipe_menu_index as usize) < opts.len() {
            return Some(self.profile.snipe_menu_index as usize);
        }
        for (i, opt) in opts.iter().enumerate() {
            let f = fold_vi(opt);
            if f.contains("tuchoi") || f.contains("huongdan") || f.contains("dong") {
                continue;
            }
            if self.menu_keywords.iter().any(|kw| f.contains(kw)) {
                return Some(i);
            }
        }
        Some(if opts.len() >= 2 { 1 } else { 0 })
    }

    pub(super) fn step_anti_afk(&mut self, st: &mut SessionState, now_ms: i64, pkts: &mut Vec<Packet>) {
        let mode = self.profile.snipe_anti_afk_mode.trim().to_ascii_lowercase();
        if mode == "off" || mode == "none" {
            return;
        }
        if mode == "jump" {
            if self.jump_anchor_map != st.map_id || self.jump_anchor_y <= 0 {
                self.jump_anchor_map = st.map_id;
                self.jump_anchor_y = st.cy;
            }
            if self.last_jump_at > 0 && now_ms - self.last_jump_at < 500 {
                return;
            }
            self.last_jump_at = now_ms;
            st.cy = if st.cy == self.jump_anchor_y {
                (self.jump_anchor_y - 50).max(24)
            } else {
                self.jump_anchor_y
            };
            pkts.push(tx::char_move(true, st.cx, Some(st.cy)));
            return;
        }
        if self.last_nudge_at > 0 && now_ms - self.last_nudge_at < 10_000 {
            return;
        }
        self.last_nudge_at = now_ms;
        if self.nudge_dir == 0 {
            self.nudge_dir = 1;
        }
        st.cx = (st.cx + self.nudge_dir).max(24);
        self.nudge_dir = if self.nudge_dir < 1 { 1 } else { -1 };
        pkts.push(tx::char_move(false, st.cx, Some(st.cy)));
    }

    pub(super) fn send_next_fast_scan(&mut self, st: &SessionState, now_ms: i64, pkts: &mut Vec<Packet>) {
        if self.assigned_tabs.is_empty() {
            return;
        }
        let pm = self.profile.snipe_page_mode.trim().to_ascii_lowercase();
        let slots_per_tab = if pm == "both" { 2 } else { 1 };
        let total_slots = self.assigned_tabs.len() * slots_per_tab;
        let idx = self.scan_cursor % total_slots;
        self.scan_cursor = (self.scan_cursor + 1) % total_slots;

        let tab = self.assigned_tabs[idx / slots_per_tab];
        let sub = idx % slots_per_tab;
        let max_p = st.kigui_max_page.get(tab).copied().unwrap_or(1).max(1) as i8;
        let page = if pm == "last" {
            max_p - 1
        } else if pm == "both" && sub == 1 && max_p > 1 {
            max_p - 1
        } else {
            0
        };
        self.last_scan_sent_at = now_ms;
        pkts.push(tx::kigui_page(tab as i8, page));
        self.set_state(
            "SCANNING",
            &format!("⚡ Quét Tab {} · Tr.{}/{} ({}ms)", tab + 1, page + 1, max_p, self.profile.snipe_scan_delay_ms),
        );
    }
}

pub fn compute_next_scan_time(now_ms: i64, delay_ms: i64, stagger_ms: i64, group_size: usize) -> i64 {
    if stagger_ms <= 0 || group_size <= 1 {
        return now_ms + delay_ms;
    }
    let period = delay_ms.max(50);
    let phase = stagger_ms % period;
    let mut slot = ((now_ms - phase) / period + 1) * period + phase;
    if slot - now_ms < 35 {
        slot += period;
    }
    slot
}

pub(super) fn split_keywords(raw: &str, fallback: &[&str]) -> Vec<String> {
    let mut out = Vec::new();
    for p in raw.split(|c: char| c == ';' || c == ',') {
        let f = fold_vi(p.trim());
        if !f.is_empty() {
            out.push(f);
        }
    }
    if out.is_empty() {
        fallback.iter().map(|s| s.to_string()).collect()
    } else {
        out
    }
}

fn fmt_money_short(v: i64) -> String {
    if v >= 1_000_000_000 {
        format!("{:.2}Tỷ", v as f64 / 1_000_000_000.0)
    } else if v >= 1_000_000 {
        format!("{:.2}Tr", v as f64 / 1_000_000.0)
    } else if v >= 1_000 {
        format!("{}k", v / 1_000)
    } else {
        v.to_string()
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::bot::profile::{FarmProfile, SnipeRule};
    use crate::state::{ItemOption, KyGuiItem};
    use crate::world::graph::MapGraph;
    use crate::world::shared::SharedWorld;
    use std::path::Path;
    use std::sync::Arc;

    #[test]
    fn kigui_0ms_snipe_fires_buy_packet_and_confirms_on_wallet_drop() {
        let mut prof = FarmProfile::default();
        prof.snipe_rules = vec![SnipeRule {
            id: "r1".into(),
            enabled: true,
            name: "Dau 7 re".into(),
            item_ids: "750;65".into(),
            currency: "gold".into(),
            price_mode: "unit".into(),
            max_price: 500_000,
            min_qty: 1,
            max_qty: 10,
            options: "107:3".into(),
        }];
        let mut fsm = BotFsm::new(prof);
        let world = SharedWorld::load(Path::new("nonexistent"));
        let graph = Arc::new(MapGraph::nro_default());
        let mut st = SessionState::default();
        st.char_name = "sniper".into();
        st.map_id = 84;
        st.hp = 1000;
        st.hp_max = 1000;
        st.xu = 5_000_000;
        st.bag = vec![None; 20];
        st.kigui_tabs[0].push(KyGuiItem {
            tab: 0,
            template_id: 750,
            item_id: 4321,
            buy_coin: 1_000_000,
            buy_gold: 0,
            buy_type: 0,
            quantity: 2,
            is_me: 0,
            options: vec![ItemOption { id: 107, param: 4 }],
        });
        st.kigui_dirty_mask = 1;

        let pkts = fsm.on_kigui_received(&mut st, &world, 1000);
        assert_eq!(pkts.len(), 1);
        assert_eq!(pkts[0].cmd, -100);
        assert_eq!(fsm.fsm_state, "BUY_PENDING");

        // Simulate wallet drop confirmation
        st.xu = 4_000_000;
        let (_p2, evs) = fsm.tick(&mut st, &graph, &world, 1200);
        assert_eq!(fsm.bought_count, 1);
        assert_eq!(fsm.spent_gold, 1_000_000);
        assert!(evs.iter().any(|e| matches!(e, BotEvent::SnipeBought { .. })));
    }

    #[test]
    fn dead_sends_return_town_on_first_tick() {
        let mut prof = FarmProfile::default();
        prof.snipe_rules.push(SnipeRule {
            id: "r1".into(),
            enabled: true,
            name: "test".into(),
            item_ids: "750".into(),
            max_price: 100,
            ..Default::default()
        });
        let mut fsm = BotFsm::new(prof);
        let world = SharedWorld::load(Path::new("nonexistent"));
        let graph = Arc::new(MapGraph::nro_default());
        let mut st = SessionState::default();
        st.is_die = true;
        st.hp = 0;
        let (pkts, _) = fsm.tick(&mut st, &graph, &world, 500);
        assert!(pkts.iter().any(|p| p.cmd == -15));
    }

    #[test]
    fn stagger_aligns_to_epoch_phase() {
        let s = compute_next_scan_time(10000, 200, 100, 2);
        assert!(s >= 10035 && s % 200 == 100);
    }
}
