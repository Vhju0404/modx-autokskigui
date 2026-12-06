package manager

import (
	"fmt"
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"hteam/modx-autokskigui/internal/model"
	"hteam/modx-autokskigui/internal/protocol"
	"hteam/modx-autokskigui/internal/store"
)

func TestIsInAnyTimeWindowMultiShiftAndOvernight(t *testing.T) {
	shifts := []model.TimeWindow{
		{Start: "04:30", End: "12:30"},
		{Start: "16:30", End: "00:30"},
	}

	at := func(h, m int) time.Time {
		return time.Date(2026, 5, 10, h, m, 0, 0, time.Local)
	}

	cases := []struct {
		h, m int
		want bool
	}{
		{4, 29, false},
		{4, 30, true},
		{10, 0, true},
		{12, 29, true},
		{12, 30, false},
		{14, 15, false},
		{16, 29, false},
		{16, 30, true},
		{23, 59, true},
		{0, 0, true},
		{0, 29, true},
		{0, 30, false},
		{3, 15, false},
	}

	for _, tc := range cases {
		got := IsInAnyTimeWindow(at(tc.h, tc.m), shifts)
		if got != tc.want {
			t.Errorf("at %02d:%02d: got %v, want %v", tc.h, tc.m, got, tc.want)
		}
	}

	if !IsInAnyTimeWindow(at(14, 0), nil) {
		t.Error("expected empty shift list to allow running")
	}
	if !IsInAnyTimeWindow(at(14, 0), []model.TimeWindow{{Start: "bad", End: "time"}}) {
		t.Error("expected invalid shift list to allow running")
	}
}

func TestProbeNROHandshake(t *testing.T) {
	lnOK, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen ok server: %v", err)
	}
	defer lnOK.Close()
	go func() {
		conn, err := lnOK.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		buf := make([]byte, 3)
		if _, err := conn.Read(buf); err != nil {
			return
		}
		if buf[0] == 0xE5 {
			_, _ = conn.Write([]byte{0xE5, 0x00, 0x05, 0x04, 11, 22, 33, 44})
		}
	}()
	if !ProbeNROHandshake(lnOK.Addr().String(), 2*time.Second) {
		t.Error("expected ProbeNROHandshake to return true for valid NRO -27 reply")
	}

	lnBad, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen bad server: %v", err)
	}
	defer lnBad.Close()
	go func() {
		conn, err := lnBad.Accept()
		if err != nil {
			return
		}
		_, _ = conn.Write([]byte("HTTP/1.1 503"))
		_ = conn.Close()
	}()
	if ProbeNROHandshake(lnBad.Addr().String(), 2*time.Second) {
		t.Error("expected ProbeNROHandshake to return false for non-NRO reply")
	}
}

func TestProbeNROHandshakeViaHTTPProxy(t *testing.T) {
	nroLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen nro: %v", err)
	}
	defer nroLn.Close()
	go func() {
		conn, err := nroLn.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		var req [3]byte
		if _, err := io.ReadFull(conn, req[:]); err == nil && req[0] == 0xE5 {
			_, _ = conn.Write([]byte{0xE5, 0x00, 0x05, 0x04, 1, 2, 3, 4})
		}
	}()
	nHost, nPortStr, _ := net.SplitHostPort(nroLn.Addr().String())
	nPort, _ := strconv.Atoi(nPortStr)

	prxLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen proxy: %v", err)
	}
	defer prxLn.Close()
	go func() {
		clientConn, err := prxLn.Accept()
		if err != nil {
			return
		}
		defer clientConn.Close()
		buf := make([]byte, 512)
		_, _ = clientConn.Read(buf)
		upConn, err := net.Dial("tcp", net.JoinHostPort(nHost, nPortStr))
		if err != nil {
			return
		}
		defer upConn.Close()
		_, _ = clientConn.Write([]byte("HTTP/1.1 200 OK\r\nX-Proxy: test\r\n\r\n"))
		go io.Copy(upConn, clientConn)
		_, _ = io.Copy(clientConn, upConn)
	}()
	pHost, pPortStr, _ := net.SplitHostPort(prxLn.Addr().String())
	pPort, _ := strconv.Atoi(pPortStr)

	ok := ProbeNROHandshakeViaProxy(model.ProxyItem{Type: "http", Host: pHost, Port: pPort}, nHost, nPort, 3*time.Second)
	if !ok {
		t.Fatal("expected ProbeNROHandshakeViaProxy to succeed through HTTP CONNECT tunnel")
	}
}

func TestHandleSnipeBoughtRecordsHistory(t *testing.T) {
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	_ = st.UpdateAccount(model.Account{ID: "acc_ks1", Username: "sniper01", Password: "pw", ServerID: "sv1", ProfileID: "prof_ks_fast"})
	m := New(st, nil)
	defer m.cancel()

	m.handleEvent("acc_ks1", protocol.EventPayload{
		Kind:    "snipe_bought",
		Message: "[1612] Khúc mía x12 · 300k vàng",
		Snipe: &protocol.SnipeEventItem{
			RuleName:   "Khúc mía rẻ",
			TemplateID: 1612,
			ItemName:   "Khúc mía",
			ItemID:     9001,
			Quantity:   12,
			Currency:   "gold",
			TotalPrice: 300000,
			UnitPrice:  25000,
		},
	})

	hist := st.GetSnipeHistory()
	if len(hist) != 1 || hist[0].TemplateID != 1612 || hist[0].TotalPrice != 300000 {
		t.Fatalf("expected 1 snipe history entry, got %+v", hist)
	}
	rep := m.GetSnipeReport()
	if rep.TotalOrders != 1 || rep.TotalGold != 300000 || rep.TotalQty != 12 {
		t.Fatalf("unexpected snipe report: %+v", rep)
	}
}

func TestStopAllTabsConcurrentClearsStateCleanly(t *testing.T) {
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	m := New(st, nil)
	defer m.cancel()

	for i := 0; i < 25; i++ {
		id := fmt.Sprintf("acc_%d", i)
		m.desiredRunning[id] = true
		m.launchModeOverride[id] = "headless"
		m.runtimes[id] = &model.AccountRuntime{
			AccountID: id,
			Running:   true,
			Headless:  true,
			FSMState:  "SCANNING",
		}
	}

	start := time.Now()
	m.StopAllTabs()
	if elapsed := time.Since(start); elapsed > 1500*time.Millisecond {
		t.Fatalf("StopAllTabs took too long: %v", elapsed)
	}
	if len(m.desiredRunning) != 0 || len(m.launchModeOverride) != 0 {
		t.Fatalf("expected desiredRunning and launchModeOverride cleared, got %d / %d", len(m.desiredRunning), len(m.launchModeOverride))
	}
	for id, rt := range m.runtimes {
		if rt.Running || rt.FSMState != "IDLE" {
			t.Fatalf("expected runtime %s stopped/IDLE, got running=%v state=%s", id, rt.Running, rt.FSMState)
		}
	}
}
