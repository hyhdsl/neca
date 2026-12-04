// 本文件实现 necat 的环境诊断服务，复用 CLI doctor 的检查项。
package tui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/hyhdsl/neca/internal/core"
	"github.com/hyhdsl/neca/internal/helper"
)

// DoctorCheck 是一项诊断结果；Status 为 OK/WARN/FAIL。
type DoctorCheck struct {
	Name   string
	Status string
	Detail string
}

// DoctorReport 是诊断结果集合；任一 FAIL 时 OK 为 false。
type DoctorReport struct {
	Checks []DoctorCheck
	OK     bool
}

func (s *coreService) Doctor(ctx context.Context) (*DoctorReport, error) {
	cfg, err := core.LoadConfigReadOnly()
	if err != nil {
		return nil, err
	}
	checks := []DoctorCheck{{Name: "config", Status: "OK", Detail: cfg.ConfigFile}}
	addFile := func(name, path string) {
		info, statErr := os.Stat(path)
		if statErr != nil {
			checks = append(checks, DoctorCheck{Name: name, Status: "FAIL", Detail: path + ": " + statErr.Error()})
			return
		}
		checks = append(checks, DoctorCheck{Name: name, Status: "OK", Detail: fmt.Sprintf("%s (%s)", path, info.Mode().Perm())})
	}
	addFile("caCert", cfg.CACert)
	addFile("caKey", cfg.CAKey)
	addFile("index", cfg.IndexFile)
	addFile("crl", cfg.CRLFile)
	if webErr := cfg.Web.Validate(); webErr != nil {
		checks = append(checks, DoctorCheck{Name: "webConfig", Status: "FAIL", Detail: webErr.Error()})
	} else {
		checks = append(checks, DoctorCheck{Name: "webConfig", Status: "OK", Detail: cfg.Web.Listen})
	}
	if _, lookErr := exec.LookPath(cfg.DockerBin); lookErr != nil {
		checks = append(checks, DoctorCheck{Name: "docker", Status: "WARN", Detail: cfg.DockerBin + " not found: " + lookErr.Error()})
	} else {
		checks = append(checks, DoctorCheck{Name: "docker", Status: "OK", Detail: cfg.DockerBin})
	}
	if _, auditErr := os.Stat(cfg.AuditFile); auditErr != nil && !os.IsNotExist(auditErr) {
		checks = append(checks, DoctorCheck{Name: "audit", Status: "FAIL", Detail: auditErr.Error()})
	} else {
		checks = append(checks, DoctorCheck{Name: "audit", Status: "OK", Detail: cfg.AuditFile})
	}
	if txnErr := core.PendingImportTransaction(cfg); txnErr != nil {
		checks = append(checks, DoctorCheck{Name: "importTxn", Status: "FAIL", Detail: txnErr.Error()})
	} else {
		checks = append(checks, DoctorCheck{Name: "importTxn", Status: "OK", Detail: "none"})
	}
	helperCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	status, helperErr := helper.NewClient(helperSocketPath()).Status(helperCtx)
	if helperErr != nil {
		checks = append(checks, DoctorCheck{Name: "helper", Status: "WARN", Detail: helperErr.Error()})
	} else {
		checks = append(checks, DoctorCheck{Name: "helper", Status: "OK", Detail: status.Version})
	}
	report := &DoctorReport{Checks: checks, OK: true}
	for _, check := range checks {
		if check.Status == "FAIL" {
			report.OK = false
		}
	}
	return report, nil
}
