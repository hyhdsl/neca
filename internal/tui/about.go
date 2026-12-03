// 本文件实现 necat 的“关于”页面：探测主机/容器内所有部件的安装状态与版本。
package tui

import (
	"context"
	"fmt"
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
	Status      *P0Status
}

type aboutLoadedMsg struct {
	Info aboutInfo
}

type aboutModel struct {
	loading bool
	info    aboutInfo
	service Service
}

func newAboutModel(service Service) *aboutModel {
	return &aboutModel{loading: true, service: service}
}

func (a *aboutModel) loadCmd() tea.Cmd {
	return func() tea.Msg {
		info := collectAboutInfo()
		if a.service != nil {
			status, err := a.service.Status(context.Background())
			if err != nil {
				info.Status = &P0Status{Warnings: []string{err.Error()}}
			} else {
				info.Status = status
			}
		}
		return aboutLoadedMsg{Info: info}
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
	case "r":
		if m.about != nil {
			m.about.loading = true
			return m, m.about.loadCmd()
		}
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
		info.DockerNote = tuiText("about.docker_unavailable_container_components_not_probed")
		for _, item := range containers {
			info.Components = append(info.Components, aboutComponent{
				Name: item.name, Container: true, Note: tuiText("about.docker_unavailable"),
			})
		}
		return info
	}
	running, err := runningContainers(dockerPath)
	if err != nil {
		info.DockerNote = tuiText("about.docker_daemon_unavailable_container_components_not_pro")
		for _, item := range containers {
			info.Components = append(info.Components, aboutComponent{
				Name: item.name, Container: true, Note: tuiText("about.docker_unavailable"),
			})
		}
		return info
	}
	info.DockerReady = true
	for _, item := range containers {
		component := aboutComponent{Name: item.name, Container: true}
		if _, ok := running[item.container]; !ok {
			component.Note = tuiText("about.container_not_running")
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
		return true, tuiText("about.version_read_failed"), tuiText("about.command_execution_failed")
	}
	version := firstOutputLine(out)
	if version == "" {
		return true, "", tuiText("about.installed_no_version_output")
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
		return false, tuiText("about.version_read_failed"), tuiText("about.not_installed_or_unreadable_in_container")
	}
	version := firstOutputLine(out)
	if version == "" {
		return true, "", tuiText("about.no_version_output_in_container")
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
		return tuiText("about.installed")
	}
	if c.Container {
		return tuiText("about.not_detected")
	}
	return tuiText("about.not_installed")
}

func (a *aboutModel) view(width, height int) string {
	if width < 24 || height < 8 {
		return tuiText("about.about_window_too_small")
	}
	var b strings.Builder
	b.WriteString(tuiText("about.about_neca"))
	if a.loading {
		b.WriteString(tuiText("about.reading_component_information"))
		return b.String()
	}
	b.WriteString(tuiText("about.component_installed_version_status"))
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
	if a.info.Status != nil {
		s := a.info.Status
		b.WriteString(tuiText("about.runtime_status"))
		socket := tuiText("about.broker_not_configured")
		if s.ReloadSocket != "" {
			socket = tuiText("about.broker_unreachable")
			if s.BrokerReachable {
				socket = tuiText("about.broker_reachable")
			}
		}
		fmt.Fprintf(&b, tuiText("about.reload_status"), s.ReloadMode, socket)
		fmt.Fprintf(&b, tuiText("about.index_rows"), s.IndexRows)
		fmt.Fprintf(&b, tuiText("about.trash_entries"), s.TrashEntries)
		fmt.Fprintf(&b, tuiText("about.downloads"), s.DownloadCount, formatFileSize(s.DownloadBytes))
		for _, warning := range s.Warnings {
			b.WriteString("  " + cut(tuiText("about.status_warning")+clean(warning), width-2) + "\n")
		}
		b.WriteString("\n")
	}
	b.WriteString(tuiText("about.repository") + necaRepositoryURL + "\n")
	b.WriteString(tuiText("about.note_container_components_are_probed_through_docker_no"))
	if a.info.DockerNote != "" {
		b.WriteString("          " + cut(a.info.DockerNote, width-12) + "\n")
	}
	return b.String()
}
