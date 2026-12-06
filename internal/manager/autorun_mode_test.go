package manager

import (
	"hteam/modx-autokskigui/internal/store"
	"strings"
	"testing"
)

func TestAutoRunModeAndCleanDefaults(t *testing.T) {
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	cfg := st.GetSettings()
	if !strings.HasSuffix(strings.ToLower(cfg.GameExePath), "nroclient250.exe") {
		t.Fatalf("expected NroClient250.exe default, got %q", cfg.GameExePath)
	}

	mgr := New(st, nil)
	defer mgr.Stop()

	mgr.SetAutoRunningWithMode(true, "headless")
	if !mgr.IsAutoRunning() || mgr.AutoRunMode() != "headless" {
		t.Fatalf("expected headless autorun, got on=%v mode=%q", mgr.IsAutoRunning(), mgr.AutoRunMode())
	}
	if sum := mgr.GetSummary(); sum.AutoRunMode != "headless" {
		t.Fatalf("summary auto_run_mode mismatch: %q", sum.AutoRunMode)
	}

	mgr.SetAutoRunningWithMode(true, "visible")
	if mgr.AutoRunMode() != "visible" {
		t.Fatalf("expected visible mode, got %q", mgr.AutoRunMode())
	}

	mgr.SetAutoRunningWithMode(false, "")
	if mgr.IsAutoRunning() || mgr.AutoRunMode() != "" {
		t.Fatalf("expected stopped autorun, got on=%v mode=%q", mgr.IsAutoRunning(), mgr.AutoRunMode())
	}
}
