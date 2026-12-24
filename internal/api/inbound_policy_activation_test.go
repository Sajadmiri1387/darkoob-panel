package api

import "testing"

func TestInboundPolicyExecutionFeatureGateDefaultsOff(t *testing.T) {
 t.Setenv("DARKOOB_INBOUND_POLICY_EXECUTION_ENABLED","")
 if inboundPolicyExecutionEnabled(){t.Fatal("feature gate must default to disabled")}
 t.Setenv("DARKOOB_INBOUND_POLICY_EXECUTION_ENABLED","false")
 if inboundPolicyExecutionEnabled(){t.Fatal("false must keep live activation disabled")}
 t.Setenv("DARKOOB_INBOUND_POLICY_EXECUTION_ENABLED","true")
 if !inboundPolicyExecutionEnabled(){t.Fatal("explicit true must enable live activation")}
 t.Setenv("DARKOOB_INBOUND_POLICY_EXECUTION_ENABLED","TRUE")
 if !inboundPolicyExecutionEnabled(){t.Fatal("feature gate should be case-insensitive")}
}
