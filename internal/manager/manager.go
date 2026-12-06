package manager

import (
	"context"
	"fmt"
	"hteam/modx-autokskigui/internal/launcher"
	"hteam/modx-autokskigui/internal/model"
	"hteam/modx-autokskigui/internal/notify"
	"hteam/modx-autokskigui/internal/protocol"
	"hteam/modx-autokskigui/internal/store"
	"sync"
	"time"
)

const maxLogEntries = 500

// Manager là bộ não điều phối đa tab, vòng đời tiến trình, Proxy, Watchdog, chia pha KS Ký Gửi & Telegram.
type Manager struct {
	store    *store.Store
	hub      *protocol.Hub
	telegram *notify.TelegramClient
	swarm    *launcher.SwarmDaemon

	mu                 sync.RWMutex
	runtimes           map[string]*model.AccountRuntime
	desiredRunning     map[string]bool
	restartTimes       map[string][]time.Time
	fatalErrors        map[string]string
	ramHighSince       map[string]time.Time
	ramLastTrimAt      map[string]time.Time
	headlessLastTrimAt map[string]time.Time
	launchModeOverride map[string]string
	launching          map[string]bool
	lastSentSnipeSig   map[string]string
	lastRamSampleAt    time.Time
	autoRunning        bool
	autoRunMode        string
	inMaintenance      bool
	outsideSchedule    bool
	maintReason        string
	dynamicMaintActive bool
	dynamicMaintUntil  time.Time
	lastMaintProbeAt   time.Time
	nextLaunchAt       time.Time
	logs               []model.LogEntry
	onStateChanged     func()

	ctx    context.Context
	cancel context.CancelFunc
}

func New(st *store.Store, onStateChanged func()) *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{
		store:              st,
		telegram:           notify.NewTelegramClient(),
		runtimes:           make(map[string]*model.AccountRuntime),
		desiredRunning:     make(map[string]bool),
		restartTimes:       make(map[string][]time.Time),
		fatalErrors:        make(map[string]string),
		ramHighSince:       make(map[string]time.Time),
		ramLastTrimAt:      make(map[string]time.Time),
		headlessLastTrimAt: make(map[string]time.Time),
		launchModeOverride: make(map[string]string),
		launching:          make(map[string]bool),
		lastSentSnipeSig:   make(map[string]string),
		logs:               make([]model.LogEntry, 0, maxLogEntries),
		onStateChanged:     onStateChanged,
		ctx:                ctx,
		cancel:             cancel,
	}

	cfg := st.GetSettings()
	m.swarm = launcher.NewSwarmDaemon(m.onSwarmAccountExit)
	m.hub = protocol.NewHub(cfg.SocketPort, protocol.Handlers{
		CanAcceptHello: m.canAcceptHello,
		OnHello:        m.handleHello,
		OnTelemetry:    m.handleTelemetry,
		OnEvent:        m.handleEvent,
		OnCaptcha:      m.handleCaptcha,
		OnDisconnect:   m.handleDisconnect,
	})
	return m
}

func (m *Manager) Start() error {
	if err := m.hub.Start(m.ctx); err != nil {
		m.addLog("ERROR", "SYSTEM", err.Error())
		return err
	}
	cfg := m.store.GetSettings()
	m.addLog("INFO", "SYSTEM", fmt.Sprintf("Socket NDJSON KS Ký Gửi sẵn sàng tại 127.0.0.1:%d", cfg.SocketPort))
	go m.supervisorLoop()
	return nil
}

func (m *Manager) Stop() {
	m.SetAutoRunning(false)
	m.StopAllTabs()
	if m.swarm != nil {
		m.swarm.Shutdown()
	}
	m.cancel()
	m.hub.Close()
}

func (m *Manager) isSwarmPID(pid int) bool {
	if pid <= 0 || m.swarm == nil {
		return false
	}
	spid := m.swarm.PID()
	return spid > 0 && pid == spid
}

func (m *Manager) onSwarmAccountExit(accountID, reason string) {
	m.mu.Lock()
	delete(m.lastSentSnipeSig, accountID)
	rt, ok := m.runtimes[accountID]
	if ok && rt.Running && rt.Headless {
		rt.Running = false
		rt.Connected = false
		rt.PID = 0
		rt.HWND = 0
		rt.RamMB = 0
		if rt.FSMState != "ERROR" {
			rt.FSMState = "IDLE"
			if m.desiredRunning[accountID] {
				rt.StatusText = "Phiên ẩn tab vừa ngắt — Watchdog chuẩn bị nối lại..."
			} else if reason != "" {
				rt.StatusText = reason
			} else {
				rt.StatusText = "Đã dừng ẩn tab"
			}
		}
	}
	m.mu.Unlock()
	go m.runSnipeDispatch()
	m.notifyUI()
}

func (m *Manager) SetAutoRunning(on bool) {
	m.SetAutoRunningWithMode(on, "")
}

