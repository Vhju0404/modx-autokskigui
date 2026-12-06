package manager

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"hteam/modx-autokskigui/internal/launcher"
	"hteam/modx-autokskigui/internal/model"
	"hteam/modx-autokskigui/internal/protocol"
	"hteam/modx-autokskigui/internal/store"
	"html"
	"strings"
	"time"
)

func (m *Manager) handleTelemetry(accountID string, t protocol.TelemetryPayload) {
	if _, exists := m.store.GetAccountByID(accountID); !exists {
		_ = m.hub.SendTo(accountID, protocol.ServerCmd{Cmd: "exit"})
		m.hub.Disconnect(accountID)
		return
	}

	planet := "TĐ"
	switch t.Gender {
	case 1:
		planet = "NM"
	case 2:
		planet = "XD"
	}

	m.mu.Lock()
	rt := m.getOrCreateRuntimeLocked(accountID)
	prevState := rt.FSMState
	prevStatus := rt.StatusText
	prevMap := rt.MapName
	rt.Connected = true
	rt.Running = true
	rt.CharID = t.CharID
	rt.CharName = t.CharName
	rt.Gender = t.Gender
	rt.Planet = planet
	rt.MapID = t.MapID
	rt.MapName = t.MapName
	rt.ZoneID = t.ZoneID
	rt.ZonePlayers = t.ZonePlayers
	rt.ZoneMax = t.ZoneMax
	rt.CX = t.CX
	rt.CY = t.CY
	rt.HP = t.HP
	rt.HPMax = t.HPMax
	rt.MP = t.MP
	rt.MPMax = t.MPMax
	rt.Power = t.Power
	rt.Gold = t.Gold
	rt.Gem = t.Gem
	rt.GemLock = t.GemLock
	rt.BagUsed = t.BagUsed
	rt.BagMax = t.BagMax
	rt.BoxUsed = t.BoxUsed
	rt.BoxMax = t.BoxMax
	rt.FSMState = t.FSMState
	rt.StatusText = t.StatusText
	rt.Paused = t.Paused
	rt.BlackScreen = t.BlackScreen
	if t.ActiveProxy != "" {
		rt.ActiveProxy = t.ActiveProxy
	}
	rt.SnipeScanCount = t.SnipeScanCount
	rt.SnipeBoughtCount = t.SnipeBoughtCount
	rt.SnipeSpentGold = t.SnipeSpentGold
	rt.SnipeSpentGem = t.SnipeSpentGem
	rt.SnipeLastItem = t.SnipeLastItem
	rt.SnipeLastScanMs = t.SnipeLastScanMs
	if t.SnipeAssignedTabs != "" {
		rt.SnipeAssignedTabs = t.SnipeAssignedTabs
	}
	if t.SnipeStaggerMs > 0 || rt.SnipeStaggerMs == 0 {
		rt.SnipeStaggerMs = t.SnipeStaggerMs
	}
	rt.SnipeCooldownSec = t.SnipeCooldownSec
	rt.LastHeartbeat = model.NowUnixMs()

	if prevState != t.FSMState || prevStatus != t.StatusText || prevMap != t.MapName {
		locTag := t.MapName
		if locTag != "" {
			locTag += fmt.Sprintf(" K%d", t.ZoneID)
		}
		appendAccHistoryLocked(rt, fmt.Sprintf("[%s] %s · %s", t.FSMState, t.StatusText, locTag))
	}
	m.mu.Unlock()

	m.notifyUI()
}

