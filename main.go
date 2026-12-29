// codable : le client en ligne de commande de la plateforme Codable.
package main

import (
	"os"

	"codable-cli/internal/cmd"
)

func main() { os.Exit(cmd.Execute()) }
