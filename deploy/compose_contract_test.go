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

// TestWebAuditLogHasWritableParentDirectory 防止把审计日志文件单独挂载到只读父目录。
func TestWebAuditLogHasWritableParentDirectory(t *testing.T) {
	composeBytes, err := os.ReadFile("docker-compose.neca.yml")
	if err != nil {
		t.Fatal(err)
	}
	compose := string(composeBytes)
	if !strings.Contains(compose, "NECA_WEB_AUDIT_LOG: /opt/ipsec/web-audit/web-audit.log") {
		t.Fatalf("Web audit path must use the dedicated web-audit directory")
	}
	if !strings.Contains(compose, "/opt/ipsec/web-audit:/opt/ipsec/web-audit:rw") {
		t.Fatalf("Web audit directory must be mounted read-write")
	}
	if strings.Contains(compose, "web-secrets/web-audit.log") {
		t.Fatalf("Web audit log must not be mounted as a single file under web-secrets")
	}

	scriptBytes, err := os.ReadFile("init-web-secrets.sh")
	if err != nil {
		t.Fatal(err)
	}
	script := string(scriptBytes)
	if !strings.Contains(script, `AUDIT="${ROOT}/web-audit"`) {
		t.Fatalf("init script must define the dedicated audit directory")
	}
	if !strings.Contains(script, `install -d -m 0770 -o root -g "${GROUP}" "${AUDIT}"`) {
		t.Fatalf("init script must create a group-writable audit directory")
	}
}
