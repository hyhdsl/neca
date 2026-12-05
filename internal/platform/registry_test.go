// 本文件测试平台注册表。
package platform

import (
	"context"
	"testing"

	"github.com/hyhdsl/neca/internal/credential"
)

type fakeDriver struct{ name string }

func (f fakeDriver) Platform() string                                      { return f.name }
func (f fakeDriver) Capabilities() Capabilities                            { return Capabilities{CapList: true} }
func (f fakeDriver) Validate(context.Context) error                        { return nil }
func (f fakeDriver) List(context.Context) ([]credential.Credential, error) { return nil, nil }
func (f fakeDriver) Status(context.Context) (*Status, error)               { return &Status{Healthy: true}, nil }
func (f fakeDriver) Issue(context.Context, IssueRequest) (*IssueResult, error) {
	return nil, ErrUnsupported
}
func (f fakeDriver) Revoke(context.Context, CredentialRef, string) error { return ErrUnsupported }
func (f fakeDriver) Reload(context.Context) error                        { return ErrUnsupported }

func TestRegistry(t *testing.T) {
	r := NewRegistry()
	if err := r.Register(fakeDriver{name: "b"}); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(fakeDriver{name: "a"}); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(fakeDriver{name: "a"}); err == nil {
		t.Fatal("duplicate must fail")
	}
	got := r.List()
	if len(got) != 2 || got[0].Platform() != "a" || got[1].Platform() != "b" {
		t.Fatalf("list = %v", got)
	}
	if d, ok := r.Get("b"); !ok || !d.Capabilities().Has(CapList) {
		t.Fatal("get b failed")
	}
}
