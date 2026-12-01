// 本文件校验 Docker compose 的 CLI 默认入口，防止无参数再次被强制成 list/help。
package deploy

import (
	"os"
	"strings"
	"testing"
)

func TestCLIComposeDefaultsToWizard(t *testing.T) {
	data, err := os.ReadFile("docker-compose.neca.yml")
	if err != nil {
		t.Fatal(err)
	}
	compose := string(data)
	if !strings.Contains(compose, `command: ["wizard"]`) {
		t.Fatalf("CLI compose command must default to wizard")
	}
	if strings.Contains(compose, `command: ["list"]`) || strings.Contains(compose, `command: ["help"]`) {
		t.Fatalf("CLI compose still forces list/help")
	}
}

// TestWebAuditUsesHelperRootFile 确保 Web 不直接写审计文件，由 helper 追加到 root-only 文件。
func TestWebAuditUsesHelperRootFile(t *testing.T) {
	composeBytes, err := os.ReadFile("docker-compose.neca.yml")
	if err != nil {
		t.Fatal(err)
	}
	compose := string(composeBytes)
	webStart := strings.Index(compose, "container_name: neca-web")
	if webStart < 0 {
		t.Fatal("Web service not found")
	}
	necapStart := strings.Index(compose[webStart:], "container_name: necap")
	if necapStart < 0 {
		t.Fatal("Web or necap service not found")
	}
	web := compose[webStart : webStart+necapStart]
	if strings.Contains(web, "NECA_WEB_AUDIT_LOG") || strings.Contains(web, "/opt/ipsec/web-audit") {
		t.Fatal("Web must not receive a writable audit path")
	}
	helperStart := strings.Index(compose, "container_name: neca-web-helper")
	if helperStart < 0 {
		t.Fatal("Web helper service not found")
	}
	helper := compose[helperStart:]
	if !strings.Contains(helper, "NECA_WEB_AUDIT_LOG: /opt/ipsec/web-audit/web-audit.jsonl") {
		t.Fatal("Web helper must receive the root audit path")
	}

	scriptBytes, err := os.ReadFile("init-web-secrets.sh")
	if err != nil {
		t.Fatal(err)
	}
	script := string(scriptBytes)
	if !strings.Contains(script, `install -d -m 0700 -o root -g root "${AUDIT}"`) {
		t.Fatal("init script must create a root-only audit directory")
	}
	if strings.Contains(script, `install -m 0660`) {
		t.Fatal("init script must not create a group-writable audit file")
	}
}

// TestWebHelperHasNoDockerSocket 防止 helper 重新获得 Docker 控制权。
func TestWebHelperHasNoDockerSocket(t *testing.T) {
	data, err := os.ReadFile("docker-compose.neca.yml")
	if err != nil {
		t.Fatal(err)
	}
	compose := string(data)
	idx := strings.Index(compose, "container_name: neca-web-helper")
	if idx < 0 {
		t.Fatal("web-helper service not found")
	}
	helper := compose[idx:]
	if strings.Contains(helper, "/var/run/docker.sock:") {
		t.Fatal("web-helper must not mount the Docker socket")
	}
	if !strings.Contains(helper, "NECA_RELOAD_SOCKET: /run/neca/reload.sock") {
		t.Fatal("web-helper must use the reload broker socket")
	}
}
