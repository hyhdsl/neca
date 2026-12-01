// 本文件覆盖只读 TUI 的加载、列表/详情导航、F1 窗口树和退出键。
package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/hyhdsl/neca/internal/core"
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

func TestListAndQuit(t *testing.T) {
	m := newLoadedModel()
	view := m.listView()
	if !strings.Contains(view, "alice") || !strings.Contains(view, "bob") {
		t.Fatalf("list view missing certs: %s", view)
	}
	_, cmd := m.handleKey("q")
	if cmd == nil {
		t.Fatal("expected quit command")
	}
}
