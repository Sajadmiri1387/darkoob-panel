package api

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "net"
 "regexp"
 "net/http"
 "net/url"
 "sort"
 "strings"
 "time"
)

type realityTargetResult struct{
 Target string `json:"target"`
 Host string `json:"host"`
 IP string `json:"ip,omitempty"`
 Port int `json:"port"`
 LatencyMS float64 `json:"latency_ms"`
 Feasible bool `json:"feasible"`
 TLSVersion string `json:"tls_version,omitempty"`
 H2 bool `json:"h2"`
 X25519 bool `json:"x25519"`
 CertValid bool `json:"cert_valid"`
 Reason string `json:"reason,omitempty"`
 ServerNames []string `json:"server_names,omitempty"`
}

func (s *Server) scanSaaneiRealityTargets(w http.ResponseWriter,r *http.Request){
 if !s.authorizedOperator(r){writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"operator role required"});return}
 var q struct{Targets string `json:"targets"`}
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,8192)).Decode(&q);err!=nil&&!errors.Is(err,io.EOF){writeJSON(w,http.StatusBadRequest,map[string]string{"error":"invalid JSON"});return}
 q.Targets=strings.TrimSpace(q.Targets)
 if len(q.Targets)>2048||strings.ContainsAny(q.Targets,"\r\n"){writeJSON(w,http.StatusBadRequest,map[string]string{"error":"invalid target list"});return}
 if q.Targets!=""{
  parts:=strings.Split(q.Targets,",")
  if len(parts)>12{writeJSON(w,http.StatusBadRequest,map[string]string{"error":"at most 12 REALITY targets can be scanned"});return}
  hostPattern:=regexp.MustCompile(`^[a-zA-Z0-9.-]{1,253}package api

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "net"
 "regexp"
 "net/http"
 "net/url"
 "sort"
 "strings"
 "time"
)

type realityTargetResult struct{
 Target string `json:"target"`
 Host string `json:"host"`
 IP string `json:"ip,omitempty"`
 Port int `json:"port"`
 LatencyMS float64 `json:"latency_ms"`
 Feasible bool `json:"feasible"`
 TLSVersion string `json:"tls_version,omitempty"`
 H2 bool `json:"h2"`
 X25519 bool `json:"x25519"`
 CertValid bool `json:"cert_valid"`
 Reason string `json:"reason,omitempty"`
 ServerNames []string `json:"server_names,omitempty"`
}

func (s *Server) scanSaaneiRealityTargets(w http.ResponseWriter,r *http.Request){
 if !s.authorizedOperator(r){writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"operator role required"});return}
 var q struct{Targets string `json:"targets"`}
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,8192)).Decode(&q);err!=nil&&!errors.Is(err,io.EOF){writeJSON(w,http.StatusBadRequest,map[string]string{"error":"invalid JSON"});return}
)
  for _,part:=range parts{
   part=strings.TrimSpace(part);host:=part
   if strings.Contains(part,":"){h,p,e:=net.SplitHostPort(part);if e!=nil||p!="443"{writeJSON(w,http.StatusBadRequest,map[string]string{"error":"targets must use port 443"});return};host=h}
   if strings.Contains(host,"/")||net.ParseIP(host)==nil&&!hostPattern.MatchString(host){writeJSON(w,http.StatusBadRequest,map[string]string{"error":"invalid REALITY target host"});return}
  }
 }
 base,client,csrf,err:=s.saaneiPanelSession(r,r.PathValue("id"));if err!=nil{writeJSON(w,http.StatusForbidden,map[string]string{"error":err.Error()});return}
 ctx,cancel:=context.WithTimeout(r.Context(),60*time.Second);defer cancel()
 form:=url.Values{};if q.Targets!=""{form.Set("targets",q.Targets)}
 resp,err:=saaneiRequest(ctx,client,http.MethodPost,base+"/panel/api/server/scanRealityTargets",csrf,strings.NewReader(form.Encode()),"application/x-www-form-urlencoded")
 if err!=nil{writeJSON(w,http.StatusBadGateway,map[string]string{"error":"could not reach the REALITY target scanner"});return}
 body,err:=readSaaneiResponse(resp,2<<20);if err!=nil{writeJSON(w,http.StatusBadGateway,map[string]string{"error":"REALITY target scan is unavailable on this panel version"});return}
 var envelope saaneiEnvelope
 if json.Unmarshal(body,&envelope)!=nil||!envelope.Success{writeJSON(w,http.StatusBadGateway,map[string]string{"error":"panel rejected REALITY target scan; upgrade the panel or check its API token scope"});return}
 var raw []map[string]json.RawMessage
 if json.Unmarshal(envelope.Obj,&raw)!=nil{writeJSON(w,http.StatusBadGateway,map[string]string{"error":"panel returned an invalid REALITY scan result"});return}
 results:=make([]realityTargetResult,0,len(raw))
 for _,item:=range raw{
  var x realityTargetResult
  _=json.Unmarshal(item["target"],&x.Target);_ = json.Unmarshal(item["host"],&x.Host);_ = json.Unmarshal(item["ip"],&x.IP);_ = json.Unmarshal(item["port"],&x.Port);_ = json.Unmarshal(item["latencyMs"],&x.LatencyMS);_ = json.Unmarshal(item["feasible"],&x.Feasible);_ = json.Unmarshal(item["tlsVersion"],&x.TLSVersion);_ = json.Unmarshal(item["h2"],&x.H2);_ = json.Unmarshal(item["x25519"],&x.X25519);_ = json.Unmarshal(item["certValid"],&x.CertValid);_ = json.Unmarshal(item["reason"],&x.Reason);_ = json.Unmarshal(item["serverNames"],&x.ServerNames)
  if x.Target!=""{results=append(results,x)}
 }
 sort.SliceStable(results,func(i,j int)bool{if results[i].Feasible!=results[j].Feasible{return results[i].Feasible};return results[i].LatencyMS<results[j].LatencyMS})
 w.Header().Set("Cache-Control","no-store")
 writeJSON(w,http.StatusOK,map[string]any{"items":results,"feasible_count":countFeasibleRealityTargets(results),"ranked_by":"feasibility_then_latency","source":"connected Saanei panel live TLS probe"})
}
func countFeasibleRealityTargets(items []realityTargetResult)int{n:=0;for _,x:=range items{if x.Feasible{n++}};return n}
