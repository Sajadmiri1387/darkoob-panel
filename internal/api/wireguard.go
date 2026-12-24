package api

import (
	"context"
	"encoding/base64"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"
)

func validWGPublicKey(key string) bool { raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(key)); return err == nil && len(raw) == 32 }

func agentVersionAtLeast(version, minimum string) bool {
	parse := func(v string) []int { v = strings.TrimPrefix(strings.TrimSpace(v), "v"); parts := strings.Split(v, "."); out := make([]int, 3); for i := 0; i < len(parts) && i < 3; i++ { digits := ""; for _, r := range parts[i] { if r < '0' || r > '9' { break }; digits += string(r) }; if digits != "" { out[i], _ = strconv.Atoi(digits) } }; return out }
	a, b := parse(version), parse(minimum)
	for i := 0; i < 3; i++ { if a[i] > b[i] { return true }; if a[i] < b[i] { return false } }
	return true
}

func validWireGuardAddressPair(localAddress, peerAllowed string) (string, error) {
	localIP, localNet, err := net.ParseCIDR(strings.TrimSpace(localAddress))
	if err != nil || localIP.To4() == nil { return "", fmt.Errorf("آدرس سمت ایران باید IPv4/CIDR معتبر باشد") }
	peerIP, peerNet, err := net.ParseCIDR(strings.TrimSpace(peerAllowed))
	if err != nil || peerIP.To4() == nil { return "", fmt.Errorf("Allowed IP باید IPv4/CIDR معتبر باشد") }
	ones, bits := peerNet.Mask.Size()
	if bits != 32 || ones != 32 { return "", fmt.Errorf("Allowed IP این نسخه باید یک آدرس میزبان /32 باشد") }
	if !localNet.Contains(peerIP) || localIP.Equal(peerIP) { return "", fmt.Errorf("آدرس همتا باید با آدرس ایران در یک subnet و متفاوت باشد") }
	return peerIP.String(), nil
}

