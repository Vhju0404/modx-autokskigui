package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hteam/modx-autokskigui/internal/model"
)

func TestStoreEncryptsPasswordAndSeedsSnipeDefaults(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatalf("New store failed: %v", err)
	}
	if !RuntimeIntegrityOK() {
		t.Fatalf("expected RuntimeIntegrityOK() == true")
	}
	if len(st.GetServers()) != 21 {
		t.Fatalf("expected 21 official servers, got %d", len(st.GetServers()))
	}
	if len(st.GetProfiles()) < 3 {
		t.Fatalf("expected >=3 default snipe profiles, got %d", len(st.GetProfiles()))
	}
	if p, ok := st.GetProfileByID("prof_ks_fast"); !ok || !p.SnipeEnabled || p.SnipeMapID != 84 {
		t.Fatalf("expected default profile prof_ks_fast with map 84, got ok=%v prof=%+v", ok, p)
	}
	if cfg := st.GetSettings(); cfg.SocketPort != 20296 || cfg.UIPort != 20297 {
		t.Fatalf("expected ports 20296/20297, got %d/%d", cfg.SocketPort, cfg.UIPort)
	}

	secret := "MySuperSecretPass!99"
	err = st.UpdateAccount(model.Account{
		ID:       "acc_1",
		Username: "player01",
		Password: secret,
		ServerID: "sv1",
	})
	if err != nil {
		t.Fatalf("UpdateAccount failed: %v", err)
	}

	rawBytes, err := os.ReadFile(filepath.Join(dir, "accounts.json"))
	if err != nil {
		t.Fatalf("read accounts.json failed: %v", err)
	}
	if strings.Contains(string(rawBytes), secret) {
		t.Fatalf("plaintext password leaked into accounts.json!")
	}

	st2, err := New(dir)
	if err != nil {
		t.Fatalf("reload store failed: %v", err)
	}
	acc, ok := st2.GetAccountByID("acc_1")
	if !ok || acc.Password != secret {
		t.Fatalf("expected decrypted password %q, got ok=%v pw=%q", secret, ok, acc.Password)
	}
}

func TestSnipeHistoryAndDeleteAccountsCleansRuntime(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatalf("New store failed: %v", err)
	}

	if err := st.UpdateAccount(model.Account{ID: "acc_old", Username: "old_user", Password: "p1", ServerID: "sv7", ProfileID: "prof_ks_fast"}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateAccount(model.Account{ID: "acc_keep", Username: "keep_user", Password: "p2", ServerID: "sv7", ProfileID: "prof_ks_fast"}); err != nil {
		t.Fatal(err)
	}

	oldRuntime := filepath.Join(st.RuntimeDir(), "profile_acc_old.json")
	keepRuntime := filepath.Join(st.RuntimeDir(), "profile_acc_keep.json")
	orphanRuntime := filepath.Join(st.RuntimeDir(), "profile_acc_ghost.json")
	_ = os.WriteFile(oldRuntime, []byte(`{}`), 0o600)
	_ = os.WriteFile(keepRuntime, []byte(`{}`), 0o600)
	_ = os.WriteFile(orphanRuntime, []byte(`{}`), 0o600)

	_ = st.AppendSnipeHistory(model.SnipeHistoryEntry{ID: "s1", AccountID: "acc_old", TemplateID: 1612, TotalPrice: 300000})
	_ = st.AppendSnipeHistory(model.SnipeHistoryEntry{ID: "s2", AccountID: "acc_keep", TemplateID: 65, TotalPrice: 50000})

	if err := st.DeleteAccounts([]string{"acc_old"}); err != nil {
		t.Fatalf("DeleteAccounts failed: %v", err)
	}
	if _, err := os.Stat(oldRuntime); !os.IsNotExist(err) {
		t.Fatalf("expected deleted account runtime profile to be removed")
	}
	if _, err := os.Stat(keepRuntime); err != nil {
		t.Fatalf("expected kept account runtime profile to remain: %v", err)
	}

	stReload, err := New(dir)
	if err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	if _, err := os.Stat(orphanRuntime); !os.IsNotExist(err) {
		t.Fatalf("expected orphan runtime file to be pruned on load")
	}
	if got := len(stReload.GetSnipeHistory()); got != 2 {
		t.Fatalf("expected snipe history preserved (2 entries), got %d", got)
	}
	if err := stReload.ClearSnipeHistory(); err != nil || len(stReload.GetSnipeHistory()) != 0 {
		t.Fatalf("expected ClearSnipeHistory to empty list, err=%v len=%d", err, len(stReload.GetSnipeHistory()))
	}
}
