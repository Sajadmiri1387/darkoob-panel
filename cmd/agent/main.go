package main

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"runtime"
	"time"
)
type heartbeat struct { NodeID string `json:"id"`; Name string `json:"name"`; OS string `json:"os"`; Arch string `json:"arch"` }
func main() {
	apiURL,token,id,name:=os.Getenv("CONTROL_PLANE_URL"),os.Getenv("NODE_TOKEN"),os.Getenv("NODE_ID"),os.Getenv("NODE_NAME")
	if apiURL==""||token==""||id==""||name=="" { log.Fatal("CONTROL_PLANE_URL, NODE_TOKEN, NODE_ID and NODE_NAME are required") }
	client:=&http.Client{Timeout:8*time.Second}; ticker:=time.NewTicker(20*time.Second); defer ticker.Stop()
	send:=func(){ body,_:=json.Marshal(heartbeat{id,name,runtime.GOOS,runtime.GOARCH}); req,err:=http.NewRequest(http.MethodPost,apiURL+"/api/v1/agent/heartbeat",bytes.NewReader(body)); if err!=nil {log.Printf("request: %v",err);return}; req.Header.Set("Authorization","Bearer "+token); req.Header.Set("Content-Type","application/json"); resp,err:=client.Do(req); if err!=nil {log.Printf("heartbeat failed: %v",err);return}; defer resp.Body.Close(); if resp.StatusCode>=300 {log.Printf("heartbeat rejected: %s",resp.Status)} }
	send(); for range ticker.C { send() }
}
