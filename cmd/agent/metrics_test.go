package main

import "testing"

func TestCollectMetricsReturnsValidRanges(t *testing.T) {
 cpu,total,used,rx,tx:=collectMetrics()
 if cpu<0||cpu>100 { t.Fatalf("CPU percent out of range: %f",cpu) }
 if total>0&&used>total { t.Fatalf("used memory %d exceeds total %d",used,total) }
 _=rx
 _=tx
}
