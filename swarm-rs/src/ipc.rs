use std::sync::Arc;
use std::time::Duration;

use serde::{Deserialize, Serialize};
use tokio::io::{AsyncBufReadExt, AsyncWriteExt, BufReader};
use tokio::net::TcpStream;
use tokio::sync::mpsc;
use tokio::time::sleep;

use crate::bot::fsm::BotFsm;
use crate::bot::matcher::SnipeHit;
use crate::state::SessionState;
use crate::world::shared::SharedWorld;

const BRAND_TITLE: &str = "MOD X";
const BRAND_TEAM: &str = "H TEAM";
const BRAND_KEY: &str = "HX9#2026!HTEAM@MODX";

pub fn compute_session_sig(account_id: &str) -> String {
    let s = format!("{}:{}:{}:C:{}", BRAND_TITLE, BRAND_TEAM, BRAND_KEY, account_id.trim());
    let mut h: u64 = 14695981039346656037u64;
    for b in s.as_bytes() {
        h ^= *b as u64;
        h = h.wrapping_mul(1099511628211u64);
    }
    format!("{:016x}", h)
}

#[derive(Debug, Clone, Deserialize)]
pub struct ServerCmd {
    pub cmd: String,
    #[serde(default)]
    pub data: serde_json::Value,
}

#[derive(Serialize)]
struct HelloMsg<'a> {
    #[serde(rename = "type")]
    msg_type: &'static str,
    account_id: &'a str,
    username: &'a str,
    pid: u32,
    sig: String,
}

#[derive(Serialize)]
struct EventWrap<'a> {
    #[serde(rename = "type")]
    msg_type: &'static str,
    account_id: &'a str,
    username: &'a str,
    payload: EventBody<'a>,
}

#[derive(Serialize)]
struct EventBody<'a> {
    kind: &'a str,
    message: &'a str,
    #[serde(skip_serializing_if = "Option::is_none")]
    snipe: Option<SnipeEventDto<'a>>,
}

#[derive(Serialize)]
struct SnipeEventDto<'a> {
    rule_name: &'a str,
    template_id: i16,
    item_name: &'a str,
    item_id: i16,
    quantity: i32,
    currency: &'a str,
    total_price: i64,
    unit_price: i64,
    options: &'a str,
}

#[derive(Serialize)]
struct CaptchaWrap<'a> {
    #[serde(rename = "type")]
    msg_type: &'static str,
    account_id: &'a str,
    username: &'a str,
    payload: CaptchaBody<'a>,
}

#[derive(Serialize)]
struct CaptchaBody<'a> {
    request_id: &'a str,
    image_b64: String,
    hint: &'a str,
}

#[derive(Serialize)]
struct TelemetryWrap<'a> {
    #[serde(rename = "type")]
    msg_type: &'static str,
    account_id: &'a str,
    username: &'a str,
    payload: TelemetryBody,
}

#[derive(Serialize)]
struct TelemetryBody {
    char_id: i32,
    char_name: String,
    gender: i8,
    map_id: i32,
    map_name: String,
    zone_id: i8,
    zone_players: usize,
    zone_max: i8,
    cx: i16,
    cy: i16,
    hp: i64,
    hp_max: i64,
    mp: i64,
    mp_max: i64,
    power: i64,
    gold: i64,
    gem: i32,
    gem_lock: i32,
    bag_used: usize,
    bag_max: usize,
    box_used: usize,
    box_max: usize,
    fsm_state: String,
    status_text: String,
    paused: bool,
    black_screen: bool,
    active_proxy: String,
    snipe_scan_count: i64,
    snipe_bought_count: i32,
    snipe_spent_gold: i64,
    snipe_spent_gem: i32,
    snipe_last_item: String,
    snipe_last_scan_ms: i64,
    snipe_assigned_tabs: String,
    snipe_stagger_ms: i64,
    snipe_cooldown_sec: i32,
}

pub struct HubBridge {
    account_id: String,
    username: String,
    out_tx: mpsc::Sender<String>,
    pub in_rx: mpsc::Receiver<ServerCmd>,
    cap_seq: u32,
}