func (m *Manager) handleEvent(accountID string, e protocol.EventPayload) {
	acc, hasAcc := m.store.GetAccountByID(accountID)
	if !hasAcc {
		_ = m.hub.SendTo(accountID, protocol.ServerCmd{Cmd: "exit"})
		m.hub.Disconnect(accountID)
		return
	}
	uname := acc.Username
	sv, _ := m.store.GetServerByID(acc.ServerID)
	cfg := m.store.GetSettings()

	switch e.Kind {
	case "snipe_bought":
		var entry model.SnipeHistoryEntry
		if e.Snipe != nil {
			entry = model.SnipeHistoryEntry{
				ID:         genEventID("ks"),
				AccountID:  accountID,
				Username:   uname,
				ServerName: sv.Name,
				RuleName:   e.Snipe.RuleName,
				TemplateID: e.Snipe.TemplateID,
				ItemName:   e.Snipe.ItemName,
				ItemID:     e.Snipe.ItemID,
				Quantity:   e.Snipe.Quantity,
				Currency:   e.Snipe.Currency,
				TotalPrice: e.Snipe.TotalPrice,
				UnitPrice:  e.Snipe.UnitPrice,
				Options:    e.Snipe.Options,
				BoughtAt:   model.NowUnixMs(),
			}
			_ = m.store.AppendSnipeHistory(entry)
		}
		msgText := strings.TrimSpace(e.Message)
		if msgText == "" && e.Snipe != nil {
			curLabel := "vàng"
			if e.Snipe.Currency == "gem" {
				curLabel = "ngọc"
			}
			msgText = fmt.Sprintf("[%d] %s x%d · Giá: %s %s", e.Snipe.TemplateID, e.Snipe.ItemName, e.Snipe.Quantity, formatMoneyVN(e.Snipe.TotalPrice), curLabel)
		}
		m.mu.Lock()
		rt := m.getOrCreateRuntimeLocked(accountID)
		appendAccHistoryLocked(rt, "[HÚP] "+msgText)
		remainGold := rt.Gold
		remainGem := rt.Gem
		m.mu.Unlock()
		m.addLog("LOOT", uname, "🎯 HÚP THÀNH CÔNG: "+msgText)

		if cfg.TelegramEnabled && cfg.NotifyOnSnipeBuy {
			optLine := ""
			if entry.Options != "" {
				optLine = "\nChỉ số: <code>" + html.EscapeString(entry.Options) + "</code>"
			}
			curLabel := "Vàng"
			if entry.Currency == "gem" {
				curLabel = "Ngọc"
			}
			go m.telegram.Send(cfg.TelegramBotToken, cfg.TelegramChatID, "", 0,
				fmt.Sprintf("<b>[%s]</b>\n🎯 <b>KS KÝ GỬI THÀNH CÔNG!</b>\nAcc: <code>%s</code> (%s)\nMón: <b>[%d] %s</b> x%d\nGiá: <b>%s %s</b> (đơn giá: %s)%s\nCòn lại: <b>%s vàng · %d ngọc</b>",
					html.EscapeString(store.NotifyHeaderText()),
					html.EscapeString(uname),
					html.EscapeString(sv.Name),
					entry.TemplateID,
					html.EscapeString(entry.ItemName),
					entry.Quantity,
					formatMoneyVN(entry.TotalPrice),
					curLabel,
					formatMoneyVN(entry.UnitPrice),
					optLine,
					formatMoneyVN(remainGold),
					remainGem,
				))
		}
	case "snipe_limit":
		m.mu.Lock()
		rt := m.getOrCreateRuntimeLocked(accountID)
		rt.FSMState = "PAUSED_LIMIT"
		rt.StatusText = e.Message
		appendAccHistoryLocked(rt, "[LIMIT] "+e.Message)
		m.mu.Unlock()
		m.addLog("WARN", uname, "⛔ Tạm dừng KS: "+e.Message)
		if cfg.TelegramEnabled && cfg.NotifyOnLimit {
			go m.telegram.Send(cfg.TelegramBotToken, cfg.TelegramChatID, "limit_"+accountID, 15*time.Minute,
				fmt.Sprintf("<b>[%s]</b>\n⚠️ <b>Tạm Dừng KS Ký Gửi (Đầy túi / Hết tiền)</b>\nAcc: <code>%s</code> (%s)\nLý do: %s",
					html.EscapeString(store.NotifyHeaderText()),
					html.EscapeString(uname),
					html.EscapeString(sv.Name),
					html.EscapeString(e.Message)))
		}
	case "snipe_log":
		if e.Message != "" {
			m.mu.Lock()
			appendAccHistoryLocked(m.getOrCreateRuntimeLocked(accountID), "[KS] "+e.Message)
			m.mu.Unlock()
			m.addLog("INFO", uname, "⚡ "+e.Message)
		}
	case "stuck":
		m.mu.Lock()
		appendAccHistoryLocked(m.getOrCreateRuntimeLocked(accountID), "[STUCK] "+e.Message)
		m.mu.Unlock()
		m.addLog("WARN", uname, "Chống kẹt: "+e.Message)
	case "login_status":
		m.mu.Lock()
		rt := m.getOrCreateRuntimeLocked(accountID)
		if rt.FSMState != "ERROR" {
			rt.FSMState = "LOGIN"
			rt.StatusText = e.Message
		}
		rt.LastHeartbeat = model.NowUnixMs()
		if e.Message != "" {
			appendAccHistoryLocked(rt, "[LOGIN] "+e.Message)
		}
		m.mu.Unlock()
		if e.Message != "" {
			m.addLog("WARN", uname, e.Message)
		}
	case "login_heartbeat":
		m.mu.Lock()
		rt := m.getOrCreateRuntimeLocked(accountID)
		rt.LastHeartbeat = model.NowUnixMs()
		if e.Message != "" && rt.FSMState == "LOGIN" {
			rt.StatusText = e.Message
		}
		m.mu.Unlock()
	case "maint_notice":
		if e.Message != "" {
			m.mu.Lock()
			appendAccHistoryLocked(m.getOrCreateRuntimeLocked(accountID), "[MAINT] "+e.Message)
			m.mu.Unlock()
			m.addLog("WARN", uname, "📢 Server thông báo bảo trì: "+e.Message)
		}
	case "server_maintenance":
		rawMsg := strings.TrimSpace(e.Message)
		isImminent := strings.HasPrefix(rawMsg, "imminent|")
		dispMsg := strings.TrimPrefix(rawMsg, "imminent|")
		waitBeforeProbe := 60 * time.Second
		reasonText := "Server đang bảo trì — tự dò bắt tay NRO mỗi 60s"
		if isImminent {
			waitBeforeProbe = 2 * time.Minute
			reasonText = "Server bảo trì (≤ 1p) — đã đóng tab, bắt đầu dò mỗi 60s sau 2p"
		}
		m.mu.Lock()
		appendAccHistoryLocked(m.getOrCreateRuntimeLocked(accountID), "[MAINT] "+dispMsg)
		alreadyDyn := m.dynamicMaintActive
		m.dynamicMaintActive = true
		m.inMaintenance = true
		m.dynamicMaintUntil = time.Now().Add(waitBeforeProbe)
		m.lastMaintProbeAt = time.Time{}
		m.maintReason = reasonText
		m.mu.Unlock()
		if !alreadyDyn {
			m.addLog("WARN", uname, "🌙 Server bảo trì ("+dispMsg+") → tự đóng tab nghỉ, dò bắt tay NRO mỗi 60s!")
			go m.stopAllTabsInternal("Server bảo trì (tự dò mở lại mỗi 60s)", true)
		}
	case "fatal_error":
		reason := strings.TrimSpace(e.Message)
		if reason == "" {
			reason = "Lỗi đăng nhập nghiêm trọng (sai mật khẩu / khóa acc)"
		}
		m.mu.Lock()
		delete(m.desiredRunning, accountID)
		m.fatalErrors[accountID] = reason
		rt := m.getOrCreateRuntimeLocked(accountID)
		rt.FSMState = "ERROR"
		rt.LastError = reason
		rt.StatusText = reason
		appendAccHistoryLocked(rt, "[ERROR] "+reason)
		m.mu.Unlock()
		m.addLog("ERROR", uname, "Dừng auto-relog: "+reason)
		if cfg.TelegramEnabled {
			go m.telegram.Send(cfg.TelegramBotToken, cfg.TelegramChatID, "fatal_"+accountID, 30*time.Minute,
				fmt.Sprintf("<b>[%s]</b>\n⛔ <b>Lỗi Đăng Nhập (Đã dừng tự relog)</b>\nAcc: <code>%s</code>\nLý do: %s",
					html.EscapeString(store.NotifyHeaderText()), html.EscapeString(uname), html.EscapeString(reason)))
		}
		go func() {
			time.Sleep(1500 * time.Millisecond)
			m.StopOne(accountID, reason)
		}()
	default:
		if e.Message != "" {
			m.addLog("INFO", uname, e.Message)
		}
	}
	m.notifyUI()
}

