// Package api appelle l'API REST de Codable avec le token d'accès du compte.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const DefaultURL = "https://api.codable-platform.com"

const prefix = "/api/v1"

// Error est une réponse 4xx ou 5xx de l'API.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string {
	switch {
	case e.Status == http.StatusUnauthorized:
		return "token refusé (inconnu ou régénéré) : relancez `codable login`"
	case e.Message == "account suspended":
		return "ce compte est suspendu"
	case e.Message == "namespace not found":
		return "environnement introuvable : `codable envs` donne la liste"
	case e.Message == "component not found":
		return "composant introuvable : `codable status <env>` donne la liste"
	case e.Message == "":
		return fmt.Sprintf("l'API a répondu HTTP %d", e.Status)
	}
	return fmt.Sprintf("%s (HTTP %d)", e.Message, e.Status)
}

// Client porte l'adresse de l'API et le token.
type Client struct {
	Base    string // origine, sans /api/v1
	Token   string
	Version string
	HTTP    *http.Client
	skew    time.Duration
}

// NormalizeURL valide l'adresse de l'API : HTTPS, sauf sur la machine locale, pour ne
// jamais envoyer le token en clair.
func NormalizeURL(raw string) (string, error) {
	if raw = strings.TrimSpace(raw); raw == "" {
		return DefaultURL, nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("CODABLE_API_URL invalide : attendu une adresse comme %s", DefaultURL)
	}
	host := u.Hostname()
	ip := net.ParseIP(host)
	local := host == "localhost" || (ip != nil && ip.IsLoopback())
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return "", errors.New("CODABLE_API_URL doit être en https")
	}
	p := strings.TrimSuffix(strings.TrimRight(u.Path, "/"), prefix)
	return u.Scheme + "://" + strings.ToLower(u.Host) + p, nil
}

func New(base, token, version string) *Client {
	return &Client{Base: base, Token: token, Version: version, HTTP: &http.Client{
		Timeout: 2 * time.Minute,
		// L'API ne redirige jamais : suivre une redirection enverrait le token ailleurs.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Now est l'heure du serveur, si l'horloge du poste est décalée.
func (c *Client) Now() time.Time { return time.Now().Add(c.skew) }

// Raw envoie une requête et rend le statut et le corps, erreurs de l'API comprises.
func (c *Client) Raw(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Base+prefix+path, r)
	if err != nil {
		return 0, nil, fmt.Errorf("requête invalide : %w", err)
	}
	req.Header.Set("X-API-Key", c.Token)
	req.Header.Set("User-Agent", "codable-cli/"+c.Version)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("API injoignable : %w", err)
	}
	defer resp.Body.Close()
	if d, err := http.ParseTime(resp.Header.Get("Date")); err == nil {
		c.skew = 0
		if s := time.Until(d); s > 5*time.Second || s < -5*time.Second {
			c.skew = s
		}
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, nil, fmt.Errorf("réponse interrompue : %w", err)
	}
	return resp.StatusCode, data, nil
}

// Do envoie in en JSON (nil : pas de corps) et lit la réponse dans out (nil : ignorée).
func (c *Client) Do(ctx context.Context, method, path string, in, out any) error {
	var body []byte
	if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return err
		}
	}
	status, data, err := c.Raw(ctx, method, path, body)
	if err != nil {
		return err
	}
	if status < 200 || status > 299 {
		return ErrorFrom(status, data)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("réponse inattendue de l'API : %w", err)
	}
	return nil
}

func ErrorFrom(status int, body []byte) error {
	var e struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(body, &e)
	return &Error{Status: status, Message: e.Error}
}

// Path assemble un chemin en échappant chaque segment.
func Path(segments ...string) string {
	var b strings.Builder
	for _, s := range segments {
		b.WriteString("/" + url.PathEscape(s))
	}
	return b.String()
}
