package cmd

import (
	"fmt"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"codable-cli/internal/api"
)

type component struct {
	Name         string `json:"name"`
	Type         string `json:"type"`
	Image        string `json:"image,omitempty"`
	Status       string `json:"status"`
	StatusReason string `json:"statusReason,omitempty"`
	PodsReady    int    `json:"podsReady"`
	PodsTotal    int    `json:"podsTotal"`
	URL          string `json:"url,omitempty"`
}

type environment struct {
	Name       string      `json:"name"`
	Status     string      `json:"status"`
	StopReason string      `json:"stopReason,omitempty"`
	Size       string      `json:"size"`
	PodsReady  int         `json:"podsReady"`
	PodsTotal  int         `json:"podsTotal"`
	Parent     string      `json:"parent,omitempty"`
	Components []component `json:"components"`
}

func pods(ready, total int) string { return fmt.Sprintf("%d/%d", ready, total) }

func envsCmd() *cobra.Command {
	c := &cobra.Command{Use: "envs", Aliases: []string{"ls"}, Short: "Liste vos environnements", Args: args(0, 0)}
	asJSON := jsonFlag(c)
	c.RunE = func(c *cobra.Command, _ []string) error {
		cl, err := newClient()
		if err != nil {
			return err
		}
		var envs []environment
		if err := cl.Do(c.Context(), "GET", "/namespaces?summary=true", nil, &envs); err != nil {
			return err
		}
		if *asJSON {
			return printJSON(c.OutOrStdout(), envs)
		}
		if len(envs) == 0 {
			fmt.Fprintln(c.ErrOrStderr(), "Aucun environnement.")
			return nil
		}
		rows := [][]string{}
		for _, e := range envs {
			rows = append(rows, []string{e.Name, e.Status, e.Size, pods(e.PodsReady, e.PodsTotal), strconv.Itoa(len(e.Components))})
		}
		table(c.OutOrStdout(), []string{"ENVIRONNEMENT", "ÉTAT", "TAILLE", "PODS", "COMPOSANTS"}, rows)
		return nil
	}
	return c
}

func statusCmd() *cobra.Command {
	c := &cobra.Command{Use: "status <env>", Short: "Montre l'état d'un environnement et de ses composants", Args: args(1, 1),
		Example: "  codable status prod"}
	asJSON := jsonFlag(c)
	c.RunE = func(c *cobra.Command, a []string) error {
		cl, ns, err := openEnv(c.Context(), a[0])
		if err != nil {
			return err
		}
		var e environment
		if err := cl.Do(c.Context(), "GET", api.Path("namespaces", ns), nil, &e); err != nil {
			return err
		}
		if *asJSON {
			return printJSON(c.OutOrStdout(), e)
		}
		fmt.Fprintf(c.OutOrStdout(), "%s : %s, taille %s\n\n", clean(e.Name), clean(e.Status), clean(e.Size))
		rows := [][]string{}
		for _, k := range e.Components {
			state := k.Status
			if k.StatusReason != "" {
				state += " (" + k.StatusReason + ")"
			}
			rows = append(rows, []string{k.Name, k.Type, state, pods(k.PodsReady, k.PodsTotal), k.URL})
		}
		table(c.OutOrStdout(), []string{"COMPOSANT", "TYPE", "ÉTAT", "PODS", "ADRESSE"}, rows)
		return nil
	}
	return c
}

func restartCmd() *cobra.Command {
	return &cobra.Command{Use: "restart <env> <composant>", Short: "Redémarre un composant", Args: args(2, 2),
		RunE: func(c *cobra.Command, a []string) error {
			cl, ns, err := openEnv(c.Context(), a[0])
			if err != nil {
				return err
			}
			if err := cl.Do(c.Context(), "POST", api.Path("namespaces", ns, "components", a[1], "restart"), nil, nil); err != nil {
				return err
			}
			fmt.Fprintf(c.ErrOrStderr(), "Redémarrage de %s demandé.\n", a[1])
			return nil
		}}
}

func stopCmd() *cobra.Command {
	c := &cobra.Command{Use: "stop <env>", Short: "Arrête un environnement", Args: args(1, 1)}
	yes := yesFlag(c)
	c.RunE = func(c *cobra.Command, a []string) error {
		cl, ns, err := openEnv(c.Context(), a[0])
		if err != nil {
			return err
		}
		if err := confirm(c, *yes, "Arrêter "+ns+" ? Ses composants ne répondront plus."); err != nil {
			return err
		}
		if err := cl.Do(c.Context(), "POST", api.Path("namespaces", ns, "stop"), nil, nil); err != nil {
			return err
		}
		fmt.Fprintf(c.ErrOrStderr(), "Arrêt de %s demandé.\n", ns)
		return nil
	}
	return c
}

