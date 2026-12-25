package main

import (
	"os"

	"mlxpress/internal/cli"
)

const version = "1.0.0"

func main() {
	cli.Run(os.Args[1:], version)
}
