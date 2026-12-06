package manager

import (
	"fmt"
	"hteam/modx-autokskigui/internal/launcher"
	"hteam/modx-autokskigui/internal/model"
	"hteam/modx-autokskigui/internal/protocol"
	"hteam/modx-autokskigui/internal/store"
	"time"
)

func (m *Manager) supervisorLoop() {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
			m.tickSupervisor()
		}
	}
}

func (m *Manager) tickSupervisor() {
	if !store.RuntimeIntegrityOK() {
		m.stopAllTabsInternal("Phát hiện bản cài đặt bị chỉnh sửa", false)
		return
	}
	cfg := m.store.GetSettings()
	launcher.CloseCrashDialogs()
	nowTime := time.Now()

	// 0. Đồng bộ chia pha / chia tab nếu có thay đổi online
	m.runSnipeDispatch()

	// 0.5. Kiểm tra Lịch Khung Giờ Chạy Tự Chọn
	outsideSched := cfg.ScheduleEnabled && len(cfg.ScheduleWindows) > 0 && !IsInAnyTimeWindow(nowTime, cfg.ScheduleWindows)
	m.mu.Lock()
	prevOutSched := m.outsideSchedule
	m.outsideSchedule = outsideSched
	if outsideSched {
		m.maintReason = "Nghỉ ngoài khung giờ ca chạy"
	} else if prevOutSched && !m.inMaintenance {
		m.maintReason = ""
	}
	m.mu.Unlock()

	if outsideSched {
		if !prevOutSched {
			m.addLog("INFO", "SYSTEM", "Hết ca chạy theo khung giờ → tự đóng toàn bộ tab nghỉ & xả RAM!")
			m.stopAllTabsInternal("Nghỉ ngoài khung giờ chơi", true)
			m.notifyUI()
		}
		return
	} else if prevOutSched {
		m.addLog("INFO", "SYSTEM", "⏰ Đến khung giờ ca chạy → tự động mở lại dàn acc KS!")
		m.notifyUI()
	}

	// 1. Bảo trì thông minh + dò cổng TCP mỗi 60s
	inSchedMaint := cfg.MaintenanceEnabled && isInTimeWindow(nowTime, cfg.MaintenanceStart, cfg.MaintenanceEnd)
	m.mu.Lock()
	prevMaint := m.inMaintenance
	dynActive := m.dynamicMaintActive
	dynUntil := m.dynamicMaintUntil
	lastProbe := m.lastMaintProbeAt
	m.mu.Unlock()

	if inSchedMaint {
		m.mu.Lock()
		m.inMaintenance = true
		m.maintReason = fmt.Sprintf("Nghỉ bảo trì định kỳ (%s–%s)", cfg.MaintenanceStart, cfg.MaintenanceEnd)
		m.mu.Unlock()
		if !prevMaint {
			m.addLog("WARN", "SYSTEM", fmt.Sprintf("Vào khung giờ nghỉ bảo trì (%s–%s) → tạm đóng tab xả RAM!", cfg.MaintenanceStart, cfg.MaintenanceEnd))
			m.stopAllTabsInternal("Nghỉ khung giờ bảo trì", true)
			m.notifyUI()
		}
		return
	}

	if dynActive || prevMaint {
		if dynActive && nowTime.Before(dynUntil) {
			return
		}
		if prevMaint && !dynActive {
			lastProbe = time.Time{}
		}
		if nowTime.Sub(lastProbe) < 60*time.Second {
			return
		}
		m.mu.Lock()
		m.lastMaintProbeAt = nowTime
		m.mu.Unlock()

		if !m.probeAnyServerPort() {
			m.mu.Lock()
			m.inMaintenance = true
			m.dynamicMaintActive = true
			m.maintReason = "Server NRO chưa mở (đã dò bắt tay) — thử lại sau 60s"
			m.mu.Unlock()
			m.addLog("WARN", "SYSTEM", "Dò bắt tay server NRO chưa mở → đợi tiếp 60s...")
			m.notifyUI()
			return
		}

		m.mu.Lock()
		m.inMaintenance = false
		m.dynamicMaintActive = false
		m.maintReason = ""
		m.mu.Unlock()
		m.addLog("INFO", "SYSTEM", "✅ Server NRO đã mở lại → tự động bung lại dàn acc KS Ký Gửi!")
		m.notifyUI()
	}

	// 2. Watchdog kiểm tra PID, treo cửa sổ, mất nhịp tim & giám sát RAM
	now := model.NowUnixMs()
	startupTimeoutMs := int64(cfg.StartupTimeoutSec) * 1000
	if startupTimeoutMs < 20000 {
		startupTimeoutMs = 45000
	}

	m.mu.Lock()
	shouldSampleRam := nowTime.Sub(m.lastRamSampleAt) >= 10*time.Second
	if shouldSampleRam {
		m.lastRamSampleAt = nowTime
	}
	m.mu.Unlock()

	var deadOrHung []string
	var exitedUnexpectedly []string
	var ramTrimTargets []struct {
		id  string
		pid int
		mb  int
	}
	var ramSoftRestartTargets []struct {
		id string
		mb int
	}
	var headlessTrimPIDs []int
	validAccs := make(map[string]bool)
	for _, a := range m.store.GetAccounts() {
		validAccs[a.ID] = true
	}

	m.mu.Lock()
	for id, rt := range m.runtimes {
		if !validAccs[id] {
			delete(m.runtimes, id)
			delete(m.desiredRunning, id)
			delete(m.restartTimes, id)
			delete(m.fatalErrors, id)
			delete(m.ramHighSince, id)
			delete(m.ramLastTrimAt, id)
			delete(m.headlessLastTrimAt, id)
			delete(m.launchModeOverride, id)
			delete(m.launching, id)
			delete(m.lastSentSnipeSig, id)
			continue
		}
		if !rt.Running {
			rt.RamMB = 0
			delete(m.ramHighSince, id)
			continue
		}
		inSwarm := m.swarm != nil && (m.swarm.IsAccountActive(id) || m.isSwarmPID(rt.PID))
		alive := false
		if inSwarm {
			alive = m.swarm.IsAccountActive(id) && launcher.IsProcessAlive(m.swarm.PID())
		} else if rt.PID > 0 {
			alive = launcher.IsProcessAlive(rt.PID)
		}
		if rt.PID > 0 && !alive {
			rt.Running = false
			rt.Connected = false
			rt.PID = 0
			rt.HWND = 0
			rt.RamMB = 0
			delete(m.ramHighSince, id)
			delete(m.lastSentSnipeSig, id)
			if rt.FSMState != "ERROR" {
				rt.FSMState = "IDLE"
				if m.desiredRunning[id] {
					rt.StatusText = "Tab vừa thoát — Watchdog chuẩn bị mở lại..."
					exitedUnexpectedly = append(exitedUnexpectedly, id)
				} else {
					rt.StatusText = "Tiến trình đã thoát"
				}
			}
			continue
		}
		if !rt.Connected && now-rt.StartedAt > startupTimeoutMs {
			deadOrHung = append(deadOrHung, id)
			continue
		}
		if !rt.Headless && rt.HWND != 0 && launcher.IsWindowHung(rt.HWND) && now-rt.LastHeartbeat > 25000 {
			deadOrHung = append(deadOrHung, id)
			continue
		}
		if rt.Connected && now-rt.LastHeartbeat > 75000 {
			deadOrHung = append(deadOrHung, id)
			continue
		}

		if rt.Headless && !inSwarm && rt.Connected && rt.PID > 0 && now-rt.StartedAt > 15000 {
			if lastT := m.headlessLastTrimAt[id]; lastT.IsZero() || nowTime.Sub(lastT) >= 90*time.Second {
				m.headlessLastTrimAt[id] = nowTime
				headlessTrimPIDs = append(headlessTrimPIDs, rt.PID)
			}
		}

		if shouldSampleRam && rt.PID > 0 {
			if inSwarm {
				totalMB := launcher.GetProcessMemoryMB(rt.PID)
				cnt := m.swarm.ActiveCount()
				if cnt <= 0 {
					cnt = 1
				}
				perAcc := totalMB / cnt
				if perAcc < 1 && totalMB > 0 {
					perAcc = 1
				}
				rt.RamMB = perAcc
				continue
			}
			mb := launcher.GetProcessMemoryMB(rt.PID)
			if mb > 0 {
				rt.RamMB = mb
			}
			if cfg.MaxTabRamMB > 0 && rt.Connected {
				if rt.RamMB >= cfg.MaxTabRamMB {
					since, tracking := m.ramHighSince[id]
					if !tracking {
						m.ramHighSince[id] = nowTime
						since = nowTime
					}
					lastTrim := m.ramLastTrimAt[id]
					if nowTime.Sub(since) >= 3*time.Minute && !lastTrim.IsZero() && nowTime.Sub(lastTrim) >= 60*time.Second {
						if rt.FSMState == "SCANNING" || rt.FSMState == "IDLE" {
							delete(m.ramHighSince, id)
							ramSoftRestartTargets = append(ramSoftRestartTargets, struct {
								id string
								mb int
							}{id: id, mb: rt.RamMB})
						}
					} else if nowTime.Sub(lastTrim) >= 90*time.Second {
						m.ramLastTrimAt[id] = nowTime
						ramTrimTargets = append(ramTrimTargets, struct {
							id  string
							pid int
							mb  int
						}{id: id, pid: rt.PID, mb: rt.RamMB})
					}
				} else if rt.RamMB < cfg.MaxTabRamMB-20 {
					delete(m.ramHighSince, id)
				}
			}
		}
	}
	m.mu.Unlock()

	for _, pid := range headlessTrimPIDs {
		launcher.TrimProcessWorkingSet(pid)
	}
	for _, t := range ramTrimTargets {
		_ = m.hub.SendTo(t.id, protocol.ServerCmd{Cmd: "trim_memory"})
		launcher.TrimProcessWorkingSet(t.pid)
		if acc, ok := m.store.GetAccountByID(t.id); ok {
			m.addLog("INFO", acc.Username, fmt.Sprintf("🧹 RAM đạt %dMB → đã xả rác nhẹ", t.mb))
		}
	}
	for _, t := range ramSoftRestartTargets {
		if acc, ok := m.store.GetAccountByID(t.id); ok {
			m.addLog("WARN", acc.Username, fmt.Sprintf("♻️ RAM %dMB vượt ngưỡng liên tục > 3 phút → restart mềm xả sạch RAM!", t.mb))
		}
		m.stopOneInternal(t.id, fmt.Sprintf("Restart mềm xả RAM (%dMB)", t.mb), true)
	}
	for _, id := range exitedUnexpectedly {
		m.recordRestart(id)
		if acc, ok := m.store.GetAccountByID(id); ok {
			m.addLog("WARN", acc.Username, "Phát hiện tab tự thoát / crash → Watchdog 24/7 sẽ mở lại!")
		}
		m.notifyUI()
	}
	for _, id := range deadOrHung {
		m.recordRestart(id)
		m.stopOneInternal(id, "Watchdog diệt tab treo / mất nhịp tim (sẽ mở lại)", true)
	}

	// 2.5. Watchdog 24/7 Auto-Reopen
	m.mu.RLock()
	canLaunchNow := !time.Now().Before(m.nextLaunchAt)
	desiredIDs := make([]string, 0, len(m.desiredRunning))
	for id, want := range m.desiredRunning {
		if want {
			desiredIDs = append(desiredIDs, id)
		}
	}
	m.mu.RUnlock()

	if canLaunchNow && len(desiredIDs) > 0 {
		for _, id := range desiredIDs {
			acc, exists := m.store.GetAccountByID(id)
			if !exists {
				m.mu.Lock()
				delete(m.desiredRunning, id)
				m.mu.Unlock()
				continue
			}
			m.mu.RLock()
			rt, ok := m.runtimes[id]
			isRunning := (ok && rt.Running) || m.launching[id]
			fatalReason, isFatal := m.fatalErrors[id]
			m.mu.RUnlock()
			if isRunning {
				continue
			}
			if isFatal {
				m.mu.Lock()
				delete(m.desiredRunning, id)
				r := m.getOrCreateRuntimeLocked(id)
				r.FSMState = "ERROR"
				r.LastError = fatalReason
				r.StatusText = fatalReason
				m.mu.Unlock()
				continue
			}
			if m.isCircuitOpen(id, cfg.MaxRestarts10Min) {
				m.mu.Lock()
				delete(m.desiredRunning, id)
				r := m.getOrCreateRuntimeLocked(id)
				r.FSMState = "ERROR"
				r.LastError = fmt.Sprintf("Tạm ngưng (tự mở lại quá %d lần/10p)", cfg.MaxRestarts10Min)
				r.StatusText = r.LastError
				m.mu.Unlock()
				m.addLog("ERROR", acc.Username, "Circuit breaker kích hoạt — dừng mở lại để tránh spam")
				m.notifyUI()
				continue
			}

			m.addLog("INFO", acc.Username, "🔄 Watchdog 24/7 tự mở lại tab KS...")
			if err := m.StartOne(id); err == nil {
				delay := randomDelayMs(cfg.LoginDelayMinMs, cfg.LoginDelayMaxMs)
				m.mu.Lock()
				m.nextLaunchAt = time.Now().Add(delay)
				m.mu.Unlock()
				if cfg.AutoArrangeGrid {
					go func() {
						time.Sleep(1200 * time.Millisecond)
						m.ArrangeAllWindows()
					}()
				}
			}
			return
		}
	}

	// 3. AutoRunning giữ đủ MaxTabs
	if !m.IsAutoRunning() {
		return
	}
	m.mu.RLock()
	if time.Now().Before(m.nextLaunchAt) {
		m.mu.RUnlock()
		return
	}
	runningCount := 0
	for _, rt := range m.runtimes {
		if rt.Running {
			runningCount++
		}
	}
	m.mu.RUnlock()

	if runningCount >= cfg.MaxTabs {
		return
	}

	accs := m.store.GetAccounts()
	for _, acc := range accs {
		m.mu.RLock()
		rt, exists := m.runtimes[acc.ID]
		isRunning := (exists && rt.Running) || m.launching[acc.ID]
		fatalReason, isFatal := m.fatalErrors[acc.ID]
		m.mu.RUnlock()
		if isRunning {
			continue
		}
		if isFatal {
			m.mu.Lock()
			r := m.getOrCreateRuntimeLocked(acc.ID)
			r.FSMState = "ERROR"
			r.LastError = fatalReason
			r.StatusText = fatalReason
			m.mu.Unlock()
			continue
		}
		if m.isCircuitOpen(acc.ID, cfg.MaxRestarts10Min) {
			m.mu.Lock()
			r := m.getOrCreateRuntimeLocked(acc.ID)
			r.FSMState = "ERROR"
			r.LastError = "Tạm ngưng (restart liên tiếp quá ngưỡng)"
			r.StatusText = r.LastError
			m.mu.Unlock()
			continue
		}

		if err := m.StartOne(acc.ID); err == nil {
			delay := randomDelayMs(cfg.LoginDelayMinMs, cfg.LoginDelayMaxMs)
			m.mu.Lock()
			m.nextLaunchAt = time.Now().Add(delay)
			m.mu.Unlock()
			if cfg.AutoArrangeGrid {
				go func() {
					time.Sleep(1200 * time.Millisecond)
					m.ArrangeAllWindows()
				}()
			}
		}
		break
	}
}
