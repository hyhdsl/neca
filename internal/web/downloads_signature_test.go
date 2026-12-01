// 本文件测试 Web 下载签名链接、签名文件响应与路径边界。
package web

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hyhdsl/neca/internal/core"
)

func signedWebDownload(t *testing.T, h *webHarness, signaturePath string) core.DownloadEntry {
	t.Helper()
	now := *h.clock
	zipPath := filepath.Join(h.config.DownloadsDir, "TMP01-20261201-000000-test.zip")
	if err := os.WriteFile(zipPath, []byte("zip-body"), 0o600); err != nil {
		t.Fatal(err)
	}
	if signaturePath == "" {
		signaturePath = zipPath + ".asc"
	}
	if err := os.WriteFile(signaturePath, []byte("signature-body"), 0o600); err != nil {
		t.Fatal(err)
	}
	entry := core.DownloadEntry{
		Path: zipPath, CN: "TMP01", CreatedAt: now, ExpiresAt: now.Add(5 * time.Minute),
		Size: 8, SHA256: "deadbeef", Platforms: []string{core.PlatformWindows}, P12Profile: string(core.P12Compat),
		SignaturePath: signaturePath, SignerFingerprint: "0123456789ABCDEF0123456789ABCDEF01234567", SignatureSHA256: "cafebabe",
	}
	meta, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(zipPath+".json", meta, 0o600); err != nil {
		t.Fatal(err)
	}
	return entry
}

func readWebBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestWebDownloadSignatureLinkAndServing(t *testing.T) {
	h := newWebHarness(t)
	defer h.close()
	h.login(t)
	entry := signedWebDownload(t, h, "")
	sigID := downloadID(entry.SignaturePath)

	body := readWebBody(t, h.do(t, http.MethodGet, "/downloads", nil))
	if !strings.Contains(body, entry.SignerFingerprint) {
		t.Fatalf("downloads page missing signer: %s", body)
	}
	if !strings.Contains(body, "/api/v1/downloads/"+sigID+"/signature") {
		t.Fatalf("downloads page missing signature link: %s", body)
	}
	if !strings.Contains(body, "download-signature-link") {
		t.Fatalf("downloads page missing signature test id: %s", body)
	}

	resp := h.do(t, http.MethodGet, "/api/v1/downloads/"+sigID+"/signature", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("signature status = %d, want 200", resp.StatusCode)
	}
	if got := resp.Header.Get("Content-Type"); got != "application/pgp-signature" {
		t.Fatalf("signature content type = %q", got)
	}
	if got := resp.Header.Get("Content-Disposition"); !strings.Contains(got, ".zip.asc") {
		t.Fatalf("signature disposition = %q", got)
	}
	if got := readWebBody(t, resp); got != "signature-body" {
		t.Fatalf("signature body = %q", got)
	}

	detail := readWebBody(t, h.do(t, http.MethodGet, "/certs/TMP01", nil))
	if !strings.Contains(detail, "package-signature") || !strings.Contains(detail, entry.SignerFingerprint) {
		t.Fatalf("cert detail missing signature: %s", detail)
	}
}

func TestWebDownloadSignatureExpired(t *testing.T) {
	h := newWebHarness(t)
	defer h.close()
	h.login(t)
	entry := signedWebDownload(t, h, "")
	entry.ExpiresAt = h.clock.Add(-time.Minute)
	meta, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(entry.Path+".json", meta, 0o600); err != nil {
		t.Fatal(err)
	}
	resp := h.do(t, http.MethodGet, "/api/v1/downloads/"+downloadID(entry.SignaturePath)+"/signature", nil)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusGone {
		t.Fatalf("expired signature status = %d, want 410", resp.StatusCode)
	}
}

func TestWebDownloadSignatureRejectsOutsidePath(t *testing.T) {
	h := newWebHarness(t)
	defer h.close()
	h.login(t)
	outside := filepath.Join(t.TempDir(), "outside.asc")
	entry := signedWebDownload(t, h, outside)
	body := readWebBody(t, h.do(t, http.MethodGet, "/downloads", nil))
	if strings.Contains(body, entry.SignerFingerprint) {
		t.Fatalf("outside signature should not be rendered: %s", body)
	}
	resp := h.do(t, http.MethodGet, "/api/v1/downloads/"+downloadID(outside)+"/signature", nil)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("outside signature status = %d, want 404", resp.StatusCode)
	}
}
