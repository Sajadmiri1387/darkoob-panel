package api

import (
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "net/url"
 "strings"
 "testing"
)

func TestSaaneiXrayTemplateRequestParsesPanelResponse(t *testing.T) {
 server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Method!=http.MethodPost||r.URL.Path!="/panel/api/xray/"{t.Errorf("unexpected request %s %s",r.Method,r.URL.Path)}
  _=json.NewEncoder(w).Encode(map[string]any{"success":true,"obj":map[string]any{"xraySetting":string(samplePolicyXrayConfig()),"inboundTags":`["in-443"]`,"outboundTestUrl":"https://example.test/204"}})
 }))
 defer server.Close()
 result,err:=saaneiXrayTemplateRequest(context.Background(),server.Client(),server.URL,"")
 if err!=nil{t.Fatal(err)}
 if result.Setting==""||!containsTag(result.InboundTags,"in-443")||result.OutboundTestURL!="https://example.test/204"{t.Fatalf("unexpected template result: %#v",result)}
}

func TestSaaneiSaveXrayTemplateSendsFormAndChecksSuccess(t *testing.T) {
 server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Method!=http.MethodPost||r.URL.Path!="/panel/api/xray/update"{t.Errorf("unexpected request %s %s",r.Method,r.URL.Path)}
  if err:=r.ParseForm();err!=nil{t.Error(err)}
  if r.Form.Get("xraySetting")!="{\"inbounds\":[]}"||r.Form.Get("outboundTestUrl")!="https://example.test/204"{t.Errorf("unexpected form values: %#v",r.Form)}
  w.Header().Set("Content-Type","application/json");_,_=w.Write([]byte(`{"success":true}`))
 }))
 defer server.Close()
 if err:=saaneiSaveXrayTemplate(context.Background(),server.Client(),server.URL,"","{\"inbounds\":[] }","https://example.test/204");err==nil{t.Fatal("mismatched template should still send exact payload and test should fail")}
 _=url.Values{}
 _=strings.TrimSpace
}
