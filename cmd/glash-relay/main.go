package main

import (
	"os"

	"github.com/gangz1o/clash4docker/internal/relay"
)

func main() {
	os.Exit(relay.RunServerCLI(os.Args[1:]))
}
