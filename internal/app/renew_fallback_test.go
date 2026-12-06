// 本文件测试 adopt 后没有 generation 行时的续期回退。
package app

import (
	"context"
	"strings"
	"testing"

	"github.com/hyhdsl/neca/internal/credential"
	"github.com/hyhdsl/neca/internal/platform"
)

func TestRenewWithoutGenerationFallsBack(t *testing.T) {
	dir, _ := setup(t)
	a, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	fd := &renewDriver{}
	a.UseDriver(fd)
	old := credential.Credential{ID: credential.NewID("ss", "ikev2", "alice"), Platform: "ss", InstanceID: "ikev2", Name: "alice", Kind: credential.KindX509, Status: credential.StatusActive, CAFingerprint: "adopted-without-generation"}
	if err := a.store.SaveIssueBundle(context.Background(), old, nil, nil); err != nil {
		t.Fatal(err)
	}
	res, err := a.Renew(context.Background(), "ss", "alice", platform.IssueRequest{Profile: "client"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(res.Credential.Name, "alice-") {
		t.Fatalf("new name = %s", res.Credential.Name)
	}
	if len(fd.issued) != 1 || len(fd.revoked) != 1 {
		t.Fatalf("issued=%v revoked=%v", fd.issued, fd.revoked)
	}
}
