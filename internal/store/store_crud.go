package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"hteam/modx-autokskigui/internal/model"
	"os"
	"path/filepath"
)

func (s *Store) GetAccounts() []model.Account {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Account, len(s.Accounts))
	copy(out, s.Accounts)
	return out
}

func (s *Store) GetAccountByID(id string) (model.Account, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, a := range s.Accounts {
		if a.ID == id {
			return a, true
		}
	}
	return model.Account{}, false
}

func (s *Store) SaveAccounts(list []model.Account) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Accounts = make([]model.Account, len(list))
	copy(s.Accounts, list)
	return s.persistAccountsLocked()
}

func (s *Store) UpdateAccount(acc model.Account) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.Accounts {
		if s.Accounts[i].ID == acc.ID {
			if acc.Password == "" {
				acc.Password = s.Accounts[i].Password
			}
			s.Accounts[i] = acc
			return s.persistAccountsLocked()
		}
	}
	s.Accounts = append(s.Accounts, acc)
	return s.persistAccountsLocked()
}

func (s *Store) DeleteAccounts(ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	del := make(map[string]bool, len(ids))
	for _, id := range ids {
		del[id] = true
		_ = os.Remove(filepath.Join(s.RuntimeDir(), fmt.Sprintf("profile_%s.json", id)))
	}
	kept := make([]model.Account, 0, len(s.Accounts))
	for _, a := range s.Accounts {
		if !del[a.ID] {
			kept = append(kept, a)
		}
	}
	s.Accounts = kept
	return s.persistAccountsLocked()
}

func (s *Store) MarkAccountDone(id string, done bool, reason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.Accounts {
		if s.Accounts[i].ID == id {
			s.Accounts[i].Done = done
			s.Accounts[i].DoneReason = reason
			return s.persistAccountsLocked()
		}
	}
	return nil
}

func (s *Store) persistAccountsLocked() error {
	disk := make([]model.Account, 0, len(s.Accounts))
	for _, a := range s.Accounts {
		enc, err := s.encrypt(a.Password)
		if err != nil {
			return err
		}
		copyAcc := a
		copyAcc.Password = ""
		copyAcc.PasswordEnc = enc
		disk = append(disk, copyAcc)
	}
	return writeJSONAtomic(filepath.Join(s.dataDir, "accounts.json"), disk)
}

func cloneProfile(p model.FarmProfile) model.FarmProfile {
	out := p
	if len(p.SnipeTabs) > 0 {
		out.SnipeTabs = append([]int(nil), p.SnipeTabs...)
	} else {
		out.SnipeTabs = []int{0, 1, 2, 3}
	}
	if len(p.SnipeRules) > 0 {
		out.SnipeRules = append([]model.SnipeRule(nil), p.SnipeRules...)
	} else {
		out.SnipeRules = []model.SnipeRule{}
	}
	return out
}

func (s *Store) GetProfiles() []model.FarmProfile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.FarmProfile, len(s.Profiles))
	for i, p := range s.Profiles {
		out[i] = cloneProfile(p)
	}
	return out
}

func (s *Store) GetProfileByID(id string) (model.FarmProfile, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.Profiles {
		if p.ID == id {
			return cloneProfile(p), true
		}
	}
	if len(s.Profiles) > 0 {
		return cloneProfile(s.Profiles[0]), true
	}
	return model.FarmProfile{}, false
}

func (s *Store) SaveProfile(p model.FarmProfile) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := cloneProfile(p)
	for i := range s.Profiles {
		if s.Profiles[i].ID == cp.ID {
			s.Profiles[i] = cp
			return writeJSONAtomic(filepath.Join(s.dataDir, "profiles.json"), s.Profiles)
		}
	}
	s.Profiles = append(s.Profiles, cp)
	return writeJSONAtomic(filepath.Join(s.dataDir, "profiles.json"), s.Profiles)
}

