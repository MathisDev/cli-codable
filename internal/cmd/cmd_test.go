package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"codable-cli/internal/api"
	"codable-cli/internal/config"
)

const token = "sk_test_secret"

// fake monte une fausse API : /me répond pour le bon token, le reste vient de routes
// (« MÉTHODE /chemin »). Rend la liste des appels reçus.
func fake(t *testing.T, routes map[string]http.HandlerFunc) *[]string {
	t.Helper()
	dir := t.TempDir()
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(k, dir)
	}
	keyring.MockInit()
	calls := &[]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/api/v1")
		*calls = append(*calls, r.Method+" "+p)
		if r.Header.Get("X-API-Key") != token {
			w.WriteHeader(401)
			io.WriteString(w, `{"error":"invalid API key"}`)
			return
		}
		if p == "/me" {
			io.WriteString(w, `{"email":"a@b.c","slug":"acme","tier":"pro"}`)
			return
		}
		if h := routes[r.Method+" "+p]; h != nil {
			h(w, r)
			return
		}
		w.WriteHeader(404)
		io.WriteString(w, `{"error":"namespace not found"}`)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("CODABLE_API_URL", srv.URL)
	t.Setenv("CODABLE_TOKEN", token)
	return calls
}

func reply(s string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, s) }
}

func cli(stdin string, a ...string) (code int, out, errOut string) {
	var o, e bytes.Buffer
	root := newRoot()
	root.SetArgs(a)
	root.SetIn(strings.NewReader(stdin))
	root.SetOut(&o)
	root.SetErr(&e)
	code = run(root, &e)
	return code, o.String(), e.String()
}

func TestLogin(t *testing.T) {
	fake(t, nil)
	t.Setenv("CODABLE_TOKEN", "")
	base, _ := apiURL()

	code, out, errOut := cli("sk_mauvais\n", "login")
	if code != 1 || !strings.Contains(errOut, "copiez-le de nouveau") {
		t.Fatalf("mauvais token : %d %s", code, errOut)
	}
	if _, err := config.Load(base); err == nil {
		t.Fatal("un token refusé a été enregistré")
	}
	code, out, errOut = cli(token+"\n", "login")
	if code != 0 || !strings.Contains(errOut, "a@b.c") {
		t.Fatalf("login : %d %s", code, errOut)
	}
	if strings.Contains(out+errOut, token) {
		t.Fatal("token affiché")
	}
	if code, out, _ = cli("", "whoami"); code != 0 || !strings.Contains(out, "acme") {
		t.Fatalf("whoami : %d %s", code, out)
	}
	cli("", "logout")
	if code, _, errOut = cli("", "whoami"); code != 1 || !strings.Contains(errOut, "codable login") {
		t.Fatalf("après logout : %d %s", code, errOut)
	}
}

func TestEnvNames(t *testing.T) {
	fake(t, map[string]http.HandlerFunc{
		"GET /namespaces/ns-acme-prod": reply(`{"name":"ns-acme-prod","status":"Active","components":[{"name":"web\u001b[2J","status":"Active","podsReady":1,"podsTotal":1}]}`),
	})
	for _, name := range []string{"prod", "ns-acme-prod"} {
		code, out, errOut := cli("", "status", name)
		if code != 0 || !strings.Contains(out, "web") || strings.Contains(out, "\x1b") {
			t.Fatalf("%s : %d %q %s", name, code, out, errOut)
		}
	}
	if code, _, errOut := cli("", "status", "absent"); code != 1 || !strings.Contains(errOut, "environnement introuvable") {
		t.Fatalf("absent : %d %s", code, errOut)
	}
}

