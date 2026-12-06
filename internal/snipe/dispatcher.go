package snipe

import (
	"sort"
	"strconv"
	"strings"
)

// AccountInput thông tin 1 acc đang online cần chia pha / chia tab quét Ký Gửi.
type AccountInput struct {
	AccountID   string
	ServerID    string
	ProfileID   string
	MultiMode   string // "stagger" | "split_tabs" | "independent"
	ScanDelayMs int
	Tabs        []int
}

// DispatchAssignment phân bổ thực tế gửi xuống client C# qua lệnh `snipe_dispatch`.
type DispatchAssignment struct {
	AssignedTabs    []int  `json:"assigned_tabs"`
	AssignedTabsStr string `json:"assigned_tabs_str"`
	StaggerOffsetMs int    `json:"stagger_offset_ms"`
	GroupSize       int    `json:"group_size"`
	SlotIndex       int    `json:"slot_index"`
}

// ComputeDispatch chia pha lệch nhịp (stagger) hoặc chia đều Tab (split_tabs) cho các acc cùng Server + Profile.
func ComputeDispatch(inputs []AccountInput) map[string]DispatchAssignment {
	out := make(map[string]DispatchAssignment, len(inputs))
	if len(inputs) == 0 {
		return out
	}

	type groupKey struct {
		serverID  string
		profileID string
	}
	groups := make(map[groupKey][]AccountInput)
	for _, in := range inputs {
		k := groupKey{serverID: in.ServerID, profileID: in.ProfileID}
		groups[k] = append(groups[k], in)
	}

	for _, members := range groups {
		sort.Slice(members, func(i, j int) bool {
			return members[i].AccountID < members[j].AccountID
		})
		n := len(members)
		for idx, m := range members {
			tabs := normalizeTabs(m.Tabs)
			delay := m.ScanDelayMs
			if delay < 50 {
				delay = 50
			}
			mode := strings.ToLower(strings.TrimSpace(m.MultiMode))
			if mode == "" {
				mode = "stagger"
			}

			assigned := tabs
			stagger := 0

			switch mode {
			case "split_tabs":
				if n > 1 && len(tabs) > 1 {
					slice := make([]int, 0, len(tabs))
					for tIdx, tab := range tabs {
						if tIdx%n == idx {
							slice = append(slice, tab)
						}
					}
					if len(slice) > 0 {
						assigned = slice
					} else {
						// Nhiều acc hơn số tab -> gán xoay vòng tab kèm lệch pha
						assigned = []int{tabs[idx%len(tabs)]}
						stagger = (idx * delay) / n
					}
				}
			case "stagger":
				if n > 1 {
					stagger = (idx * delay) / n
				}
			default: // independent
				stagger = 0
			}

			out[m.AccountID] = DispatchAssignment{
				AssignedTabs:    assigned,
				AssignedTabsStr: formatTabsLabel(assigned),
				StaggerOffsetMs: stagger,
				GroupSize:       n,
				SlotIndex:       idx,
			}
		}
	}
	return out
}

func normalizeTabs(tabs []int) []int {
	if len(tabs) == 0 {
		return []int{0, 1, 2, 3}
	}
	seen := make(map[int]bool, 4)
	out := make([]int, 0, len(tabs))
	for _, t := range tabs {
		if t < 0 || t > 3 || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	if len(out) == 0 {
		return []int{0, 1, 2, 3}
	}
	sort.Ints(out)
	return out
}

func formatTabsLabel(tabs []int) string {
	parts := make([]string, 0, len(tabs))
	for _, t := range tabs {
		parts = append(parts, strconv.Itoa(t+1))
	}
	return strings.Join(parts, ",")
}
