package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"codable-cli/internal/api"
)

type secret struct {
	Name      string    `json:"name"`
	Version   int       `json:"version"`
	ManagedBy string    `json:"managedBy"`
	UpdatedAt time.Time `json:"updatedAt"`
	UsedBy    []struct {
		Component      string `json:"component"`
		EnvName        string `json:"envName"`
		PendingRestart bool   `json:"pendingRestart"`
	} `json:"usedBy"`
}

func jsonLine(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func listSecrets(c *cobra.Command, cl *api.Client, ns string) ([]secret, error) {
	var res struct {
		Secrets []secret `json:"secrets"`
	}
	err := cl.Do(c.Context(), "GET", api.Path("namespaces", ns, "secrets"), nil, &res)
	return res.Secrets, err
}

func secretsCmd() *cobra.Command {
	c := &cobra.Command{Use: "secrets", Short: "Gère les secrets d'un environnement", Args: noSubcommand,
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() }}
	c.AddCommand(secretsListCmd(), secretsSetCmd(), secretsGetCmd(), secretsRmCmd())
	return c
}

func secretsListCmd() *cobra.Command {
	c := &cobra.Command{Use: "list <env>", Aliases: []string{"ls"}, Short: "Liste les secrets, sans leur valeur", Args: args(1, 1)}
	asJSON := jsonFlag(c)
	c.RunE = func(c *cobra.Command, a []string) error {
		cl, ns, err := openEnv(c.Context(), a[0])
		if err != nil {
			return err
		}
		list, err := listSecrets(c, cl, ns)
		if err != nil {
			return err
		}
		if *asJSON {
			return printJSON(c.OutOrStdout(), list)
		}
		if len(list) == 0 {
			fmt.Fprintln(c.ErrOrStderr(), "Aucun secret.")
			return nil
		}
		rows := [][]string{}
		for _, s := range list {
			used := []string{}
			for _, u := range s.UsedBy {
				t := u.Component
				if u.PendingRestart {
					t += " (redémarrage en attente)"
				}
				used = append(used, t)
			}
			rows = append(rows, []string{s.Name, strconv.Itoa(s.Version), date(s.UpdatedAt), strings.Join(used, ", ")})
		}
		table(c.OutOrStdout(), []string{"SECRET", "VERSION", "MODIFIÉ", "UTILISÉ PAR"}, rows)
		return nil
	}
	return c
}

func secretsSetCmd() *cobra.Command {
	c := &cobra.Command{Use: "set <env> <nom>", Short: "Crée un secret ou change sa valeur", Args: args(2, 2),
		Long:    "Crée un secret ou change sa valeur. La valeur est demandée sans être affichée, ou lue sur\nl'entrée standard : jamais en argument, elle resterait dans l'historique du shell.",
		Example: "  codable secrets set prod STRIPE_KEY\n  codable secrets set prod CERT < cert.pem"}
	restart := c.Flags().Bool("restart", false, "redémarre les composants qui utilisent ce secret")
	c.RunE = func(c *cobra.Command, a []string) error {
		cl, ns, err := openEnv(c.Context(), a[0])
		if err != nil {
			return err
		}
		list, err := listSecrets(c, cl, ns)
		if err != nil {
			return err
		}
		value, err := readSecret(c, "Valeur de "+a[1]+" (saisie masquée) : ")
		if err != nil {
			return err
		}
		if value == "" {
			return errors.New("valeur vide")
		}
		for _, s := range list {
			if s.Name != a[1] {
				continue
			}
			if err := cl.Do(c.Context(), "PATCH", api.Path("namespaces", ns, "secrets", a[1]), map[string]any{"value": value, "restart": *restart}, nil); err != nil {
				return err
			}
			fmt.Fprintf(c.ErrOrStderr(), "Secret %s mis à jour.\n", a[1])
			if len(s.UsedBy) > 0 && !*restart {
				fmt.Fprintln(c.ErrOrStderr(), "Les composants qui l'utilisent gardent l'ancienne valeur jusqu'à leur redémarrage.")
			}
			return nil
		}
		if err := cl.Do(c.Context(), "POST", api.Path("namespaces", ns, "secrets"), map[string]string{"name": a[1], "value": value}, nil); err != nil {
			return err
		}
		fmt.Fprintf(c.ErrOrStderr(), "Secret %s créé.\n", a[1])
		return nil
	}
	return c
}

func secretsGetCmd() *cobra.Command {
	return &cobra.Command{Use: "get <env> <nom>", Short: "Affiche la valeur d'un secret", Args: args(2, 2),
		RunE: func(c *cobra.Command, a []string) error {
			cl, ns, err := openEnv(c.Context(), a[0])
			if err != nil {
				return err
			}
			var res struct {
				Value string `json:"value"`
			}
			if err := cl.Do(c.Context(), "POST", api.Path("namespaces", ns, "secrets", a[1], "reveal"), nil, &res); err != nil {
				return err
			}
			// Valeur exacte dans un tube ou un fichier ; retour à la ligne au terminal.
			fmt.Fprint(c.OutOrStdout(), res.Value)
			if isTerminal(c.OutOrStdout()) {
				fmt.Fprintln(c.OutOrStdout())
			}
			return nil
		}}
}

func secretsRmCmd() *cobra.Command {
	c := &cobra.Command{Use: "rm <env> <nom>", Short: "Supprime un secret", Args: args(2, 2)}
	yes := yesFlag(c)
	c.RunE = func(c *cobra.Command, a []string) error {
		cl, ns, err := openEnv(c.Context(), a[0])
		if err != nil {
			return err
		}
		if err := confirm(c, *yes, "Supprimer le secret "+a[1]+" de "+ns+" ?"); err != nil {
			return err
		}
		if err := cl.Do(c.Context(), "DELETE", api.Path("namespaces", ns, "secrets", a[1]), nil, nil); err != nil {
			return err
		}
		fmt.Fprintf(c.ErrOrStderr(), "Secret %s supprimé.\n", a[1])
		return nil
	}
	return c
}
