// 本文件实现 v3 平台上下文 CLI（neca <platform> <cmd> 与交互 shell）。
package cli3

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/hyhdsl/neca/internal/app"
	"github.com/hyhdsl/neca/internal/ca"
	"github.com/hyhdsl/neca/internal/config"
	"github.com/hyhdsl/neca/internal/i18n"
	"github.com/hyhdsl/neca/internal/logconvert"
	"github.com/hyhdsl/neca/internal/platform"
	"github.com/hyhdsl/neca/internal/version"
)

// Run 是 v3 CLI 入口。
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	configDir, langFlag := "", ""
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] == "--config-dir" {
			if i+1 >= len(args) {
				fmt.Fprintf(stderr, "[ERR]  %s\n", i18n.T("cli3.config_dir_missing"))
				return 2
			}
			configDir = args[i+1]
			i++
			continue
		}
		if args[i] == "--lang" {
			if i+1 >= len(args) {
				fmt.Fprintf(stderr, "[ERR]  %s\n", i18n.T("cli3.lang_missing"))
				return 2
			}
			langFlag = args[i+1]
			i++
			continue
		}
		rest = append(rest, args[i])
	}
	if langFlag != "" {
		lang, err := i18n.Resolve(langFlag)
		if err != nil {
			fmt.Fprintf(stderr, "[ERR]  %s\n", i18n.T("cli3.error.language", langFlag, strings.Join(i18n.Languages(), " / ")))
			return 2
		}
		_ = i18n.SetLanguage(lang)
	} else if lang, err := i18n.ResolveWithConfig("", ""); err == nil {
		_ = i18n.SetLanguage(lang)
	}
	if len(rest) == 1 && (rest[0] == "help" || rest[0] == "-h" || rest[0] == "--help") {
		writeHelp(stdout)
		return 0
	}
	if len(rest) == 1 && (rest[0] == "--version" || rest[0] == "version") {
		fmt.Fprintln(stdout, version.Get().StringFor("neca"))
		return 0
	}
	if len(rest) > 0 && rest[0] == "web" {
		return dispatchWeb(rest[1:], configDir, stdin, stdout, stderr)
	}
	var vopt options
	if len(rest) > 0 {
		var vpos []string
		var verr error
		vpos, vopt, verr = parse(rest)
		if verr != nil {
			return usage(stderr, verr.Error(), vopt.json)
		}
		if err := validateFlags(vpos, vopt); err != nil {
			return usage(stderr, err.Error(), vopt.json)
		}
	}
	if len(rest) > 0 && rest[0] == "logs" {
		return dispatchLogs(rest[1:], configDir, stdin, stdout, stderr)
	}
	var a *app.App
	var err error
	switch {
	case len(rest) >= 2 && rest[0] == "backup" && rest[1] == "restore":
		a, err = app.OpenRestore(configDir)
	case len(rest) >= 3 && (rest[0] == "ss" || rest[0] == "op") && rest[1] == "ca" && rest[2] == "restore":
		a, err = app.OpenCA(configDir)
	case len(rest) >= 2 && rest[0] == "ca" && (rest[1] == "create" || rest[1] == "verify"):
		a, err = app.OpenCA(configDir)
	default:
		a, err = app.Open(configDir)
	}
	if err != nil {
		return fail(stderr, err, vopt.json)
	}
	defer func() { _ = a.Close() }()
	if langFlag == "" {
		if lang, err := i18n.ResolveWithConfig("", a.Language()); err == nil {
			_ = i18n.SetLanguage(lang)
		}
	}

	if len(rest) >= 3 && (rest[0] == "ss" || rest[0] == "op") && rest[1] == "ca" && rest[2] == "restore" {
		return dispatchPlatformCARestore(a, rest[0], rest[3:], stdout, stderr)
	}
	if len(rest) >= 2 && rest[0] == "ca" && (rest[1] == "create" || rest[1] == "verify") {
		return dispatchCA(a, rest[1:], stdout, stderr)
	}
	if len(rest) > 0 && rest[0] == "backup" {
		return dispatchBackup(a, rest[1:], stdout, stderr)
	}
	if len(rest) == 0 {
		fmt.Fprintln(stdout, i18n.T("cli3.banner"))
		fmt.Fprintln(stdout, i18n.T("cli3.usage"))
		fmt.Fprintf(stdout, "%s\n", i18n.T("cli3.platforms", strings.Join(a.Platforms(), ", ")))
		return 0
	}
	platformName := rest[0]
	if strings.Contains(platformName, "+") {
		parts, perr := splitCompositePlatforms(platformName)
		if perr != nil {
			return usage(stderr, perr.Error(), vopt.json)
		}
		for _, p := range parts {
			if _, ok := a.Driver(p); !ok {
				return usage(stderr, i18n.T("cli3.platform_missing", p), vopt.json)
			}
		}
		if len(rest) < 2 {
			return usage(stderr, i18n.T("cli3.need_subcommand", platformName, platformName), vopt.json)
		}
		return dispatchComposite(a, parts, rest[1:], stdout, stderr)
	}
	if _, ok := a.Driver(platformName); !ok {
		return usage(stderr, i18n.T("cli3.platform_missing", platformName), vopt.json)
	}
	if len(rest) == 1 {
		if f, ok := stdin.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
			return interactive(a, platformName, stdin, stdout, stderr)
		}
		return usage(stderr, i18n.T("cli3.need_subcommand", platformName, platformName), vopt.json)
	}
	return dispatch(a, platformName, rest[1:], stdout, stderr)
}

