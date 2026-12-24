package api

import "testing"

func TestValidGREPointToPointPair(t *testing.T) {
 valid := [][2]string{
  {"10.77.0.1", "10.77.0.0"},
  {"10.77.0.0", "10.77.0.1"},
  {"192.0.2.254", "192.0.2.255"},
 }
 for _, pair := range valid {
  if !validGREPointToPointPair(pair[0], pair[1]) {
   t.Errorf("expected %s and %s to form one IPv4 /31 pair", pair[0], pair[1])
  }
 }
}

func TestValidGREPointToPointPairRejectsInvalidPairs(t *testing.T) {
 invalid := [][2]string{
  {"10.77.0.1", "10.77.0.3"}, // not adjacent
  {"10.77.0.1", "10.77.1.0"}, // different /24
  {"10.77.0.1", "10.77.0.1"}, // same address
  {"2001:db8::1", "2001:db8::2"},
  {"not-an-ip", "10.77.0.1"},
 }
 for _, pair := range invalid {
  if validGREPointToPointPair(pair[0], pair[1]) {
   t.Errorf("expected %s and %s to be rejected", pair[0], pair[1])
  }
 }
}

func TestTunnelEngineImplemented(t *testing.T) {
	tests := []struct {
		engine string
		want   bool
	}{
		{engine: "gre", want: true},
		{engine: "wireguard", want: false},
		{engine: "frp", want: false},
		{engine: "backhaul", want: false},
		{engine: "tcp-forward", want: false},
		{engine: "unknown", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.engine, func(t *testing.T) {
			if got := tunnelEngineImplemented(tt.engine); got != tt.want {
				t.Fatalf("tunnelEngineImplemented(%q) = %v, want %v", tt.engine, got, tt.want)
			}
		})
	}
}
