// 本文件实现 necat 的“关于”页面：探测主机/容器内所有部件的安装状态与版本。
package tui

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

const (
	necaRepositoryURL = "https://github.com/hyhdsl/neca"
	probeTimeout      = 800 * time.Millisecond
)

type aboutComponent struct {
	Name      string
	Installed bool
	Container bool
	Version   string
	Note      string
}

type aboutInfo struct {
	Components  []aboutComponent
	DockerReady bool
	DockerNote  string
}

type aboutLoadedMsg struct {
	Info aboutInfo
}

type aboutModel struct {
	loading bool
	info    aboutInfo
}

func newAboutModel() *aboutModel {
	return &aboutModel{loading: true}
}

func (a *aboutModel) loadCmd() tea.Cmd {
	return func() tea.Msg {
		return aboutLoadedMsg{Info: collectAboutInfo()}
	}
}

func (a *aboutModel) handleLoaded(msg aboutLoadedMsg) {
	a.loading = false
	a.info = msg.Info
}

func (m Model) handleAbout(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "f1":
		m.nav = true
		m.navIndex = 0
	case "esc":
		m.screen = ScreenHome
		m.about = nil
	}
	return m, nil
}

func collectAboutInfo() aboutInfo {
	info := aboutInfo{}
	hosts := []struct {
		name string
		path string
		args []string
	}{
		{name: "neca", path: "/usr/local/bin/neca", args: []string{"version"}},
		{name: "necat", path: "/usr/local/libexec/neca/necat", args: []string{"--version"}},
		{name: "neca-reloadd", path: "/usr/local/sbin/neca-reloadd", args: []string{"--version"}},
	}
	for _, item := range hosts {
		installed, version, note := probeExecutable(item.path, item.args...)
		info.Components = append(info.Components, aboutComponent{
			Name: item.name, Installed: installed, Version: version, Note: note,
		})
	}
	containers := []struct {
		name      string
		container string
		path      string
	}{
		{name: "necad", container: "neca-web", path: "/usr/local/bin/necad"},
		{name: "neca-web-helper", container: "neca-web-helper", path: "/usr/local/bin/neca-web-helper"},
		{name: "necap", container: "necap", path: "/usr/local/bin/necap"},
	}
	dockerPath, dockerErr := exec.LookPath("docker")
	if dockerErr != nil {
		info.DockerNote = "Docker 不可用，容器部件未探测"
		for _, item := range containers {
			info.Components = append(info.Components, aboutComponent{
				Name: item.name, Container: true, Note: "Docker 不可用",
			})
		}
		return info
	}
	running, err := runningContainers(dockerPath)
	if err != nil {
		info.DockerNote = "Docker 守护进程不可用，容器部件未探测"
		for _, item := range containers {
			info.Components = append(info.Components, aboutComponent{
				Name: item.name, Container: true, Note: "Docker 不可用",
			})
		}
		return info
	}
	info.DockerReady = true
	for _, item := range containers {
		component := aboutComponent{Name: item.name, Container: true}
		if _, ok := running[item.container]; !ok {
			component.Note = "容器未运行"
			info.Components = append(info.Components, component)
			continue
		}
		installed, version, note := probeDockerExec(dockerPath, item.container, item.path)
		component.Installed = installed
		component.Version = version
		component.Note = note
		info.Components = append(info.Components, component)
	}
	return info
}

func probeExecutable(path string, args ...string) (bool, string, string) {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false, "", ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, args...).CombinedOutput()
	if err != nil {
		return true, "版本读取失败", "命令执行失败"
	}
	version := firstOutputLine(out)
	if version == "" {
		return true, "", "已安装，无版本输出"
	}
	return true, version, ""
}

func runningContainers(dockerPath string) (map[string]struct{}, error) {
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, dockerPath, "ps", "--format", "{{.Names}}").CombinedOutput()
	if err != nil {
		return nil, err
	}
	running := make(map[string]struct{})
	for _, line := range strings.Split(string(out), "\n") {
		name := strings.TrimSpace(line)
		if name != "" {
			running[name] = struct{}{}
		}
	}
	return running, nil
}

func probeDockerExec(dockerPath, container, binary string) (bool, string, string) {
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, dockerPath, "exec", container, binary, "--version").CombinedOutput()
	if err != nil {
		return false, "版本读取失败", "容器内未安装或无法读取"
	}
	version := firstOutputLine(out)
	if version == "" {
		return true, "", "容器内无版本输出"
	}
	return true, version, ""
}

func firstOutputLine(out []byte) string {
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			if len(line) > 240 {
				line = line[:240]
			}
			return clean(line)
		}
	}
	return ""
}

func (c aboutComponent) status() string {
	if c.Installed {
		return "已安装"
	}
	if c.Container {
		return "未检测"
	}
	return "未安装"
}

func (a *aboutModel) view(width, height int) string {
	if width < 24 || height < 8 {
		return "关于窗口尺寸不足\n"
	}
	var b strings.Builder
	b.WriteString("关于 neca\n\n")
	if a.loading {
		b.WriteString("正在读取部件信息…\n")
		return b.String()
	}
	b.WriteString("部件              安装      版本 / 状态\n")
	nameWidth, statusWidth := 14, 6
	for _, c := range a.info.Components {
		version := c.Version
		if version == "" && c.Note != "" {
			version = c.Note
		}
		if version == "" {
			version = "—"
		}
		line := pad(c.Name, nameWidth) + " " + pad(c.status(), statusWidth) + " " + version
		b.WriteString("  " + cut(line, width-2) + "\n")
	}
	b.WriteString("\n仓库地址  " + necaRepositoryURL + "\n")
	b.WriteString("说明      容器部件通过 Docker 探测；未运行时显示未检测。\n")
	if a.info.DockerNote != "" {
		b.WriteString("          " + cut(a.info.DockerNote, width-12) + "\n")
	}
	return b.String()
}
