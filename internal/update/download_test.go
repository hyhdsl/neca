// 本文件覆盖 GitHub 更新包下载的地址、TLS、大小与重定向边界。
package update

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGitHubPackageURL(t *testing.T) {
	for _, arch := range []string{"amd64", "arm64"} {
		got, err := GitHubPackageURL(arch)
		if err != nil {
			t.Fatal(err)
		}
		want := "https://github.com/hyhdsl/neca/releases/latest/download/neca-update-linux-" + arch + ".tar.gz"
		if got != want {
			t.Fatalf("url=%q want=%q", got, want)
		}
	}
	if _, err := GitHubPackageURL("386"); err == nil {
		t.Fatal("expected unsupported architecture rejection")
	}
}

func TestDownloadToTLS(t *testing.T) {
	payload := []byte("signed-update-package")
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer srv.Close()
	var buf bytes.Buffer
	allowed := map[string]struct{}{"127.0.0.1": {}}
	if err := downloadTo(context.Background(), srv.URL+"/pkg", &buf, srv.Client(), allowed, 1024); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf.Bytes(), payload) {
		t.Fatalf("download=%q want=%q", buf.Bytes(), payload)
	}
}

func TestDownloadToProgress(t *testing.T) {
	payload := []byte("signed-update-package")
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "21")
		_, _ = w.Write(payload)
	}))
	defer srv.Close()
	var updates []DownloadProgress
	var buf bytes.Buffer
	if err := downloadToWithProgress(context.Background(), srv.URL+"/pkg", &buf, srv.Client(), map[string]struct{}{"127.0.0.1": {}}, 1024, func(update DownloadProgress) {
		updates = append(updates, update)
	}); err != nil {
		t.Fatal(err)
	}
	if len(updates) == 0 {
		t.Fatal("expected progress updates")
	}
	last := updates[len(updates)-1]
	if last.Received != int64(len(payload)) || last.Total != int64(len(payload)) {
		t.Fatalf("last progress = %+v, want received/total %d", last, len(payload))
	}
}

func TestDownloadToRejectsOversize(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("1234"))
	}))
	defer srv.Close()
	var buf bytes.Buffer
	err := downloadTo(context.Background(), srv.URL+"/pkg", &buf, srv.Client(), map[string]struct{}{"127.0.0.1": {}}, 3)
	if err == nil || !strings.Contains(err.Error(), "超过下载上限") {
		t.Fatalf("expected size rejection, got %v", err)
	}
}

func TestDownloadToRejectsRedirectHost(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://example.com/pkg", http.StatusFound)
	}))
	defer srv.Close()
	var buf bytes.Buffer
	err := downloadTo(context.Background(), srv.URL+"/pkg", &buf, srv.Client(), map[string]struct{}{"127.0.0.1": {}}, 1024)
	if err == nil || !strings.Contains(err.Error(), "不受信任") {
		t.Fatalf("expected redirect-host rejection, got %v", err)
	}
}

func TestDownloadToRejectsHTTP(t *testing.T) {
	var buf bytes.Buffer
	err := downloadTo(context.Background(), "http://github.com/pkg", &buf, nil, defaultDownloadHosts, 1024)
	if err == nil || !strings.Contains(err.Error(), "HTTPS") {
		t.Fatalf("expected HTTPS rejection, got %v", err)
	}
}
