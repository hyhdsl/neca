// 本文件覆盖只读 TUI 的加载、列表/详情导航、F1 窗口树和退出键。
package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hyhdsl/neca/internal/core"
	necaupdate "github.com/hyhdsl/neca/internal/update"
	"github.com/hyhdsl/neca/internal/version"
)

type fakeService struct {
	result  *core.ListResult
	err     error
	revoked string
	trashed string
	issued  string
}

func (f *fakeService) List(context.Context) (*core.ListResult, error) {
	return f.result, f.err
}

func (f *fakeService) Issue(_ context.Context, in IssueInput) (*core.CertificateResult, error) {
	f.issued = in.CN
	return &core.CertificateResult{CN: in.CN, Serial: "ISSUED"}, nil
}

func (f *fakeService) Revoke(_ context.Context, cn string) (*core.CertificateResult, error) {
	f.revoked = cn
	return &core.CertificateResult{CN: cn, Serial: "REVOKED"}, nil
}

func (f *fakeService) Trash(_ context.Context, cn string) (*core.CertificateResult, error) {
	f.trashed = cn
	return &core.CertificateResult{CN: cn, Serial: "TRASHED"}, nil
}

func newLoadedModel() Model {
	m := NewModel(&fakeService{result: &core.ListResult{
		Certs: []core.CertInfo{
			{CN: "alice", Status: "有效", Serial: "A1B2C3D4", Expires: "2027-06-01", Platforms: "linux"},
			{CN: "bob", Status: "已吊销", Serial: "E5F6", Expires: "2026-12-15", Platforms: "windows"},
		},
		CRLRevoked: 1,
	}})
	m.loading = false
	m.result = &core.ListResult{
		Certs: []core.CertInfo{
			{CN: "alice", Status: "有效", Serial: "A1B2C3D4", Expires: "2027-06-01", Platforms: "linux"},
			{CN: "bob", Status: "已吊销", Serial: "E5F6", Expires: "2026-12-15", Platforms: "windows"},
		},
		CRLRevoked: 1,
	}
	m.width = 100
	m.height = 30
	return m
}

func TestReadOnlyNavigation(t *testing.T) {
	m := newLoadedModel()
	next, _ := m.handleKey("enter")
	m = next.(Model)
	if m.screen != ScreenList {
		t.Fatalf("expected list, got %v", m.screen)
	}
	next, _ = m.handleKey("j")
	m = next.(Model)
	if m.selected != 1 {
		t.Fatalf("expected selected 1, got %d", m.selected)
	}
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if m.screen != ScreenDetail {
		t.Fatalf("expected detail, got %v", m.screen)
	}
	next, _ = m.handleKey("esc")
	m = next.(Model)
	if m.screen != ScreenList {
		t.Fatalf("expected list, got %v", m.screen)
	}
}

func TestF1WindowNavigation(t *testing.T) {
	m := newLoadedModel()
	next, _ := m.handleKey("f1")
	m = next.(Model)
	if !m.nav {
		t.Fatal("expected nav open")
	}
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if m.nav || m.screen != ScreenHome {
		t.Fatalf("expected home after nav, got nav=%v screen=%v", m.nav, m.screen)
	}
}

