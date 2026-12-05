// 本文件定义平台驱动契约与注册表。
package platform

import (
	"context"
	"fmt"
	"sort"

	"github.com/hyhdsl/neca/internal/credential"
	"github.com/hyhdsl/neca/internal/runner"
)

// Capability 是平台能力。
type Capability string

const (
	CapList   Capability = "list"
	CapIssue  Capability = "issue"
	CapRevoke Capability = "revoke"
	CapReload Capability = "reload"
	CapStatus Capability = "status"
)

// Capabilities 是能力集合。
type Capabilities map[Capability]bool

// Has 判断能力是否存在。
func (c Capabilities) Has(cap Capability) bool { return c[cap] }

// Status 是平台只读状态。
type Status struct {
	Platform string
	Layout   string
	Healthy  bool
	Details  []string
	Warnings []string
}

// IssueRequest 是一次签发请求。
type IssueRequest struct {
	Name    string
	Profile string
	Days    int
	Server  bool
}

// IssueResult 是签发结果。
type IssueResult struct {
	Credential credential.Credential
	Files      map[string]string
	Metadata   map[string]string
}

// CredentialRef 指向一条凭据。
type CredentialRef struct {
	Name   string
	Serial string
	Path   string
}

// CommandRunner 是命令执行器；runner.Runner 满足该接口。
type CommandRunner interface {
	Run(ctx context.Context, cmd runner.Command) (*runner.Result, error)
}

// ErrUnsupported 表示平台尚未实现该能力。
var ErrUnsupported = fmt.Errorf("platform.unsupported")

// Driver 是平台驱动。
type Driver interface {
	Platform() string
	Capabilities() Capabilities
	Validate(ctx context.Context) error
	List(ctx context.Context) ([]credential.Credential, error)
	Issue(ctx context.Context, req IssueRequest) (*IssueResult, error)
	Revoke(ctx context.Context, ref CredentialRef, reason string) error
	Reload(ctx context.Context) error
	Status(ctx context.Context) (*Status, error)
}

// Registry 保存已注册的平台驱动。
type Registry struct {
	drivers map[string]Driver
}

// NewRegistry 创建空注册表。
func NewRegistry() *Registry {
	return &Registry{drivers: make(map[string]Driver)}
}

// Register 注册驱动；重复或空平台返回错误。
func (r *Registry) Register(d Driver) error {
	if d == nil || d.Platform() == "" {
		return fmt.Errorf("platform.register: 空驱动或平台")
	}
	if _, ok := r.drivers[d.Platform()]; ok {
		return fmt.Errorf("platform.register: 重复平台 %s", d.Platform())
	}
	r.drivers[d.Platform()] = d
	return nil
}

// Get 按平台取驱动。
func (r *Registry) Get(platform string) (Driver, bool) {
	d, ok := r.drivers[platform]
	return d, ok
}

// List 返回按平台名排序的驱动。
func (r *Registry) List() []Driver {
	names := make([]string, 0, len(r.drivers))
	for name := range r.drivers {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]Driver, 0, len(names))
	for _, name := range names {
		out = append(out, r.drivers[name])
	}
	return out
}
