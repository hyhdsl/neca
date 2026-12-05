// 本文件定义平台配置的对外类型与枚举。
package config

// Platform 是平台标识，同时用作配置文件名与 CLI 命令域。
type Platform string

const (
	PlatformSS Platform = "ss"
	PlatformOP Platform = "op"
	PlatformWG Platform = "wg"
)

// Layout 是证书/密钥目录布局。
type Layout string

const (
	LayoutEasyRSA3  Layout = "easyrsa3"
	LayoutOpenSSLCA Layout = "openssl-ca"
	LayoutSwanctl   Layout = "swanctl"
	LayoutIPSecD    Layout = "ipsecd"
	LayoutWGQuick   Layout = "wg-quick"
)

// ToolSource 指定工具在宿主还是运行环境（容器）执行。
type ToolSource string

const (
	ToolHost    ToolSource = "host"
	ToolRuntime ToolSource = "runtime"
)

// CAMode 指定 CA 是采用既有还是由 neca 管理。
type CAMode string

const (
	CAModeAdopt  CAMode = "adopt"
	CAModeManage CAMode = "manage"
)

// Config 是一个平台配置文件（ss.json / op.json / wg.json）。
// 字段名与 JSON key 大小写不敏感匹配，因此不写结构体标签。
type Config struct {
	SchemaVersion int
	Platform      Platform
	Name          string
	Variables     map[string]string
	Paths         map[string]string
	Layout        Layout
	Pool          string
	Endpoint      string
	DNS           string
	Keepalive     int
	AllowedIPs    string
	Instances     []Instance
	Tools         map[string]Tool
	Exec          Exec
	Permissions   Permissions
	CA            CA
	Profiles      map[string]Profile
}

// Instance 是平台内的一个服务实例（如 OpenVPN TCP/UDP 或 wg 接口）。
type Instance struct {
	ID      string
	Service string
	Proto   string
	Port    int
	Remote  string
	Dev     string
	Reload  *Action
	Status  *Action
}

// Action 是一次命令动作；Host 为 true 时不加 exec 前缀。
type Action struct {
	Argv    []string
	Host    bool
	Timeout string
}

// Exec 定义默认调用前缀与动作。
type Exec struct {
	Prefix  []string
	Actions map[string]Action
	Timeout string
}

// Tool 是一个能力对应的命令行工具。
type Tool struct {
	Source ToolSource
	Argv   []string
}

// Permissions 指定写入文件的属主/权限。
type Permissions struct {
	Owner string
	Group string
	Mode  string
}

// CA 配置 CA 采用/管理参数。
type CA struct {
	Mode       CAMode
	CommonName string
	Days       int
	KeyBits    int
}

// Profile 是签发模板。
type Profile struct {
	Days    int
	KeyBits int
	EKU     []string
	SAN     []string
}

// Error 是带 code 的配置错误，展示层据此本地化。
type Error struct {
	Code   string
	Field  string
	Detail string
}

// ErrorCode 返回语义错误 ID。
func (e *Error) ErrorCode() string { return e.Code }

func (e *Error) Error() string {
	if e.Field != "" {
		return e.Code + ": " + e.Field + ": " + e.Detail
	}
	return e.Code + ": " + e.Detail
}

func newError(code, field, detail string) *Error {
	return &Error{Code: code, Field: field, Detail: detail}
}
