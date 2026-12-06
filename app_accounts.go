package main

import (
	"context"
	"errors"
	"fmt"
	"hteam/modx-autokskigui/internal/model"
	"hteam/modx-autokskigui/internal/proxy"
	"strconv"
	"strings"
	"time"
)

type BulkAddRequest struct {
	RawText     string `json:"raw_text"`
	Tag         string `json:"tag"`
	ServerID    string `json:"server_id"`
	ProfileID   string `json:"profile_id"`
	MapID       int    `json:"map_id"`
	ZoneMode    string `json:"zone_mode"`
	ZoneID      int    `json:"zone_id"`
	ProxyID     string `json:"proxy_id"`
	CustomProxy string `json:"custom_proxy"`
}

type ProxyCheckResult struct {
	OK         bool   `json:"ok"`
	Type       string `json:"type"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Username   string `json:"username"`
	Normalized string `json:"normalized"`
	PingMs     int64  `json:"ping_ms"`
	Message    string `json:"message"`
}

func (a *App) CheckProxyString(raw string, serverID string) ProxyCheckResult {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ProxyCheckResult{OK: false, Message: "Chưa nhập chuỗi proxy"}
	}
	targetHost := "dragon1.teamobi.com"
	targetPort := 14445
	if serverID != "" {
		if sv, ok := a.store.GetServerByID(serverID); ok && sv.Host != "" {
			targetHost = sv.Host
			if sv.Port > 0 {
				targetPort = sv.Port
			}
		}
	} else if svs := a.store.GetServers(); len(svs) > 0 {
		targetHost = svs[0].Host
		targetPort = svs[0].Port
	}

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	item, ok, ping, err := proxy.CheckOneAuto(ctx, raw, targetHost, targetPort, 5*time.Second)
	if item.Host == "" && err != nil {
		return ProxyCheckResult{OK: false, Message: err.Error()}
	}
	norm := proxy.NormalizeRaw(item)
	if ok {
		return ProxyCheckResult{
			OK:         true,
			Type:       item.Type,
			Host:       item.Host,
			Port:       item.Port,
			Username:   item.Username,
			Normalized: norm,
			PingMs:     ping,
			Message:    fmt.Sprintf("LIVE (%s · %d ms · %s:%d)", strings.ToUpper(item.Type), ping, item.Host, item.Port),
		}
	}
	errMsg := "Không kết nối được tới server NRO"
	if err != nil {
		errMsg = err.Error()
	}
	return ProxyCheckResult{
		OK:         false,
		Type:       item.Type,
		Host:       item.Host,
		Port:       item.Port,
		Username:   item.Username,
		Normalized: norm,
		PingMs:     0,
		Message:    fmt.Sprintf("DIE (%s:%d) — %s", item.Host, item.Port, errMsg),
	}
}

type BulkAddResult struct {
	Added   int `json:"added"`
	Skipped int `json:"skipped"`
}

func (a *App) AddAccountsBulk(req BulkAddRequest) (BulkAddResult, error) {
	rawText := strings.TrimPrefix(req.RawText, "\uFEFF")
	lines := strings.Split(strings.ReplaceAll(rawText, "\r\n", "\n"), "\n")
	existing := a.store.GetAccounts()
	existingSet := make(map[string]bool, len(existing))
	for _, acc := range existing {
		existingSet[strings.ToLower(acc.Username)+"@"+acc.ServerID] = true
	}

	if prof, ok := a.store.GetProfileByID(req.ProfileID); ok {
		req.ProfileID = prof.ID
	}
	if sv, ok := a.store.GetServerByID(req.ServerID); ok {
		req.ServerID = sv.ID
	}
	if req.ZoneMode == "" {
		req.ZoneMode = "profile"
	}
	defaultCustomProxy := strings.TrimSpace(req.CustomProxy)
	if defaultCustomProxy != "" {
		if cp, err := proxy.ParseLine(defaultCustomProxy, "http"); err != nil {
			return BulkAddResult{}, fmt.Errorf("proxy riêng không hợp lệ: %v", err)
		} else {
			defaultCustomProxy = proxy.NormalizeRaw(cp)
			req.ProxyID = "custom"
		}
	} else if req.ProxyID == "" {
		req.ProxyID = "auto"
	}

	added := 0
	skipped := 0
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		sep := "|"
		if !strings.Contains(line, "|") {
			if strings.Contains(line, "\t") {
				sep = "\t"
			} else if strings.Contains(line, ":") {
				sep = ":"
			} else if strings.Contains(line, ",") {
				sep = ","
			}
		}
		parts := strings.Split(line, sep)
		if len(parts) < 2 {
			skipped++
			continue
		}
		user := strings.TrimSpace(parts[0])
		pass := strings.TrimSpace(parts[1])
		if user == "" {
			skipped++
			continue
		}

		svID := req.ServerID
		mapID := req.MapID
		zoneID := req.ZoneID
		zoneMode := req.ZoneMode
		tag := strings.TrimSpace(req.Tag)
		prxID := req.ProxyID
		customPrx := defaultCustomProxy

		if len(parts) == 3 && strings.Contains(parts[2], ":") {
			if cp, err := proxy.ParseLine(parts[2], "http"); err == nil {
				customPrx = proxy.NormalizeRaw(cp)
				prxID = "custom"
			}
		} else if sep == ":" && len(parts) >= 4 && strings.Contains(parts[2], ".") {
			if cp, err := proxy.ParseLine(strings.Join(parts[2:], ":"), "http"); err == nil {
				customPrx = proxy.NormalizeRaw(cp)
				prxID = "custom"
			}
		} else {
			if len(parts) >= 3 && strings.TrimSpace(parts[2]) != "" {
				svRaw := strings.TrimSpace(parts[2])
				if n, err := strconv.Atoi(svRaw); err == nil && n >= 1 && n <= 15 {
					svID = fmt.Sprintf("sv%d", n)
				} else {
					svID = svRaw
				}
			}
			if len(parts) >= 4 && strings.TrimSpace(parts[3]) != "" {
				if m, err := strconv.Atoi(strings.TrimSpace(parts[3])); err == nil {
					mapID = m
				}
			}
			if len(parts) >= 5 && strings.TrimSpace(parts[4]) != "" {
				if z, err := strconv.Atoi(strings.TrimSpace(parts[4])); err == nil {
					zoneID = z
					if z >= 0 {
						zoneMode = "fixed"
					}
				}
			}
			if len(parts) >= 6 && strings.TrimSpace(parts[5]) != "" {
				tag = strings.TrimSpace(parts[5])
			}
			if len(parts) >= 7 && strings.TrimSpace(parts[6]) != "" {
				if cp, err := proxy.ParseLine(parts[6], "http"); err == nil {
					customPrx = proxy.NormalizeRaw(cp)
					prxID = "custom"
				}
			}
		}

		key := strings.ToLower(user) + "@" + svID
		if existingSet[key] {
			skipped++
			continue
		}
		existingSet[key] = true

		existing = append(existing, model.Account{
			ID:          newID("acc"),
			Tag:         tag,
			Username:    user,
			Password:    pass,
			ServerID:    svID,
			ProfileID:   req.ProfileID,
			MapID:       mapID,
			ZoneMode:    zoneMode,
			ZoneID:      zoneID,
			ProxyID:     prxID,
			CustomProxy: customPrx,
			CreatedAt:   model.NowUnixMs(),
		})
		added++
	}

	if added > 0 {
		if err := a.store.SaveAccounts(existing); err != nil {
			return BulkAddResult{}, err
		}
		a.bumpAndEmitNow()
	}
	return BulkAddResult{Added: added, Skipped: skipped}, nil
}

func (a *App) UpdateAccount(acc model.Account) error {
	acc.Username = strings.TrimSpace(acc.Username)
	if acc.Username == "" {
		return errors.New("tên tài khoản không được rỗng")
	}
	acc.CustomProxy = strings.TrimSpace(acc.CustomProxy)
	if acc.CustomProxy != "" {
		cp, err := proxy.ParseLine(acc.CustomProxy, "http")
		if err != nil {
			return fmt.Errorf("proxy riêng không hợp lệ: %v", err)
		}
		acc.CustomProxy = proxy.NormalizeRaw(cp)
		acc.ProxyID = "custom"
	} else if acc.ProxyID == "custom" {
		acc.ProxyID = "auto"
	}
	if prof, ok := a.store.GetProfileByID(acc.ProfileID); ok {
		acc.ProfileID = prof.ID
	}
	if sv, ok := a.store.GetServerByID(acc.ServerID); ok {
		acc.ServerID = sv.ID
	}

	oldAcc, hadOld := a.store.GetAccountByID(acc.ID)
	if acc.ID == "" || !hadOld {
		acc.ID = newID("acc")
		acc.CreatedAt = model.NowUnixMs()
	} else if hadOld {
		if !strings.EqualFold(oldAcc.Username, acc.Username) || oldAcc.ServerID != acc.ServerID {
			acc.Done = false
			acc.DoneReason = ""
		}
	}
	if err := a.store.UpdateAccount(acc); err != nil {
		return err
	}
	if hadOld {
		a.mgr.SyncAccountUpdated(oldAcc, acc)
	}
	a.bumpAndEmitNow()
	return nil
}

type BulkAssignRequest struct {
	IDs         []string `json:"ids"`
	SetTag      bool     `json:"set_tag"`
	Tag         string   `json:"tag"`
	SetServer   bool     `json:"set_server"`
	ServerID    string   `json:"server_id"`
	SetProf     bool     `json:"set_profile"`
	ProfileID   string   `json:"profile_id"`
	SetMap      bool     `json:"set_map"`
	MapID       int      `json:"map_id"`
	SetZone     bool     `json:"set_zone"`
	ZoneMode    string   `json:"zone_mode"`
	ZoneID      int      `json:"zone_id"`
	SetProxy    bool     `json:"set_proxy"`
	ProxyID     string   `json:"proxy_id"`
	CustomProxy string   `json:"custom_proxy"`
}

func (a *App) BulkAssignAccounts(req BulkAssignRequest) error {
	customPrx := strings.TrimSpace(req.CustomProxy)
	if req.SetProxy && customPrx != "" {
		cp, err := proxy.ParseLine(customPrx, "http")
		if err != nil {
			return fmt.Errorf("proxy riêng không hợp lệ: %v", err)
		}
		customPrx = proxy.NormalizeRaw(cp)
		req.ProxyID = "custom"
	}
	idSet := make(map[string]bool, len(req.IDs))
	for _, id := range req.IDs {
		idSet[id] = true
	}
	list := a.store.GetAccounts()
	for i := range list {
		if !idSet[list[i].ID] {
			continue
		}
		if req.SetTag {
			list[i].Tag = strings.TrimSpace(req.Tag)
		}
		if req.SetServer && req.ServerID != "" {
			list[i].ServerID = req.ServerID
		}
		if req.SetProf && req.ProfileID != "" {
			list[i].ProfileID = req.ProfileID
		}
		if req.SetMap {
			list[i].MapID = req.MapID
		}
		if req.SetZone {
			list[i].ZoneMode = req.ZoneMode
			list[i].ZoneID = req.ZoneID
		}
		if req.SetProxy {
			if customPrx != "" {
				list[i].ProxyID = "custom"
				list[i].CustomProxy = customPrx
			} else if req.ProxyID != "" {
				list[i].ProxyID = req.ProxyID
				if req.ProxyID != "custom" {
					list[i].CustomProxy = ""
				}
			}
		}
	}
	if err := a.store.SaveAccounts(list); err != nil {
		return err
	}
	if req.SetProxy || req.SetServer {
		a.mgr.ResetCircuitBreaker(req.IDs)
	}
	if req.SetProf && req.ProfileID != "" {
		if prof, ok := a.store.GetProfileByID(req.ProfileID); ok {
			a.mgr.PushProfileUpdate(prof)
		}
	}
	a.bumpAndEmitNow()
	return nil
}

func (a *App) DeleteAccounts(ids []string) error {
	a.mgr.PurgeAccounts(ids)
	if err := a.store.DeleteAccounts(ids); err != nil {
		return err
	}
	a.bumpAndEmitNow()
	return nil
}

func (a *App) ResetDoneAccounts(ids []string) error {
	for _, id := range ids {
		_ = a.store.MarkAccountDone(id, false, "")
	}
	a.mgr.ResetCircuitBreaker(ids)
	a.bumpAndEmitNow()
	return nil
}

func (a *App) ExportAccountsText(ids []string, onlyBought bool, includePassword bool) string {
	rows := a.mgr.GetAccountRows()
	accAll := a.store.GetAccounts()
	passMap := make(map[string]string, len(accAll))
	for _, ac := range accAll {
		passMap[ac.ID] = ac.Password
	}

	filterIDs := len(ids) > 0
	idSet := make(map[string]bool, len(ids))
	for _, id := range ids {
		idSet[id] = true
	}

	var b strings.Builder
	for _, r := range rows {
		if filterIDs && !idSet[r.Account.ID] {
			continue
		}
		if onlyBought && r.Runtime.SnipeBoughtCount <= 0 {
			continue
		}
		if includePassword {
			fmt.Fprintf(&b, "%s|%s|%s|Hup:%d|Quet:%d|Vang:%d|Ngoc:%d\n", r.Account.Username, passMap[r.Account.ID], r.ServerName, r.Runtime.SnipeBoughtCount, r.Runtime.SnipeScanCount, r.Runtime.Gold, r.Runtime.Gem)
		} else {
			fmt.Fprintf(&b, "%s|%s|Hup:%d|Quet:%d|Vang:%d|Ngoc:%d\n", r.Account.Username, r.ServerName, r.Runtime.SnipeBoughtCount, r.Runtime.SnipeScanCount, r.Runtime.Gold, r.Runtime.Gem)
		}
	}
	return b.String()
}
