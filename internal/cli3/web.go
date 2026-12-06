// 本文件实现 neca web 管理命令；认证服务本身由 neca-web 运行。
// 所有密码只从 stdin 读取，不接受命令行明文参数。
package cli3

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/hyhdsl/neca/internal/webauth"
)

func dispatchWeb(args []string, configDir string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		writeWebHelp(stdout)
		return 0
	}
	switch args[0] {
	case "password":
		return dispatchWebPassword(args[1:], configDir, stdin, stdout, stderr)
	case "config":
		return dispatchWebConfig(args[1:], configDir, stdout, stderr)
	case "rootpath":
		return dispatchWebRootPath(args[1:], configDir, stdout, stderr)
	case "auth":
		return dispatchWebAuth(args[1:], configDir, stdout, stderr)
	case "passkey":
		return dispatchWebPasskey(args[1:], configDir, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "[ERR]  unknown web command: %s\n", args[0])
		writeWebHelp(stderr)
		return 2
	}
}

func dispatchWebPassword(args []string, configDir string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "set" {
		fmt.Fprintln(stderr, "[ERR]  usage: neca web password set [--state-dir DIR]")
		return 2
	}
	fs := flag.NewFlagSet("web password set", flag.ContinueOnError)
	fs.SetOutput(stderr)
	stateDir := fs.String("state-dir", "", "Web state directory")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	path, err := webauth.DBPath(configDir, *stateDir)
	if err != nil {
		fmt.Fprintf(stderr, "[ERR]  %v\n", err)
		return 1
	}
	password, err := readWebPassword(stdin, stdout)
	if err != nil {
		fmt.Fprintf(stderr, "[ERR]  %v\n", err)
		return 1
	}
	store, err := webauth.Open(path)
	if err != nil {
		fmt.Fprintf(stderr, "[ERR]  %v\n", err)
		return 1
	}
	defer func() { _ = store.Close() }()
	if err := store.SetPassword("admin", password); err != nil {
		fmt.Fprintf(stderr, "[ERR]  %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "[OK]  admin password set; database=%s\n", path)
	return 0
}

func readWebPassword(stdin io.Reader, stdout io.Writer) (string, error) {
	if f, ok := stdin.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		fmt.Fprint(stdout, "New admin password: ")
		first, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(stdout)
		if err != nil {
			return "", err
		}
		fmt.Fprint(stdout, "Confirm admin password: ")
		second, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(stdout)
		if err != nil {
			return "", err
		}
		if string(first) != string(second) {
			return "", errors.New("passwords do not match")
		}
		return string(first), nil
	}
	scanner := bufio.NewScanner(stdin)
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return "", err
		}
		return "", errors.New("password is required on stdin")
	}
	password := strings.TrimRight(scanner.Text(), "\r\n")
	if password == "" {
		return "", errors.New("password is empty")
	}
	return password, nil
}

