package cmd

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"codable-cli/internal/api"
	"codable-cli/internal/config"
)

func loginCmd() *cobra.Command {
	return &cobra.Command{
		Use: "login", Short: "Enregistre votre token d'accès", Args: args(0, 0),
		Long: "Enregistre votre token d'accès, à copier dans la Console : Paramètres > Token d'accès.\n" +
			"Il est vérifié puis rangé dans le trousseau du système.",
		Example: "  codable login\n  codable login < fichier-du-token",
		RunE: func(c *cobra.Command, _ []string) error {
			base, err := apiURL()
			if err != nil {
				return err
			}
			token, err := readSecret(c, "Token d'accès (Console > Paramètres, saisie masquée) : ")
			if err != nil {
				return err
			}
			token = strings.TrimSpace(token)
			if !strings.HasPrefix(token, "sk_") || strings.ContainsAny(token, " \t\r\n") {
				return errors.New("ce n'est pas un token d'accès : il commence par sk_")
			}
			var m me
			if err := api.New(base, token, Version).Do(c.Context(), "GET", "/me", nil, &m); err != nil {
				var e *api.Error
				if errors.As(err, &e) && e.Status == 401 {
					return errors.New("token refusé : copiez-le de nouveau depuis la Console")
				}
				return err
			}
			where, err := config.Save(base, token)
			if err != nil {
				return err
			}
			fmt.Fprintf(c.ErrOrStderr(), "Connecté : %s\nToken enregistré dans %s\n", clean(m.Email), where)
			if os.Getenv("CODABLE_TOKEN") != "" {
				fmt.Fprintln(c.ErrOrStderr(), "Attention : CODABLE_TOKEN est définie et reste prioritaire.")
			}
			return nil
		},
	}
}

func logoutCmd() *cobra.Command {
	return &cobra.Command{
		Use: "logout", Short: "Efface le token de ce poste", Args: args(0, 0),
		Long: "Efface le token de ce poste. Il reste valable ailleurs : pour le révoquer, régénérez-le dans la Console.",
		RunE: func(c *cobra.Command, _ []string) error {
			base, err := apiURL()
			if err != nil {
				return err
			}
			if err := config.Delete(base); err != nil {
				return err
			}
			fmt.Fprintln(c.ErrOrStderr(), "Token effacé de ce poste.")
			return nil
		},
	}
}

func whoamiCmd() *cobra.Command {
	c := &cobra.Command{Use: "whoami", Short: "Affiche le compte connecté", Args: args(0, 0)}
	asJSON := jsonFlag(c)
	c.RunE = func(c *cobra.Command, _ []string) error {
		cl, err := newClient()
		if err != nil {
			return err
		}
		var m me
		if err := cl.Do(c.Context(), "GET", "/me", nil, &m); err != nil {
			return err
		}
		if *asJSON {
			return printJSON(c.OutOrStdout(), m)
		}
		fmt.Fprintf(c.OutOrStdout(), "%s (compte %s, offre %s)\n", clean(m.Email), clean(m.Slug), clean(m.Tier))
		return nil
	}
	return c
}
