// 本文件是 Web 面板的薄入口。
// 认证、会话和静态资源由 internal/webpanel 负责；默认只监听回环地址。
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/hyhdsl/neca/internal/webpanel"
)

func main() {
	addr := os.Getenv("NECA_WEB_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8088"
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           webpanel.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("neca webpanel listening on %s", addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
