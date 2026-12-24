package api

import (
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "net/http"
 "net/url"
 "io"
 "strings"
)

type saaneiXrayTemplate struct {
 Setting string
 InboundTags []string
 OutboundTestURL string
}

func saaneiAuthenticatedClient(ctx context.Context, baseURL, username, secret, authMode string) (*http.Client,string,error) {
 if authMode=="api_token" { return newSaaneiHTTPClientWithBearer(secret),"",nil }
 if authMode!=""&&authMode!="password" { return nil,"",errors.New("unsupported Saanei authentication mode") }
 return saaneiLogin(ctx,baseURL,username,secret)
}

func saaneiXrayTemplateRequest(ctx context.Context,client *http.Client,baseURL,csrf string)(saaneiXrayTemplate,error) {
 resp,err:=saaneiRequest(ctx,client,http.MethodPost,baseURL+"/panel/api/xray/",csrf,nil,"")
 if err!=nil { return saaneiXrayTemplate{},fmt.Errorf("could not read Saanei Xray template: %w",err) }
 defer resp.Body.Close()
 body,err:=readLimitedBody(resp,4<<20)
 if err!=nil { return saaneiXrayTemplate{},err }
 if resp.StatusCode<200||resp.StatusCode>=300 { return saaneiXrayTemplate{},fmt.Errorf("Saanei Xray template API returned HTTP %d",resp.StatusCode) }
 var envelope saaneiEnvelope
 if json.Unmarshal(body,&envelope)!=nil||!envelope.Success { return saaneiXrayTemplate{},errors.New("Saanei did not return a successful Xray template response") }
 fields:=decodeSaaneiObject(envelope.Obj)
 var result saaneiXrayTemplate
 if len(fields["xraySetting"])==0||json.Unmarshal(fields["xraySetting"],&result.Setting)!=nil||strings.TrimSpace(result.Setting)=="" { return result,errors.New("Saanei Xray template response has no xraySetting string") }
 if len(fields["inboundTags"])>0 {
  var rawTags string
  if json.Unmarshal(fields["inboundTags"],&rawTags)==nil {
   if err=json.Unmarshal([]byte(rawTags),&result.InboundTags);err!=nil { return result,errors.New("Saanei returned malformed inboundTags") }
  } else if err=json.Unmarshal(fields["inboundTags"],&result.InboundTags);err!=nil { return result,errors.New("Saanei returned malformed inboundTags") }
 }
 if len(fields["outboundTestUrl"])>0 { _=json.Unmarshal(fields["outboundTestUrl"],&result.OutboundTestURL) }
 return result,nil
}

func readLimitedBody(resp *http.Response,limit int64)([]byte,error) {
 if resp==nil||resp.Body==nil { return nil,errors.New("Saanei returned an empty HTTP response") }
 body,err:=io.ReadAll(io.LimitReader(resp.Body,limit+1))
 if err==nil&&int64(len(body))>limit { return nil,errors.New("Saanei API response is too large") }
 if err!=nil { return nil,errors.New("could not read Saanei API response") }
 return body,nil
}

func saaneiSaveXrayTemplate(ctx context.Context,client *http.Client,baseURL,csrf,setting,outboundTestURL string) error {
 form:=url.Values{"xraySetting":{setting}}
 if strings.TrimSpace(outboundTestURL)!="" { form.Set("outboundTestUrl",outboundTestURL) }
 resp,err:=saaneiRequest(ctx,client,http.MethodPost,baseURL+"/panel/api/xray/update",csrf,strings.NewReader(form.Encode()),"application/x-www-form-urlencoded")
 if err!=nil { return fmt.Errorf("could not save Saanei Xray template: %w",err) }
 defer resp.Body.Close()
 body,err:=readLimitedBody(resp,1<<20);if err!=nil{return err}
 if resp.StatusCode<200||resp.StatusCode>=300{return fmt.Errorf("Saanei Xray update returned HTTP %d",resp.StatusCode)}
 var envelope saaneiEnvelope
 if json.Unmarshal(body,&envelope)!=nil||!envelope.Success { return errors.New("Saanei rejected the Xray template update") }
 return nil
}

func saaneiRestartXray(ctx context.Context,client *http.Client,baseURL,csrf string) error {
 resp,err:=saaneiRequest(ctx,client,http.MethodPost,baseURL+"/panel/api/server/restartXrayService",csrf,nil,"")
 if err!=nil{return fmt.Errorf("could not restart Saanei Xray: %w",err)}
 defer resp.Body.Close()
 body,err:=readLimitedBody(resp,1<<20);if err!=nil{return err}
 if resp.StatusCode<200||resp.StatusCode>=300{return fmt.Errorf("Saanei Xray restart returned HTTP %d",resp.StatusCode)}
 var envelope saaneiEnvelope
 if json.Unmarshal(body,&envelope)!=nil||!envelope.Success{return errors.New("Saanei did not confirm Xray restart")}
 return nil
}

func saaneiRunningXrayConfig(ctx context.Context,client *http.Client,baseURL,csrf string)([]byte,error) {
 resp,err:=saaneiRequest(ctx,client,http.MethodGet,baseURL+"/panel/api/server/getConfigJson",csrf,nil,"")
 if err!=nil{return nil,fmt.Errorf("could not verify running Xray config: %w",err)}
 defer resp.Body.Close()
 body,err:=readLimitedBody(resp,8<<20);if err!=nil{return nil,err}
 if resp.StatusCode<200||resp.StatusCode>=300{return nil,fmt.Errorf("Saanei runtime config API returned HTTP %d",resp.StatusCode)}
 var envelope saaneiEnvelope
 if json.Unmarshal(body,&envelope)!=nil||!envelope.Success||len(envelope.Obj)==0{return nil,errors.New("Saanei did not return a valid running Xray config")}
 var encoded string
 if json.Unmarshal(envelope.Obj,&encoded)==nil { if !json.Valid([]byte(encoded)){return nil,errors.New("Saanei runtime config string is not valid JSON")};return []byte(encoded),nil }
 if !json.Valid(envelope.Obj){return nil,errors.New("Saanei runtime config is not valid JSON")}
 return envelope.Obj,nil
}

func containsTag(tags []string,want string)bool {
 for _,tag:=range tags { if tag==want{return true} }
 return false
}
