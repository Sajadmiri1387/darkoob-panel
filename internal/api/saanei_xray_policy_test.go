package api

import (
 "encoding/json"
 "strings"
 "testing"
)

func samplePolicyXrayConfig() []byte {
 return []byte(`{"log":{"loglevel":"warning"},"inbounds":[{"tag":"in-443","port":443}],"outbounds":[{"tag":"direct","protocol":"freedom"},{"tag":"block","protocol":"blackhole"}],"routing":{"domainStrategy":"AsIs","rules":[{"type":"field","ip":["geoip:private"],"outboundTag":"block"},{"type":"field","network":"tcp,udp","outboundTag":"direct"}]}}`)
}

func TestAddManagedXrayInboundPolicyPreservesExistingConfig(t *testing.T) {
 got, err := addManagedXrayInboundPolicy(samplePolicyXrayConfig(), "in-443", 0xD001)
 if err != nil { t.Fatal(err) }
 var config map[string]any
 if err := json.Unmarshal(got, &config); err != nil { t.Fatal(err) }
 outbounds := config["outbounds"].([]any)
 if len(outbounds) != 3 { t.Fatalf("outbounds length = %d", len(outbounds)) }
 routing := config["routing"].(map[string]any)
 rules := routing["rules"].([]any)
 if len(rules) != 3 { t.Fatalf("rules length = %d", len(rules)) }
 first := rules[0].(map[string]any)
 if first["outboundTag"] != "darkoob-egress-d001" { t.Fatalf("managed rule not first: %#v", first) }
 outbound := outbounds[2].(map[string]any)
 sockopt := outbound["streamSettings"].(map[string]any)["sockopt"].(map[string]any)
 if sockopt["mark"] != float64(0xD001) { t.Fatalf("unexpected socket mark: %#v", sockopt["mark"]) }
}

func TestAddManagedXrayInboundPolicyIsIdempotent(t *testing.T) {
 first, err := addManagedXrayInboundPolicy(samplePolicyXrayConfig(), "in-443", 0xD001)
 if err != nil { t.Fatal(err) }
 second, err := addManagedXrayInboundPolicy(first, "in-443", 0xD001)
 if err != nil { t.Fatal(err) }
 var a,b map[string]any
 _ = json.Unmarshal(first,&a); _ = json.Unmarshal(second,&b)
 if len(a["outbounds"].([]any)) != len(b["outbounds"].([]any)) || len(a["routing"].(map[string]any)["rules"].([]any)) != len(b["routing"].(map[string]any)["rules"].([]any)) { t.Fatal("second apply duplicated managed Xray objects") }
}

func TestAddManagedXrayInboundPolicyRejectsUserRuleConflict(t *testing.T) {
 raw := []byte(`{"inbounds":[{"tag":"in-443"}],"outbounds":[{"tag":"direct","protocol":"freedom"}],"routing":{"rules":[{"type":"field","inboundTag":["in-443"],"outboundTag":"direct"}]}}`)
 if _, err := addManagedXrayInboundPolicy(raw,"in-443",0xD001); err == nil || !strings.Contains(err.Error(),"user-managed") { t.Fatalf("expected user rule conflict, got %v",err) }
}

func TestRemoveManagedXrayInboundPolicyPreservesOtherRules(t *testing.T) {
 applied, err := addManagedXrayInboundPolicy(samplePolicyXrayConfig(),"in-443",0xD001)
 if err != nil { t.Fatal(err) }
 removed, err := removeManagedXrayInboundPolicy(applied,"in-443",0xD001)
 if err != nil { t.Fatal(err) }
 var config map[string]any
 if err := json.Unmarshal(removed,&config); err != nil { t.Fatal(err) }
 if len(config["outbounds"].([]any)) != 2 { t.Fatal("managed outbound was not removed") }
 if len(config["routing"].(map[string]any)["rules"].([]any)) != 2 { t.Fatal("managed rule was not removed or user rules were changed") }
}

