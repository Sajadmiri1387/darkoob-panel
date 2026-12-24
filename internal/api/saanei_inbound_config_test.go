package api

import "testing"

func TestDecodeInboundPayload(t *testing.T) {
 valid := []byte("{\"remark\":\"vless test\",\"enable\":true,\"port\":8443,\"protocol\":\"vless\",\"settings\":{\"clients\":[]},\"streamSettings\":{\"network\":\"tcp\"},\"sniffing\":{\"enabled\":true}}")
 if _, err := decodeInboundPayload(valid); err != nil { t.Fatalf("valid inbound rejected: %v", err) }
 invalidPort := []byte("{\"remark\":\"bad\",\"port\":70000,\"protocol\":\"vless\",\"settings\":{},\"streamSettings\":{},\"sniffing\":{}}")
 if _, err := decodeInboundPayload(invalidPort); err == nil { t.Fatal("expected invalid port to be rejected") }
 unsupported := []byte("{\"remark\":\"bad\",\"port\":443,\"protocol\":\"unsupported\",\"settings\":{},\"streamSettings\":{},\"sniffing\":{}}")
 if _, err := decodeInboundPayload(unsupported); err == nil { t.Fatal("expected unsupported protocol to be rejected") }
}