type compositeCredential struct {
	Platform string `json:"platform"`
	Name     string `json:"name"`
	Status   string `json:"status"`
	Serial   string `json:"serial"`
	Expires  string `json:"expires"`
}

type compositeStatus struct {
	Platform string   `json:"platform"`
	Layout   string   `json:"layout"`
	Healthy  bool     `json:"healthy"`
	Details  []string `json:"details,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

func splitCompositePlatforms(name string) ([]string, error) {
	parts := strings.Split(name, "+")
	if len(parts) < 2 {
		return nil, fmt.Errorf(i18n.T("cli3.composite_invalid"), name)
	}
	seen := make(map[string]bool, len(parts))
	for _, p := range parts {
		if p == "" || seen[p] {
			return nil, fmt.Errorf(i18n.T("cli3.composite_invalid"), name)
		}
		seen[p] = true
	}
	return parts, nil
}

func dispatchComposite(a *app.App, platforms []string, args []string, stdout, stderr io.Writer) int {
	pos, opt, err := parse(args)
	if err != nil {
		return usage(stderr, err.Error(), opt.json)
	}
	if len(pos) == 0 {
		return usage(stderr, i18n.T("cli3.composite_readonly"), opt.json)
	}
	ctx := context.Background()
	switch pos[0] {
	case "list":
		rows := make([]compositeCredential, 0)
		for _, p := range platforms {
			creds, err := a.List(ctx, p)
			if err != nil {
				return fail(stderr, err, opt.json)
			}
			for _, c := range creds {
				expires := ""
				if !c.NotAfter.IsZero() {
					expires = c.NotAfter.Format("2006-01-02")
				}
				rows = append(rows, compositeCredential{Platform: p, Name: c.Name, Status: string(c.Status), Serial: c.Serial, Expires: expires})
			}
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "command": "list", "platforms": platforms, "data": rows})
		}
		fmt.Fprintln(stdout, "PLATFORM\tNAME\tSTATUS\tSERIAL\tEXPIRES")
		for _, row := range rows {
			fmt.Fprintf(stdout, "%s\t%s\t%s\t%s\t%s\n", row.Platform, row.Name, row.Status, row.Serial, row.Expires)
		}
		return 0
	case "status":
		rows := make([]compositeStatus, 0, len(platforms))
		for _, p := range platforms {
			st, err := a.Status(ctx, p)
			if err != nil {
				return fail(stderr, err, opt.json)
			}
			rows = append(rows, compositeStatus{Platform: st.Platform, Layout: st.Layout, Healthy: st.Healthy, Details: st.Details, Warnings: st.Warnings})
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "command": "status", "platforms": platforms, "data": rows})
		}
		fmt.Fprintln(stdout, "PLATFORM\tLAYOUT\tHEALTHY")
		for _, row := range rows {
			fmt.Fprintf(stdout, "%s\t%s\t%v\n", row.Platform, row.Layout, row.Healthy)
		}
		return 0
	default:
		return usage(stderr, i18n.T("cli3.composite_readonly"), opt.json)
	}
}

func validateFlags(rest []string, opt options) error {
	allowed := map[string]bool{"json": true}
	add := func(names ...string) {
		for _, n := range names {
			allowed[n] = true
		}
	}
	if len(rest) == 0 {
		return nil
	}
	switch rest[0] {
	case "logs":
		add("file", "level", "since", "color")
		switch {
		case len(rest) >= 2 && rest[1] == "convert":
		case len(rest) >= 2 && rest[1] == "export":
			add("out", "force")
		default:
			add("follow", "from-start", "tail")
		}
		delete(allowed, "json")
	case "backup":
		if len(rest) < 2 {
			break
		}
		switch rest[1] {
		case "create":
			add("out")
		case "verify":
			add("file")
		case "restore":
			add("file", "out", "in-place", "yes", "dry-run")
		}
	case "ca":
		if len(rest) < 2 {
			break
		}
		switch rest[1] {
		case "create":
			add("out", "cn", "days", "key-bits", "dry-run", "yes", "passphrase-file")
		case "verify":
			add("dir")
		case "restore", "rotate":
			return fmt.Errorf("%s", i18n.T("cli3.ca_platform_hint"))
		}
	default:
		if len(rest) < 2 {
			break
		}
		switch rest[1] {
		case "issue":
			add("profile", "days", "server", "ca-generation")
		case "renew":
			add("profile", "days", "server")
		case "revoke":
			add("reason")
		case "import":
			add("cert", "key", "p12", "password-file", "name", "allow-expired", "dry-run")
		case "clients", "connections", "pools":
			add("sync")
		case "ca":
			if len(rest) < 3 {
				break
			}
			switch rest[2] {
			case "backup":
				add("dir")
			case "restore":
				add("file", "out", "dry-run")
			case "rotate":
				if len(rest) < 4 {
					break
				}
				switch rest[3] {
				case "prepare":
					add("new-dir", "yes")
				case "activate", "retire":
					add("generation", "yes")
				case "deploy":
					add("yes", "dry-run", "no-reload")
				case "trust", "clients":
					add("out")
				case "crl":
					add("generation")
				}
			}
		}
	}
	for name := range opt.seen {
		if !allowed[name] {
			return fmt.Errorf(i18n.T("cli3.flag_not_allowed"), name)
		}
	}
	return nil
}

func dispatchLogs(args []string, configDir string, stdin io.Reader, stdout, stderr io.Writer) int {
	pos, opt, err := parse(append([]string{"logs"}, args...))
	if err != nil {
		return usage(stderr, err.Error(), false)
	}
	convert := len(pos) > 1 && pos[1] == "convert"
	export := len(pos) > 1 && pos[1] == "export"
	if len(pos) > 1 && !convert && !export {
		return usage(stderr, i18n.T("cli3.usage.logs"), false)
	}
	usageText := i18n.T("cli3.usage.logs")
	if convert {
		usageText = i18n.T("cli3.usage.logs_convert")
	}
	if export {
		usageText = i18n.T("cli3.usage.logs_export")
	}
	if len(pos) > 2 {
		return usage(stderr, usageText, false)
	}
	file := opt.file
	if file == "" {
		global, err := config.LoadGlobalSecure(filepath.Join(config.ResolveDir(configDir), "neca.json"))
		if err != nil {
			return fail(stderr, err, false)
		}
		file = global.Audit.File
	}
	if file == "" {
		return fail(stderr, i18n.NewError("cli.logs_no_audit_file"), false)
	}
	level, err := logconvert.ParseLevel(opt.level)
	if err != nil {
		return usage(stderr, i18n.T("cli3.logs.level_invalid"), false)
	}
	var since time.Time
	if opt.since != "" {
		since, err = time.Parse(time.RFC3339Nano, opt.since)
		if err != nil {
			return usage(stderr, i18n.T("cli3.logs.since_invalid"), false)
		}
	}
	color, err := logColor(opt.color, stdout)
	if err != nil {
		return usage(stderr, i18n.T("cli3.logs.color_invalid"), false)
	}
	if export {
		color = false
	}
	opts := logconvert.Options{MinLevel: level, Since: since, Color: color, FromStart: opt.fromStart, Tail: opt.tail}
	if export {
		if opt.out == "" {
			return usage(stderr, i18n.T("cli3.logs.out_required"), false)
		}
		if !strings.HasSuffix(strings.ToLower(opt.out), ".log") {
			return usage(stderr, i18n.T("cli3.logs.out_ext"), false)
		}
		if file != "-" && samePath(file, opt.out) {
			return usage(stderr, i18n.T("cli3.logs.out_same"), false)
		}
		var reader io.Reader
		if file == "-" {
			reader = stdin
		} else {
			f, err := os.Open(file)
			if err != nil {
				return fail(stderr, i18n.WrapError("cli.logs_open_failed", []any{file}, err), false)
			}
			defer f.Close()
			reader = f
		}
		if _, err := logconvert.Export(reader, opt.out, stderr, opts, opt.force); err != nil {
			if errors.Is(err, logconvert.ErrOutputExists) {
				return fail(stderr, i18n.NewError("cli.logs_output_exists", opt.out), false)
			}
			return fail(stderr, i18n.WrapError("cli.logs_export_failed", []any{opt.out}, err), false)
		}
		return 0
	}
	if convert {
		var reader io.Reader
		if file == "-" {
			reader = stdin
		} else {
			f, err := os.Open(file)
			if err != nil {
				return fail(stderr, i18n.WrapError("cli.logs_open_failed", []any{file}, err), false)
			}
			defer f.Close()
			reader = f
		}
		if _, err := logconvert.Render(reader, stdout, stderr, opts); err != nil {
			return fail(stderr, err, false)
		}
		return 0
	}
	if file == "-" {
		return usage(stderr, usageText, false)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := logconvert.Follow(ctx, file, stdout, stderr, opts); err != nil {
		return fail(stderr, i18n.WrapError("cli.logs_follow_failed", nil, err), false)
	}
	return 0
}

func samePath(a, b string) bool {
	ap, err := filepath.Abs(a)
	if err != nil {
		return false
	}
	bp, err := filepath.Abs(b)
	if err != nil {
		return false
	}
	return ap == bp
}

func logColor(mode string, stdout io.Writer) (bool, error) {
	switch mode {
	case "", "auto":
		if os.Getenv("NO_COLOR") != "" {
			return false, nil
		}
		f, ok := stdout.(*os.File)
		return ok && term.IsTerminal(int(f.Fd())), nil
	case "always":
		return true, nil
	case "never":
		return false, nil
	default:
		return false, fmt.Errorf("invalid color: %s", mode)
	}
}

func dispatchPlatformCARestore(a *app.App, platformName string, args []string, stdout, stderr io.Writer) int {
	_, opt, err := parse(append([]string{"restore"}, args...))
	if err != nil {
		return usage(stderr, err.Error(), opt.json)
	}
	if opt.file == "" || opt.out == "" {
		return usage(stderr, i18n.T("cli3.usage.ca_restore"), opt.json)
	}
	res, err := a.RestoreCA(context.Background(), opt.file, platformName, opt.out, opt.dryRun)
	if err != nil {
		return fail(stderr, err, opt.json)
	}
	if opt.json {
		return emitJSON(stdout, map[string]any{"ok": true, "platform": platformName, "command": "ca restore", "data": res})
	}
	if res.DryRun {
		fmt.Fprintf(stdout, "DRY-RUN\t%s\t%s\n", res.Out, platformName)
		return 0
	}
	fmt.Fprintf(stdout, "CA\t%s\t%s\t%s\n", res.Subject, res.Fingerprint, res.NotAfter)
	fmt.Fprintf(stdout, "DIR\t%s\n", res.Out)
	return 0
}

func dispatchCARotate(a *app.App, platformName string, args []string, opt options, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return usage(stderr, i18n.T("cli3.usage.ca_rotate"), opt.json)
	}
	ctx := context.Background()
	switch args[0] {
	case "prepare":
		if opt.newDir == "" {
			return usage(stderr, i18n.T("cli3.usage.ca_rotate"), opt.json)
		}
		res, err := a.PrepareCARotation(ctx, platformName, opt.newDir, opt.yes)
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "command": "ca rotate prepare", "data": res})
		}
		for _, g := range res.Generations {
			fmt.Fprintf(stdout, "GEN\t%d\t%s\t%s\t%s\n", g.Generation, g.Status, g.Fingerprint, g.Subject)
		}
		return 0
	case "activate":
		if opt.generation == 0 {
			return usage(stderr, i18n.T("cli3.usage.ca_rotate"), opt.json)
		}
		gen, err := a.ActivateCAGeneration(ctx, platformName, opt.generation, opt.yes)
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "command": "ca rotate activate", "data": gen})
		}
		fmt.Fprintf(stdout, "ACTIVATED\t%d\t%s\t%s\n", gen.Generation, gen.Fingerprint, gen.Subject)
		return 0
	case "retire":
		if opt.generation == 0 {
			return usage(stderr, i18n.T("cli3.usage.ca_rotate"), opt.json)
		}
		gen, err := a.RetireCAGeneration(ctx, platformName, opt.generation, opt.yes)
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "command": "ca rotate retire", "data": gen})
		}
		fmt.Fprintf(stdout, "RETIRED\t%d\t%s\t%s\n", gen.Generation, gen.Fingerprint, gen.Subject)
		return 0
	case "deploy":
		res, err := a.DeployCATrust(ctx, platformName, opt.yes, opt.dryRun, opt.noReload)
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "command": "ca rotate deploy", "data": res})
		}
		if res.DryRun {
			fmt.Fprintf(stdout, "DRY-RUN\t%s\t%s\n", res.Bundle, res.CRLDir)
			for _, file := range res.Files {
				fmt.Fprintf(stdout, "FILE\t%s\n", file)
			}
			return 0
		}
		fmt.Fprintf(stdout, "DEPLOY\t%s\tbackup=%s\treloaded=%v\n", res.Bundle, res.Backup, res.Reloaded)
		for _, file := range res.Files {
			fmt.Fprintf(stdout, "FILE\t%s\n", file)
		}
		return 0
	case "clients":
		if opt.out == "" {
			return usage(stderr, i18n.T("cli3.usage.ca_rotate"), opt.json)
		}
		res, err := a.ExportCAClients(ctx, platformName, opt.out)
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "command": "ca rotate clients", "data": res})
		}
		fmt.Fprintf(stdout, "CLIENTS\t%s\t%d\n", res.Path, res.Clients)
		for _, file := range res.Files {
			fmt.Fprintf(stdout, "FILE\t%s\n", file)
		}
		return 0
	case "trust":
		if opt.out == "" {
			return usage(stderr, i18n.T("cli3.usage.ca_rotate"), opt.json)
		}
		bundle, err := a.ExportCATrustBundle(ctx, platformName, opt.out)
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "command": "ca rotate trust", "data": bundle})
		}
		fmt.Fprintf(stdout, "TRUST\t%s\t%d\n", bundle.Path, len(bundle.Entries))
		for _, entry := range bundle.Entries {
			fmt.Fprintf(stdout, "GEN\t%d\t%s\t%s\n", entry.Generation, entry.Status, entry.Fingerprint)
		}
		return 0
	case "status":
		gens, err := a.CARotationStatus(ctx, platformName)
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "command": "ca rotate status", "data": gens})
		}
		for _, g := range gens {
			fmt.Fprintf(stdout, "GEN\t%d\t%s\t%s\t%s\n", g.Generation, g.Status, g.Fingerprint, g.Subject)
		}
		return 0
	case "crl":
		if opt.generation == 0 {
			return usage(stderr, i18n.T("cli3.usage.ca_rotate"), opt.json)
		}
		path, err := a.GenerateCARotationCRL(ctx, platformName, opt.generation)
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "command": "ca rotate crl", "data": map[string]string{"path": path}})
		}
		fmt.Fprintf(stdout, "CRL\t%s\n", path)
		return 0
	default:
		return usage(stderr, i18n.T("cli3.usage.ca_rotate"), opt.json)
	}
}

func readPassphraseFile(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, i18n.WrapError("ca.create.passphrase_read", nil, err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		return nil, i18n.NewError("ca.create.passphrase_permissions", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, i18n.WrapError("ca.create.passphrase_read", nil, err)
	}
	data = []byte(strings.TrimRight(string(data), "\r\n"))
	if len(data) == 0 {
		return nil, i18n.NewError("ca.create.passphrase_empty")
	}
	return data, nil
}

func dispatchCA(a *app.App, args []string, stdout, stderr io.Writer) int {
	pos, opt, err := parse(args)
	if err != nil {
		return usage(stderr, err.Error(), opt.json)
	}
	ctx := context.Background()
	switch pos[0] {
	case "create":
		if opt.out == "" {
			return usage(stderr, i18n.T("cli3.usage.ca_create"), opt.json)
		}
		var passphrase []byte
		if opt.passphraseFile != "" {
			passphrase, err = readPassphraseFile(opt.passphraseFile)
			if err != nil {
				return fail(stderr, err, opt.json)
			}
		}
		res, err := a.CreateCA(ctx, ca.CreateRequest{
			Dir: opt.out, CommonName: opt.cn, Days: opt.days, KeyBits: opt.keyBits,
			DryRun: opt.dryRun, Yes: opt.yes, Passphrase: passphrase,
		})
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "command": "ca create", "data": res})
		}
		if res.DryRun {
			fmt.Fprintf(stdout, "DRY-RUN\t%s\n", res.Dir)
			return 0
		}
		fmt.Fprintf(stdout, "CA\t%s\t%s\t%s\n", res.Subject, res.Fingerprint, res.NotAfter.Format(time.RFC3339))
		fmt.Fprintf(stdout, "DIR\t%s\n", res.Dir)
		return 0
	case "verify":
		if opt.dir == "" {
			return usage(stderr, i18n.T("cli3.usage.ca_verify"), opt.json)
		}
		c, err := a.VerifyCA(ctx, opt.dir)
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "command": "ca verify", "data": c})
		}
		fmt.Fprintf(stdout, "CA\t%s\t%s\t%s\n", c.Subject, c.Fingerprint, c.NotAfter.Format(time.RFC3339))
		return 0
	default:
		return usage(stderr, i18n.T("cli3.usage.ca_create"), opt.json)
	}
}

func dispatchBackup(a *app.App, args []string, stdout, stderr io.Writer) int {
	pos, opt, err := parse(args)
	if err != nil {
		return usage(stderr, err.Error(), opt.json)
	}
	ctx := context.Background()
	switch pos[0] {
	case "create":
		path, err := a.CreateBackup(ctx, opt.out)
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "command": "backup create", "data": map[string]string{"path": path}})
		}
		fmt.Fprintf(stdout, "BACKUP\t%s\n", path)
		return 0
	case "verify":
		if opt.file == "" {
			return usage(stderr, i18n.T("cli3.usage.backup"), opt.json)
		}
		n, err := a.VerifyBackup(opt.file)
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "command": "backup verify", "data": map[string]int{"files": n}})
		}
		fmt.Fprintf(stdout, "VERIFY\t%d\n", n)
		return 0
	case "restore":
		if opt.file == "" {
			return usage(stderr, i18n.T("cli3.usage.backup"), opt.json)
		}
		res, err := a.RestoreBackup(ctx, opt.file, opt.out, opt.inPlace, opt.yes, opt.dryRun)
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "command": "backup restore", "data": res})
		}
		if opt.dryRun {
			names := make([]string, 0, len(res.Targets))
			for name := range res.Targets {
				names = append(names, name)
			}
			sort.Strings(names)
			fmt.Fprintf(stdout, "DRY-RUN\t%d\n", res.Count)
			for _, name := range names {
				fmt.Fprintf(stdout, "TARGET\t%s\t%s\n", name, res.Targets[name])
			}
			return 0
		}
		if res.InPlace {
			fmt.Fprintf(stdout, "RESTORED\t%d\tpre=%s\n", res.Count, res.Backup)
			return 0
		}
		fmt.Fprintf(stdout, "RESTORE\t%s\t%d\n", res.Out, res.Count)
		return 0
	default:
		return usage(stderr, i18n.T("cli3.usage.backup"), opt.json)
	}
}

func interactive(a *app.App, platformName string, stdin io.Reader, stdout, stderr io.Writer) int {
	scanner := bufio.NewScanner(stdin)
	prompt := "neca/" + platformName + "> "
	for {
		fmt.Fprint(stdout, prompt)
		if !scanner.Scan() {
			fmt.Fprintln(stdout)
			return 0
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if fields[0] == "exit" || fields[0] == "quit" {
			return 0
		}
		_ = dispatch(a, platformName, fields, stdout, stderr)
	}
}

func dispatch(a *app.App, platformName string, args []string, stdout, stderr io.Writer) int {
	pos, opt, err := parse(args)
	if err != nil {
		return usage(stderr, err.Error(), opt.json)
	}
	ctx := context.Background()
	switch pos[0] {
	case "help":
		writeHelp(stdout)
		return 0
	case "list":
		creds, err := a.List(ctx, platformName)
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "platform": platformName, "command": "list", "data": creds})
		}
		fmt.Fprintln(stdout, "NAME\tSTATUS\tSERIAL\tEXPIRES")
		for _, c := range creds {
			expires := ""
			if !c.NotAfter.IsZero() {
				expires = c.NotAfter.Format("2006-01-02")
			}
			fmt.Fprintf(stdout, "%s\t%s\t%s\t%s\n", c.Name, c.Status, c.Serial, expires)
		}
		return 0
	case "show":
		if len(pos) < 2 {
			return usage(stderr, i18n.T("cli3.usage.show"), opt.json)
		}
		c, err := a.Show(ctx, platformName, pos[1])
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "platform": platformName, "command": "show", "data": c})
		}
		fmt.Fprintf(stdout, "%s\t%s\t%s\t%s\n", c.Name, c.Status, c.Serial, c.NotAfter.Format("2006-01-02"))
		return 0
	case "issue":
		if len(pos) < 2 {
			return usage(stderr, i18n.T("cli3.usage.issue"), opt.json)
		}
		lock, err := a.AcquireWriteLock(ctx)
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		defer lock.Close()
		req := platform.IssueRequest{Name: pos[1], Profile: opt.profile, Days: opt.days, Server: opt.server}
		var res *platform.IssueResult
		if opt.caGeneration > 0 {
			res, err = a.IssueCARotation(ctx, platformName, opt.caGeneration, req)
		} else {
			res, err = a.Issue(ctx, platformName, req)
		}
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "platform": platformName, "command": "issue", "data": res})
		}
		fmt.Fprintf(stdout, "ISSUED\t%s\t%s\n", res.Credential.Name, res.Credential.Serial)
		for kind, path := range res.Files {
			fmt.Fprintf(stdout, "%s\t%s\n", kind, path)
		}
		return 0
	case "revoke":
		if len(pos) < 2 {
			return usage(stderr, i18n.T("cli3.usage.revoke"), opt.json)
		}
		lock, err := a.AcquireWriteLock(ctx)
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		defer lock.Close()
		if err := a.Revoke(ctx, platformName, platform.CredentialRef{Name: pos[1]}, opt.reason); err != nil {
			return fail(stderr, err, opt.json)
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "platform": platformName, "command": "revoke"})
		}
		fmt.Fprintf(stdout, "REVOKED\t%s\n", pos[1])
		return 0
	case "import":
		if (opt.certFile == "" || opt.keyFile == "") && opt.p12File == "" {
			return usage(stderr, i18n.T("cli3.usage.import"), opt.json)
		}
		res, err := a.Import(ctx, platformName, app.ImportRequest{
			CertFile: opt.certFile, KeyFile: opt.keyFile, P12File: opt.p12File,
			PasswordFile: opt.passwordFile, Name: opt.name, AllowExpired: opt.allowExpired, DryRun: opt.dryRun,
		})
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "platform": platformName, "command": "import", "data": res})
		}
		if res.DryRun {
			fmt.Fprintf(stdout, "DRY-RUN\t%s\t%s\n", res.Credential.Name, res.Credential.Serial)
		} else {
			fmt.Fprintf(stdout, "IMPORTED\t%s\t%s\n", res.Credential.Name, res.Credential.Serial)
		}
		for kind, path := range res.Files {
			fmt.Fprintf(stdout, "%s\t%s\n", kind, path)
		}
		return 0
	case "ca":
		if len(pos) < 2 {
			return usage(stderr, i18n.T("cli3.usage.ca"), opt.json)
		}
		switch pos[1] {
		case "adopt":
			adopted, err := a.AdoptCA(ctx, platformName)
			if err != nil {
				return fail(stderr, err, opt.json)
			}
			if opt.json {
				return emitJSON(stdout, map[string]any{"ok": true, "platform": platformName, "command": "ca adopt", "data": adopted})
			}
			fmt.Fprintf(stdout, "CA\t%s\t%s\t%s\n", adopted.Subject, adopted.Fingerprint, adopted.NotAfter.Format(time.RFC3339))
			return 0
		case "status":
			info, err := a.CAStatus(ctx, platformName)
			if err != nil {
				return fail(stderr, err, opt.json)
			}
			if opt.json {
				return emitJSON(stdout, map[string]any{"ok": true, "platform": platformName, "command": "ca status", "data": info})
			}
			fmt.Fprintf(stdout, "CA\t%s\t%s\t%s\n", info.Subject, info.Fingerprint, info.NotAfter.Format(time.RFC3339))
			fmt.Fprintf(stdout, "ADOPTED\t%s\n", info.AdoptedAt.Format(time.RFC3339))
			if info.CRLPath != "" {
				fmt.Fprintf(stdout, "CRL\t%s\t%s\n", info.CRLPath, info.CRLNextUpdate.Format("2006-01-02"))
			}
			return 0
		case "backup":
			path, err := a.BackupCA(ctx, platformName, opt.dir)
			if err != nil {
				return fail(stderr, err, opt.json)
			}
			if opt.json {
				return emitJSON(stdout, map[string]any{"ok": true, "platform": platformName, "command": "ca backup", "data": map[string]string{"path": path}})
			}
			fmt.Fprintf(stdout, "BACKUP\t%s\n", path)
			return 0
		case "crl":
			if len(pos) < 3 || pos[2] != "refresh" {
				return usage(stderr, i18n.T("cli3.usage.ca"), opt.json)
			}
			path, err := a.RefreshCRL(ctx, platformName)
			if err != nil {
				return fail(stderr, err, opt.json)
			}
			if opt.json {
				return emitJSON(stdout, map[string]any{"ok": true, "platform": platformName, "command": "ca crl refresh", "data": map[string]string{"path": path}})
			}
			fmt.Fprintf(stdout, "CRL\t%s\n", path)
			return 0
		case "rotate":
			if len(pos) < 3 {
				return usage(stderr, i18n.T("cli3.usage.ca_rotate"), opt.json)
			}
			return dispatchCARotate(a, platformName, pos[2:], opt, stdout, stderr)
		default:
			return usage(stderr, i18n.T("cli3.usage.ca"), opt.json)
		}
	case "renew":
		if len(pos) < 2 {
			return usage(stderr, i18n.T("cli3.usage.renew"), opt.json)
		}
		lock, err := a.AcquireWriteLock(ctx)
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		defer lock.Close()
		res, err := a.Renew(ctx, platformName, pos[1], platform.IssueRequest{Profile: opt.profile, Days: opt.days, Server: opt.server})
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "platform": platformName, "command": "renew", "data": res})
		}
		fmt.Fprintf(stdout, "RENEWED\t%s\t%s\told=%s\n", res.Credential.Name, res.Credential.Serial, pos[1])
		for kind, path := range res.Files {
			fmt.Fprintf(stdout, "%s\t%s\n", kind, path)
		}
		return 0
	case "clients":
		if opt.sync {
			if _, err := a.SyncClients(ctx, platformName); err != nil {
				return fail(stderr, err, opt.json)
			}
		}
		rows, err := a.Clients(ctx, platformName)
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "platform": platformName, "command": "clients", "data": rows})
		}
		fmt.Fprintln(stdout, "INSTANCE\tCN\tVIRTUAL_IP\tRX\tTX")
		for _, c := range rows {
			fmt.Fprintf(stdout, "%s\t%s\t%s\t%d\t%d\n", c.InstanceID, c.CN, c.VirtualIP, c.BytesRx, c.BytesTx)
		}
		return 0
	case "connections":
		if opt.sync {
			if _, err := a.SyncConnections(ctx, platformName); err != nil {
				return fail(stderr, err, opt.json)
			}
		}
		rows, err := a.Connections(ctx, platformName)
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "platform": platformName, "command": "connections", "data": rows})
		}
		fmt.Fprintln(stdout, "INSTANCE\tNAME\tLOCAL_TS\tREMOTE_TS\tPOOL")
		for _, c := range rows {
			fmt.Fprintf(stdout, "%s\t%s\t%s\t%s\t%s\n", c.InstanceID, c.Name, c.LocalTS, c.RemoteTS, c.PoolRef)
		}
		return 0
	case "pools":
		if opt.sync {
			if _, err := a.SyncPools(ctx, platformName); err != nil {
				return fail(stderr, err, opt.json)
			}
		}
		rows, err := a.Pools(ctx, platformName)
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "platform": platformName, "command": "pools", "data": rows})
		}
		fmt.Fprintln(stdout, "INSTANCE\tNAME\tCIDR")
		for _, p := range rows {
			fmt.Fprintf(stdout, "%s\t%s\t%s\n", p.InstanceID, p.Name, p.CIDR)
		}
		return 0
	case "crls":
		rows, err := a.CRLs(ctx)
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "platform": platformName, "command": "crls", "data": rows})
		}
		fmt.Fprintln(stdout, "ISSUER\tPATH\tNEXT_UPDATE")
		for _, c := range rows {
			fmt.Fprintf(stdout, "%s\t%s\t%s\n", c.Issuer, c.Path, c.NextUpdate.Format("2006-01-02"))
		}
		return 0
	case "status":
		st, err := a.Status(ctx, platformName)
		if err != nil {
			return fail(stderr, err, opt.json)
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "platform": platformName, "command": "status", "data": st})
		}
		fmt.Fprintf(stdout, "platform=%s layout=%s healthy=%v\n", st.Platform, st.Layout, st.Healthy)
		for _, d := range st.Details {
			fmt.Fprintf(stdout, "  %s\n", d)
		}
		return 0
	case "reload":
		if err := a.Reload(ctx, platformName); err != nil {
			return fail(stderr, err, opt.json)
		}
		if opt.json {
			return emitJSON(stdout, map[string]any{"ok": true, "platform": platformName, "command": "reload"})
		}
		fmt.Fprintln(stdout, "RELOADED")
		return 0
	default:
		return usage(stderr, i18n.T("cli3.unknown_command", pos[0]), opt.json)
	}
}

type options struct {
	json           bool
	profile        string
	days           int
	reason         string
	server         bool
	sync           bool
	dir            string
	out            string
	file           string
	inPlace        bool
	yes            bool
	dryRun         bool
	certFile       string
	cn             string
	keyBits        int
	keyFile        string
	p12File        string
	passwordFile   string
	name           string
	allowExpired   bool
	passphraseFile string
	newDir         string
	generation     int
	caGeneration   int
	noReload       bool
	follow         bool
	fromStart      bool
	tail           int
	force          bool
	level          string
	since          string
	color          string
	seen           map[string]bool
}

func parse(args []string) ([]string, options, error) {
	var opt options
	opt.seen = map[string]bool{}
	opt.tail = 50
	pos := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if strings.HasPrefix(args[i], "-") {
			name := strings.TrimLeft(args[i], "-")
			if name == "y" {
				name = "yes"
			}
			if name != "" {
				opt.seen[name] = true
			}
		}
		switch args[i] {
		case "--json":
			opt.json = true
		case "--server":
			opt.server = true
		case "--sync":
			opt.sync = true
		case "--in-place":
			opt.inPlace = true
		case "--yes", "-y":
			opt.yes = true
		case "--dry-run":
			opt.dryRun = true
		case "--no-reload":
			opt.noReload = true
		case "--allow-expired":
			opt.allowExpired = true
		case "--passphrase-file":
			if i+1 >= len(args) {
				return nil, opt, fmt.Errorf(i18n.T("cli3.flag_missing"), "--passphrase-file")
			}
			opt.passphraseFile = args[i+1]
			i++
		case "--new-dir":
			if i+1 >= len(args) {
				return nil, opt, fmt.Errorf(i18n.T("cli3.flag_missing"), "--new-dir")
			}
			opt.newDir = args[i+1]
			i++
		case "--generation":
			if i+1 >= len(args) {
				return nil, opt, fmt.Errorf(i18n.T("cli3.flag_missing"), "--generation")
			}
			g, err := strconv.Atoi(args[i+1])
			if err != nil || g <= 0 {
				return nil, opt, fmt.Errorf(i18n.T("cli3.flag_missing"), "--generation")
			}
			opt.generation = g
			i++
		case "--follow":
			opt.follow = true
		case "--from-start":
			opt.fromStart = true
		case "--force":
			opt.force = true
		case "--tail":
			if i+1 >= len(args) {
				return nil, opt, fmt.Errorf(i18n.T("cli3.flag_missing"), "--tail")
			}
			n, err := strconv.Atoi(args[i+1])
			if err != nil || n < 0 {
				return nil, opt, fmt.Errorf("%s", i18n.T("cli3.logs.tail_invalid"))
			}
			opt.tail = n
			i++
		case "--level":
			if i+1 >= len(args) {
				return nil, opt, fmt.Errorf(i18n.T("cli3.flag_missing"), "--level")
			}
			opt.level = args[i+1]
			i++
		case "--since":
			if i+1 >= len(args) {
				return nil, opt, fmt.Errorf(i18n.T("cli3.flag_missing"), "--since")
			}
			opt.since = args[i+1]
			i++
		case "--color":
			if i+1 >= len(args) {
				return nil, opt, fmt.Errorf(i18n.T("cli3.flag_missing"), "--color")
			}
			opt.color = args[i+1]
			i++
		case "--ca-generation":
			if i+1 >= len(args) {
				return nil, opt, fmt.Errorf(i18n.T("cli3.flag_missing"), "--ca-generation")
			}
			g, err := strconv.Atoi(args[i+1])
			if err != nil || g <= 0 {
				return nil, opt, fmt.Errorf(i18n.T("cli3.flag_missing"), "--ca-generation")
			}
			opt.caGeneration = g
			i++
		case "--cn":
			if i+1 >= len(args) {
				return nil, opt, fmt.Errorf(i18n.T("cli3.flag_missing"), "--cn")
			}
			opt.cn = args[i+1]
			i++
		case "--key-bits":
			if i+1 >= len(args) {
				return nil, opt, fmt.Errorf(i18n.T("cli3.flag_missing"), "--key-bits")
			}
			bits, err := strconv.Atoi(args[i+1])
			if err != nil {
				return nil, opt, fmt.Errorf(i18n.T("cli3.flag_missing"), "--key-bits")
			}
			opt.keyBits = bits
			i++
		case "--cert":
			if i+1 >= len(args) {
				return nil, opt, fmt.Errorf(i18n.T("cli3.flag_missing"), "--cert")
			}
			opt.certFile = args[i+1]
			i++
		case "--key":
			if i+1 >= len(args) {
				return nil, opt, fmt.Errorf(i18n.T("cli3.flag_missing"), "--key")
			}
			opt.keyFile = args[i+1]
			i++
		case "--p12":
			if i+1 >= len(args) {
				return nil, opt, fmt.Errorf(i18n.T("cli3.flag_missing"), "--p12")
			}
			opt.p12File = args[i+1]
			i++
		case "--password-file":
			if i+1 >= len(args) {
				return nil, opt, fmt.Errorf(i18n.T("cli3.flag_missing"), "--password-file")
			}
			opt.passwordFile = args[i+1]
			i++
		case "--name":
			if i+1 >= len(args) {
				return nil, opt, fmt.Errorf(i18n.T("cli3.flag_missing"), "--name")
			}
			opt.name = args[i+1]
			i++
		case "--dir":
			if i+1 >= len(args) {
				return nil, opt, fmt.Errorf("%s", i18n.T("cli3.dir_missing"))
			}
			opt.dir = args[i+1]
			i++
		case "--out":
			if i+1 >= len(args) {
				return nil, opt, fmt.Errorf("%s", i18n.T("cli3.out_missing"))
			}
			opt.out = args[i+1]
			i++
		case "--file":
			if i+1 >= len(args) {
				return nil, opt, fmt.Errorf("%s", i18n.T("cli3.file_missing"))
			}
			opt.file = args[i+1]
			i++
		case "--profile":
			if i+1 >= len(args) {
				return nil, opt, fmt.Errorf("%s", i18n.T("cli3.profile_missing"))
			}
			opt.profile = args[i+1]
			i++
		case "--days":
			if i+1 >= len(args) {
				return nil, opt, fmt.Errorf("%s", i18n.T("cli3.days_missing"))
			}
			days, err := strconv.Atoi(args[i+1])
			if err != nil {
				return nil, opt, fmt.Errorf("%s", i18n.T("cli3.days_invalid"))
			}
			opt.days = days
			i++
		case "--reason":
			if i+1 >= len(args) {
				return nil, opt, fmt.Errorf("%s", i18n.T("cli3.reason_missing"))
			}
			opt.reason = args[i+1]
			i++
		default:
			pos = append(pos, args[i])
		}
	}
	if len(pos) == 0 {
		return nil, opt, fmt.Errorf("%s", i18n.T("cli3.missing_command"))
	}
	return pos, opt, nil
}

func emitJSON(w io.Writer, value any) int {
	_ = json.NewEncoder(w).Encode(value)
	return 0
}

func fail(stderr io.Writer, err error, jsonMode bool) int {
	if jsonMode {
		_ = json.NewEncoder(stderr).Encode(map[string]any{
			"ok":    false,
			"error": map[string]string{"code": i18n.Code(err), "message": i18n.Message(err)},
		})
		return 4
	}
	fmt.Fprintf(stderr, "[ERR]  %s\n", i18n.Message(err))
	return 4
}

func usage(stderr io.Writer, text string, jsonMode bool) int {
	if jsonMode {
		_ = json.NewEncoder(stderr).Encode(map[string]any{
			"ok":    false,
			"error": map[string]string{"code": "cli.usage", "message": text},
		})
		return 2
	}
	fmt.Fprintf(stderr, "[ERR]  %s\n", text)
	return 2
}

func writeHelp(w io.Writer) {
	fmt.Fprintln(w, i18n.T("cli3.help"))
}
