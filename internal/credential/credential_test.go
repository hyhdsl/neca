// 本文件测试凭据与产物校验。
package credential

import (
	"testing"
	"time"
)

func TestCredentialValidate(t *testing.T) {
	c := Credential{
		ID: "ss/i/a", Platform: "ss", InstanceID: "i", Name: "a",
		Kind: KindX509, Status: StatusActive,
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	c.Kind = "bad"
	if err := c.Validate(); err == nil {
		t.Fatal("bad kind must fail")
	}
	c.Kind = KindX509
	c.NotBefore = time.Now()
	c.NotAfter = c.NotBefore.Add(-time.Hour)
	if err := c.Validate(); err == nil {
		t.Fatal("reversed time must fail")
	}
}
