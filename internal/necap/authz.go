// 本文件实现 neca v2 的服务端能力矩阵：主组/执行者权利到能力、证书 profile 与判定。
package necap

import (
	"fmt"
	"strings"
)

// Capability 是服务端统一授权的能力类别；路由与操作只能按能力判断。
type Capability string

const (
	CapView     Capability = "view"
	CapDownload Capability = "download"
	CapIssue    Capability = "issue"
	CapRevoke   Capability = "revoke"
	CapUnrevoke Capability = "unrevoke"
	CapDelete   Capability = "delete"
	CapEditUser Capability = "edit-user"
	CapAdmin    Capability = "admin"
)

// allCapabilities 是能力全集的稳定顺序。
var allCapabilities = []Capability{
	CapView, CapDownload, CapIssue, CapRevoke, CapUnrevoke, CapDelete, CapEditUser, CapAdmin,
}

// executorRights 是 executor 组内可选权利的稳定顺序。
var executorRights = []Capability{
	CapDownload, CapIssue, CapRevoke, CapUnrevoke, CapDelete,
}

// AllCapabilities 返回能力全集副本。
func AllCapabilities() []Capability { return append([]Capability(nil), allCapabilities...) }

// ExecutorRights 返回 executor 可选权利副本。
func ExecutorRights() []Capability { return append([]Capability(nil), executorRights...) }

// IsExecutorRight 判断能力是否为 executor 可选权利。
func IsExecutorRight(cap Capability) bool {
	for _, item := range executorRights {
		if item == cap {
			return true
		}
	}
	return false
}

// NormalizeRole 校验主组名称。
func NormalizeRole(role string) (string, error) {
	switch strings.TrimSpace(role) {
	case GroupRead:
		return GroupRead, nil
	case GroupExecutor:
		return GroupExecutor, nil
	case GroupAdministrator:
		return GroupAdministrator, nil
	default:
		return "", fmt.Errorf("未知主组: %q", role)
	}
}

// NormalizeExecutorRights 去重、校验并按稳定顺序返回 executor 权利。
func NormalizeExecutorRights(rights []string) ([]Capability, error) {
	seen := make(map[Capability]bool, len(rights))
	for _, raw := range rights {
		cap := Capability(strings.TrimSpace(raw))
		if !IsExecutorRight(cap) {
			return nil, fmt.Errorf("未知 executor 权利: %q", raw)
		}
		seen[cap] = true
	}
	out := make([]Capability, 0, len(seen))
	for _, cap := range executorRights {
		if seen[cap] {
			out = append(out, cap)
		}
	}
	return out, nil
}

// CapabilitiesForRole 计算主组与 executor 权利对应的能力集合。
func CapabilitiesForRole(role string, rights []Capability) []Capability {
	granted := make(map[Capability]bool, len(allCapabilities))
	switch role {
	case GroupRead:
		granted[CapView] = true
	case GroupExecutor:
		granted[CapView] = true
		for _, cap := range rights {
			if IsExecutorRight(cap) {
				granted[cap] = true
			}
		}
	case GroupAdministrator:
		for _, cap := range allCapabilities {
			granted[cap] = true
		}
	}
	out := make([]Capability, 0, len(granted))
	for _, cap := range allCapabilities {
		if granted[cap] {
			out = append(out, cap)
		}
	}
	return out
}

// IsWriteRole 判断主组是否属于写/执行角色（write 是派生集合，不存储）。
func IsWriteRole(role string) bool {
	return role == GroupExecutor || role == GroupAdministrator
}

// HasCapability 判断能力集合是否包含指定能力。
func HasCapability(caps []Capability, want Capability) bool {
	for _, cap := range caps {
		if cap == want {
			return true
		}
	}
	return false
}

// CertProfile 是证书用途分类；授权必须按 profile 判断。
type CertProfile string

const (
	// CertProfileUser 是用户证书，包含 VPN 客户端/用户证书。
	CertProfileUser CertProfile = "user"
	// CertProfileServer 是 Web TLS 与 VPN 服务器证书；仅 administrator/root 可签发。
	CertProfileServer CertProfile = "server"
	// CertProfileCA 是 CA 证书；仅 administrator/root 可签发。
	CertProfileCA CertProfile = "ca"
)

// ValidCertProfile 判断 profile 是否受支持。
func ValidCertProfile(profile CertProfile) bool {
	switch profile {
	case CertProfileUser, CertProfileServer, CertProfileCA:
		return true
	default:
		return false
	}
}

// CanIssueProfile 判断能力集合是否允许签发指定 profile。
func CanIssueProfile(caps []Capability, profile CertProfile) bool {
	switch profile {
	case CertProfileUser:
		return HasCapability(caps, CapIssue)
	case CertProfileServer, CertProfileCA:
		return HasCapability(caps, CapAdmin)
	default:
		return false
	}
}

// CanDownloadProfile 判断能力集合是否允许下载指定 profile 的证书包。
func CanDownloadProfile(caps []Capability, profile CertProfile) bool {
	switch profile {
	case CertProfileUser:
		return HasCapability(caps, CapDownload)
	case CertProfileServer, CertProfileCA:
		return HasCapability(caps, CapAdmin)
	default:
		return false
	}
}

// RequiresAdmin 判断能力集合是否具备系统管理员能力。
func RequiresAdmin(caps []Capability) bool { return HasCapability(caps, CapAdmin) }
