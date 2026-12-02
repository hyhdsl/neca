// 本文件从固定 GitHub Release 入口下载更新包，并限制协议、主机、重定向与大小。
package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	maxDownloadSize = 256 << 20
	downloadTimeout = 5 * time.Minute
)

var defaultDownloadHosts = map[string]struct{}{
	"github.com":                           {},
	"objects.githubusercontent.com":        {},
	"release-assets.githubusercontent.com": {},
}

// GitHubPackageURL 返回当前架构的稳定版更新包地址；不拼接用户可控的主机或路径。
func GitHubPackageURL(arch string) (string, error) {
	switch arch {
	case "amd64", "arm64":
	default:
		return "", fmt.Errorf("不支持的更新包架构: %s", arch)
	}
	return fmt.Sprintf("https://github.com/hyhdsl/neca/releases/latest/download/neca-update-linux-%s.tar.gz", arch), nil
}

// DownloadGitHubPackage 下载稳定版更新包到 0600 临时文件，返回文件路径。
// 调用方读取完成后负责删除该临时文件。
func DownloadGitHubPackage(ctx context.Context, arch string) (string, error) {
	rawURL, err := GitHubPackageURL(arch)
	if err != nil {
		return "", err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()

	f, err := os.CreateTemp("", "neca-update-*.tar.gz")
	if err != nil {
		return "", fmt.Errorf("创建下载临时文件: %w", err)
	}
	path := f.Name()
	ok := false
	defer func() {
		if !ok {
			_ = f.Close()
			_ = os.Remove(path)
		}
	}()
	if err := downloadTo(ctx, rawURL, f, nil, defaultDownloadHosts, maxDownloadSize); err != nil {
		return "", err
	}
	if err := f.Sync(); err != nil {
		return "", fmt.Errorf("同步下载文件: %w", err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("关闭下载文件: %w", err)
	}
	ok = true
	return path, nil
}

// downloadTo 将 HTTPS 响应写入 dst；测试可注入受信任的客户端和主机白名单。
func downloadTo(ctx context.Context, rawURL string, dst io.Writer, client *http.Client, allowed map[string]struct{}, limit int64) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("解析更新包地址: %w", err)
	}
	if err := validateDownloadURL(u, allowed); err != nil {
		return err
	}
	if client == nil {
		client = &http.Client{Timeout: downloadTimeout}
	}
	c := *client
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("更新包下载重定向过多")
		}
		return validateDownloadURL(req.URL, allowed)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return fmt.Errorf("创建更新包请求: %w", err)
	}
	resp, err := c.Do(req)
	if err != nil {
		return fmt.Errorf("下载更新包: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载更新包返回 HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > limit {
		return fmt.Errorf("更新包超过下载上限 %d 字节", limit)
	}
	n, err := io.Copy(dst, io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return fmt.Errorf("写入更新包: %w", err)
	}
	if n > limit {
		return fmt.Errorf("更新包超过下载上限 %d 字节", limit)
	}
	return nil
}

func validateDownloadURL(u *url.URL, allowed map[string]struct{}) error {
	if u == nil {
		return errors.New("更新包地址为空")
	}
	if u.Scheme != "https" {
		return errors.New("更新包地址必须使用 HTTPS")
	}
	host := strings.ToLower(u.Hostname())
	if _, ok := allowed[host]; !ok {
		return fmt.Errorf("更新包地址主机不受信任: %s", host)
	}
	return nil
}
