package manager

import (
	"encoding/json"
	"fmt"
	"hteam/modx-autokskigui/internal/launcher"
	"hteam/modx-autokskigui/internal/model"
	"hteam/modx-autokskigui/internal/protocol"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

func (m *Manager) StopAccounts(ids []string) {
	if len(ids) == 0 {
		return
	}
	if len(ids) == 1 {
		m.stopOneInternal(ids[0], "Người dùng dừng", false)
		return
	}
	sem := make(chan struct{}, 32)
	var wg sync.WaitGroup
	for _, id := range ids {
		accID := id
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			m.stopOneNoNotify(accID, "Người dùng dừng", false)
		}()
	}
	wg.Wait()
	go m.runSnipeDispatch()
	m.notifyUI()
}

func (m *Manager) RestartAccounts(ids []string) {
	if len(ids) == 0 {
		return
	}
	go func() {
		cfg := m.store.GetSettings()
		anyVisible := false
		for i, id := range ids {
			m.mu.Lock()
			if m.launching[id] {
				m.mu.Unlock()
				continue
			}
			m.launching[id] = true
			savedMode := m.launchModeOverride[id]
			if savedMode == "" {
				if rt, ok := m.runtimes[id]; ok && rt.Running {
					if rt.Headless {
						savedMode = "headless"
					} else {
						savedMode = "visible"
					}
				}
			}
			wasRunning := false
			if rt, ok := m.runtimes[id]; ok && (rt.Running || rt.PID > 0) {
				wasRunning = true
			}
			delete(m.desiredRunning, id)
			m.mu.Unlock()

			func() {
				defer func() {
					m.mu.Lock()
					delete(m.launching, id)
					m.mu.Unlock()
				}()
				if wasRunning {
					m.stopOneNoNotify(id, "Đang khởi động lại tab...", true)
					select {
					case <-time.After(1500 * time.Millisecond):
					case <-m.ctx.Done():
						return
					}
					m.mu.RLock()
					stillLaunching := m.launching[id]
					m.mu.RUnlock()
					if !stillLaunching {
						return
					}
				}
				m.mu.Lock()
				if savedMode != "" {
					m.launchModeOverride[id] = savedMode
				}
				m.mu.Unlock()
				m.ResetCircuitBreaker([]string{id})
				if err := m.startOneInternal(id, true); err != nil {
					m.addLog("ERROR", id, err.Error())
				} else if savedMode != "headless" {
					anyVisible = true
				}
			}()

			if i < len(ids)-1 {
				delay := randomDelayMs(cfg.LoginDelayMinMs, cfg.LoginDelayMaxMs)
				select {
				case <-time.After(delay):
				case <-m.ctx.Done():
					return
				}
			}
		}
		if anyVisible && cfg.AutoArrangeGrid {
			select {
			case <-time.After(800 * time.Millisecond):
				m.ArrangeAllWindows()
			case <-m.ctx.Done():
			}
		}
	}()
}

func (m *Manager) PurgeAccounts(ids []string) {
	for _, id := range ids {
		m.stopOneInternal(id, "Đã xóa tài khoản", false)
		m.hub.Disconnect(id)
		_ = os.Remove(filepath.Join(m.store.RuntimeDir(), fmt.Sprintf("profile_%s.json", id)))
	}
	m.mu.Lock()
	for _, id := range ids {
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
	}
	m.mu.Unlock()
	go m.runSnipeDispatch()
	m.notifyUI()
}

func (m *Manager) SyncAccountUpdated(oldAcc, newAcc model.Account) {
	identityChanged := !strings.EqualFold(oldAcc.Username, newAcc.Username) || oldAcc.ServerID != newAcc.ServerID
	if identityChanged {
		m.stopOneInternal(newAcc.ID, "Đã cập nhật tài khoản mới", false)
		m.hub.Disconnect(newAcc.ID)
		m.mu.Lock()
		delete(m.runtimes, newAcc.ID)
		delete(m.desiredRunning, newAcc.ID)
		delete(m.restartTimes, newAcc.ID)
		delete(m.fatalErrors, newAcc.ID)
		delete(m.lastSentSnipeSig, newAcc.ID)
		m.mu.Unlock()
	} else {
		m.ResetCircuitBreaker([]string{newAcc.ID})
		m.mu.Lock()
		delete(m.lastSentSnipeSig, newAcc.ID)
		m.mu.Unlock()
	}

	if prof, ok := m.store.GetProfileByID(newAcc.ProfileID); ok {
		pFile := filepath.Join(m.store.RuntimeDir(), fmt.Sprintf("profile_%s.json", newAcc.ID))
		if b, err := json.Marshal(prof); err == nil {
			_ = os.WriteFile(pFile, b, 0o600)
		}
		if !identityChanged && m.hub.IsConnected(newAcc.ID) {
			_ = m.hub.SendTo(newAcc.ID, protocol.ServerCmd{
				Cmd:  "profile_update",
				Data: prof,
			})
		}
	}
	go m.runSnipeDispatch()
	m.notifyUI()
}

func (m *Manager) StopOne(accountID string, reason string) {
	m.stopOneInternal(accountID, reason, false)
}

func (m *Manager) stopOneInternal(accountID string, reason string, keepDesired bool) {
	m.stopOneNoNotify(accountID, reason, keepDesired)
	go m.runSnipeDispatch()
	m.notifyUI()
}

