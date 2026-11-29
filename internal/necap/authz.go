// 本文件实现 neca v2 的服务端能力矩阵：固定组到能力的映射、证书 profile 授权与判定函数。
package necap

// Capability 是服务端统一授权的能力类别；路由与操作只能按能力判断，不能按 HTTP 方法或按钮存在与否判断。
type Capability string

const (
	CapView     Capability = "view"
	CapDownload Capability = "download"
	CapIssue    Capability = "issue"
	CapRevoke   Capability = "revoke"
	CapUnrevoke Capability = "unrevoke"
	CapDelete   Capability = "delete"
	CapAdmin    Capability = "admin"
)

// allCapabilities 是能力全集的稳定顺序，用于返回给 Web/CLI 与测试比较。
var allCapabilities = []Capability{
	CapView, CapDownload, CapIssue, CapRevoke, CapUnrevoke, CapDelete, CapAdmin,
}

// AllCapabilities 返回能力全集副本。
func AllCapabilities() []Capability { return append([]Capability(nil), allCapabilities...) }

// groupCapabilities 是固定组到能力的映射；与开发文档的权限矩阵一一对应。
// administrator 拥有全部能力；cert-issue 额外拥有下载与打包；read-only 只有查看。
var groupCapabilities = map[string][]Capability{
	GroupAdministrator: {CapView, CapDownload, CapIssue, CapRevoke, CapUnrevoke, CapDelete, CapAdmin},
	GroupCertIssue:     {CapView, CapDownload, CapIssue},
	GroupCertRevoke:    {CapView, CapRevoke},
	GroupCertUnrevoke:  {CapView, CapUnrevoke},
	GroupCertDelete:    {CapView, CapDelete},
	GroupReadOnly:      {CapView},
}

// CapabilitiesForGroups 计算用户组的权限并集，按能力全集顺序返回，未知组被忽略。
func CapabilitiesForGroups(groups []string) []Capability {
	granted := make(map[Capability]bool, len(allCapabilities))
	for _, group := range groups {
		for _, cap := range groupCapabilities[group] {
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

// HasCapability 判断能力集合是否包含指定能力。
func HasCapability(caps []Capability, want Capability) bool {
	for _, cap := range caps {
		if cap == want {
			return true
		}
	}
	return false
}

// CertProfile 是证书用途分类；授权必须按 profile 判断，不能只按“签发”动作放行。
type CertProfile string

const (
	// CertProfileUser 是用户证书，包含 VPN 客户端/用户证书；cert-issue 可签发。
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
// 用户证书要求 issue 能力；服务器与 CA 证书要求 administrator 级别的 admin 能力。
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

// RequiresAdmin 判断能力集合是否具备全部管理员能力。
func RequiresAdmin(caps []Capability) bool { return HasCapability(caps, CapAdmin) }
