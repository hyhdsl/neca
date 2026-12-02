// 本文件测试 cli 相关逻辑。
package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// runCLI 是测试辅助函数：用内存 buffer 替换真实 stdout/stderr，
// 同时返回退出码，避免测试依赖进程级全局状态。
func runCLI(args ...string) (code int, stdout, stderr string) {
	var out, errBuf bytes.Buffer
	code = RunWithIO(args, strings.NewReader(""), &out, &errBuf)
	return code, out.String(), errBuf.String()
}

// TestVersionSubcommand 校验 `neca version` 输出完整版本摘要且退出码为 0。
func TestVersionSubcommand(t *testing.T) {
	code, out, errOut := runCLI("version")
	if code != ExitOK {
		t.Fatalf("exit code = %d, want %d", code, ExitOK)
	}
	if !strings.HasPrefix(out, "neca ") {
		t.Fatalf("版本输出必须以程序名开头，实际为：%q", out)
	}
	if !strings.Contains(out, "commit ") || !strings.Contains(out, "built ") {
		t.Fatalf("版本输出缺少 commit/built 字段：%q", out)
	}
	if errOut != "" {
		t.Fatalf("成功路径不应写 stderr，实际为：%q", errOut)
	}
}

// TestVersionFlag 校验 --version 与 -V 只输出一行版本号，
// 这是脚本取值时依赖的稳定契约。
func TestVersionFlag(t *testing.T) {
	for _, flag := range []string{"--version", "-V"} {
		code, out, errOut := runCLI(flag)
		if code != ExitOK {
			t.Fatalf("%s exit code = %d, want %d", flag, code, ExitOK)
		}
		if !strings.HasPrefix(out, "neca ") {
			t.Fatalf("%s 输出必须以程序名开头：%q", flag, out)
		}
		if strings.Count(out, "\n") != 1 {
			t.Fatalf("%s 必须只输出一行，实际为：%q", flag, out)
		}
		if errOut != "" {
			t.Fatalf("%s 不应写 stderr：%q", flag, errOut)
		}
	}
}

// TestHelp 校验三个帮助入口都输出用法说明并返回成功。
func TestHelp(t *testing.T) {
	for _, cmd := range []string{"help", "-h", "--help"} {
		code, out, _ := runCLI(cmd)
		if code != ExitOK {
			t.Fatalf("%s exit code = %d, want %d", cmd, code, ExitOK)
		}
		if !strings.Contains(out, "用法") || !strings.Contains(out, "version") {
			t.Fatalf("%s 帮助文本缺少关键内容：%q", cmd, out)
		}
	}
}

// TestUnknownCommand 校验未知子命令返回用法错误（退出码 1）并写入 stderr。
func TestUnknownCommand(t *testing.T) {
	code, _, errOut := runCLI("frobnicate")
	if code != ExitUsage {
		t.Fatalf("exit code = %d, want %d", code, ExitUsage)
	}
	if !strings.Contains(errOut, "[ERR]") || !strings.Contains(errOut, "frobnicate") {
		t.Fatalf("stderr 应包含 [ERR] 前缀与命令名，实际为：%q", errOut)
	}
}

// TestPassPolicyPasskeyUsesWeb 校验 CLI 不会绕过 Web 的 Passkey 断言。
func TestPassPolicyPasskeyUsesWeb(t *testing.T) {
	var out, errOut bytes.Buffer
	code := runPassPolicy(Env{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut}, []string{"passkey"})
	if code == ExitOK {
		t.Fatal("pass policy passkey must not succeed without WebAuthn")
	}
	if !strings.Contains(errOut.String(), "Web") || !strings.Contains(errOut.String(), "Passkey") {
		t.Fatalf("unexpected error: %q", errOut.String())
	}
}

// TestNoArgsBanner 校验无参数时显示版本、Web/TUI 状态和简易命令，而不是向导。
func TestNoArgsBanner(t *testing.T) {
	code, out, errOut := runCLI()
	if code != ExitOK {
		t.Fatalf("exit code = %d, want %d", code, ExitOK)
	}
	for _, needle := range []string{"neca ", "neca web", "neca tui", "neca help"} {
		if !strings.Contains(out, needle) {
			t.Fatalf("无参数 banner 缺少 %q：%q", needle, out)
		}
	}
	if strings.Contains(out, "交互向导") {
		t.Fatalf("无参数不应进入向导：%q", out)
	}
	if errOut != "" {
		t.Fatalf("banner 不应写 stderr：%q", errOut)
	}
}

// TestNoArgsJSON 校验 --json 无参数输出结构化状态。
func TestNoArgsJSON(t *testing.T) {
	code, out, errOut := runCLI("--json")
	if code != ExitOK || errOut != "" {
		t.Fatalf("json exit=%d stderr=%q", code, errOut)
	}
	var envelope struct {
		OK   bool `json:"ok"`
		Data struct {
			Version string `json:"version"`
			Web     string `json:"web"`
			TUI     string `json:"tui"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &envelope); err != nil {
		t.Fatalf("json parse: %v, output=%q", err, out)
	}
	if !envelope.OK || envelope.Data.Version == "" || envelope.Data.Web == "" || envelope.Data.TUI == "" {
		t.Fatalf("unexpected json banner: %+v", envelope)
	}
}

// TestWizardRemoved 校验 neca wizard 已不再注册。
func TestWizardRemoved(t *testing.T) {
	code, _, errOut := runCLI("wizard")
	if code != ExitUsage {
		t.Fatalf("wizard exit = %d, want %d", code, ExitUsage)
	}
	if !strings.Contains(errOut, "wizard") {
		t.Fatalf("wizard should be reported as unknown: %q", errOut)
	}
}

// TestExitCodeContract 固化文档 §6.3 规定的退出码数值。
// 这些常量是对外契约，任何改动都必须同时修改开发文档与下游脚本。
func TestExitCodeContract(t *testing.T) {
	if ExitOK != 0 || ExitUsage != 1 || ExitRuntime != 2 || ExitPrecondition != 3 {
		t.Fatalf("退出码契约被破坏：ok=%d usage=%d runtime=%d precondition=%d",
			ExitOK, ExitUsage, ExitRuntime, ExitPrecondition)
	}
}
