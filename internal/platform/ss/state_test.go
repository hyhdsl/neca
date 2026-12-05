// 本文件测试 swanctl 连接/池解析。
package ss

import "testing"

func TestParseConnections(t *testing.T) {
	text := "conn1: ikev2\n" +
		"  pools: pool1\n" +
		"  children:\n" +
		"    child1:\n" +
		"      local_ts: 10.0.0.0/24\n" +
		"      remote_ts: 10.8.0.0/24\n"
	got := ParseConnections(text)
	if len(got) != 1 {
		t.Fatalf("got = %+v", got)
	}
	if got[0].Name != "conn1/child1" || got[0].LocalTS != "10.0.0.0/24" || got[0].RemoteTS != "10.8.0.0/24" || got[0].PoolRef != "pool1" {
		t.Fatalf("conn = %+v", got[0])
	}
}

func TestParsePools(t *testing.T) {
	text := "pool: pool1\n  base: 10.8.0.0/24\n"
	got := ParsePools(text)
	if len(got) != 1 || got[0].Name != "pool1" || got[0].CIDR != "10.8.0.0/24" {
		t.Fatalf("pools = %+v", got)
	}
}