func TestRemoveManagedXrayInboundPolicyRefusesForeignOutbound(t *testing.T) {
 raw := []byte(`{"inbounds":[{"tag":"in-443"}],"outbounds":[{"tag":"darkoob-egress-d001","protocol":"blackhole"}],"routing":{"rules":[]}}`)
 if _, err := removeManagedXrayInboundPolicy(raw,"in-443",0xD001); err == nil { t.Fatal("must not remove an outbound not owned by Darkoob") }
}

func TestAddManagedXrayInboundPolicyRequiresExistingInbound(t *testing.T) {
 if _, err := addManagedXrayInboundPolicy(samplePolicyXrayConfig(), "missing-inbound", 0xD001); err == nil {
  t.Fatal("must not create a policy for an inbound absent from the Xray config")
 }
}

func TestManagedXrayPolicyAbsentAfterRemoval(t *testing.T) {
 applied,err:=addManagedXrayInboundPolicy(samplePolicyXrayConfig(),"in-443",0xD001)
 if err!=nil{t.Fatal(err)}
 if err=hasManagedXrayInboundPolicy(applied,"in-443",0xD001);err!=nil{t.Fatalf("expected managed policy to be present: %v",err)}
 removed,err:=removeManagedXrayInboundPolicy(applied,"in-443",0xD001)
 if err!=nil{t.Fatal(err)}
 if err=managedXrayPolicyAbsent(removed,"in-443",0xD001);err!=nil{t.Fatalf("expected managed policy to be absent: %v",err)}
 if err=managedXrayPolicyAbsent(applied,"in-443",0xD001);err==nil{t.Fatal("managed policy should not be reported absent while still present")}
}

func TestManagedXrayRuntimeVerificationAllowsPanelDefaults(t *testing.T) {
 applied,err:=addManagedXrayInboundPolicy(samplePolicyXrayConfig(),"in-443",0xD001)
 if err!=nil{t.Fatal(err)}
 var config map[string]any
 if err=json.Unmarshal(applied,&config);err!=nil{t.Fatal(err)}
 outbounds:=config["outbounds"].([]any)
 managed:=outbounds[len(outbounds)-1].(map[string]any)
 managed["runtimeDefault"]="added-by-xray"
 runtime,err:=json.Marshal(config);if err!=nil{t.Fatal(err)}
 if err=hasManagedXrayInboundPolicy(runtime,"in-443",0xD001);err!=nil{t.Fatalf("runtime defaults should not invalidate the managed mark: %v",err)}
}

func TestManagedXrayRuntimeVerificationRejectsShadowedInboundRule(t *testing.T) {
 applied,err:=addManagedXrayInboundPolicy(samplePolicyXrayConfig(),"in-443",0xD001)
 if err!=nil{t.Fatal(err)}
 var config map[string]any
 if err=json.Unmarshal(applied,&config);err!=nil{t.Fatal(err)}
 routing:=config["routing"].(map[string]any)
 rules:=routing["rules"].([]any)
 routing["rules"]=append(rules[1:],rules[0])
 shadowed,err:=json.Marshal(config);if err!=nil{t.Fatal(err)}
 if err=hasManagedXrayInboundPolicy(shadowed,"in-443",0xD001);err==nil||!strings.Contains(err.Error(),"shadowed"){t.Fatalf("expected shadowed inbound rule to be rejected, got %v",err)}
}

func TestManagedXrayRuntimeVerificationRejectsDuplicateOutbound(t *testing.T) {
 applied,err:=addManagedXrayInboundPolicy(samplePolicyXrayConfig(),"in-443",0xD001)
 if err!=nil{t.Fatal(err)}
 var config map[string]any
 if err=json.Unmarshal(applied,&config);err!=nil{t.Fatal(err)}
 outbounds:=config["outbounds"].([]any)
 config["outbounds"]=append(outbounds,outbounds[len(outbounds)-1])
 duplicated,err:=json.Marshal(config);if err!=nil{t.Fatal(err)}
 if err=hasManagedXrayInboundPolicy(duplicated,"in-443",0xD001);err==nil||!strings.Contains(err.Error(),"exactly one"){t.Fatalf("expected duplicate outbound to be rejected, got %v",err)}
}
