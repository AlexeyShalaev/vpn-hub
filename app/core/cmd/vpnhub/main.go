// The command line of the VPN Hub app, see core/cli.
package main

import (
	"os"

	"github.com/AlexeyShalaev/vpn-hub/app/core/cli"
)

var version = "dev" // set by the build scripts

func main() { os.Exit(cli.Run(os.Args[1:], version, cli.Terminal())) }