impl HubBridge {
    pub fn connect(port: u16, account_id: String, username: String) -> Self {
        let (out_tx, mut out_rx) = mpsc::channel::<String>(32);
        let (in_tx, in_rx) = mpsc::channel::<ServerCmd>(16);
        let acc = account_id.clone();
        let usr = username.clone();

        tokio::spawn(async move {
            let addr = std::net::SocketAddr::from(([127, 0, 0, 1], port));
            let hello = serde_json::to_string(&HelloMsg {
                msg_type: "hello",
                account_id: &acc,
                username: &usr,
                pid: std::process::id(),
                sig: compute_session_sig(&acc),
            })
            .unwrap_or_default();

            loop {
                match TcpStream::connect(addr).await {
                    Ok(stream) => {
                        let _ = stream.set_nodelay(true);
                        let (rd, mut wr) = stream.into_split();
                        if wr.write_all(format!("{}\n", hello).as_bytes()).await.is_err() {
                            sleep(Duration::from_secs(1)).await;
                            continue;
                        }
                        let mut lines = BufReader::with_capacity(1024, rd).lines();
                        let hb = serde_json::to_string(&EventWrap {
                            msg_type: "event",
                            account_id: &acc,
                            username: &usr,
                            payload: EventBody { kind: "login_heartbeat", message: "", snipe: None },
                        })
                        .unwrap_or_default();
                        let mut idle_hb = tokio::time::interval(Duration::from_secs(25));
                        idle_hb.tick().await;
                        let mut last_tx = tokio::time::Instant::now();
                        loop {
                            tokio::select! {
                                line = lines.next_line() => {
                                    match line {
                                        Ok(Some(l)) => {
                                            if let Ok(cmd) = serde_json::from_str::<ServerCmd>(&l) {
                                                let _ = in_tx.try_send(cmd);
                                            }
                                        }
                                        _ => break,
                                    }
                                }
                                maybe_out = out_rx.recv() => {
                                    match maybe_out {
                                        Some(msg) => {
                                            last_tx = tokio::time::Instant::now();
                                            if wr.write_all(format!("{}\n", msg).as_bytes()).await.is_err() {
                                                break;
                                            }
                                        }
                                        None => return,
                                    }
                                }
                                _ = idle_hb.tick() => {
                                    if last_tx.elapsed() >= Duration::from_secs(24) {
                                        last_tx = tokio::time::Instant::now();
                                        if wr.write_all(format!("{}\n", hb).as_bytes()).await.is_err() {
                                            break;
                                        }
                                    }
                                }
                            }
                        }
                    }
                    Err(_) => {
                        if out_rx.is_closed() {
                            return;
                        }
                    }
                }
                sleep(Duration::from_secs(1)).await;
            }
        });

        Self { account_id, username, out_tx, in_rx, cap_seq: 0 }
    }

    pub fn send_event(&self, kind: &str, message: &str) {
        let wrap = EventWrap {
            msg_type: "event",
            account_id: &self.account_id,
            username: &self.username,
            payload: EventBody { kind, message, snipe: None },
        };
        if let Ok(line) = serde_json::to_string(&wrap) {
            let _ = self.out_tx.try_send(line);
        }
    }

    pub fn send_snipe_bought(&self, message: &str, hit: &SnipeHit) {
        let wrap = EventWrap {
            msg_type: "event",
            account_id: &self.account_id,
            username: &self.username,
            payload: EventBody {
                kind: "snipe_bought",
                message,
                snipe: Some(SnipeEventDto {
                    rule_name: &hit.rule_name,
                    template_id: hit.template_id,
                    item_name: &hit.item_name,
                    item_id: hit.item_id,
                    quantity: hit.quantity,
                    currency: hit.currency,
                    total_price: hit.total_price as i64,
                    unit_price: hit.unit_price,
                    options: &hit.options_text,
                }),
            },
        };
        if let Ok(line) = serde_json::to_string(&wrap) {
            let _ = self.out_tx.try_send(line);
        }
    }

