// Command unslop checks text a host model wrote against the source it was
// written from. See "unslop --help".
package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/ALIBRAGIMOV/unslop/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := cli.Run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
