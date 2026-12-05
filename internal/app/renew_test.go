// 本文件测试 renew 的先签新后吊销旧顺序。
package app

import (
	"context"
	"strings"
	"testing"

	"github.com/hyhdsl/neca/internal/credential"
	"github.com/hyhdsl/neca/internal/platform"
)

type renewDriver struct {
	issued  []string
	revoked []string
}

func (*renewDriver) Platform() string { return "ss" }
func (*renewDriver) Capabilities() platform.Capabilities {
	return platform.Capabilities{platform.CapList: true}
}
func (*renewDriver) Validate(context.Context) error { return nil }
func (*renewDriver) List(context.Context) ([]credential.Credential, error) {
	return nil, nil
}
func (*renewDriver) Status(context.Context) (*platform.Status, error) {
	return &platform.Status{Healthy: true}, nil
}
func (f *renewDriver) Revoke(_ context.Context, ref platform.CredentialRef, _ string) error {
	f.revoked = append(f.revoked, ref.Name)
	return nil
}
func (*renewDriver) Reload(context.Context) error { return nil }
func (f *renewDriver) Issue(_ context.Context, req platform.IssueRequest) (*platform.IssueResult, error) {
	f.issued = append(f.issued, req.Name)
	return &platform.IssueResult{
		Credential: credential.Credential{ID: credential.NewID("ss", "ikev2", req.Name), Platform: "ss", InstanceID: "ikev2", Name: req.Name, Kind: credential.KindX509, Status: credential.StatusActive},
		Files:      map[string]string{"cert": "/tmp/" + req.Name + ".crt"},
	}, nil
}

func TestRenewIssuesThenRevokes(t *testing.T) {
	dir, _ := setup(t)
	a, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	fd := &renewDriver{}
	a.UseDriver(fd)
	res, err := a.Renew(context.Background(), "ss", "alice", platform.IssueRequest{Profile: "client"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(res.Credential.Name, "alice-") {
		t.Fatalf("new name = %s", res.Credential.Name)
	}
	if len(fd.issued) != 1 || len(fd.revoked) != 1 || fd.revoked[0] != "alice" {
		t.Fatalf("issued=%v revoked=%v", fd.issued, fd.revoked)
	}
}