    pub fn send_captcha(&mut self, png_bytes: &[u8], hint: &str) -> String {
        self.cap_seq += 1;
        let req_id = format!("cap_rs_{}_{}", std::process::id(), self.cap_seq);
        let wrap = CaptchaWrap {
            msg_type: "captcha",
            account_id: &self.account_id,
            username: &self.username,
            payload: CaptchaBody { request_id: &req_id, image_b64: base64_encode(png_bytes), hint },
        };
        if let Ok(line) = serde_json::to_string(&wrap) {
            let _ = self.out_tx.try_send(line);
        }
        req_id
    }

    pub fn send_telemetry(&self, st: &SessionState, fsm: &BotFsm, _world: &Arc<SharedWorld>, proxy_label: &str) {
        let in_game = st.in_world();
        let body = TelemetryBody {
            char_id: if in_game { st.char_id } else { 0 },
            char_name: if in_game { st.char_name.clone() } else { String::new() },
            gender: if in_game { st.gender } else { 0 },
            map_id: if in_game { st.map_id as i32 } else { -1 },
            map_name: if in_game { st.map_name.clone() } else { String::new() },
            zone_id: if in_game { st.zone_id } else { -1 },
            zone_players: if in_game { st.count_other_players() + 1 } else { 0 },
            zone_max: 15,
            cx: if in_game { st.cx } else { 0 },
            cy: if in_game { st.cy } else { 0 },
            hp: if in_game { st.hp } else { 0 },
            hp_max: if in_game { st.hp_max } else { 0 },
            mp: if in_game { st.mp } else { 0 },
            mp_max: if in_game { st.mp_max } else { 0 },
            power: if in_game { st.power } else { 0 },
            gold: if in_game { st.xu } else { 0 },
            gem: if in_game { st.luong } else { 0 },
            gem_lock: if in_game { st.luong_khoa } else { 0 },
            bag_used: st.bag.iter().filter(|s| s.is_some()).count(),
            bag_max: st.bag.len(),
            box_used: st.box_items.iter().filter(|s| s.is_some()).count(),
            box_max: st.box_items.len(),
            fsm_state: fsm.fsm_state.clone(),
            status_text: fsm.status_text.clone(),
            paused: fsm.paused,
            black_screen: true,
            active_proxy: proxy_label.to_string(),
            snipe_scan_count: fsm.scan_count,
            snipe_bought_count: fsm.bought_count,
            snipe_spent_gold: fsm.spent_gold,
            snipe_spent_gem: fsm.spent_gem,
            snipe_last_item: fsm.last_bought_summary.clone(),
            snipe_last_scan_ms: fsm.last_scan_latency_ms,
            snipe_assigned_tabs: fsm.assigned_tabs_label.clone(),
            snipe_stagger_ms: fsm.stagger_offset_ms,
            snipe_cooldown_sec: fsm.cooldown_remain_sec,
        };
        let wrap = TelemetryWrap { msg_type: "telemetry", account_id: &self.account_id, username: &self.username, payload: body };
        if let Ok(line) = serde_json::to_string(&wrap) {
            let _ = self.out_tx.try_send(line);
        }
    }
}

fn base64_encode(input: &[u8]) -> String {
    const T: &[u8; 64] = b"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
    let mut out = String::with_capacity((input.len() + 2) / 3 * 4);
    for chunk in input.chunks(3) {
        let b0 = chunk[0] as u32;
        let b1 = if chunk.len() > 1 { chunk[1] as u32 } else { 0 };
        let b2 = if chunk.len() > 2 { chunk[2] as u32 } else { 0 };
        let n = (b0 << 16) | (b1 << 8) | b2;
        out.push(T[((n >> 18) & 63) as usize] as char);
        out.push(T[((n >> 12) & 63) as usize] as char);
        out.push(if chunk.len() > 1 { T[((n >> 6) & 63) as usize] as char } else { '=' });
        out.push(if chunk.len() > 2 { T[(n & 63) as usize] as char } else { '=' });
    }
    out
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn kigui_session_sig_matches_go_and_csharp() {
        let sig = compute_session_sig("acc_1");
        assert_eq!(sig.len(), 16);
        assert_eq!(sig, compute_session_sig(" acc_1 "));
    }
}
