package api

import "testing"

func TestValidWireGuardAddressPair(t *testing.T) {
	remote, err := validWireGuardAddressPair("10.77.0.1/24", "10.77.0.2/32")
	if err != nil { t.Fatalf("valid WireGuard address pair rejected: %v", err) }
	if remote != "10.77.0.2" { t.Fatalf("unexpected peer address %q", remote) }
}

func TestValidWireGuardAddressPairRejectsInvalidInputs(t *testing.T) {
	tests := [][2]string{
		{"10.77.0.1/24", "10.78.0.2/32"},
		{"10.77.0.1/24", "10.77.0.1/32"},
		{"10.77.0.1/24", "10.77.0.2/24"},
		{"2001:db8::1/64", "2001:db8::2/128"},
		{"not-an-ip", "10.77.0.2/32"},
	}
	for _, pair := range tests {
		if _, err := validWireGuardAddressPair(pair[0], pair[1]); err == nil {
			t.Errorf("expected invalid pair %q / %q to be rejected", pair[0], pair[1])
		}
	}
}

func TestAgentVersionAtLeast(t *testing.T) {
	if !agentVersionAtLeast("0.9.0", "0.9.0") { t.Fatal("equal version should pass") }
	if !agentVersionAtLeast("0.10.0", "0.9.0") { t.Fatal("newer minor version should pass") }
	if agentVersionAtLeast("0.8.9", "0.9.0") { t.Fatal("older version should fail") }
}
