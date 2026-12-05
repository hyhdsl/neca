// 本文件实现 strongSwan 服务端证书签发（EKU serverAuth + SAN）。
package ss

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/hyhdsl/neca/internal/credential"
	"github.com/hyhdsl/neca/internal/platform"
	"github.com/hyhdsl/neca/internal/runner"
)

func (d *Driver) issueServer(ctx context.Context, req platform.IssueRequest) (*platform.IssueResult, error) {
	name := strings.TrimSpace(req.Name)
	caConf, err := d.requiredPath("caConf")
	if err != nil {
		return nil, err
	}
	clientsDir, err := d.requiredPath("clientsDir")
	if err != nil {
		return nil, err
	}
	profile := d.cfg.Profiles["server"]
	if len(profile.SAN) == 0 {
		return nil, fmt.Errorf("ss.issue server: profiles.server.san 不能为空")
	}
	if err := os.MkdirAll(clientsDir, 0o700); err != nil {
		return nil, fmt.Errorf("ss.issue server: %w", err)
	}
	days, bits := d.profile("server", req.Days)
	keyPath := filepath.Join(clientsDir, name+".key")
	csrPath := filepath.Join(clientsDir, name+".csr")
	crtPath := filepath.Join(clientsDir, name+".crt")

	san := make([]string, 0, len(profile.SAN))
	for _, entry := range profile.SAN {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if net.ParseIP(entry) != nil {
			san = append(san, "IP:"+entry)
		} else {
			san = append(san, "DNS:"+entry)
		}
	}
	if len(san) == 0 {
		return nil, fmt.Errorf("ss.issue server: SAN 为空")
	}
	reqCmd := runner.Command{Argv: []string{
		"openssl", "req", "-new", "-newkey", fmt.Sprintf("rsa:%d", bits), "-nodes",
		"-keyout", keyPath, "-out", csrPath, "-subj", "/CN=" + name,
		"-addext", "subjectAltName=" + strings.Join(san, ","),
	}}
	if _, err := d.run.Run(ctx, reqCmd); err != nil {
		return nil, fmt.Errorf("ss.issue server req: %w", err)
	}
	eku := "serverAuth"
	if len(profile.EKU) > 0 {
		eku = strings.Join(profile.EKU, ",")
	}
	ext := "[neca_server]\n" +
		"basicConstraints = CA:FALSE\n" +
		"keyUsage = digitalSignature,keyEncipherment\n" +
		"extendedKeyUsage = " + eku + "\n" +
		"subjectAltName = " + strings.Join(san, ",") + "\n"
	extFile, err := os.CreateTemp(clientsDir, ".neca-server-*.ext")
	if err != nil {
		return nil, fmt.Errorf("ss.issue server ext: %w", err)
	}
	extPath := extFile.Name()
	if _, err := extFile.WriteString(ext); err != nil {
		_ = extFile.Close()
		_ = os.Remove(extPath)
		return nil, fmt.Errorf("ss.issue server ext: %w", err)
	}
	_ = extFile.Close()
	_ = os.Chmod(extPath, 0o600)
	signCmd := runner.Command{Argv: append([]string{
		"openssl", "ca", "-config", caConf, "-batch", "-notext",
		"-in", csrPath, "-out", crtPath, "-days", fmt.Sprintf("%d", days),
		"-extfile", extPath, "-extensions", "neca_server",
	}, d.passinArgs()...)}
	_, signErr := d.run.Run(ctx, signCmd)
	_ = os.Remove(extPath)
	if signErr != nil {
		_ = os.Remove(keyPath)
		_ = os.Remove(csrPath)
		_ = os.Remove(crtPath)
		return nil, fmt.Errorf("ss.issue server sign: %w", signErr)
	}
	_ = os.Remove(csrPath)
	if err := os.Chmod(keyPath, 0o600); err != nil {
		return nil, fmt.Errorf("ss.issue server chmod: %w", err)
	}
	serial, notAfter, err := readCert(crtPath)
	if err != nil {
		return nil, err
	}
	inst := d.instanceID()
	return &platform.IssueResult{
		Credential: credential.Credential{
			ID: credential.NewID(d.Platform(), inst, name), Platform: d.Platform(),
			InstanceID: inst, Name: name, Kind: credential.KindX509, Profile: "server",
			Serial: serial, Status: credential.StatusActive, NotAfter: notAfter,
		},
		Files: map[string]string{"key": keyPath, "cert": crtPath},
	}, nil
}
