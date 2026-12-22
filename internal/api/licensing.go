package api

import (
	"crypto/ed25519"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"
)

type signedLicensePayload struct {
	LicenseID      string   `json:"license_id"`
	InstallationID string   `json:"installation_id"`
	Tier           string   `json:"tier"`
	ExpiresAt      int64    `json:"expires_at"`
	Features       []string `json:"features"`
}

type planResponse struct {
	Tier           string   `json:"tier"`
	LicenseStatus  string   `json:"license_status"`
	InstallationID string   `json:"installation_id"`
	ExpiresAt      *string  `json:"expires_at,omitempty"`
	Features       []string `json:"features"`
}

var standardFeatures = []string{"dashboard", "nodes.read", "nodes.enroll.basic", "tunnels.basic"}
var premiumFeatures = []string{
	"dashboard", "nodes.read", "nodes.enroll.basic", "tunnels.basic",
	"tunnels.wireguard", "tunnels.gre", "tunnels.frp", "tunnels.backhaul",
	"ports.advanced", "routing.multipath", "routing.failover",
	"monitoring.advanced", "cluster.load-balancing",
}

func (s *Server) getPlan(w http.ResponseWriter, r *http.Request) {
	var installationID string
	if err := s.db.QueryRowContext(r.Context(), `SELECT installation_id::text FROM panel_license WHERE singleton=true`).Scan(&installationID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not read installation identity"})
		return
	}
	response := planResponse{Tier: "standard", LicenseStatus: "not_activated", InstallationID: installationID, Features: standardFeatures}
	var rawPayload []byte
	var signature []byte
	var expiresAt time.Time
	err := s.db.QueryRowContext(r.Context(), `SELECT license_payload, license_signature, expires_at FROM panel_license WHERE singleton=true AND license_payload IS NOT NULL`).Scan(&rawPayload, &signature, &expiresAt)
	if err == sql.ErrNoRows {
		writeJSON(w, http.StatusOK, response)
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not read license"})
		return
	}
	if !verifyLicense(rawPayload, signature) || time.Now().UTC().After(expiresAt) {
		response.LicenseStatus = "expired_or_invalid"
		writeJSON(w, http.StatusOK, response)
		return
	}
	var payload signedLicensePayload
	if err := json.Unmarshal(rawPayload, &payload); err != nil || payload.InstallationID != installationID || payload.Tier != "premium" {
		response.LicenseStatus = "invalid"
		writeJSON(w, http.StatusOK, response)
		return
	}
	exp := expiresAt.UTC().Format(time.RFC3339)
	response.Tier = "premium"
	response.LicenseStatus = "active"
	response.ExpiresAt = &exp
	response.Features = payload.Features
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) activateLicense(w http.ResponseWriter, r *http.Request) {
	if !s.authorizedAdmin(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	var req struct { License string `json:"license"` }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&req); err != nil || strings.TrimSpace(req.License) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "a signed license is required"})
		return
	}
	parts := strings.Split(strings.TrimSpace(req.License), ".")
	if len(parts) != 2 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid license format"})
		return
	}
	payloadBytes, err1 := base64.RawURLEncoding.DecodeString(parts[0])
	signature, err2 := base64.RawURLEncoding.DecodeString(parts[1])
	if err1 != nil || err2 != nil || !verifyLicense(payloadBytes, signature) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "license signature is invalid"})
		return
	}
	var payload signedLicensePayload
	if err := json.Unmarshal(payloadBytes, &payload); err != nil || payload.LicenseID == "" || payload.Tier != "premium" || payload.ExpiresAt <= time.Now().Unix() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "license payload is invalid or expired"})
		return
	}
	var installationID string
	if err := s.db.QueryRowContext(r.Context(), `SELECT installation_id::text FROM panel_license WHERE singleton=true`).Scan(&installationID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not read installation identity"})
		return
	}
	if payload.InstallationID != installationID {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "license belongs to a different installation"})
		return
	}
	expiresAt := time.Unix(payload.ExpiresAt, 0).UTC()
	_, err := s.db.ExecContext(r.Context(), `UPDATE panel_license SET license_id=$1, license_payload=$2::jsonb, license_signature=$3, expires_at=$4, activated_at=now() WHERE singleton=true`, payload.LicenseID, string(payloadBytes), signature, expiresAt)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not activate license"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "active", "tier": "premium", "expires_at": expiresAt, "message": "Premium license activated"})
}

func verifyLicense(payload, signature []byte) bool {
	encoded := strings.TrimSpace(os.Getenv("LICENSE_PUBLIC_KEY"))
	publicKey, err := base64.RawStdEncoding.DecodeString(encoded)
	if err != nil {
		publicKey, err = base64.StdEncoding.DecodeString(encoded)
	}
	if err != nil || len(publicKey) != ed25519.PublicKeySize || len(signature) != ed25519.SignatureSize || len(payload) == 0 {
		return false
	}
	digest := sha256.Sum256(payload)
	return ed25519.Verify(ed25519.PublicKey(publicKey), digest[:], signature) || ed25519.Verify(ed25519.PublicKey(publicKey), payload, signature)
}

var _ = errors.New