func TestRevokeYNAndResult(t *testing.T) {
	fake := &fakeService{result: &core.ListResult{Certs: []core.CertInfo{{CN: "alice", Status: "有效", Serial: "A1B2"}}}}
	m := NewModel(fake)
	m.loading = false
	m.result = fake.result
	m.width = 100
	m.height = 30
	m.screen = ScreenDetail

	next, _ := m.handleKey("r")
	m = next.(Model)
	if m.pending != actionRevoke {
		t.Fatalf("expected revoke pending, got %v", m.pending)
	}
	next, _ = m.handleKey("n")
	m = next.(Model)
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if m.pending != actionNone || fake.revoked != "" {
		t.Fatal("N must cancel without mutation")
	}

	next, _ = m.handleKey("r")
	m = next.(Model)
	next, _ = m.handleKey("y")
	m = next.(Model)
	next, cmd := m.handleKey("enter")
	m = next.(Model)
	if cmd == nil || !m.busy {
		t.Fatal("expected async revoke command")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if m.screen != ScreenResult || fake.revoked != "alice" || m.actionErr != nil {
		t.Fatalf("unexpected result: screen=%v revoked=%q err=%v", m.screen, fake.revoked, m.actionErr)
	}
}

func TestIssueFlow(t *testing.T) {
	fake := &fakeService{result: &core.ListResult{}}
	m := NewModel(fake)
	m.loading = false
	m.width = 100
	m.height = 30

	next, _ := m.handleKey("i")
	m = next.(Model)
	if m.screen != ScreenIssue {
		t.Fatalf("expected issue screen, got %v", m.screen)
	}
	for _, key := range []string{"a", "l", "i", "c", "e"} {
		next, _ = m.handleKey(key)
		m = next.(Model)
	}
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if m.screen != ScreenIssueReview {
		t.Fatalf("expected issue review, got %v", m.screen)
	}
	next, cmd := m.handleKey("enter")
	m = next.(Model)
	if cmd == nil || !m.busy {
		t.Fatal("expected issue command")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if m.screen != ScreenResult || fake.issued != "alice" || m.actionErr != nil {
		t.Fatalf("unexpected issue result: screen=%v issued=%q err=%v", m.screen, fake.issued, m.actionErr)
	}
}

func TestIssueF1DiscardGuard(t *testing.T) {
	fake := &fakeService{result: &core.ListResult{}}
	m := NewModel(fake)
	m.loading = false
	m.width = 100
	m.height = 30
	m.screen = ScreenIssue
	m.issue = newIssueForm()
	m.issue.cn = "alice"

	next, _ := m.handleKey("f1")
	m = next.(Model)
	if m.pending != actionDiscardIssue {
		t.Fatalf("expected discard pending, got %v", m.pending)
	}
	next, _ = m.handleKey("n")
	m = next.(Model)
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if m.screen != ScreenIssue || m.issue == nil || m.issue.cn != "alice" {
		t.Fatal("N must preserve the form")
	}

	next, _ = m.handleKey("f1")
	m = next.(Model)
	next, _ = m.handleKey("y")
	m = next.(Model)
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if !m.nav || m.issue != nil {
		t.Fatal("Y must discard the form and open navigation")
	}
}

func TestPagingAndInvalidYN(t *testing.T) {
	fake := &fakeService{result: &core.ListResult{Certs: []core.CertInfo{
		{CN: "a", Status: "有效"}, {CN: "b", Status: "有效"}, {CN: "c", Status: "有效"},
		{CN: "d", Status: "有效"}, {CN: "e", Status: "有效"}, {CN: "f", Status: "有效"},
	}}}
	m := NewModel(fake)
	m.loading = false
	m.result = fake.result
	m.width = 100
	m.height = 30
	m.screen = ScreenList
	next, _ := m.handleKey("pgdown")
	m = next.(Model)
	if m.selected == 0 {
		t.Fatal("PgDown should move selection")
	}
	m.screen = ScreenDetail
	m.pending = actionRevoke
	next, _ = m.handleKey("x")
	m = next.(Model)
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if !m.ynErr || m.pending != actionRevoke {
		t.Fatal("invalid Y/N input must keep the modal")
	}
}

func TestListAndCtrlCQuit(t *testing.T) {
	m := newLoadedModel()
	view := m.listView()
	if !strings.Contains(view, "alice") || !strings.Contains(view, "bob") {
		t.Fatalf("list view missing certs: %s", view)
	}
	if _, cmd := m.handleKey("q"); cmd != nil {
		t.Fatal("q must not quit")
	}
	_, cmd := m.handleKey("ctrl+c")
	if cmd == nil {
		t.Fatal("expected quit command from ctrl+c")
	}
}

func TestViewUsesSolidFrame(t *testing.T) {
	m := newLoadedModel()
	m.screen = ScreenList
	view := m.View()
	if !view.AltScreen {
		t.Fatal("view must use the alternate screen")
	}
	lines := strings.Split(view.Content, "\n")
	if len(lines) != m.height {
		t.Fatalf("frame height = %d, want %d", len(lines), m.height)
	}
	if !strings.HasPrefix(lines[0], "┌") || !strings.HasSuffix(lines[0], "┐") {
		t.Fatalf("bad top border: %q", lines[0])
	}
	if got := len([]rune(lines[0])); got != m.width {
		t.Fatalf("top border width = %d, want %d", got, m.width)
	}
	last := lines[len(lines)-1]
	if !strings.HasPrefix(last, "└") || !strings.HasSuffix(last, "┘") {
		t.Fatalf("bad bottom border: %q", last)
	}
	for i, line := range lines[1 : len(lines)-1] {
		side := strings.HasPrefix(line, "│ ") && strings.HasSuffix(line, " │")
		separator := strings.HasPrefix(line, "├") && strings.HasSuffix(line, "┤")
		if !side && !separator {
			t.Fatalf("bad border at %d: %q", i+1, line)
		}
	}
	if strings.Count(view.Content, "[Ctrl+C] 退出") != 1 {
		t.Fatal("expected exactly one shared exit hint in the key band")
	}
	if !strings.Contains(view.Content, "[Esc]") {
		t.Fatal("expected Esc hint in the list key band")
	}
	if !strings.Contains(view.Content, "alice") {
		t.Fatal("framed list view missing certificate content")
	}
}

func TestHomeStatusBand(t *testing.T) {
	m := newLoadedModel()
	view := m.View()
	if !strings.Contains(view.Content, "NECA "+version.Get().Version) || !strings.Contains(view.Content, "CA: 正常") {
		t.Fatal("home status band missing version or CA status")
	}
	if !strings.Contains(view.Content, "证书状态摘要") {
		t.Fatal("home content missing summary heading")
	}
	if !strings.Contains(view.Content, "├") {
		t.Fatal("home view missing status/content separator")
	}
}

func TestViewFitsMinimumSize(t *testing.T) {
	m := newLoadedModel()
	m.width = 72
	m.height = 18
	lines := strings.Split(m.View().Content, "\n")
	if len(lines) != m.height {
		t.Fatalf("minimum frame height = %d, want %d", len(lines), m.height)
	}
	if got := len([]rune(lines[0])); got != m.width {
		t.Fatalf("minimum top border width = %d, want %d", got, m.width)
	}
	m.screen = ScreenList
	listView := m.View().Content
	if !strings.Contains(listView, "[Esc] 返回") || !strings.Contains(listView, "[Ctrl+C] 退出") {
		t.Fatal("minimum-width list must keep both Esc and Ctrl+C hints")
	}
}

func TestListColumnsScale(t *testing.T) {
	m := newLoadedModel()
	m.width = 72
	narrow, _, _, _ := m.listColumns()
	m.width = 140
	wide, _, _, _ := m.listColumns()
	if wide <= narrow {
		t.Fatalf("CN column did not scale: narrow=%d wide=%d", narrow, wide)
	}
}

func TestNoColorKeepsPrefix(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	row := selectableRow("> test", 20, true)
	if strings.Contains(row, "\x1b[") {
		t.Fatalf("NO_COLOR row contains ANSI: %q", row)
	}
	if !strings.HasPrefix(row, "> test") {
		t.Fatalf("NO_COLOR row lost prefix: %q", row)
	}
}

func TestSelectedListRowReverse(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	m := newLoadedModel()
	m.screen = ScreenList
	view := m.listView()
	if got := strings.Count(view, "\x1b[7m"); got != 1 {
		t.Fatalf("selected row reverse count = %d, want 1: %q", got, view)
	}
	for _, line := range strings.Split(view, "\n") {
		if strings.Contains(line, "alice") && !strings.HasPrefix(line, "\x1b[7m") {
			t.Fatal("alice row must be reversed")
		}
		if strings.Contains(line, "bob") && strings.Contains(line, "\x1b[7m") {
			t.Fatal("bob row must not be reversed")
		}
	}
	m.selected = 1
	view = m.listView()
	if got := strings.Count(view, "\x1b[7m"); got != 1 {
		t.Fatalf("after move reverse count = %d, want 1", got)
	}
	for _, line := range strings.Split(view, "\n") {
		if strings.Contains(line, "alice") && strings.Contains(line, "\x1b[7m") {
			t.Fatal("old row left reverse residue")
		}
		if strings.Contains(line, "bob") && !strings.HasPrefix(line, "\x1b[7m") {
			t.Fatal("new row is not reversed")
		}
	}
}

func TestViewHidesStatusOutsideHome(t *testing.T) {
	m := newLoadedModel()
	m.screen = ScreenList
	view := m.View().Content
	if strings.Contains(view, "NECA "+version.Get().Version) || strings.Contains(view, "CA:") {
		t.Fatal("non-home screen must not show NECA status summary")
	}
	m.screen = ScreenHome
	view = m.View().Content
	if !strings.Contains(view, "NECA "+version.Get().Version) || !strings.Contains(view, "CA:") {
		t.Fatal("home must show NECA status summary")
	}
}

func TestIssueFieldBoxAndLabelOnlyReverse(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	m := NewModel(&fakeService{})
	m.width = 100
	m.height = 30
	m.screen = ScreenIssue
	m.issue = newIssueForm()
	m.issue.cn = "abc"
	m.issue.cursor[0] = 1
	view := m.issueView()
	if got := strings.Count(view, "\x1b[7m"); got != 1 {
		t.Fatalf("issue label reverse count = %d, want 1: %q", got, view)
	}
	if !strings.Contains(view, "\x1b[7m> CN") {
		t.Fatal("focused CN label must be reversed with marker")
	}
	if !strings.Contains(view, "[a▌bc") {
		t.Fatalf("input box/cursor missing: %q", view)
	}
}

func TestIssueCursorEditing(t *testing.T) {
	m := NewModel(&fakeService{})
	m.screen = ScreenIssue
	m.issue = newIssueForm()
	m.issue.cn = "abc"
	m.issue.cursor[0] = 1
	next, _ := m.handleKey("X")
	m = next.(Model)
	if m.issue.cn != "aXbc" || m.issue.cursor[0] != 2 {
		t.Fatalf("insert failed: %q cursor=%d", m.issue.cn, m.issue.cursor[0])
	}
	next, _ = m.handleKey("left")
	m = next.(Model)
	next, _ = m.handleKey("backspace")
	m = next.(Model)
	if m.issue.cn != "Xbc" || m.issue.cursor[0] != 0 {
		t.Fatalf("backspace after left failed: %q cursor=%d", m.issue.cn, m.issue.cursor[0])
	}
}

func TestListHorizontalPan(t *testing.T) {
	m := newLoadedModel()
	m.width = 72
	m.height = 24
	m.result.Certs[0].CN = strings.Repeat("长", 40)
	m.screen = ScreenList
	if m.listTable().maxOffset == 0 {
		t.Fatal("long CN should overflow the table")
	}
	next, _ := m.handleKey("right")
	m = next.(Model)
	if m.hOffset != 1 {
		t.Fatalf("horizontal offset = %d, want 1", m.hOffset)
	}
	if !strings.Contains(m.footerHint(), "横移") || !strings.Contains(m.footerHint(), "[Esc] 返回") || !strings.Contains(m.footerHint(), "[^C] 退出") {
		t.Fatalf("overflow footer missing hints: %q", m.footerHint())
	}
	lines := strings.Split(m.View().Content, "\n")
	if len(lines) != m.height {
		t.Fatalf("view height = %d, want %d", len(lines), m.height)
	}
}

func TestFilePickerSingleAndMulti(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "neca-update.tar.gz")
	if err := os.WriteFile(file, []byte("pkg"), 0o600); err != nil {
		t.Fatal(err)
	}
	p, cmd := newFilePicker(filePickRequest{Prompt: "选择更新包", Mode: filePickSingle, StartDir: root, AllowedExts: []string{".tar.gz"}})
	p.handleLoaded(cmd().(fileDirLoadedMsg))
	if len(p.entries) != 3 || !p.entries[0].Parent || !p.entries[1].Dir {
		t.Fatalf("unexpected entries: %+v", p.entries)
	}
	view := p.View(80, 24)
	if !strings.Contains(view, "📁../") || !strings.Contains(view, "📁folder") || !strings.Contains(view, "📄neca-update.tar.gz") {
		t.Fatalf("file picker icons missing: %q", view)
	}
	if !strings.Contains(view, "修改时间") {
		t.Fatalf("file picker modification time header missing: %q", view)
	}
	if info, err := os.Stat(file); err == nil && !strings.Contains(view, formatFileModTime(info.ModTime())) {
		t.Fatalf("file picker modification time missing: %q", view)
	}
	p.cursor = 2
	if !strings.Contains(p.View(80, 24), "> 📄") {
		t.Fatal("focused file row must keep a > prefix")
	}
	p.handleKey("enter")
	if len(p.selected) != 1 {
		t.Fatal("first single selection missing")
	}
	second := filepath.Join(root, "second.tar.gz")
	if err := os.WriteFile(second, []byte("pkg2"), 0o600); err != nil {
		t.Fatal(err)
	}
	p.handleLoaded(cmd().(fileDirLoadedMsg))
	p.cursor = 3
	p.handleKey("enter")
	if len(p.selected) != 1 || p.selected[0] != second {
		t.Fatalf("single selection did not replace: %+v", p.selected)
	}
	_, result := p.handleKey("c")
	if result == nil || result.Canceled || len(result.Paths) != 1 || result.Paths[0] != second {
		t.Fatalf("single confirm failed: %+v", result)
	}

	p2, cmd2 := newFilePicker(filePickRequest{Prompt: "多选", Mode: filePickMulti, StartDir: root, AllowedExts: []string{".tar.gz", ".tgz"}})
	p2.handleLoaded(cmd2().(fileDirLoadedMsg))
	for i := range p2.entries {
		if !p2.entries[i].Dir {
			p2.cursor = i
			p2.handleKey("space")
		}
	}
	_, result = p2.handleKey("c")
	if result == nil || len(result.Paths) != 2 {
		t.Fatalf("multi confirm failed: %+v", result)
	}
}

func TestFilePickerParentNavigationAndModificationTime(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "a.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	p, cmd := newFilePicker(filePickRequest{Prompt: "文件", Mode: filePickSingle, StartDir: root})
	p.handleLoaded(cmd().(fileDirLoadedMsg))
	if len(p.entries) == 0 || !p.entries[0].Parent || p.entries[0].Name != ".." {
		t.Fatalf("parent entry missing: %+v", p.entries)
	}
	if p.entries[0].ModTime.IsZero() {
		t.Fatal("parent modification time missing")
	}
	p.cursor = 0
	parentCmd, _ := p.handleKey("enter")
	if parentCmd == nil || p.cwd != filepath.Dir(root) {
		t.Fatalf("parent navigation failed: cwd=%q cmd=%v", p.cwd, parentCmd)
	}
	p.handleLoaded(parentCmd().(fileDirLoadedMsg))

	entries, err := readFileEntries("/", true, nil)
	if err == nil && len(entries) > 0 && entries[0].Parent {
		t.Fatalf("filesystem root must not show a parent row: %+v", entries[0])
	}
}

func TestAboutViewAndSettingsNavigation(t *testing.T) {
	m := newLoadedModel()
	next, _ := m.handleKey("f1")
	m = next.(Model)
	if !strings.Contains(m.navView(), "设置") || !strings.Contains(m.navView(), "更新软件") || !strings.Contains(m.navView(), "关于") {
		t.Fatalf("settings navigation entries missing: %q", m.navView())
	}
	m.navIndex = 4
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if m.navSettingsOpen {
		t.Fatal("settings group should collapse")
	}
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if !m.navSettingsOpen {
		t.Fatal("settings group should reopen")
	}
	m.nav = true
	m.navIndex = 6
	next, cmd := m.handleKey("enter")
	m = next.(Model)
	if m.screen != ScreenAbout || m.about == nil || cmd == nil {
		t.Fatalf("about screen not opened: screen=%v about=%v cmd=%v", m.screen, m.about, cmd)
	}
	m.about = &aboutModel{loading: false, info: aboutInfo{
		Components: []aboutComponent{
			{Name: "neca", Installed: true, Version: "neca v2.2.0"},
			{Name: "necat", Installed: true, Version: "necat v2.2.0"},
			{Name: "neca-reloadd", Note: "未安装"},
			{Name: "necad", Container: true, Note: "容器未运行"},
			{Name: "neca-web-helper", Container: true, Note: "容器未运行"},
			{Name: "necap", Container: true, Note: "容器未运行"},
		},
	}}
	view := m.View().Content
	if !strings.Contains(view, "关于 neca") || !strings.Contains(view, "仓库地址") || !strings.Contains(view, "已安装") || !strings.Contains(view, "未检测") {
		t.Fatalf("about view missing content: %q", view)
	}
	if strings.Contains(view, "CA:") {
		t.Fatal("about page must not show home status")
	}
	next, _ = m.handleKey("f1")
	m = next.(Model)
	if !m.nav {
		t.Fatal("F1 from about should open navigation")
	}
	next, _ = m.handleKey("esc")
	m = next.(Model)
	next, _ = m.handleKey("esc")
	m = next.(Model)
	if m.nav || m.screen != ScreenHome || m.about != nil {
		t.Fatalf("about return failed: nav=%v screen=%v about=%v", m.nav, m.screen, m.about)
	}

	m = newLoadedModel()
	m.screen = ScreenUpdate
	m.update = newUpdateModel()
	next, _ = m.handleKey("f1")
	m = next.(Model)
	if !m.nav {
		t.Fatal("F1 from update should open navigation")
	}
}

func TestF1NavKeepsArrowKeysOnUpdateAndAbout(t *testing.T) {
	m := newLoadedModel()
	m.screen = ScreenUpdate
	m.update = newUpdateModel()
	next, _ := m.handleKey("f1")
	m = next.(Model)
	next, _ = m.handleKey("down")
	m = next.(Model)
	if !m.nav || m.navIndex != 1 || m.update.cursor != 0 {
		t.Fatalf("update F1 nav arrows broken: nav=%v navIndex=%d updateCursor=%d", m.nav, m.navIndex, m.update.cursor)
	}
	next, _ = m.handleKey("esc")
	m = next.(Model)

	m.screen = ScreenAbout
	m.about = &aboutModel{loading: false}
	next, _ = m.handleKey("f1")
	m = next.(Model)
	next, _ = m.handleKey("down")
	m = next.(Model)
	if !m.nav || m.navIndex != 1 {
		t.Fatalf("about F1 nav arrows broken: nav=%v navIndex=%d", m.nav, m.navIndex)
	}
}

func TestF1NavFromUpdateAndAboutFullPath(t *testing.T) {
	m := NewModelForUpdate(&fakeService{})
	m.width = 100
	m.height = 30
	next, _ := m.handleKey("f1")
	m = next.(Model)
	for i := 0; i < 6; i++ {
		next, _ = m.handleKey("down")
		m = next.(Model)
	}
	next, cmd := m.handleKey("enter")
	m = next.(Model)
	if m.screen != ScreenAbout || m.about == nil || cmd == nil || m.nav {
		t.Fatalf("four downs from update should open about: screen=%v about=%v cmd=%v nav=%v", m.screen, m.about, cmd, m.nav)
	}

	next, _ = m.handleKey("f1")
	m = next.(Model)
	for i := 0; i < 5; i++ {
		next, _ = m.handleKey("down")
		m = next.(Model)
	}
	next, _ = m.handleKey("enter")
	m = next.(Model)
	if m.screen != ScreenUpdate || m.nav {
		t.Fatalf("five downs from about should open update: screen=%v nav=%v", m.screen, m.nav)
	}
}

func TestUpdateVersionConfirmation(t *testing.T) {
	m := NewModel(&fakeService{})
	m.width = 100
	m.height = 30
	m.screen = ScreenUpdate
	m.update = newUpdateModel()
	m.update.currentVersion = "v2.2.0"
	m.update.relation = updateRelationSame
	m.update.pkg = &necaupdate.Package{Info: necaupdate.PackageInfo{Version: "v2.2.0"}}
	m.update.pkgPath = "same-version.tar.gz"

	next, cmd := m.handleKey("enter")
	m = next.(Model)
	if m.update.confirm != updateConfirmVersion || m.update.installing || cmd != nil {
		t.Fatalf("Enter should request version confirmation: confirm=%v installing=%v cmd=%v", m.update.confirm, m.update.installing, cmd)
	}
	view := m.View().Content
	for _, needle := range []string{"版本确认", "当前版本", "v2.2.0", "版本一致", "[Y] 继续"} {
		if !strings.Contains(view, needle) {
			t.Fatalf("version confirmation missing %q: %q", needle, view)
		}
	}
	if m.footerHint() != "[Ctrl+C] 退出" {
		t.Fatalf("unexpected confirmation footer: %q", m.footerHint())
	}

	next, _ = m.handleKey("n")
	m = next.(Model)
	if m.update.confirm != updateConfirmNone || m.update.installing {
		t.Fatalf("N must cancel without installing: confirm=%v installing=%v", m.update.confirm, m.update.installing)
	}
	next, _ = m.handleKey("enter")
	m = next.(Model)
	next, cmd = m.handleKey("y")
	m = next.(Model)
	if !m.update.installing || cmd == nil {
		t.Fatalf("same-version Y should start installation: installing=%v cmd=%v", m.update.installing, cmd)
	}
}

func TestUpdateConfirmationUsesColorAndSitsAtBottom(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	m := NewModel(&fakeService{})
	m.width = 100
	m.height = 30
	m.screen = ScreenUpdate
	m.update = newUpdateModel()
	m.update.currentVersion = "v2.2.0"
	m.update.relation = updateRelationSame
	m.update.pkg = &necaupdate.Package{Info: necaupdate.PackageInfo{Version: "v2.2.0"}}
	m.update.pkgPath = "same-version.tar.gz"
	m.update.confirm = updateConfirmVersion
	m.update.addLog("[WARN] 测试警告")

	view := m.update.view(96, 26)
	lines := strings.Split(view, string(rune(10)))
	if len(lines) != 26 {
		t.Fatalf("update view height = %d, want 26", len(lines))
	}
	if last := stripANSI(lines[len(lines)-1]); !strings.Contains(last, "[Y] 继续") {
		t.Fatalf("Y/N prompt is not the last content line: %q", last)
	}
	for _, code := range []string{"\x1b[33m", "\x1b[32m", "\x1b[31m"} {
		if !strings.Contains(view, code) {
			t.Fatalf("confirmation missing ANSI code %q: %q", code, view)
		}
	}

	m.update.confirm = updateConfirmNone
	logView := m.update.view(96, 26)
	if !strings.Contains(logView, "\x1b[33m") {
		t.Fatalf("WARN log is not colored: %q", logView)
	}

	t.Setenv("NO_COLOR", "1")
	plainView := m.update.view(96, 26)
	if strings.Contains(plainView, "\x1b[") {
		t.Fatalf("NO_COLOR view contains ANSI: %q", plainView)
	}
}

func TestUpdateRollbackRequiresSecondConfirmation(t *testing.T) {
	m := NewModel(&fakeService{})
	m.width = 100
	m.height = 30
	m.screen = ScreenUpdate
	m.update = newUpdateModel()
	m.update.currentVersion = "v2.2.0"
	m.update.relation = updateRelationRollback
	m.update.pkg = &necaupdate.Package{Info: necaupdate.PackageInfo{Version: "v2.1.0"}}
	m.update.pkgPath = "rollback.tar.gz"

	next, _ := m.handleKey("enter")
	m = next.(Model)
	next, _ = m.handleKey("y")
	m = next.(Model)
	if m.update.confirm != updateConfirmRollback || m.update.installing {
		t.Fatalf("rollback first Y must require second confirmation: confirm=%v installing=%v", m.update.confirm, m.update.installing)
	}
	if !strings.Contains(m.View().Content, "回滚二次确认") {
		t.Fatalf("rollback second confirmation missing: %q", m.View().Content)
	}
	next, cmd := m.handleKey("y")
	m = next.(Model)
	if !m.update.installing || cmd == nil {
		t.Fatalf("rollback second Y should start installation: installing=%v cmd=%v", m.update.installing, cmd)
	}
}

func TestFrameWidthWithReverse(t *testing.T) {
	m := newLoadedModel()
	m.screen = ScreenList
	for i, line := range strings.Split(m.View().Content, "\n") {
		if width := ansiWidth(line); width != m.width {
			t.Fatalf("line %d display width = %d, want %d: %q", i, width, m.width, line)
		}
	}
}

func TestUpdateGitHubDownloadStartsAndLocksExit(t *testing.T) {
	m := NewModelForUpdate(&fakeService{})
	m.width = 100
	m.height = 30
	m.update.cursor = 1
	next, cmd := m.handleKey("enter")
	m = next.(Model)
	if !m.update.downloading || cmd == nil || m.update.pkg != nil || m.update.pkgPath != "" {
		t.Fatalf("GitHub choice should start download: downloading=%v cmd=%v pkg=%v path=%q", m.update.downloading, cmd, m.update.pkg, m.update.pkgPath)
	}
	if view := m.View().Content; !strings.Contains(view, "GitHub 下载中") {
		t.Fatalf("download state missing from view: %q", view)
	}
	if got := m.footerHint(); got != "下载中，请稍候（Ctrl+C 暂不可用）" {
		t.Fatalf("unexpected download footer: %q", got)
	}
	next, _ = m.handleKey("esc")
	m = next.(Model)
	if !m.update.downloading {
		t.Fatal("Esc must not interrupt a download")
	}
	next, exitCmd := m.handleKey("ctrl+c")
	m = next.(Model)
	if exitCmd != nil || !m.update.downloading {
		t.Fatal("Ctrl+C must be ignored while downloading")
	}
}

func TestUpdateManualSelectionStartsVerification(t *testing.T) {
	m := NewModelForUpdate(&fakeService{})
	m.width = 100
	m.height = 30
	next, _ := m.handleKey("enter")
	m = next.(Model)
	m.filePicker.selected = []string{"/tmp/neca-update-test.tar.gz"}
	next, cmd := m.handleFilePicker("c")
	m = next.(Model)
	if !m.update.verifying || cmd == nil || m.update.pkg != nil {
		t.Fatalf("manual picker should start verification: verifying=%v cmd=%v pkg=%v", m.update.verifying, cmd, m.update.pkg)
	}
	if got := m.footerHint(); got != "校验中，请稍候（Ctrl+C 暂不可用）" {
		t.Fatalf("unexpected verification footer: %q", got)
	}
}

func TestUpdatePickerOpenAndCancel(t *testing.T) {
	m := NewModelForUpdate(&fakeService{})
	m.width = 100
	m.height = 30
	next, _ := m.handleKey("enter")
	m = next.(Model)
	if m.screen != ScreenFilePicker || m.filePicker == nil {
		t.Fatalf("Enter should open picker, screen=%v picker=%v", m.screen, m.filePicker)
	}
	next, _ = m.handleFilePicker("esc")
	m = next.(Model)
	if m.screen != ScreenUpdate || m.filePicker != nil {
		t.Fatalf("Esc should return to update, screen=%v picker=%v", m.screen, m.filePicker)
	}
}

func TestUpdatePageStartsInManualMode(t *testing.T) {
	m := NewModel(&fakeService{})
	m.width = 100
	m.height = 30
	m.screen = ScreenUpdate
	m.update = newUpdateModel()
	view := m.View().Content
	if !strings.Contains(view, "更新方式") || !strings.Contains(view, "手动升级包") {
		t.Fatalf("update page missing options: %q", view)
	}
	if strings.Contains(view, "CA:") {
		t.Fatal("update page must not show home status")
	}
	if !strings.Contains(m.footerHint(), "[Enter] 选择") {
		t.Fatalf("unexpected update footer: %q", m.footerHint())
	}
}
