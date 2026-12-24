package main

type greBackupPath struct {
	TunnelID string `json:"tunnel_id"`
	Interface string `json:"interface"`
	PeerIP string `json:"peer_ip"`
}

// selectFirstReachableBackup probes in configured priority order and stops at
// the first healthy path. Lower-priority backups are not probed unnecessarily.
func selectFirstReachableBackup(paths []greBackupPath, probe func(string, string) bool) (greBackupPath, bool, bool) {
	for _, path := range paths {
		if probe(path.Interface, path.PeerIP) {
			return path, true, true
		}
	}
	return greBackupPath{}, false, false
}
