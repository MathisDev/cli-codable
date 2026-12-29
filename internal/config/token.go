// Package config garde le token d'accès : trousseau du système, sinon fichier 0600.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/zalando/go-keyring"
)

const service = "codable-cli"

var ErrNoToken = errors.New("aucun token enregistré : lancez `codable login`")

// Les tokens sont rangés par adresse d'API : celui de la production n'est jamais
// envoyé à une autre adresse donnée par CODABLE_API_URL.

func filePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "codable", "tokens.json"), nil
}

func readFile() (map[string]string, error) {
	p, err := filePath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	tokens := map[string]string{}
	if err := json.Unmarshal(data, &tokens); err != nil {
		return nil, fmt.Errorf("fichier %s illisible : supprimez-le puis relancez `codable login`", p)
	}
	return tokens, nil
}

func writeFile(tokens map[string]string) error {
	p, err := filePath()
	if err != nil {
		return err
	}
	if len(tokens) == 0 {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(tokens)
	if err != nil {
		return err
	}
	// CreateTemp crée en 0600, puis remplacement d'un coup.
	tmp, err := os.CreateTemp(filepath.Dir(p), ".tokens-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), p)
}

func removeFromFile(url string) error {
	tokens, err := readFile()
	if err != nil {
		return err
	}
	if _, ok := tokens[url]; !ok {
		return nil
	}
	delete(tokens, url)
	return writeFile(tokens)
}

// Save range le token et dit où.
func Save(url, token string) (where string, err error) {
	if keyring.Set(service, url, token) == nil {
		return "le trousseau du système", removeFromFile(url)
	}
	tokens, err := readFile()
	if err != nil {
		return "", err
	}
	tokens[url] = token
	if err := writeFile(tokens); err != nil {
		return "", err
	}
	p, err := filePath()
	return p + " (pas de trousseau sur ce système)", err
}

// Load rend le token : CODABLE_TOKEN, puis le fichier, puis le trousseau. Le fichier
// n'existe que si le trousseau a refusé le dernier enregistrement : il est plus récent.
func Load(url string) (string, error) {
	if t := os.Getenv("CODABLE_TOKEN"); t != "" {
		return t, nil
	}
	tokens, err := readFile()
	if err != nil {
		return "", err
	}
	if t := tokens[url]; t != "" {
		return t, nil
	}
	t, err := keyring.Get(service, url)
	if err != nil || t == "" {
		return "", ErrNoToken
	}
	return t, nil
}

// Delete efface le token des deux endroits.
func Delete(url string) error {
	if err := removeFromFile(url); err != nil {
		return err
	}
	if _, err := keyring.Get(service, url); err != nil {
		return nil // rien dans le trousseau, ou pas de trousseau
	}
	return keyring.Delete(service, url)
}
