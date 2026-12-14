package main

import (
	"context"
	"os"

	"github.com/andreac998/Git-SySpec/internal/cli"
)

func main() {
	app := cli.NewApp(os.Stdout, os.Stderr, "")
	code := app.Run(context.Background(), os.Args[1:])
	os.Exit(code)
}