func (m *Manager) SetAutoRunningWithMode(on bool, mode string) {
	norm := ""
	if mode == "headless" || mode == "visible" {
		norm = mode
	}
	m.mu.Lock()
	m.autoRunning = on
	if on {
		m.autoRunMode = norm
	} else {
		m.autoRunMode = ""
	}
	m.nextLaunchAt = time.Time{}
	m.mu.Unlock()
	if on {
		modeTxt := "theo Profile"
		if norm == "headless" {
			modeTxt = "👻 Chạy ẩn tab (Rust IOCP)"
		} else if norm == "visible" {
			modeTxt = "👁 Chạy hiện tab (NroClient250)"
		}
		m.addLog("INFO", "SYSTEM", fmt.Sprintf("Bật chế độ tự động quản lý & duy trì dàn acc KS Ký Gửi (%s)", modeTxt))
	} else {
		m.addLog("INFO", "SYSTEM", "Tạm dừng tự động mở thêm tab")
	}
	m.notifyUI()
}

func (m *Manager) AutoRunMode() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.autoRunMode
}

func (m *Manager) IsAutoRunning() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.autoRunning
}

func (m *Manager) StartAccounts(ids []string) {
	m.mu.Lock()
	for _, id := range ids {
		delete(m.launchModeOverride, id)
	}
	m.mu.Unlock()
	go func() {
		cfg := m.store.GetSettings()
		for i, id := range ids {
			if m.ctx.Err() != nil {
				return
			}
			if err := m.StartOne(id); err != nil {
				m.addLog("ERROR", id, err.Error())
			}
			if i < len(ids)-1 {
				delay := randomDelayMs(cfg.LoginDelayMinMs, cfg.LoginDelayMaxMs)
				select {
				case <-time.After(delay):
				case <-m.ctx.Done():
					return
				}
			}
		}
		if cfg.AutoArrangeGrid {
			select {
			case <-time.After(800 * time.Millisecond):
				m.ArrangeAllWindows()
			case <-m.ctx.Done():
			}
		}
	}()
}

