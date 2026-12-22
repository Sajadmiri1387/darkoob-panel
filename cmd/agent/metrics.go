package main

import (
 "bufio"
 "os"
 "strconv"
 "strings"
 "time"
)

// collectMetrics reads Linux kernel counters without invoking shell commands.
// Unsupported platforms return zero-valued metrics and remain healthy.
func collectMetrics()(float64,uint64,uint64,uint64,uint64){
 total,used:=memoryMetrics()
 rx,tx:=networkMetrics()
 first,idle1,ok1:=cpuCounters()
 if ok1 { time.Sleep(180*time.Millisecond) }
 second,idle2,ok2:=cpuCounters()
 cpu:=float64(0)
 if ok1&&ok2&&second>first {
  delta:=second-first;idle:=idle2-idle1
  if delta>0&&idle<=delta { cpu=float64(delta-idle)*100/float64(delta) }
 }
 return cpu,total,used,rx,tx
}
func cpuCounters()(uint64,uint64,bool){
 f,e:=os.Open("/proc/stat");if e!=nil{return 0,0,false};defer f.Close()
 sc:=bufio.NewScanner(f);if !sc.Scan(){return 0,0,false}
 fields:=strings.Fields(sc.Text());if len(fields)<5||fields[0]!="cpu"{return 0,0,false}
 var sum,idle uint64
 for i,v:=range fields[1:] { n,err:=strconv.ParseUint(v,10,64);if err!=nil{continue};sum+=n;if i==3||i==4{idle+=n} }
 return sum,idle,true
}
func memoryMetrics()(uint64,uint64){
 f,e:=os.Open("/proc/meminfo");if e!=nil{return 0,0};defer f.Close()
 values:=map[string]uint64{};sc:=bufio.NewScanner(f)
 for sc.Scan(){p:=strings.Fields(sc.Text());if len(p)<2{continue};n,err:=strconv.ParseUint(p[1],10,64);if err==nil{values[strings.TrimSuffix(p[0],":")]=n*1024}}
 total:=values["MemTotal"];available:=values["MemAvailable"];if available>total{return total,0};return total,total-available
}
func networkMetrics()(uint64,uint64){
 f,e:=os.Open("/proc/net/dev");if e!=nil{return 0,0};defer f.Close()
 var rx,tx uint64;sc:=bufio.NewScanner(f)
 for sc.Scan(){line:=sc.Text();if !strings.Contains(line,":"){continue};p:=strings.SplitN(line,":",2);name:=strings.TrimSpace(p[0]);if name=="lo"{continue};v:=strings.Fields(p[1]);if len(v)<9{continue};a,ea:=strconv.ParseUint(v[0],10,64);b,eb:=strconv.ParseUint(v[8],10,64);if ea==nil{rx+=a};if eb==nil{tx+=b}}
 return rx,tx
}
