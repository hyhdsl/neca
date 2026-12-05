// 本文件测试 OpenVPN status 解析。
package op

import (
	"testing"
	"time"
)

func TestParseStatusV3(t *testing.T) {
	text := "TITLE,OpenVPN 3\n" +
		"HEADER,CLIENT_LIST,Common Name,Real Address,Virtual Address,Bytes Received,Bytes Sent,Connected Since\n" +
		"CLIENT_LIST,alice,1.2.3.4:1234,10.8.0.2,100,200,2026-12-05 06:00:00\n"
	got, err := ParseStatus(text)
	if err != nil || len(got) != 1 {
		t.Fatalf("got=%v err=%v", got, err)
	}
	if got[0].CN != "alice" || got[0].VirtualIP != "10.8.0.2" || got[0].BytesRx != 100 || got[0].BytesTx != 200 {
		t.Fatalf("client = %+v", got[0])
	}
	if got[0].ConnectedSince.IsZero() || got[0].ConnectedSince.Year() != 2026 {
		t.Fatalf("time = %v", got[0].ConnectedSince)
	}
}

func TestParseStatusClassic(t *testing.T) {
	text := "OpenVPN CLIENT LIST\n" +
		"Common Name,Real Address,Virtual Address,Bytes Received,Bytes Sent,Connected Since\n" +
		"bob,5.6.7.8:443,10.8.0.3,10,20," + time.Now().Format("2006-01-02 15:04:05") + "\n" +
		"ROUTING TABLE\n"
	got := parseClassic(splitLines(text))
	if len(got) != 1 || got[0].CN != "bob" {
		t.Fatalf("got = %+v", got)
	}
}

func splitLines(text string) []string {
	var out []string
	start := 0
	for i := 0; i < len(text); i++ {
		if text[i] == 10 {
			out = append(out, text[start:i])
			start = i + 1
		}
	}
	out = append(out, text[start:])
	return out
}
