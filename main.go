package main

import (
	"os"

	"mlxpress/internal/cli"
)

const version = "0.2.0"

func main() {
	cli.Run(os.Args[1:], version)
}