func TestConfirmation(t *testing.T) {
	calls := fake(t, map[string]http.HandlerFunc{
		"POST /namespaces/ns-acme-prod/stop":                    reply(`{}`),
		"POST /namespaces/ns-acme-prod/components/web/rollback": reply(`{}`),
		"DELETE /namespaces/ns-acme-prod/secrets/K":             func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) },
	})
	for _, a := range [][]string{{"stop", "prod"}, {"rollback", "prod", "web", "3"}, {"secrets", "rm", "prod", "K"}} {
		*calls = nil
		if code, _, errOut := cli("o\n", a...); code != 1 || !strings.Contains(errOut, "--yes") || len(*calls) != 1 {
			t.Fatalf("%v sans --yes : %d %s %v", a, code, errOut, *calls)
		}
		if code, _, errOut := cli("", append(a, "--yes")...); code != 0 {
			t.Fatalf("%v --yes : %s", a, errOut)
		}
	}
}

func TestExec(t *testing.T) {
	var got string
	fake(t, map[string]http.HandlerFunc{
		"GET /namespaces/ns-acme-prod/pods": reply(`[{"name":"web-api-1","component":"web-api","ready":"1/1"},{"name":"web-0","component":"web","ready":"0/1"},{"name":"web-1","component":"web","ready":"1/1"}]`),
		"POST /namespaces/ns-acme-prod/pods/web-1/exec": func(w http.ResponseWriter, r *http.Request) {
			var b struct{ Command string }
			json.NewDecoder(r.Body).Decode(&b)
			got = b.Command
			io.WriteString(w, `{"stdout":"out","stderr":"err","exitCode":7}`)
		},
	})
	code, out, errOut := cli("", "exec", "prod", "web", "--", "echo", "it's", "-n")
	if code != 7 || out != "out" || errOut != "err" {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	if got != `'echo' 'it'\''s' '-n'` {
		t.Fatalf("commande %q", got)
	}
	cli("", "exec", "prod", "web", "--", "ls | wc")
	if got != "ls | wc" {
		t.Fatalf("commande %q", got)
	}
}

func TestSecretsSet(t *testing.T) {
	var body string
	read := func(w http.ResponseWriter, r *http.Request) { b, _ := io.ReadAll(r.Body); body = string(b) }
	calls := fake(t, map[string]http.HandlerFunc{
		"GET /namespaces/ns-acme-prod/secrets":       reply(`{"secrets":[{"name":"OLD"}]}`),
		"POST /namespaces/ns-acme-prod/secrets":      read,
		"PATCH /namespaces/ns-acme-prod/secrets/OLD": read,
	})
	for name, method := range map[string]string{"NEW": "POST ", "OLD": "PATCH "} {
		code, out, errOut := cli("a\nb \n", "secrets", "set", "prod", name)
		last := (*calls)[len(*calls)-1]
		if code != 0 || !strings.HasPrefix(last, method) || !strings.Contains(body, `"value":"a\nb "`) {
			t.Fatalf("%s : %d %s %s %s", name, code, errOut, last, body)
		}
		if strings.Contains(out+errOut, "a\nb") {
			t.Fatal("valeur affichée")
		}
	}
	if code, _, _ := cli("", "secrets", "set", "prod", "NEW", "valeur"); code != 1 {
		t.Fatal("valeur acceptée en argument")
	}
}

// fakeLogs sert des lignes comme l'API : [start, end[, les plus récentes d'abord,
// size au plus.
func fakeLogs(lines *[]logLine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		start, _ := strconv.ParseInt(q.Get("start"), 10, 64)
		end, _ := strconv.ParseInt(q.Get("end"), 10, 64)
		size, _ := strconv.Atoi(q.Get("size"))
		out := []logLine{}
		for _, l := range *lines {
			if t := l.time(); !t.Before(time.Unix(start, 0)) && t.Before(time.Unix(end, 0)) {
				out = append(out, l)
			}
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].time().After(out[j].time()) })
		if len(out) > size {
			out = out[:size]
		}
		json.NewEncoder(w).Encode(out)
	}
}

func line(at time.Time, msg string) logLine {
	return logLine{Timestamp: at.UTC().Format(time.RFC3339Nano), Container: "web", Message: msg}
}

