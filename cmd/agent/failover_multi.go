package main

type greBackupPath struct {
	TunnelID string `json:"tunnel_id"`
	Interface string `json:"interface"`
	PeerIP string `json:"peer_ip"`
}

// selectFirstReachableBackup probes in configured priority order. It returns
// the first healthy path for failover and whether any backup path responded.
func selectFirstReachableBackup(paths []greBackupPath, probe func(string, string) bool) (greBackupPath, bool, bool) {
	var selected greBackupPath
	found, anyReachable := false, false
	for _, path := range paths {
		if !probe(path.Interface, path.PeerIP) {
			continue
		}
		anyReachable = true
		if !found {
			selected, found = path, true
		}
	}
	return selected, found, anyReachable
}