func startCmd() *cobra.Command {
	return &cobra.Command{Use: "start <env>", Short: "Démarre un environnement arrêté", Args: args(1, 1),
		RunE: func(c *cobra.Command, a []string) error {
			cl, ns, err := openEnv(c.Context(), a[0])
			if err != nil {
				return err
			}
			if err := cl.Do(c.Context(), "POST", api.Path("namespaces", ns, "start"), nil, nil); err != nil {
				return err
			}
			fmt.Fprintf(c.ErrOrStderr(), "Démarrage de %s demandé.\n", ns)
			return nil
		}}
}

type image struct {
	Revision  int       `json:"revision"`
	Image     string    `json:"image"`
	Source    string    `json:"source"`
	CreatedAt time.Time `json:"createdAt"`
	Current   bool      `json:"current"`
}

func imagesCmd() *cobra.Command {
	c := &cobra.Command{Use: "images <env> <composant>", Short: "Liste les images déjà déployées d'un composant", Args: args(2, 2)}
	asJSON := jsonFlag(c)
	c.RunE = func(c *cobra.Command, a []string) error {
		cl, ns, err := openEnv(c.Context(), a[0])
		if err != nil {
			return err
		}
		var images []image
		if err := cl.Do(c.Context(), "GET", api.Path("namespaces", ns, "components", a[1], "images"), nil, &images); err != nil {
			return err
		}
		if *asJSON {
			return printJSON(c.OutOrStdout(), images)
		}
		rows := [][]string{}
		for _, i := range images {
			current := ""
			if i.Current {
				current = "en place"
			}
			rows = append(rows, []string{strconv.Itoa(i.Revision), date(i.CreatedAt), i.Source, current, i.Image})
		}
		table(c.OutOrStdout(), []string{"RÉVISION", "DATE", "ORIGINE", "ACTUELLE", "IMAGE"}, rows)
		return nil
	}
	return c
}

func rollbackCmd() *cobra.Command {
	c := &cobra.Command{Use: "rollback <env> <composant> <révision>", Short: "Remet une image précédente", Args: args(3, 3),
		Long: "Remet une image précédente. Seule l'image change. « codable images » donne les révisions."}
	yes := yesFlag(c)
	c.RunE = func(c *cobra.Command, a []string) error {
		rev, err := strconv.Atoi(a[2])
		if err != nil || rev < 1 {
			return fmt.Errorf("révision invalide : %s", a[2])
		}
		cl, ns, err := openEnv(c.Context(), a[0])
		if err != nil {
			return err
		}
		if err := confirm(c, *yes, fmt.Sprintf("Remettre la révision %d de %s dans %s ?", rev, a[1], ns)); err != nil {
			return err
		}
		if err := cl.Do(c.Context(), "POST", api.Path("namespaces", ns, "components", a[1], "rollback"), map[string]int{"revision": rev}, nil); err != nil {
			return err
		}
		fmt.Fprintf(c.ErrOrStderr(), "Retour à la révision %d demandé.\n", rev)
		return nil
	}
	return c
}

type pipeline struct {
	ID          int       `json:"id"`
	SHA         string    `json:"sha"`
	Ref         string    `json:"ref"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
	WebURL      string    `json:"webUrl"`
	CommitTitle string    `json:"commitTitle,omitempty"`
	Deployed    bool      `json:"deployed"`
	Component   string    `json:"component,omitempty"`
}

func pipelinesCmd() *cobra.Command {
	c := &cobra.Command{Use: "pipelines <env> [composant]", Short: "Liste les dernières pipelines", Args: args(1, 2),
		Long: "Liste les dernières pipelines des dépôts Codable. Celles d'un dépôt GitHub se lisent sur GitHub."}
	asJSON := jsonFlag(c)
	c.RunE = func(c *cobra.Command, a []string) error {
		cl, ns, err := openEnv(c.Context(), a[0])
		if err != nil {
			return err
		}
		path := api.Path("namespaces", ns, "pipelines") + "?jobs=false"
		if len(a) == 2 {
			path += "&component=" + queryEscape(a[1])
		}
		var res struct {
			Pipelines []pipeline `json:"pipelines"`
		}
		if err := cl.Do(c.Context(), "GET", path, nil, &res); err != nil {
			return err
		}
		if *asJSON {
			return printJSON(c.OutOrStdout(), res.Pipelines)
		}
		if len(res.Pipelines) == 0 {
			fmt.Fprintln(c.ErrOrStderr(), "Aucune pipeline.")
			return nil
		}
		rows := [][]string{}
		for _, p := range res.Pipelines {
			sha := p.SHA
			if len(sha) > 8 {
				sha = sha[:8]
			}
			status := p.Status
			if p.Deployed {
				status += " (en place)"
			}
			rows = append(rows, []string{strconv.Itoa(p.ID), p.Component, status, p.Ref, sha, date(p.CreatedAt), p.CommitTitle})
		}
		table(c.OutOrStdout(), []string{"ID", "COMPOSANT", "ÉTAT", "BRANCHE", "COMMIT", "DATE", "TITRE"}, rows)
		return nil
	}
	return c
}
