package main

import (
	"context"
	"os"

	"aiusage/internal/interfaces/cli"
)

func main() {
	_ = cli.Run(context.Background(), os.Args[1:])
}
