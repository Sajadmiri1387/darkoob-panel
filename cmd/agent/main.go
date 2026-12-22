package main

import (
 "bytes"
 "encoding/json"
 "fmt"
 "io"
 "log"
 "net/http"
 "os"
 "path/filepath"
 "runtime"
 "strings"
 "time"
)

type nodeInfo struct { ID string `json:"id"`; Name string `json:"name"`; OS string `json:"os"`; Arch string `json:"arch"`; CPUPercent float64 `json:"cpu_percent"`; MemoryTotal uint64 `json:"memory_total_bytes"`; MemoryUsed uint64 `json:"memory_used_bytes"`; NetworkRX uint64 `json:"network_rx_bytes"`; NetworkTX uint64 `json:"network_tx_bytes"`; AgentVersion string `json:"agent_version"` }
type enrollRequest struct { Token string `json:"token"`; ID string `json:"id"`; Name string `json:"name"`; OS string `json:"os"`; Arch string `json:"arch"` }
type enrollResponse struct { NodeToken string `json:"node_token"`; Error string `json:"error"` }

func main() {
 apiURL:=strings.TrimRight(os.Getenv("CONTROL_PLANE_URL"),"/")
 token,id,name:=os.Getenv("NODE_TOKEN"),os.Getenv("NODE_ID"),os.Getenv("NODE_NAME")
 enrollment:=os.Getenv("ENROLLMENT_TOKEN")
 tokenFile:=strings.TrimSpace(os.Getenv("DARKOOB_TOKEN_FILE"));if tokenFile==""{home,_:=os.UserHomeDir();tokenFile=filepath.Join(home,".config","darkoob-agent","node-token")}
 if token==""{if saved,err:=os.ReadFile(tokenFile);err==nil{token=strings.TrimSpace(string(saved))}}
 if apiURL==""||id==""||name=="" {log.Fatal("CONTROL_PLANE_URL, NODE_ID and NODE_NAME are required")}
 client:=&http.Client{Timeout:10*time.Second}
 info:=nodeInfo{ID:id,Name:name,OS:runtime.GOOS,Arch:runtime.GOARCH,AgentVersion:"0.5.0"}
 if token=="" {
  if enrollment=="" {log.Fatal("set NODE_TOKEN or a one-time ENROLLMENT_TOKEN")}
  issued,err:=enroll(client,apiURL,enrollment,info);if err!=nil{log.Fatalf("enrollment failed: %v",err)}
  token=issued
  if err:=os.MkdirAll(filepath.Dir(tokenFile),0700);err!=nil{log.Fatalf("create token directory: %v",err)}
  if err:=os.WriteFile(tokenFile,[]byte(token+"\\n"),0600);err!=nil{log.Fatalf("persist Agent credential: %v",err)}
  log.Print("Agent enrolled and credential stored securely for future restarts.")
 }
 ticker:=time.NewTicker(20*time.Second);defer ticker.Stop()
 send:=func()error{
  cpu,memTotal,memUsed,rx,tx:=collectMetrics()
  info.CPUPercent=cpu;info.MemoryTotal=memTotal;info.MemoryUsed=memUsed;info.NetworkRX=rx;info.NetworkTX=tx
  body,err:=json.Marshal(info);if err!=nil{return err}
  req,err:=http.NewRequest(http.MethodPost,apiURL+"/api/v1/agent/heartbeat",bytes.NewReader(body));if err!=nil{return err}
  req.Header.Set("Authorization","Bearer "+token);req.Header.Set("Content-Type","application/json")
  resp,err:=client.Do(req);if err!=nil{return err};defer resp.Body.Close()
  if resp.StatusCode>=300 {data,_:=io.ReadAll(io.LimitReader(resp.Body,2048));return fmt.Errorf("heartbeat rejected: %s: %s",resp.Status,strings.TrimSpace(string(data)))}
  return nil
 }
 if err:=send();err!=nil{log.Printf("heartbeat failed: %v",err)}
 for range ticker.C {if err:=send();err!=nil{log.Printf("heartbeat failed: %v",err)}}
}
func enroll(client *http.Client,apiURL,token string,info nodeInfo)(string,error){
 body,err:=json.Marshal(enrollRequest{Token:token,ID:info.ID,Name:info.Name,OS:info.OS,Arch:info.Arch});if err!=nil{return "",err}
 req,err:=http.NewRequest(http.MethodPost,apiURL+"/api/v1/agent/enroll",bytes.NewReader(body));if err!=nil{return "",err}
 req.Header.Set("Content-Type","application/json")
 resp,err:=client.Do(req);if err!=nil{return "",err};defer resp.Body.Close()
 var result enrollResponse
 if err:=json.NewDecoder(io.LimitReader(resp.Body,1<<20)).Decode(&result);err!=nil{return "",err}
 if resp.StatusCode>=300{return "",fmt.Errorf("server returned %s: %s",resp.Status,result.Error)}
 if result.NodeToken==""{return "",fmt.Errorf("server did not return a node credential")}
 return result.NodeToken,nil
}
