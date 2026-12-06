// 本文件校验 CRL 吊销原因，避免把任意字符串传给 openssl ca。
package app

import "strings"

var validRevokeReasons = map[string]bool{
	"":                     true,
	"unspecified":          true,
	"keyCompromise":        true,
	"CACompromise":         true,
	"affiliationChanged":   true,
	"superseded":           true,
	"cessationOfOperation": true,
	"certificateHold":      true,
	"removeFromCRL":        true,
	"privilegeWithdrawn":   true,
	"AACompromise":         true,
}

func validateRevokeReason(reason string) error {
	if !validRevokeReasons[strings.TrimSpace(reason)] {
		return errf("revoke_reason_invalid", reason)
	}
	return nil
}
