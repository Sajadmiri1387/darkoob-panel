package main

import (
 "bytes"
 "encoding/json"
 "fmt"
 "io"
 "log"
 "net/http"
 "net/url"
 "os"
 "path/filepath"
 "runtime"
 "strings"
 "time"
)

const agentVersion = "0.6.0"

type nodeInfo struct { ID string `json:"id"`; Name string `json:"name"`; OS string `json:"os"`; Arch string `json:"arch"`; CPUPercent float64 `json:"cpu_percent"`; MemoryTotal uint64 `json:"memory_total_bytes"`; MemoryUsed uint64 `json:"memory_used_bytes"`; NetworkRX uint64 `json:"network_rx_bytes"`; NetworkTX uint64 `json:"network_tx_bytes"`; AgentVersion string `json:"agent_version"` }
type enrollRequest struct { Token string `json:"token"`; ID string `json:"id"`; Name string `json:"name"`; OS string `json:"os"`; Arch string `json:"arch"` }
type enrollResponse struct { NodeToken string `json:"node_token"`; Error string `json:"error"` }
type agentCommand struct { ID int64 `json:"id"`; Type string `json:"type"`; Payload map[string]any `json:"payload"`; LeaseToken string `json:"lease_token"`; ExpiresAt time.Time `json:"expires_at"` }

func main() {
 apiURL:=strings.TrimRight(os.Getenv("CONTROL_PLANE_URL"),"/")
 token,id,name:=os.Getenv("NODE_TOKEN"),os.Getenv("NODE_ID"),os.Getenv("NODE_NAME")
 enrollment:=os.Getenv("ENROLLMENT_TOKEN")
 tokenFile:=strings.TrimSpace(os.Getenv("DARKOOB_TOKEN_FILE"));if tokenFile==""{home,_:=os.UserHomeDir();tokenFile=filepath.Join(home,".config","darkoob-agent","node-token")}
 if token==""{if saved,err:=os.ReadFile(tokenFile);err==nil{token=strings.TrimSpace(string(saved))}}
 if apiURL==""||id==""||name=="" {log.Fatal("CONTROL_PLANE_URL, NODE_ID and NODE_NAME are required")}
 client:=&http.Client{Timeout:10*time.Second}
 info:=nodeInfo{ID:id,Name:name,OS:runtime.GOOS,Arch:runtime.GOARCH,AgentVersion:agentVersion}
 if token=="" {
  if enrollment=="" {log.Fatal("set NODE_TOKEN or a one-time ENROLLMENT_TOKEN")}
  issued,err:=enroll(client,apiURL,enrollment,info);if err!=nil{log.Fatalf("enrollment failed: %v",err)}
  token=issued
  if err:=os.MkdirAll(filepath.Dir(tokenFile),0700);err!=nil{log.Fatalf("create token directory: %v",err)}
  if err:=os.WriteFile(tokenFile,[]byte(token+"\n"),0600);err!=nil{log.Fatalf("persist Agent credential: %v",err)}
  log.Print("Agent enrolled and credential stored securely for future restarts.")
 }
 ticker:=time.NewTicker(20*time.Second);defer ticker.Stop()
 cycle:=func() {
  cpu,memTotal,memUsed,rx,tx:=collectMetrics()
  info.CPUPercent=cpu;info.MemoryTotal=memTotal;info.MemoryUsed=memUsed;info.NetworkRX=rx;info.NetworkTX=tx
  if err:=sendHeartbeat(client,apiURL,token,info);err!=nil{log.Printf("heartbeat failed: %v",err);return}
  if err:=pollAndRunOneCommand(client,apiURL,token,info);err!=nil{log.Printf("command poll failed: %v",err)}
 }
 cycle()
 for range ticker.C {cycle()}
}

func sendHeartbeat(client *http.Client,apiURL,token string,info nodeInfo)error{
 body,err:=json.Marshal(info);if err!=nil{return err}
 req,err:=http.NewRequest(http.MethodPost,apiURL+"/api/v1/agent/heartbeat",bytes.NewReader(body));if err!=nil{return err}
 req.Header.Set("Authorization","Bearer "+token);req.Header.Set("Content-Type","application/json")
 resp,err:=client.Do(req);if err!=nil{return err};defer resp.Body.Close()
 if resp.StatusCode>=300 {data,_:=io.ReadAll(io.LimitReader(resp.Body,2048));return fmt.Errorf("heartbeat rejected: %s: %s",resp.Status,strings.TrimSpace(string(data)))}
 return nil
}

func pollAndRunOneCommand(client *http.Client,apiURL,token string,info nodeInfo)error{
 endpoint:=apiURL+"/api/v1/agent/commands?node_id="+url.QueryEscape(info.ID)
 req,err:=http.NewRequest(http.MethodGet,endpoint,nil);if err!=nil{return err}
 req.Header.Set("Authorization","Bearer "+token)
 resp,err:=client.Do(req);if err!=nil{return err};defer resp.Body.Close()
 if resp.StatusCode==http.StatusNoContent{return nil}
 if resp.StatusCode!=http.StatusOK {data,_:=io.ReadAll(io.LimitReader(resp.Body,2048));return fmt.Errorf("command poll rejected: %s: %s",resp.Status,strings.TrimSpace(string(data)))}
 var cmd agentCommand
 if err=json.NewDecoder(io.LimitReader(resp.Body,1<<20)).Decode(&cmd);err!=nil{return err}
 status:="succeeded"
 result:=map[string]any{"agent_version":agentVersion,"node_id":info.ID,"checked_at":time.Now().UTC()}
 // Closed allow-list. The Agent deliberately does not execute shell commands or arbitrary scripts.
 switch cmd.Type {
 case "health_probe":
  result["health"]="ok";result["os"]=runtime.GOOS;result["architecture"]=runtime.GOARCH
 default:
  status="failed";result["error"]="unsupported command type"
 }
 ackBody,err:=json.Marshal(map[string]any{"lease_token":cmd.LeaseToken,"status":status,"result":result});if err!=nil{return err}
 ackURL:=apiURL+"/api/v1/agent/commands/"+fmt.Sprint(cmd.ID)+"/ack?node_id="+url.QueryEscape(info.ID)
 ack,err:=http.NewRequest(http.MethodPost,ackURL,bytes.NewReader(ackBody));if err!=nil{return err}
 ack.Header.Set("Authorization","Bearer "+token);ack.Header.Set("Content-Type","application/json")
 ackResp,err:=client.Do(ack);if err!=nil{return err};defer ackResp.Body.Close()
 if ackResp.StatusCode>=300 {data,_:=io.ReadAll(io.LimitReader(ackResp.Body,2048));return fmt.Errorf("command acknowledgement rejected: %s: %s",ackResp.Status,strings.TrimSpace(string(data)))}
 log.Printf("command %d (%s): %s",cmd.ID,cmd.Type,status)
 return nil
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
