package main

import "testing"

func TestSelectFirstReachableBackupUsesPriorityOrder(t *testing.T) {
	paths := []greBackupPath{
		{TunnelID: "de", Interface: "dkgre00000001", PeerIP: "10.0.0.2"},
		{TunnelID: "fi", Interface: "dkgre00000002", PeerIP: "10.0.0.3"},
		{TunnelID: "se", Interface: "dkgre00000003", PeerIP: "10.0.0.4"},
	}
	reachable := map[string]bool{"dkgre00000001": false, "dkgre00000002": true, "dkgre00000003": true}
	got, found, any := selectFirstReachableBackup(paths, func(iface, _ string) bool { return reachable[iface] })
	if !found || !any || got.TunnelID != "fi" {
		t.Fatalf("expected first healthy backup fi, got %#v found=%v any=%v", got, found, any)
	}
}

func TestSelectFirstReachableBackupReportsAllDown(t *testing.T) {
	paths := []greBackupPath{{TunnelID: "de", Interface: "dkgre00000001", PeerIP: "10.0.0.2"}}
	got, found, any := selectFirstReachableBackup(paths, func(string, string) bool { return false })
	if found || any || got.TunnelID != "" {
		t.Fatalf("expected no selected path, got %#v found=%v any=%v", got, found, any)
	}
}

func TestSelectFirstReachableBackupPreservesConfiguredOrder(t *testing.T) {
	paths := []greBackupPath{
		{TunnelID: "nl", Interface: "dkgre00000001", PeerIP: "10.0.0.2"},
		{TunnelID: "de", Interface: "dkgre00000002", PeerIP: "10.0.0.3"},
	}
	got, found, _ := selectFirstReachableBackup(paths, func(string, string) bool { return true })
	if !found || got.TunnelID != "nl" {
		t.Fatalf("expected first configured path nl, got %#v", got)
	}
}