func dispatchWebConfig(args []string, configDir string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "check" {
		fmt.Fprintln(stderr, "[ERR]  usage: neca web config check")
		return 2
	}
	cfg, err := webauth.LoadConfig(configDir)
	if err != nil {
		if errors.Is(err, webauth.ErrConfigMissing) {
			fmt.Fprintln(stderr, "[MISSING]  web.json")
			return 1
		}
		fmt.Fprintf(stderr, "[ERR]  %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "[OK]  web.json schema=%d listen=%s baseURL=%s authDB=%s\n", cfg.SchemaVersion, cfg.Listen, cfg.BaseURL, cfg.AuthDB)
	return 0
}

func dispatchWebRootPath(args []string, configDir string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "[ERR]  usage: neca web rootpath list|add|remove")
		return 2
	}
	switch args[0] {
	case "list":
		path := rootPathFile(configDir)
		cfg, err := webauth.LoadRootPaths(path)
		if err != nil {
			fmt.Fprintf(stderr, "[ERR]  %v\n", err)
			return 1
		}
		for _, root := range cfg.Roots {
			ro := "write"
			if root.ReadOnly {
				ro = "read-only"
			}
			fmt.Fprintf(stdout, "%s\t%s\t%s\n", root.ID, root.Path, ro)
		}
		return 0
	case "add":
		fs := flag.NewFlagSet("web rootpath add", flag.ContinueOnError)
		fs.SetOutput(stderr)
		id := fs.String("id", "", "root id")
		path := fs.String("path", "", "absolute root path")
		readOnly := fs.Bool("read-only", true, "read-only root")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		file := rootPathFile(configDir)
		cfg, err := webauth.LoadRootPaths(file)
		if err != nil {
			fmt.Fprintf(stderr, "[ERR]  %v\n", err)
			return 1
		}
		if err := cfg.Add(webauth.RootPath{ID: *id, Path: *path, ReadOnly: *readOnly}); err != nil {
			fmt.Fprintf(stderr, "[ERR]  %v\n", err)
			return 1
		}
		if err := webauth.SaveRootPaths(file, cfg); err != nil {
			fmt.Fprintf(stderr, "[ERR]  %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "[OK]  root %s added\n", *id)
		return 0
	case "remove":
		fs := flag.NewFlagSet("web rootpath remove", flag.ContinueOnError)
		fs.SetOutput(stderr)
		id := fs.String("id", "", "root id")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		file := rootPathFile(configDir)
		cfg, err := webauth.LoadRootPaths(file)
		if err != nil {
			fmt.Fprintf(stderr, "[ERR]  %v\n", err)
			return 1
		}
		if !cfg.Remove(*id) {
			fmt.Fprintf(stderr, "[ERR]  root %q not found\n", *id)
			return 1
		}
		if err := webauth.SaveRootPaths(file, cfg); err != nil {
			fmt.Fprintf(stderr, "[ERR]  %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "[OK]  root %s removed\n", *id)
		return 0
	default:
		fmt.Fprintln(stderr, "[ERR]  usage: neca web rootpath list|add|remove")
		return 2
	}
}

func dispatchWebAuth(args []string, configDir string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "mode" {
		fmt.Fprintln(stderr, "[ERR]  usage: neca web auth mode --mode password|password-passkey|passkey-only")
		return 2
	}
	fs := flag.NewFlagSet("web auth mode", flag.ContinueOnError)
	fs.SetOutput(stderr)
	mode := fs.String("mode", "", "auth mode")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	store, err := openWebStore(configDir, "")
	if err != nil {
		fmt.Fprintf(stderr, "[ERR]  %v\n", err)
		return 1
	}
	defer func() { _ = store.Close() }()
	if err := store.SetAuthMode(*mode); err != nil {
		fmt.Fprintf(stderr, "[ERR]  %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "[OK]  auth mode=%s\n", *mode)
	return 0
}

func dispatchWebPasskey(args []string, configDir string, stdout, stderr io.Writer) int {
	if len(args) == 0 || (args[0] != "list" && args[0] != "remove") {
		fmt.Fprintln(stderr, "[ERR]  usage: neca web passkey list|remove --id ID")
		return 2
	}
	store, err := openWebStore(configDir, "")
	if err != nil {
		fmt.Fprintf(stderr, "[ERR]  %v\n", err)
		return 1
	}
	defer func() { _ = store.Close() }()
	if args[0] == "list" {
		items, err := store.ListPasskeys()
		if err != nil {
			fmt.Fprintf(stderr, "[ERR]  %v\n", err)
			return 1
		}
		for _, p := range items {
			fmt.Fprintf(stdout, "%s\t%s\t%s\n", p.ID, p.Label, p.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"))
		}
		return 0
	}
	fs := flag.NewFlagSet("web passkey remove", flag.ContinueOnError)
	fs.SetOutput(stderr)
	id := fs.String("id", "", "passkey id")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if err := store.RemovePasskey(*id); err != nil {
		fmt.Fprintf(stderr, "[ERR]  %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "[OK]  passkey %s removed\n", *id)
	return 0
}

func openWebStore(configDir, stateDir string) (*webauth.Store, error) {
	path, err := webauth.DBPath(configDir, stateDir)
	if err != nil {
		return nil, err
	}
	return webauth.Open(path)
}

func rootPathFile(configDir string) string {
	if cfg, err := webauth.LoadConfig(configDir); err == nil && cfg.RootPathFile != "" {
		return cfg.RootPathFile
	}
	return configDir + string(os.PathSeparator) + webauth.RootPathName
}

func writeWebHelp(w io.Writer) {
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  neca web password set [--state-dir DIR]")
	fmt.Fprintln(w, "  neca web config check")
	fmt.Fprintln(w, "  neca web rootpath list|add|remove")
	fmt.Fprintln(w, "  neca web auth mode --mode password|password-passkey|passkey-only")
	fmt.Fprintln(w, "  neca web passkey list|remove --id ID")
	fmt.Fprintln(w, "Passwords are read from stdin; no password is accepted as a flag.")
}
