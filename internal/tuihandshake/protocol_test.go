// 本文件覆盖 TUI 启动握手帧的编码、解码和拒绝路径。
package tuihandshake

import (
	"bytes"
	"testing"
)

func TestFrameRoundTrip(t *testing.T) {
	f, err := NewFrame()
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(f.Encode())
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != ProtocolVersion || got.Nonce != f.Nonce {
		t.Fatalf("round trip mismatch: %#v != %#v", got, f)
	}
}

func TestDecodeRejectsBadInput(t *testing.T) {
	f, err := NewFrame()
	if err != nil {
		t.Fatal(err)
	}
	base := f.Encode()
	cases := []struct {
		name string
		raw  []byte
	}{
		{"short", base[:FrameSize-1]},
		{"magic", append([]byte("BADMAGIC"), base[8:]...)},
		{"version", append(base[:8], append([]byte{0, 2}, base[10:]...)...)},
		{"reserved", append(append([]byte{}, base[:42]...), append([]byte{1, 0, 0, 0, 0, 0}, base[48:]...)...)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Decode(tc.raw); err == nil {
				t.Fatal("expected decode error")
			}
		})
	}
}

func TestReadWriteFrame(t *testing.T) {
	f, err := NewFrame()
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := WriteFrame(&buf, f); err != nil {
		t.Fatal(err)
	}
	got, err := ReadFrame(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if got.Nonce != f.Nonce {
		t.Fatal("nonce mismatch")
	}
}
