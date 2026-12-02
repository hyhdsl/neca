// 本文件启动 neca reload broker；配置来自 root 环境文件或显式 flag。
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/hyhdsl/neca/internal/reload"
	"github.com/hyhdsl/neca/internal/version"
)

func main() {
	socket := flag.String("socket", envString("NECA_RELOADD_SOCKET", reload.DefaultSocket), "Unix socket 路径")
	dockerBin := flag.String("docker-bin", envString("NECA_RELOADD_DOCKER", "docker"), "docker 可执行文件")
	container := flag.String("container", envString("NECA_RELOADD_CONTAINER", ""), "VPN 容器名（必填）")
	auditPath := flag.String("audit", envString("NECA_RELOADD_AUDIT", "/var/log/neca/reload-audit.jsonl"), "root 专属审计日志")
	allowUID := flag.Uint("allow-uid", envUint("NECA_RELOADD_ALLOW_UID", 0), "允许调用 broker 的对端 UID")
	cooldown := flag.Duration("cooldown", envDuration("NECA_RELOADD_COOLDOWN", time.Second), "两次重载的最小间隔")
	timeout := flag.Duration("timeout", envDuration("NECA_RELOADD_TIMEOUT", 60*time.Second), "固定命令超时")
	showVersion := flag.Bool("version", false, "显示版本后退出")
	flag.Parse()

	if *showVersion {
		fmt.Println(version.Get().StringFor("neca-reloadd"))
		return
	}
	if *container == "" {
		fmt.Fprintln(os.Stderr, "缺少 -container 或 NECA_RELOADD_CONTAINER")
		os.Exit(2)
	}
	server, err := reload.NewServer(reload.ServerConfig{
		Socket:     *socket,
		DockerBin:  *dockerBin,
		Container:  *container,
		AuditPath:  *auditPath,
		AllowedUID: uint32(*allowUID),
		Cooldown:   *cooldown,
		Timeout:    *timeout,
	})
	if err != nil {
		log.Fatalf("初始化 reload broker: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := server.Serve(ctx); err != nil {
		log.Fatalf("reload broker: %v", err)
	}
}

func envString(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envUint(key string, fallback uint) uint {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseUint(value, 10, 32)
	if err != nil {
		log.Fatalf("%s 不是合法 UID: %q", key, value)
	}
	return uint(parsed)
}

func envDuration(key string, fallback time.Duration) time.Duration {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		log.Fatalf("%s 不是合法时长: %q", key, value)
	}
	return parsed
}
