// 本文件验证再认证完成响应同时包含 complete 与管理 token。
package necap

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"
)

func TestWriteAuthCompletionGrantIncludesComplete(t *testing.T) {
	recorder := httptest.NewRecorder()
	writeAuthCompletion(recorder, nil, &ManagementGrant{
		Token: "management-token", UserID: "user-1", Expires: time.Now().Add(time.Minute),
	})
	if recorder.Code != 200 {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["complete"] != true {
		t.Fatalf("complete = %v, want true", body["complete"])
	}
	if body["managementToken"] != "management-token" {
		t.Fatalf("managementToken = %v", body["managementToken"])
	}
	if body["userId"] != "user-1" {
		t.Fatalf("userId = %v", body["userId"])
	}
}