func (m *Manager) handleDisconnect(accountID string) {
	_, exists := m.store.GetAccountByID(accountID)
	m.mu.Lock()
	if !exists {
		delete(m.runtimes, accountID)
		delete(m.desiredRunning, accountID)
		delete(m.restartTimes, accountID)
		delete(m.fatalErrors, accountID)
		delete(m.lastSentSnipeSig, accountID)
	} else if rt, ok := m.runtimes[accountID]; ok {
		rt.Connected = false
		delete(m.lastSentSnipeSig, accountID)
		if !launcher.IsProcessAlive(rt.PID) {
			rt.Running = false
			rt.PID = 0
			rt.HWND = 0
			if rt.FSMState != "ERROR" {
				rt.FSMState = "IDLE"
				rt.StatusText = "Đã ngắt kết nối"
			}
		}
	}
	m.mu.Unlock()
	go m.runSnipeDispatch()
	m.notifyUI()
}

func genEventID(prefix string) string {
	b := make([]byte, 5)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s_%s", prefix, hex.EncodeToString(b))
}

func formatMoneyVN(v int64) string {
	if v >= 1_000_000_000 {
		return fmt.Sprintf("%.2f Tỷ", float64(v)/1_000_000_000)
	}
	if v >= 1_000_000 {
		return fmt.Sprintf("%.2f Tr", float64(v)/1_000_000)
	}
	if v >= 1_000 {
		return fmt.Sprintf("%dk", v/1_000)
	}
	return fmt.Sprintf("%d", v)
}
