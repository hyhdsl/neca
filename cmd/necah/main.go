// 本文件是 neca root helper 的入口；只监听 Unix socket，只提供只读方法。
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/hyhdsl/neca/internal/app"
	"github.com/hyhdsl/neca/internal/necah"
)

func main() {
	configDir := flag.String("config-dir", "/etc/neca", "neca config directory")
	configPath := flag.String("config", "", "necah.json path")
	flag.Parse()
	if *configPath == "" {
		*configPath = filepath.Join(*configDir, "necah.json")
	}
	cfg, err := necah.LoadConfig(*configPath)
	if err != nil {
		log.Printf("necah config: %v", err)
		os.Exit(1)
	}
	core, err := app.Open(cfg.CoreConfigDir)
	if err != nil {
		log.Printf("necah core unavailable: %v", err)
		os.Exit(1)
	}
	defer core.Close()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := necah.NewServerWithWrite(cfg, necah.AppService{App: core}, necah.AppWriteService{App: core, Enabled: cfg.WriteMode}).Serve(ctx); err != nil {
		log.Printf("necah: %v", err)
		os.Exit(1)
	}
}
