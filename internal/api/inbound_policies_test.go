package api

import "testing"

func TestParsePolicyInboundID(t *testing.T) {
 for _, value := range []string{"1","443","9223372036854775807"} {
  if !parsePolicyInboundID(value) { t.Errorf("expected %q to be accepted",value) }
 }
 for _, value := range []string{"","0","-1","1.2","abc","9223372036854775808"} {
  if parsePolicyInboundID(value) { t.Errorf("expected %q to be rejected",value) }
 }
}
