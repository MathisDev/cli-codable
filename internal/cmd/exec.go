package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"codable-cli/internal/api"
)

// shellJoin rend la commande à passer à /bin/sh -c : un seul argument est pris tel
// quel (« ls | wc -l »), plusieurs sont protégés un par un.
func shellJoin(a []string) string {
	if len(a) == 1 {
		return a[0]
	}
	quoted := make([]string, len(a))
	for i, s := range a {
		quoted[i] = "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	}
	return strings.Join(quoted, " ")
}

func execCmd() *cobra.Command {
	return &cobra.Command{
		Use: "exec <env> <composant> -- <commande>", Short: "Lance une commande dans un composant",
		Long: "Lance une commande dans un pod du composant et rend sa sortie et son code de sortie.\n" +
			"Non interactif, pour des commandes courtes : la sortie arrive à la fin.",
		Example: "  codable exec prod web -- ls -la /app\n  codable exec prod web -- \"ls /app | wc -l\"",
		Args: func(c *cobra.Command, a []string) error {
			if c.ArgsLenAtDash() != 2 || len(a) < 3 {
				return fmt.Errorf("arguments attendus : %s", c.UseLine())
			}
			return nil
		},
		RunE: func(c *cobra.Command, a []string) error {
			cl, ns, err := openEnv(c.Context(), a[0])
			if err != nil {
				return err
			}
			var list []struct {
				Name      string `json:"name"`
				Component string `json:"component"`
				Ready     string `json:"ready"`
			}
			if err := cl.Do(c.Context(), "GET", api.Path("namespaces", ns, "pods"), nil, &list); err != nil {
				return err
			}
			pod := ""
			for _, p := range list {
				ready, total, _ := strings.Cut(p.Ready, "/")
				if p.Component == a[1] && ready == total && ready != "0" && ready != "" {
					pod = p.Name
					break
				}
			}
			if pod == "" {
				return fmt.Errorf("aucun pod prêt pour %s dans %s : voir `codable status`", a[1], ns)
			}
			var res struct {
				Stdout   string `json:"stdout"`
				Stderr   string `json:"stderr"`
				ExitCode int    `json:"exitCode"`
			}
			if err := cl.Do(c.Context(), "POST", api.Path("namespaces", ns, "pods", pod, "exec"), map[string]string{"command": shellJoin(a[2:])}, &res); err != nil {
				return err
			}
			fmt.Fprint(c.OutOrStdout(), res.Stdout)
			fmt.Fprint(c.ErrOrStderr(), res.Stderr)
			if res.ExitCode != 0 {
				return &exitError{res.ExitCode}
			}
			return nil
		},
	}
}

func apiCmd() *cobra.Command {
	c := &cobra.Command{Use: "api <méthode> <chemin>", Short: "Appelle une route de l'API", Args: args(2, 2),
		Long:    "Appelle une route de l'API avec votre token et affiche la réponse. « codable api GET /man/routes »\ndonne la liste des routes.",
		Example: "  codable api GET /namespaces\n  codable api PATCH /namespaces/ns-acme-prod/size -d '{\"size\":\"s\"}'"}
	data := c.Flags().StringP("data", "d", "", "corps JSON, @fichier, ou - pour l'entrée standard")
	c.RunE = func(c *cobra.Command, a []string) error {
		method := strings.ToUpper(a[0])
		switch method {
		case "GET", "POST", "PUT", "PATCH", "DELETE":
		default:
			return fmt.Errorf("méthode inconnue : %s", a[0])
		}
		path := a[1]
		if rest, ok := strings.CutPrefix(path, "/api/v1"); ok && strings.HasPrefix(rest, "/") {
			path = rest
		}
		if u, err := url.Parse(path); err != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(path, "/") {
			return errors.New("chemin invalide : attendu une route comme /namespaces")
		}
		var body []byte
		if c.Flags().Changed("data") {
			var err error
			switch {
			case *data == "-":
				body, err = io.ReadAll(c.InOrStdin())
			case strings.HasPrefix(*data, "@"):
				body, err = os.ReadFile((*data)[1:])
			default:
				body = []byte(*data)
			}
			if err != nil {
				return err
			}
			if !json.Valid(body) {
				return errors.New("le corps n'est pas du JSON valide")
			}
		}
		cl, err := newClient()
		if err != nil {
			return err
		}
		status, res, err := cl.Raw(c.Context(), method, path, body)
		if err != nil {
			return err
		}
		out := c.OutOrStdout()
		if _, err := out.Write(res); err != nil {
			return err
		}
		if len(res) > 0 && isTerminal(out) {
			fmt.Fprintln(out)
		}
		if status < 200 || status > 299 {
			return api.ErrorFrom(status, res)
		}
		return nil
	}
	return c
}
