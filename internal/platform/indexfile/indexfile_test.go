// 本文件测试 OpenSSL index 解析。
package indexfile

import (
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	data := []byte("V\t300102120000Z\t\t01\tunknown\t/CN=alice\n" +
		"R\t290101000000Z\t250101000000Z,keyCompromise\t02\tunknown\t/CN=bob\n" +
		"E\t240101000000Z\t\t03\tunknown\t/CN=carol\n")
	entries, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Fatalf("entries = %d", len(entries))
	}
	if entries[0].CN != "alice" || entries[0].Status != StatusActive || entries[0].Serial != "01" {
		t.Fatalf("entry0 = %+v", entries[0])
	}
	want := time.Date(2030, 1, 2, 12, 0, 0, 0, time.UTC)
	if !entries[0].NotAfter.Equal(want) {
		t.Fatalf("notAfter = %v, want %v", entries[0].NotAfter, want)
	}
	if entries[1].Status != StatusRevoked || entries[1].RevokedAt.IsZero() || entries[1].RevokedReason != "keyCompromise" {
		t.Fatalf("entry1 = %+v", entries[1])
	}
	if entries[2].Status != StatusExpired {
		t.Fatalf("entry2 = %+v", entries[2])
	}
}

func TestParseBadLine(t *testing.T) {
	if _, err := Parse([]byte("V\tbad\n")); err == nil {
		t.Fatal("short line must fail")
	}
}
