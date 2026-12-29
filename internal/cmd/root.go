// Package cmd contient les commandes du CLI.
package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"codable-cli/internal/api"
	"codable-cli/internal/config"
)

// Version est posée à la compilation (scripts/build.sh).
var Version = "dev"

// exitError porte le code de sortie d'une commande distante.
type exitError struct{ code int }

func (e *exitError) Error() string { return fmt.Sprintf("code de sortie %d", e.code) }

func Execute() int {
	return run(newRoot(), os.Stderr)
}

func run(root *cobra.Command, stderr io.Writer) int {
	err := root.Execute()
	if err == nil {
		return 0
	}
	var ee *exitError
	if errors.As(err, &ee) {
		return ee.code
	}
	fmt.Fprintln(stderr, "Erreur :", clean(err.Error()))
	return 1
}

const usageTemplate = `Utilisation :
  {{if .HasAvailableSubCommands}}{{.CommandPath}} <commande>{{else}}{{.UseLine}}{{end}}{{if .HasExample}}

Exemples :
{{.Example}}{{end}}{{if .HasAvailableSubCommands}}

Commandes :{{range .Commands}}{{if .IsAvailableCommand}}
  {{rpad .Name .NamePadding}} {{.Short}}{{end}}{{end}}{{end}}{{if .HasAvailableLocalFlags}}

Options :
{{.LocalFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasAvailableSubCommands}}

« {{.CommandPath}} <commande> --help » détaille une commande.{{end}}
`

func newRoot() *cobra.Command {
	root := &cobra.Command{
		Use:           "codable",
		Short:         "Pilote vos environnements Codable depuis le terminal",
		Long:          "Pilote vos environnements Codable depuis le terminal.\n\nPour commencer : codable login",
		Version:       Version,
		SilenceErrors: true,
		SilenceUsage:  true,
		Args:          noSubcommand,
		RunE:          func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	root.SetVersionTemplate("codable {{.Version}}\n")
	root.SetUsageTemplate(usageTemplate)
	root.PersistentFlags().BoolP("help", "h", false, "affiche l'aide")
	root.Flags().BoolP("version", "v", false, "affiche la version")
	root.SetFlagErrorFunc(func(c *cobra.Command, err error) error {
		return fmt.Errorf("%w\nVoir : %s --help", err, c.CommandPath())
	})
	root.CompletionOptions.DisableDefaultCmd = true
	root.SetHelpCommand(&cobra.Command{
		Use: "help [commande]", Short: "Affiche l'aide d'une commande",
		RunE: func(c *cobra.Command, a []string) error {
			target, _, err := c.Root().Find(a)
			if err != nil || target == nil {
				return fmt.Errorf("commande inconnue : %s", strings.Join(a, " "))
			}
			return target.Help()
		},
	})
	root.AddCommand(loginCmd(), logoutCmd(), whoamiCmd(), envsCmd(), statusCmd(), logsCmd(),
		pipelinesCmd(), restartCmd(), imagesCmd(), rollbackCmd(), stopCmd(), startCmd(),
		secretsCmd(), execCmd(), apiCmd(), versionCmd(), completionCmd())
	return root
}

func noSubcommand(c *cobra.Command, a []string) error {
	if len(a) > 0 {
		return fmt.Errorf("commande inconnue : %s\nVoir : %s --help", a[0], c.CommandPath())
	}
	return nil
}

// args vérifie le nombre d'arguments, avec un message qui montre la forme attendue.
func args(min, max int) cobra.PositionalArgs {
	return func(c *cobra.Command, a []string) error {
		if len(a) < min || len(a) > max {
			return fmt.Errorf("arguments attendus : %s", c.UseLine())
		}
		return nil
	}
}

func apiURL() (string, error) { return api.NormalizeURL(os.Getenv("CODABLE_API_URL")) }

func newClient() (*api.Client, error) {
	base, err := apiURL()
	if err != nil {
		return nil, err
	}
	token, err := config.Load(base)
	if err != nil {
		return nil, err
	}
	return api.New(base, token, Version), nil
}

type me struct {
	Email string `json:"email"`
	Slug  string `json:"slug"`
	Tier  string `json:"tier"`
}

// openEnv ouvre le client et rend le nom complet de l'environnement : « prod » et
// « ns-<compte>-prod » désignent le même.
func openEnv(ctx context.Context, name string) (*api.Client, string, error) {
	c, err := newClient()
	if err != nil {
		return nil, "", err
	}
	var m me
	if err := c.Do(ctx, "GET", "/me", nil, &m); err != nil {
		return nil, "", err
	}
	full := "ns-" + m.Slug + "-"
	if !strings.HasPrefix(name, full) {
		name = full + name
	}
	return c, name, nil
}

func versionCmd() *cobra.Command {
	return &cobra.Command{Use: "version", Short: "Affiche la version", Args: args(0, 0),
		Run: func(c *cobra.Command, _ []string) { fmt.Fprintln(c.OutOrStdout(), "codable", Version) }}
}

func completionCmd() *cobra.Command {
	return &cobra.Command{
		Use: "completion <bash|zsh|fish|powershell>", Short: "Génère la complétion pour votre shell", Args: args(1, 1),
		Example: "  source <(codable completion zsh)",
		RunE: func(c *cobra.Command, a []string) error {
			out, root := c.OutOrStdout(), c.Root()
			switch a[0] {
			case "bash":
				return root.GenBashCompletionV2(out, true)
			case "zsh":
				return root.GenZshCompletion(out)
			case "fish":
				return root.GenFishCompletion(out, true)
			case "powershell":
				return root.GenPowerShellCompletionWithDesc(out)
			}
			return fmt.Errorf("shell inconnu : %s", a[0])
		},
	}
}