func (s *Store) DeleteProfile(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.Profiles) <= 1 {
		return errors.New("cần giữ lại ít nhất 1 Profile")
	}
	kept := make([]model.FarmProfile, 0, len(s.Profiles))
	for _, p := range s.Profiles {
		if p.ID != id {
			kept = append(kept, p)
		}
	}
	s.Profiles = kept
	if err := writeJSONAtomic(filepath.Join(s.dataDir, "profiles.json"), s.Profiles); err != nil {
		return err
	}
	if len(s.Profiles) > 0 {
		fallbackID := s.Profiles[0].ID
		changed := false
		for i := range s.Accounts {
			if s.Accounts[i].ProfileID == id {
				s.Accounts[i].ProfileID = fallbackID
				changed = true
			}
		}
		if changed {
			_ = s.persistAccountsLocked()
		}
	}
	return nil
}

func (s *Store) GetProxies() []model.ProxyItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.ProxyItem, len(s.Proxies))
	copy(out, s.Proxies)
	return out
}

func (s *Store) SaveProxies(list []model.ProxyItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Proxies = make([]model.ProxyItem, len(list))
	copy(s.Proxies, list)
	return writeJSONAtomic(filepath.Join(s.dataDir, "proxies.json"), s.Proxies)
}

func (s *Store) GetServers() []model.ServerConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.ServerConfig, len(s.Servers))
	copy(out, s.Servers)
	return out
}

func (s *Store) GetServerByID(id string) (model.ServerConfig, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, sv := range s.Servers {
		if sv.ID == id {
			return sv, true
		}
	}
	if len(s.Servers) > 0 {
		return s.Servers[0], true
	}
	return model.ServerConfig{}, false
}

func (s *Store) SaveServers(list []model.ServerConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Servers = make([]model.ServerConfig, len(list))
	copy(s.Servers, list)
	return writeJSONAtomic(filepath.Join(s.dataDir, "servers.json"), s.Servers)
}

func (s *Store) GetSettings() model.AppSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := s.Settings
	if len(s.Settings.ScheduleWindows) > 0 {
		out.ScheduleWindows = append([]model.TimeWindow(nil), s.Settings.ScheduleWindows...)
	}
	return out
}

func (s *Store) SaveSettings(cfg model.AppSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cfg.SocketPort <= 0 || cfg.SocketPort > 65535 {
		cfg.SocketPort = 20296
	}
	if cfg.UIPort <= 0 || cfg.UIPort > 65535 {
		cfg.UIPort = 20297
	}
	if cfg.MaxTabs <= 0 {
		cfg.MaxTabs = 5
	}
	if cfg.MaxTabRamMB < 0 {
		cfg.MaxTabRamMB = 0
	}
	if cfg.WindowWidth < 180 {
		cfg.WindowWidth = 300
	}
	if cfg.WindowHeight < 140 {
		cfg.WindowHeight = 240
	}
	if len(cfg.ScheduleWindows) == 0 {
		cfg.ScheduleWindows = []model.TimeWindow{}
	} else {
		cfg.ScheduleWindows = append([]model.TimeWindow(nil), cfg.ScheduleWindows...)
	}
	s.Settings = cfg
	return writeJSONAtomic(filepath.Join(s.dataDir, "settings.json"), s.Settings)
}

func (s *Store) AppendSnipeHistory(entry model.SnipeHistoryEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.SnipeHistory = append([]model.SnipeHistoryEntry{entry}, s.SnipeHistory...)
	if len(s.SnipeHistory) > 1000 {
		s.SnipeHistory = s.SnipeHistory[:1000]
	}
	return writeJSONAtomic(filepath.Join(s.dataDir, "snipe_history.json"), s.SnipeHistory)
}

func (s *Store) GetSnipeHistory() []model.SnipeHistoryEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.SnipeHistoryEntry, len(s.SnipeHistory))
	copy(out, s.SnipeHistory)
	return out
}

func (s *Store) ClearSnipeHistory() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.SnipeHistory = []model.SnipeHistoryEntry{}
	return writeJSONAtomic(filepath.Join(s.dataDir, "snipe_history.json"), s.SnipeHistory)
}

func readJSON(path string, target interface{}) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, target)
}

func writeJSONAtomic(path string, v interface{}) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return atomicWriteFile(path, b)
}

func atomicWriteFile(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(path)
		if err2 := os.Rename(tmp, path); err2 != nil {
			_ = os.Remove(tmp)
			return fmt.Errorf("atomic rename failed: %w", err2)
		}
	}
	return nil
}
