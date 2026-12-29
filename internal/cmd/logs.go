package cmd

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"codable-cli/internal/api"
)

const (
	maxLines = 500 // plafond de l'API par réponse
	maxSince = 7 * 24 * time.Hour
	// overlap : une ligne peut arriver dans l'historique quelques secondes après son
	// horodatage ; chaque relecture recouvre donc la précédente.
	overlap = 15 * time.Second
)

var pollEvery = 2 * time.Second

func queryEscape(s string) string { return url.QueryEscape(s) }

type logLine struct {
	Timestamp string `json:"timestamp"`
	Pod       string `json:"pod"`
	Container string `json:"container"`
	Message   string `json:"message"`
}

func (l logLine) time() time.Time {
	t, _ := time.Parse(time.RFC3339Nano, l.Timestamp)
	return t
}

var days = regexp.MustCompile(`^(\d{1,3})d$`)

func parseSince(s string) (time.Duration, error) {
	var d time.Duration
	var err error
	if m := days.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[1])
		d = time.Duration(n) * 24 * time.Hour
	} else {
		d, err = time.ParseDuration(s)
	}
	if err != nil || d < time.Second || d > maxSince {
		return 0, fmt.Errorf("--since invalide : %q (exemples : 10m, 2h, 7d, au plus 7d)", s)
	}
	return d, nil
}

type logReader struct {
	c    *api.Client
	path string // route et filtres
}

// page rend les size lignes les plus récentes de [start, end[, de la plus ancienne à
// la plus récente.
func (r *logReader) page(ctx context.Context, start, end int64, size int) ([]logLine, error) {
	var lines []logLine
	p := fmt.Sprintf("%s&size=%d&start=%d&end=%d", r.path, size, start, end)
	if err := r.c.Do(ctx, "GET", p, nil, &lines); err != nil {
		return nil, err
	}
	for i, j := 0, len(lines)-1; i < j; i, j = i+1, j-1 {
		lines[i], lines[j] = lines[j], lines[i]
	}
	return lines, nil
}

// all rend toutes les lignes de [start, end[ : une réponse pleine est relue en deux
// moitiés. lost : une seule seconde dépasse le plafond, des lignes manquent.
func (r *logReader) all(ctx context.Context, start, end int64) (lines []logLine, lost bool, err error) {
	lines, err = r.page(ctx, start, end, maxLines)
	if err != nil || len(lines) < maxLines {
		return lines, false, err
	}
	if end-start <= 1 {
		return lines, true, nil
	}
	mid := start + (end-start)/2
	a, lostA, err := r.all(ctx, start, mid)
	if err != nil {
		return nil, false, err
	}
	b, lostB, err := r.all(ctx, mid, end)
	return append(a, b...), lostA || lostB, err
}

func fatal(err error) bool {
	var e *api.Error
	return errors.As(err, &e) && e.Status < 500 && e.Status != http.StatusTooManyRequests
}

// follow affiche les nouvelles lignes jusqu'à l'annulation de ctx. shown : les lignes
// déjà affichées ; rien d'antérieur à floor n'est affiché ; from : heure de leur lecture.
func (r *logReader) follow(ctx context.Context, shown []logLine, floor, from time.Time, print func(logLine) error, warn func(string)) error {
	seen := map[logLine]bool{}
	for _, l := range shown {
		seen[l] = true
	}
	failing := false
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(pollEvery):
		}
		now := r.c.Now()
		start := from.Add(-overlap)
		// Après une longue coupure, rester dans la période que l'API accepte.
		if oldest := now.Add(-maxSince + time.Minute); start.Before(oldest) {
			start = oldest
		}
		lines, lost, err := r.all(ctx, start.Unix(), now.Unix()+1)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			if fatal(err) {
				return err
			}
			if !failing {
				warn(err.Error() + " ; nouvel essai en cours")
			}
			failing = true
			continue
		}
		failing = false
		if lost {
			warn("trop de lignes par seconde, certaines ne sont pas affichées")
		}
		for _, l := range lines {
			if seen[l] || l.time().Before(floor) {
				continue
			}
			seen[l] = true
			if err := print(l); err != nil {
				return err
			}
		}
		from = now
		for l := range seen {
			if l.time().Before(now.Add(-4 * overlap)) {
				delete(seen, l)
			}
		}
	}
}

func logsCmd() *cobra.Command {
	c := &cobra.Command{Use: "logs <env> [composant]", Short: "Affiche les logs", Args: args(1, 2),
		Example: "  codable logs prod web -f\n  codable logs prod --since 2h -q erreur"}
	asJSON := c.Flags().Bool("json", false, "sortie en JSON, un objet par ligne")
	followFlag := c.Flags().BoolP("follow", "f", false, "affiche les nouvelles lignes au fur et à mesure")
	since := c.Flags().String("since", "", "`durée` à remonter : 10m, 2h, 7d (par défaut 7d)")
	n := c.Flags().IntP("lines", "n", 200, "`nombre` de lignes, au plus 500")
	q := c.Flags().StringP("query", "q", "", "ne garde que les lignes contenant ce `texte`")
	c.RunE = func(c *cobra.Command, a []string) error {
		if *n < 1 || *n > maxLines {
			return fmt.Errorf("--lines : de 1 à %d", maxLines)
		}
		period := maxSince
		if *since != "" {
			var err error
			if period, err = parseSince(*since); err != nil {
				return err
			}
		}
		cl, ns, err := openEnv(c.Context(), a[0])
		if err != nil {
			return err
		}
		v := url.Values{"q": {*q}}
		if len(a) == 2 {
			v.Set("component", a[1])
			// L'API rend une liste vide pour un composant inconnu : le dire.
			var e environment
			if err := cl.Do(c.Context(), "GET", api.Path("namespaces", ns), nil, &e); err != nil {
				return err
			}
			known := false
			for _, k := range e.Components {
				known = known || k.Name == a[1]
			}
			if !known {
				return &api.Error{Status: 404, Message: "component not found"}
			}
		}
		out := c.OutOrStdout()
		tty := isTerminal(out)
		print := func(l logLine) error {
			if *asJSON {
				return jsonLine(out, l)
			}
			msg := l.Message
			if tty {
				msg = clean(msg)
			}
			prefix := l.time().Local().Format("02/01 15:04:05")
			if len(a) == 1 {
				prefix += " " + clean(l.Container)
			}
			_, err := fmt.Fprintln(out, prefix, msg)
			return err
		}
		warn := func(s string) { fmt.Fprintln(c.ErrOrStderr(), "Attention :", clean(s)) }

		r := &logReader{c: cl, path: api.Path("namespaces", ns, "logs") + "?" + v.Encode()}
		now := cl.Now()
		start := now.Add(-period)
		if period == maxSince {
			start = start.Add(time.Minute)
		}
		lines, err := r.page(c.Context(), start.Unix(), now.Unix()+1, *n)
		if err != nil {
			return err
		}
		for _, l := range lines {
			if err := print(l); err != nil {
				return err
			}
		}
		full := len(lines) == *n
		if !*followFlag {
			if len(lines) == 0 {
				fmt.Fprintln(c.ErrOrStderr(), "Aucune ligne sur cette période.")
			} else if full && *since != "" {
				warn(fmt.Sprintf("seules les %d lignes les plus récentes sont affichées", *n))
			}
			return nil
		}
		floor := start
		if full {
			floor = lines[0].time()
		}
		ctx, stop := signal.NotifyContext(c.Context(), os.Interrupt)
		defer stop()
		return r.follow(ctx, lines, floor, now, print, warn)
	}
	return c
}
