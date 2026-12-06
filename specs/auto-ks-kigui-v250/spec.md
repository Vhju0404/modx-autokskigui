# Spec: Auto KS KiGui v2.5.0 (Clean-Room Hybrid Multi-Session)

## 1. Goal & Provenance
- **Target:** `auto-ks-kigui` (`ModX_HTeam_AutoKSKiGui.exe`, UI `:20297`, Hub `:20296`, repo `Vhju0404/modx-autokskigui`).
- **Architecture:** Clean-room 3-tier hybrid identical to `auto-up-sm-web-v250` and `auto-skh`:
  1. **Go QLTK Supervisor** (`ModX_HTeam_AutoKSKiGui.exe`): Web UI + SSE + TCP NDJSON Hub (`127.0.0.1:20296`) + `internal/snipe` multi-acc stagger/split_tabs dispatcher + Captcha solver + Telegram + AES-GCM Vault + 2-mode Run Picker Modal (`[1] 👁 Chạy hiện tab` / `[2] 👻 Chạy ẩn tab`).
  2. **Rust Tokio IOCP Multi-Session Engine** (`game\nro-swarm.exe`, `--daemon`): handles ALL hidden (`headless`) accounts in 1 single lightweight native process (~0.5–1.5 MB/acc), running full NRO v2.4.6 TCP protocol + KyGui `-44` / `-100` 0ms immediate-buy snipe FSM + anti-AFK + Xmap to Map 84 + NPC 28 open.
  3. **`.NET 10` Native Win32 Client** (`game\NroClient250.exe`, `--stdin-launch`): handles visible (`visible`) accounts with zero password on CLI, zero third-party skeletons, hooking `IModPlugin.OnShopReceived(2)` and `IModPlugin.OnKyGuiPageReceived` for 0ms frame-same `Service.gI().kigui(3, ...)` purchase.

## 2. Wire & Control-Plane Contract
- **Handshake:** `hello` with `sig = FNV1a64("MOD X:H TEAM:HX9#2026!HTEAM@MODX:C:" + account_id)`. Go replies `session_sync`, `profile_update`, `set_privacy`, and `snipe_dispatch`.
- **Commands (Go -> Client/Swarm):** `profile_update`, `snipe_dispatch` (`assigned_tabs`, `stagger_offset_ms`, `slot_index`, `group_size`), `pause`, `resume`, `switch_zone`, `toggle_black_screen`, `toggle_char_graphics`, `toggle_inventory_mode`, `set_privacy`, `trim_memory`, `captcha_answer`, `session_sync`, `exit`.
- **Telemetry (Client/Swarm -> Go):** `char_id`, `char_name`, `gender`, `map_id`, `map_name`, `zone_id`, `zone_players`, `zone_max`, `cx`, `cy`, `hp`, `hp_max`, `mp`, `mp_max`, `power`, `gold`, `gem`, `gem_lock`, `bag_used`, `bag_max`, `box_used`, `box_max`, `fsm_state`, `status_text`, `paused`, `black_screen`, `active_proxy`, `snipe_scan_count`, `snipe_bought_count`, `snipe_spent_gold`, `snipe_spent_gem`, `snipe_last_item`, `snipe_last_scan_ms`, `snipe_assigned_tabs`, `snipe_stagger_ms`, `snipe_cooldown_sec`.
- **Events:** `snipe_bought` (with `snipe` payload: `rule_name`, `template_id`, `item_name`, `item_id`, `quantity`, `currency`, `total_price`, `unit_price`, `options`), `snipe_limit`, `snipe_log`, `stuck`, `login_status`, `login_heartbeat`, `maint_notice`, `server_maintenance`, `fatal_error`, `captcha`.

## 3. KyGui Wire Protocol Ground Truth (`Controller.cs` / `Controller2.cs`)
- **RX `cmd -44` (`shopType == 2`):** `nTabs(u8)` → per tab: `tabName(utf)`, `maxPage(u8)`, `nItems(u8)` → per item: `tid(i16)`, `itemId(i16)`, `buyCoin(i32)`, `buyGold(i32)`, `buyType(i8)`, `qty(i32)`, `isMe(i8)`, `nOpt(u8)` of `(i16, i32)`, `newItem(i8)`, `hasPart(i8)` [if 1: 4×i16], `sellerName(utf)`.
- **RX `cmd -100`:** `tab(i8)`, `maxPage(i8)`, `currPage(i8)`, `count(u8)` → per item: `tid(i16)`, `itemId(i16)`, `buyCoin(i32)`, `buyGold(i32)`, `buyType(i8)`, `qty(i32)`, `isMe(i8)`, `nOpt(i8)` [if `!= -1`: `nOpt` pairs `(i16, i32)`], `hasPart(i8)` [if 1: 4×i16], `sellerName(utf)`.
- **TX `cmd -100` (`kigui`):**
  - Action `3` (buy): `writeByte(3), writeShort(itemId), writeByte(moneyType), writeInt(money)`.
  - Action `4` (switch tab/page): `writeByte(4), writeByte(tab), writeByte(page)`.

## 4. FSM Priority Ladder & Edge Cases
1. `DEAD`: HP <= 0 -> `returnTownFromDead()` every 2s.
2. `BUY_PENDING`: wait server confirmation text (`mua thanh cong`/`ban da mua`/`nhan duoc`) OR wallet/bag delta (`gold` or `gem` drop / `bagUsed` increase); timeout 2.5s -> resume `SCANNING`; blacklist `itemId` 15s to prevent duplicate buys.
3. `PAUSED_LIMIT`: bag full or no enabled rule affordable -> emit `snipe_limit` once, stop scanning until space/funds return.
4. `COOLDOWN`: wait `snipe_post_buy_sec` while running anti-AFK (`nudge` 1px/10s or `jump` 50px/500ms).
5. `TRAVEL`: Xmap to `ResolveSnipeMapId()` (account `map_id >= 0` else profile `snipe_map_id` default 84) + optional fixed zone switch.
6. `OPEN_NPC`: move to NPC (priority: `snipe_npc_id` -> `snipe_npc_name` keywords -> NPC 28), send `openMenu`, pick `snipe_menu_index` or `snipe_menu_keyword` -> `confirmMenu`, wait `-44` (3s retry).
7. `SCANNING`: epoch-aligned stagger (`ComputeNextScanTime`), `fast_packet` sends `kigui(4, tab, page)` with 2.5s no-response fallback to `OPEN_NPC`; `reopen_npc` re-opens NPC each cycle; immediate 0ms `kigui(3)` inside RX hook on rule match (`item_ids`, `currency`, `unit`/`total` price, `min_qty`/`max_qty`, `options`, `skip_own_item`).

## 5. Verification Gates
- **T1:** `.NET 10` `NroClient250.exe --selftest` (`KyGuiSelfTest`), Rust `cargo test`, Go `go test -count=1 ./...`, `node --check`.
- **T2:** Clean-room 6-gate source + 3-EXE ASCII/UTF-16LE scan (`0` hits), public ZIP (`SENSITIVE=0`), `checksize` clean.
- **T3:** Live TeaMobi smoke test (`nro-swarm.exe --daemon`) proving real login/map/FSM/telemetry over proxy (read-only; no real gold/gem purchase spent).
