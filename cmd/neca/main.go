// Command neca 是 v3 CLI 入口。
package main

import (
	"os"

	"github.com/hyhdsl/neca/internal/cli3"
)

func main() {
	os.Exit(cli3.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