func TestLogs(t *testing.T) {
	now := time.Now()
	lines := []logLine{line(now.Add(-3*time.Hour), "vieux"), line(now.Add(-2*time.Minute), "un"), line(now.Add(-time.Minute), "deux")}
	fake(t, map[string]http.HandlerFunc{
		"GET /namespaces/ns-acme-prod/logs": fakeLogs(&lines),
		"GET /namespaces/ns-acme-prod":      reply(`{"components":[{"name":"web"}]}`),
	})
	code, out, errOut := cli("", "logs", "prod", "web", "--since", "1h")
	if code != 0 || strings.Contains(out, "vieux") || !(strings.Index(out, "un") < strings.Index(out, "deux")) {
		t.Fatalf("%d %q %s", code, out, errOut)
	}
	if code, _, errOut = cli("", "logs", "prod", "wbe"); code != 1 || !strings.Contains(errOut, "composant introuvable") {
		t.Fatalf("composant inconnu : %d %s", code, errOut)
	}
	for _, bad := range []string{"8d", "0s", "-1h", "x"} {
		if _, err := parseSince(bad); err == nil {
			t.Errorf("--since %s accepté", bad)
		}
	}
}

func TestLogsFollow(t *testing.T) {
	pollEvery = 10 * time.Millisecond
	t.Cleanup(func() { pollEvery = 2 * time.Second })
	now := time.Now()
	lines := []logLine{line(now.Add(-8*time.Second), "non affichée"), line(now.Add(-6*time.Second), "déjà")}
	shown := lines[1:]
	// Bien plus d'une réponse pleine, sur plusieurs secondes, dont une ligne en retard.
	all := append([]logLine{}, lines...)
	for i := 0; i < 1300; i++ {
		all = append(all, line(now.Add(-5*time.Second+time.Duration(i)*3*time.Millisecond), fmt.Sprint("n", i)))
	}
	polls := 0
	serve := fakeLogs(&all)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if polls++; polls == 1 {
			w.WriteHeader(502) // une panne passagère n'arrête pas le suivi
			return
		}
		if polls > 60 {
			cancel()
		}
		serve(w, r)
	}))
	defer srv.Close()
	r := &logReader{c: api.New(srv.URL, token, "t"), path: "/logs?q="}
	got := map[string]int{}
	warns := 0
	err := r.follow(ctx, shown, shown[0].time(), now, func(l logLine) error { got[l.Message]++; return nil }, func(string) { warns++ })
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1300 || got["déjà"] != 0 || got["non affichée"] != 0 {
		t.Fatalf("%d lignes différentes", len(got))
	}
	for m, n := range got {
		if n != 1 {
			t.Fatalf("%s affichée %d fois", m, n)
		}
	}
	if warns != 1 {
		t.Fatalf("%d avertissements", warns)
	}
}

func TestRedirectKeepsToken(t *testing.T) {
	leaked := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { leaked = true }))
	defer other.Close()
	fake(t, map[string]http.HandlerFunc{"GET /x": func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other.URL, 302) }})
	if code, _, _ := cli("", "api", "GET", "/x"); code != 1 || leaked {
		t.Fatalf("redirection suivie (code %d, fuite %v)", code, leaked)
	}
}

func TestURL(t *testing.T) {
	for _, bad := range []string{"http://exemple.com", "exemple.com", "ftp://localhost", "https://a:b@exemple.com"} {
		if _, err := api.NormalizeURL(bad); err == nil {
			t.Errorf("%s accepté", bad)
		}
	}
	if got, err := api.NormalizeURL("https://exemple.com/api/v1/"); err != nil || got != "https://exemple.com" {
		t.Errorf("%s %v", got, err)
	}
	fake(t, nil)
	for _, bad := range []string{"https://exemple.com/x", "//exemple.com/x", "@exemple.com"} {
		if code, _, _ := cli("", "api", "GET", bad); code != 1 {
			t.Errorf("chemin %s accepté", bad)
		}
	}
}

func TestUnknownCommand(t *testing.T) {
	for _, a := range [][]string{{"nope"}, {"secrets", "nope"}} {
		if code, _, errOut := cli("", a...); code != 1 || !strings.Contains(errOut, "commande inconnue") {
			t.Errorf("%v : %d %s", a, code, errOut)
		}
	}
}
