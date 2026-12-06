// 本文件验证 Web 到 necah 的 Unix socket 客户端。
package webpanel

import (
	"encoding/json"
	"net"
	"net/http"
	"path/filepath"
	"testing"
)

func TestWriteDisabledStatus(t *testing.T) {
	if got := helperStatusCode(&helperError{Code: "write_disabled"}); got != http.StatusForbidden {
		t.Fatalf("status = %d", got)
	}
}

func TestHelperClientUnixSocket(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "necah.sock")
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Skip("unix sockets unavailable on this host")
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(helperWireResponse{SchemaVersion: 1, RequestID: "r", OK: true, Data: json.RawMessage(`{"platforms":["ss"]}`)})
	})}
	defer srv.Close()
	go func() { _ = srv.Serve(ln) }()
	client, err := newHelperClient(socket, "1s")
	if err != nil || client == nil {
		t.Fatalf("client = %v err=%v", client, err)
	}
	data, err := client.Call(t.Context(), "platforms.list", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"platforms":["ss"]}` {
		t.Fatalf("data = %s", data)
	}
}