func (m *Manager) StartHeadless(ids []string) {
	go func() {
		cfg := m.store.GetSettings()
		for i, id := range ids {
			if m.ctx.Err() != nil {
				return
			}
			m.mu.Lock()
			if m.launching[id] {
				m.mu.Unlock()
				continue
			}
			m.launching[id] = true
			m.launchModeOverride[id] = "headless"
			rt, ok := m.runtimes[id]
			wasVisibleRunning := ok && rt.Running && !rt.Headless
			if wasVisibleRunning {
				delete(m.desiredRunning, id)
			}
			m.mu.Unlock()

			func() {
				defer func() {
					m.mu.Lock()
					delete(m.launching, id)
					m.mu.Unlock()
				}()
				if wasVisibleRunning {
					m.stopOneInternal(id, "Đang chuyển sang treo ngầm Headless...", true)
					m.mu.Lock()
					delete(m.desiredRunning, id)
					m.mu.Unlock()
					select {
					case <-time.After(2500 * time.Millisecond):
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
				m.ResetCircuitBreaker([]string{id})
				if err := m.startOneInternal(id, true); err != nil {
					m.addLog("ERROR", id, err.Error())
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
	}()
}

func (m *Manager) StartVisible(ids []string) {
	go func() {
		cfg := m.store.GetSettings()
		for i, id := range ids {
			if m.ctx.Err() != nil {
				return
			}
			m.mu.Lock()
			if m.launching[id] {
				m.mu.Unlock()
				continue
			}
			m.launching[id] = true
			m.launchModeOverride[id] = "visible"
			rt, ok := m.runtimes[id]
			wasHeadlessRunning := ok && rt.Running && rt.Headless
			if wasHeadlessRunning {
				delete(m.desiredRunning, id)
			}
			m.mu.Unlock()

			func() {
				defer func() {
					m.mu.Lock()
					delete(m.launching, id)
					m.mu.Unlock()
				}()
				if wasHeadlessRunning {
					m.stopOneInternal(id, "Đang chuyển sang chế độ có hình...", true)
					m.mu.Lock()
					delete(m.desiredRunning, id)
					m.mu.Unlock()
					select {
					case <-time.After(2500 * time.Millisecond):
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
				m.ResetCircuitBreaker([]string{id})
				if err := m.startOneInternal(id, true); err != nil {
					m.addLog("ERROR", id, err.Error())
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
		if cfg.AutoArrangeGrid {
			select {
			case <-time.After(800 * time.Millisecond):
				m.ArrangeAllWindows()
			case <-m.ctx.Done():
			}
		}
	}()
}

func (m *Manager) StartOne(accountID string) error {
	return m.startOneInternal(accountID, false)
}

func (m *Manager) startOneInternal(accountID string, alreadyLockedLaunch bool) error {
	if !store.RuntimeIntegrityOK() {
		return fmt.Errorf("phát hiện bản cài đặt đã bị chỉnh sửa — dừng khởi chạy")
	}
	acc, ok := m.store.GetAccountByID(accountID)
	if !ok {
		return fmt.Errorf("không tìm thấy tài khoản %s", accountID)
	}
	m.mu.Lock()
	if !alreadyLockedLaunch {
		if m.launching[accountID] {
			m.mu.Unlock()
			return nil
		}
		m.launching[accountID] = true
		defer func() {
			m.mu.Lock()
			delete(m.launching, accountID)
			m.mu.Unlock()
		}()
	}
	rt := m.getOrCreateRuntimeLocked(accountID)
	if rt.Running && ((rt.Headless && m.swarm != nil && m.swarm.IsAccountActive(accountID)) || (!rt.Headless && launcher.IsProcessAlive(rt.PID))) {
		m.mu.Unlock()
		return nil
	}
	modeOverride := m.launchModeOverride[accountID]
	autoMode := m.autoRunMode
	m.mu.Unlock()

	cfg := m.store.GetSettings()
	sv, _ := m.store.GetServerByID(acc.ServerID)
	prof, _ := m.store.GetProfileByID(acc.ProfileID)
	headless := prof.HeadlessMode
	if modeOverride == "headless" {
		headless = true
	} else if modeOverride == "visible" {
		headless = false
	} else if autoMode == "headless" {
		headless = true
	} else if autoMode == "visible" {
		headless = false
	}

	proxyStr, proxyType, proxyLabel := m.resolveProxyForAccount(acc, cfg)

	onStarted := func(pid int, useSwarm bool) {
		now := model.NowUnixMs()
		m.mu.Lock()
		delete(m.fatalErrors, accountID)
		m.desiredRunning[accountID] = true
		rt := m.getOrCreateRuntimeLocked(accountID)
		rt.Running = true
		rt.Connected = false
		rt.Headless = headless
		rt.PID = pid
		rt.HWND = 0
		rt.ActiveProxy = proxyLabel
		rt.StartedAt = now
		rt.LastHeartbeat = now
		rt.CharName = ""
		rt.MapID = 0
		rt.MapName = ""
		rt.ZoneID = 0
		rt.ZonePlayers = 0
		rt.ZoneMax = 0
		rt.CX = 0
		rt.CY = 0
		rt.HP = 0
		rt.HPMax = 0
		rt.MP = 0
		rt.MPMax = 0
		rt.BagUsed = 0
		rt.BagMax = 0
		rt.BoxUsed = 0
		rt.BoxMax = 0
		rt.RamMB = 0
		rt.SnipeScanCount = 0
		rt.SnipeCooldownSec = 0
		rt.FSMState = "LOGIN"
		if headless {
			if useSwarm {
				rt.StatusText = "👻 Đang chạy ẩn tab (Rust Multi-Session)..."
			} else {
				rt.StatusText = "👻 Đang khởi động ngầm & đăng nhập..."
			}
		} else {
			rt.StatusText = "Đang khởi động & đăng nhập..."
		}
		rt.LastError = ""
		if headless {
			appendAccHistoryLocked(rt, "[SYSTEM] Mở tab 👻 Ẩn tab ("+sv.Name+" · "+prof.Name+")")
		} else {
			appendAccHistoryLocked(rt, "[SYSTEM] Mở tab 👁 Hiện tab ("+sv.Name+" · "+prof.Name+")")
		}
		delete(m.headlessLastTrimAt, accountID)
		delete(m.lastSentSnipeSig, accountID)
		m.mu.Unlock()
	}

	launchSpec := launcher.LaunchSpec{
		GameExePath:  cfg.GameExePath,
		RuntimeDir:   m.store.RuntimeDir(),
		Account:      acc,
		Server:       sv,
		Profile:      prof,
		ProxyStr:     proxyStr,
		ProxyType:    proxyType,
		SocketPort:   cfg.SocketPort,
		WindowWidth:  cfg.WindowWidth,
		WindowHeight: cfg.WindowHeight,
		Headless:     headless,
		PrivacyMode:  cfg.PrivacyMode,
		DisplayAlias: m.accountDisplayAlias(acc.ID),
		TitlePrefix:  store.WindowTitlePrefix(),
		OnProcessStarted: func(pid int) {
			onStarted(pid, false)
		},
	}

	var res launcher.LaunchResult
	var err error
	if headless && m.swarm != nil && launcher.IsSwarmAvailable(cfg.GameExePath) {
		var spid int
		spid, err = m.swarm.StartAccount(launchSpec)
		if err == nil {
			res = launcher.LaunchResult{PID: spid}
			onStarted(spid, true)
		}
	} else {
		res, err = launcher.StartGame(launchSpec)
	}
	if err != nil {
		m.mu.Lock()
		rt := m.getOrCreateRuntimeLocked(accountID)
		rt.LastError = err.Error()
		rt.FSMState = "ERROR"
		rt.StatusText = err.Error()
		m.mu.Unlock()
		m.notifyUI()
		return err
	}

	if res.HWND != 0 {
		m.mu.Lock()
		rt = m.getOrCreateRuntimeLocked(accountID)
		rt.HWND = res.HWND
		m.mu.Unlock()
	}

	modeTag := ""
	if headless {
		modeTag = " · 👻 Headless"
	}
	m.addLog("INFO", acc.Username, fmt.Sprintf("Mở tab PID=%d (%s · %s%s · Proxy: %s)", res.PID, sv.Name, prof.Name, modeTag, proxyLabel))
	m.notifyUI()
	return nil
}