func (m *Manager) stopOneNoNotify(accountID string, reason string, keepDesired bool) {
	m.mu.Lock()
	if !keepDesired {
		delete(m.desiredRunning, accountID)
		delete(m.launchModeOverride, accountID)
		delete(m.launching, accountID)
	}
	delete(m.headlessLastTrimAt, accountID)
	delete(m.lastSentSnipeSig, accountID)
	rt, ok := m.runtimes[accountID]
	var pid int
	if ok {
		pid = rt.PID
		rt.Running = false
		rt.Connected = false
		rt.Headless = false
		rt.PID = 0
		rt.HWND = 0
		if rt.FSMState != "ERROR" {
			rt.FSMState = "IDLE"
			rt.StatusText = reason
		}
	}
	m.mu.Unlock()

	inSwarm := m.swarm != nil && (m.swarm.IsAccountActive(accountID) || m.isSwarmPID(pid))
	if inSwarm {
		m.swarm.StopAccount(accountID)
		if m.hub.IsConnected(accountID) {
			_ = m.hub.SendTo(accountID, protocol.ServerCmd{Cmd: "exit"})
			m.hub.Disconnect(accountID)
		}
	} else {
		if m.hub.IsConnected(accountID) {
			_ = m.hub.SendTo(accountID, protocol.ServerCmd{Cmd: "exit"})
			for waited := 0; waited < 700 && pid > 0 && launcher.IsProcessAlive(pid); waited += 50 {
				time.Sleep(50 * time.Millisecond)
			}
		}
		if pid > 0 && !m.isSwarmPID(pid) && launcher.IsProcessAlive(pid) {
			_ = launcher.KillProcess(pid)
		}
	}
	if acc, ok := m.store.GetAccountByID(accountID); ok && pid > 0 {
		m.addLog("INFO", acc.Username, fmt.Sprintf("Đã đóng tab (%s)", reason))
	}
}

func (m *Manager) StopAllTabs() {
	m.stopAllTabsInternal("Đóng toàn bộ tab", false)
}

func (m *Manager) stopAllTabsInternal(reason string, keepDesired bool) {
	m.mu.RLock()
	ids := make([]string, 0, len(m.runtimes))
	for id, rt := range m.runtimes {
		if rt.Running || rt.PID > 0 {
			ids = append(ids, id)
		}
	}
	m.mu.RUnlock()
	if !keepDesired {
		m.mu.Lock()
		m.desiredRunning = make(map[string]bool)
		m.launchModeOverride = make(map[string]string)
		m.launching = make(map[string]bool)
		m.mu.Unlock()
	}
	if len(ids) == 0 {
		return
	}
	sem := make(chan struct{}, 32)
	var wg sync.WaitGroup
	for _, id := range ids {
		accID := id
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			m.stopOneNoNotify(accID, reason, keepDesired)
		}()
	}
	wg.Wait()
	m.notifyUI()
}

func (m *Manager) SendHotCommand(ids []string, cmd string, data interface{}) int {
	sent := 0
	for _, id := range ids {
		if err := m.hub.SendTo(id, protocol.ServerCmd{Cmd: cmd, Data: data}); err == nil {
			sent++
			if acc, ok := m.store.GetAccountByID(id); ok {
				m.addLog("INFO", acc.Username, fmt.Sprintf("Gửi lệnh nóng: %s", cmd))
			}
		}
	}
	return sent
}

func (m *Manager) PushProfileUpdate(prof model.FarmProfile) {
	accs := m.store.GetAccounts()
	m.mu.Lock()
	for _, acc := range accs {
		if acc.ProfileID == prof.ID {
			delete(m.lastSentSnipeSig, acc.ID)
		}
	}
	m.mu.Unlock()

	for _, acc := range accs {
		if acc.ProfileID == prof.ID {
			pFile := filepath.Join(m.store.RuntimeDir(), fmt.Sprintf("profile_%s.json", acc.ID))
			if b, err := json.Marshal(prof); err == nil {
				_ = os.WriteFile(pFile, b, 0o600)
			}
			if m.hub.IsConnected(acc.ID) {
				_ = m.hub.SendTo(acc.ID, protocol.ServerCmd{
					Cmd:  "profile_update",
					Data: prof,
				})
			}
		}
	}
	go m.runSnipeDispatch()
	m.addLog("INFO", "SYSTEM", fmt.Sprintf("Đã đồng bộ live Profile '%s' xuống các tab đang chạy", prof.Name))
}

func (m *Manager) FocusAccountWindow(accountID string) {
	m.mu.RLock()
	rt, ok := m.runtimes[accountID]
	var hwnd uintptr
	var pid int
	if ok {
		hwnd = rt.HWND
		pid = rt.PID
	}
	m.mu.RUnlock()

	if hwnd == 0 && pid > 0 {
		hwnd = launcher.FindMainWindowByPID(pid)
	}
	if hwnd != 0 {
		launcher.FocusWindow(hwnd)
	}
}

func (m *Manager) ArrangeAllWindows() {
	cfg := m.store.GetSettings()
	type winEntry struct {
		id   string
		pid  int
		hwnd uintptr
	}
	m.mu.RLock()
	entries := make([]winEntry, 0, len(m.runtimes))
	for id, rt := range m.runtimes {
		if rt.Running && !rt.Headless && rt.PID > 0 {
			entries = append(entries, winEntry{id: id, pid: rt.PID, hwnd: rt.HWND})
		}
	}
	m.mu.RUnlock()

	hwnds := make([]uintptr, 0, len(entries))
	resolved := make(map[string]uintptr)
	for _, e := range entries {
		h := e.hwnd
		if h == 0 {
			h = launcher.FindMainWindowByPID(e.pid)
			if h != 0 {
				resolved[e.id] = h
			}
		}
		if h != 0 {
			hwnds = append(hwnds, h)
		}
	}
	if len(resolved) > 0 {
		m.mu.Lock()
		for id, h := range resolved {
			if rt, ok := m.runtimes[id]; ok {
				rt.HWND = h
			}
		}
		m.mu.Unlock()
	}
	launcher.ArrangeGrid(hwnds, cfg.WindowWidth, cfg.WindowHeight)
}
