package main

import "testing"

func TestNormalizePublicIP(t *testing.T) {
 tests:=[]struct{name,input,want string}{
  {"public ipv4","1.1.1.1","1.1.1.1"},
  {"public ipv6","2606:4700:4700::1111","2606:4700:4700::1111"},
  {"private ipv4","192.168.1.10",""},
  {"loopback","127.0.0.1",""},
  {"link local","169.254.1.1",""},
  {"unspecified","0.0.0.0",""},
  {"invalid","not-an-ip",""},
 }
 for _,tt:=range tests{t.Run(tt.name,func(t *testing.T){if got:=normalizePublicIP(tt.input);got!=tt.want{t.Fatalf("normalizePublicIP(%q)=%q want %q",tt.input,got,tt.want)}})}
}
