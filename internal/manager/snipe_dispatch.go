package manager

import (
	"fmt"
	"hteam/modx-autokskigui/internal/protocol"
	"hteam/modx-autokskigui/internal/snipe"
)

// runSnipeDispatch tính lại lệch pha (stagger) / chia Tab (split_tabs) cho các acc đang online cùng server & profile.
func (m *Manager) runSnipeDispatch() {
	accs := m.store.GetAccounts()
	profs := m.store.GetProfiles()
	profMap := make(map[string]struct {
		enabled   bool
		multiMode string
		delayMs   int
		tabs      []int
	}, len(profs))
	for _, p := range profs {
		profMap[p.ID] = struct {
			enabled   bool
			multiMode string
			delayMs   int
			tabs      []int
		}{
			enabled:   p.SnipeEnabled,
			multiMode: p.SnipeMultiMode,
			delayMs:   p.SnipeScanDelayMs,
			tabs:      p.SnipeTabs,
		}
	}

	inputs := make([]snipe.AccountInput, 0, len(accs))
	onlineSet := make(map[string]bool)
	for _, a := range accs {
		if !m.hub.IsConnected(a.ID) {
			continue
		}
		onlineSet[a.ID] = true
		pm, ok := profMap[a.ProfileID]
		if !ok && len(profs) > 0 {
			pm = profMap[profs[0].ID]
		}
		if !pm.enabled {
			continue
		}
		inputs = append(inputs, snipe.AccountInput{
			AccountID:   a.ID,
			ServerID:    a.ServerID,
			ProfileID:   a.ProfileID,
			MultiMode:   pm.multiMode,
			ScanDelayMs: pm.delayMs,
			Tabs:        pm.tabs,
		})
	}

	assigned := snipe.ComputeDispatch(inputs)

	type pendingSend struct {
		accountID string
		assign    snipe.DispatchAssignment
	}
	var toSend []pendingSend
	changedUI := false

	m.mu.Lock()
	for id := range m.lastSentSnipeSig {
		if !onlineSet[id] {
			delete(m.lastSentSnipeSig, id)
		}
	}
	for id, asg := range assigned {
		sig := fmt.Sprintf("%s|%d|%d|%d", asg.AssignedTabsStr, asg.StaggerOffsetMs, asg.SlotIndex, asg.GroupSize)
		if m.lastSentSnipeSig[id] != sig {
			m.lastSentSnipeSig[id] = sig
			toSend = append(toSend, pendingSend{accountID: id, assign: asg})
			changedUI = true
		}
		if rt, ok := m.runtimes[id]; ok {
			rt.SnipeAssignedTabs = asg.AssignedTabsStr
			rt.SnipeStaggerMs = asg.StaggerOffsetMs
		}
	}
	m.mu.Unlock()

	for _, item := range toSend {
		_ = m.hub.SendTo(item.accountID, protocol.ServerCmd{
			Cmd:  "snipe_dispatch",
			Data: item.assign,
		})
	}
	if changedUI {
		m.notifyUI()
	}
}
