package api

import "testing"

func TestPartnerBillingValidation(t *testing.T) {
 validMoney:=[]string{"0","1","1250","1250.5","999999999999.99"}
 for _,v:=range validMoney{if !validPartnerMoney(v){t.Errorf("valid money rejected: %q",v)}}
 invalidMoney:=[]string{"","-1","1.234","01","1,000","1e5","1000000000000"}
 for _,v:=range invalidMoney{if validPartnerMoney(v){t.Errorf("invalid money accepted: %q",v)}}
 validRates:=[]string{"0","1","50","99.99","100","100.00"}
 for _,v:=range validRates{if !validPartnerRate(v){t.Errorf("valid commission rate rejected: %q",v)}}
 invalidRates:=[]string{"-1","100.01","101","1.234","abc",""}
 for _,v:=range invalidRates{if validPartnerRate(v){t.Errorf("invalid commission rate accepted: %q",v)}}
}