func (s *Server) processWireGuardCommandAck(ctx context.Context, tx *sql.Tx, nodeID, commandType, status string, payload, result []byte) error {
	var meta struct { TunnelID string `json:"tunnel_id"`; Interface string `json:"interface"` }
	if err := json.Unmarshal(payload, &meta); err != nil || meta.TunnelID == "" { return fmt.Errorf("invalid WireGuard command metadata") }

	if commandType == "wireguard_rollback" {
		var total, done, failed int
		if err := tx.QueryRowContext(ctx, `SELECT count(*),count(*) FILTER(WHERE status IN ('succeeded','failed')),count(*) FILTER(WHERE status='failed') FROM node_commands WHERE command_type='wireguard_rollback' AND payload->>'tunnel_id'=$1`, meta.TunnelID).Scan(&total,&done,&failed); err != nil { return err }
		if total >= 2 && done == total {
			state := "failed"; if failed > 0 { state = "degraded" }
			_, err := tx.ExecContext(ctx, `UPDATE tunnels SET status=$2,updated_at=now() WHERE id=$1::uuid AND status='rolling_back'`, meta.TunnelID,state)
			return err
		}
		return nil
	}

	if commandType != "wireguard_prepare" && commandType != "wireguard_apply" && commandType != "wireguard_verify" { return nil }

	if status == "failed" {
		res, err := tx.ExecContext(ctx, `UPDATE tunnels SET status='rolling_back',updated_at=now() WHERE id=$1::uuid AND status IN ('applying','verifying')`, meta.TunnelID)
		if err != nil { return err }
		n, _ := res.RowsAffected()
		if n > 0 { return queueWireGuardRollback(ctx, tx, meta.TunnelID, meta.Interface) }
		return nil
	}

	switch commandType {
	case "wireguard_prepare":
		var tunnelStatus string
		if err := tx.QueryRowContext(ctx, "SELECT status FROM tunnels WHERE id=$1::uuid FOR UPDATE", meta.TunnelID).Scan(&tunnelStatus); err != nil { return err }
		if tunnelStatus != "applying" { return nil }
		var alreadyQueued int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM node_commands WHERE command_type='wireguard_apply' AND payload->>'tunnel_id'=$1", meta.TunnelID).Scan(&alreadyQueued); err != nil { return err }
		if alreadyQueued > 0 { return nil }
		var total, succeeded int
		if err := tx.QueryRowContext(ctx, `SELECT count(*),count(*) FILTER(WHERE status='succeeded') FROM node_commands WHERE command_type='wireguard_prepare' AND payload->>'tunnel_id'=$1`, meta.TunnelID).Scan(&total,&succeeded); err != nil { return err }
		if total != 2 || succeeded != 2 { return nil }
		rows, err := tx.QueryContext(ctx, `SELECT node_id,payload,result FROM node_commands WHERE command_type='wireguard_prepare' AND payload->>'tunnel_id'=$1 ORDER BY node_id`, meta.TunnelID)
		if err != nil { return err }
		type prepared struct { node string; payload []byte; publicKey string }
		items := make([]prepared,0,2)
		for rows.Next() {
			var item prepared; var raw []byte
			if err = rows.Scan(&item.node,&item.payload,&raw); err != nil { rows.Close(); return err }
			var response struct { PublicKey string `json:"public_key"` }
			if json.Unmarshal(raw,&response) != nil || !validWGPublicKey(response.PublicKey) { rows.Close(); return fmt.Errorf("Agent returned an invalid WireGuard public key") }
			item.publicKey = response.PublicKey; items = append(items,item)
		}
		if err = rows.Err(); err != nil { rows.Close(); return err }; rows.Close()
		if len(items) != 2 { return fmt.Errorf("WireGuard preparation requires exactly two endpoints") }
		for i := range items {
			var local struct { TunnelID string `json:"tunnel_id"`; Interface string `json:"interface"`; LocalAddress string `json:"local_address"`; PeerAddress string `json:"peer_address"`; ListenPort int `json:"listen_port"` }
			if err = json.Unmarshal(items[i].payload,&local); err != nil { return err }
			var remote struct { LocalAddress string `json:"local_address"` }
			if err = json.Unmarshal(items[1-i].payload,&remote); err != nil { return err }
			var remoteIP string
			if err = tx.QueryRowContext(ctx,`SELECT host(public_address) FROM nodes WHERE id=$1`,items[1-i].node).Scan(&remoteIP); err != nil { return err }
			var own struct { PublicAddress string }
			if err = tx.QueryRowContext(ctx,`SELECT host(public_address) FROM nodes WHERE id=$1`,items[i].node).Scan(&own.PublicAddress); err != nil { return err }
			if net.ParseIP(remoteIP)==nil || net.ParseIP(remoteIP).To4()==nil || net.ParseIP(own.PublicAddress)==nil || net.ParseIP(own.PublicAddress).To4()==nil { return fmt.Errorf("WireGuard endpoints require public IPv4 addresses") }
			applyPayload, _ := json.Marshal(map[string]any{
				"tunnel_id":local.TunnelID,"interface":local.Interface,"local_address":local.LocalAddress,
				"peer_address":local.PeerAddress,"listen_port":local.ListenPort,
				"peer_public_key":items[1-i].publicKey,"peer_endpoint":net.JoinHostPort(remoteIP,strconv.Itoa(local.ListenPort)),
			})
			if _, err = tx.ExecContext(ctx,`INSERT INTO node_commands(node_id,command_type,payload,status,expires_at) VALUES($1,'wireguard_apply',$2::jsonb,'queued',now()+interval '5 minutes')`,items[i].node,string(applyPayload)); err != nil { return err }
		}
	case "wireguard_apply":
		var tunnelStatus string
		if err := tx.QueryRowContext(ctx, "SELECT status FROM tunnels WHERE id=$1::uuid FOR UPDATE", meta.TunnelID).Scan(&tunnelStatus); err != nil { return err }
		if tunnelStatus != "applying" { return nil }
		var alreadyQueued int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM node_commands WHERE command_type='wireguard_verify' AND payload->>'tunnel_id'=$1", meta.TunnelID).Scan(&alreadyQueued); err != nil { return err }
		if alreadyQueued > 0 { return nil }
		var total, succeeded int
		if err := tx.QueryRowContext(ctx, `SELECT count(*),count(*) FILTER(WHERE status='succeeded') FROM node_commands WHERE command_type='wireguard_apply' AND payload->>'tunnel_id'=$1`, meta.TunnelID).Scan(&total,&succeeded); err != nil { return err }
		if total != 2 || succeeded != 2 { return nil }
		rows, err := tx.QueryContext(ctx, `SELECT node_id,payload FROM node_commands WHERE command_type='wireguard_apply' AND payload->>'tunnel_id'=$1`, meta.TunnelID)
		if err != nil { return err }
		type job struct { node string; payload []byte }; jobs := make([]job,0,2)
		for rows.Next() { var j job; if err=rows.Scan(&j.node,&j.payload); err != nil { rows.Close(); return err }; jobs=append(jobs,j) }
		if err=rows.Err(); err != nil { rows.Close(); return err }; rows.Close()
		if len(jobs)!=2 { return fmt.Errorf("WireGuard apply command set is incomplete") }
		for _, j := range jobs { if _,err=tx.ExecContext(ctx,`INSERT INTO node_commands(node_id,command_type,payload,status,expires_at) VALUES($1,'wireguard_verify',$2::jsonb,'queued',now()+interval '3 minutes')`,j.node,string(j.payload)); err!=nil{return err} }
		_, err = tx.ExecContext(ctx,`UPDATE tunnels SET status='verifying',updated_at=now() WHERE id=$1::uuid AND status='applying'`,meta.TunnelID)
		return err
	case "wireguard_verify":
		var tunnelStatus string
		if err := tx.QueryRowContext(ctx, "SELECT status FROM tunnels WHERE id=$1::uuid FOR UPDATE", meta.TunnelID).Scan(&tunnelStatus); err != nil { return err }
		if tunnelStatus != "verifying" { return nil }
		var total, succeeded int
		if err := tx.QueryRowContext(ctx, `SELECT count(*),count(*) FILTER(WHERE status='succeeded') FROM node_commands WHERE command_type='wireguard_verify' AND payload->>'tunnel_id'=$1`, meta.TunnelID).Scan(&total,&succeeded); err != nil { return err }
		if total==2 && succeeded==2 { _,err:=tx.ExecContext(ctx,`UPDATE tunnels SET status='active',updated_at=now() WHERE id=$1::uuid AND status='verifying'`,meta.TunnelID); return err }
	}
	return nil
}

func queueWireGuardRollback(ctx context.Context, tx *sql.Tx, tunnelID, iface string) error {
	rows, err := tx.QueryContext(ctx,`SELECT node_id FROM tunnel_endpoints WHERE tunnel_id=$1::uuid`,tunnelID)
	if err != nil { return err }
	nodes:=make([]string,0,2)
	for rows.Next(){var id string;if err=rows.Scan(&id);err!=nil{rows.Close();return err};nodes=append(nodes,id)}
	if err=rows.Err();err!=nil{rows.Close();return err};rows.Close()
	if len(nodes)!=2 { return fmt.Errorf("WireGuard rollback requires exactly two endpoints") }
	for _, id := range nodes {
		payload,_:=json.Marshal(map[string]string{"tunnel_id":tunnelID,"interface":iface})
		if _,err=tx.ExecContext(ctx,`INSERT INTO node_commands(node_id,command_type,payload,status,expires_at) VALUES($1,'wireguard_rollback',$2::jsonb,'queued',now()+interval '5 minutes')`,id,string(payload));err!=nil{return err}
	}
	return nil
}
