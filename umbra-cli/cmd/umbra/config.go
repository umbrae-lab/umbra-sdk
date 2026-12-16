package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	umbra "github.com/Umbrae-Labs/umbra-sdk/umbra-go"
	"github.com/zalando/go-keyring"
)

type config struct {
	Endpoint string `json:"endpoint"`
	Issuer   string `json:"issuer"`
}

func readJSON(name string, v any) error {
	data, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if dec.Decode(new(any)) != io.EOF {
		return fmt.Errorf("%s: unexpected trailing data", name)
	}
	return nil
}

func loadConfig() (config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return config{}, err
	}
	dir := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(home, ".config")
	}
	cfg := config{Endpoint: "https://api.umbrae.cc"}
	err = readJSON(filepath.Join(dir, "umbra", "config.json"), &cfg)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return config{}, err
	}
	cfg.Endpoint = strings.TrimSuffix(cfg.Endpoint, "/")
	if cfg.Issuer == "" {
		cfg.Issuer = cfg.Endpoint
		if cfg.Endpoint == "https://api.umbrae.cc" {
			cfg.Issuer = "https://accounts.umbrae.cc"
		}
	}
	cfg.Issuer = strings.TrimSuffix(cfg.Issuer, "/")
	for _, s := range []string{cfg.Endpoint, cfg.Issuer} {
		u, err := url.Parse(s)
		if err != nil || u.Hostname() == "" || u.User != nil || s != u.Scheme+"://"+u.Host ||
			(u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"))) {
			return config{}, errors.New("expected HTTPS origins for endpoint and issuer (HTTP allowed on loopback)")
		}
	}
	return cfg, nil
}

func (cfg config) client(store umbra.TokenStore) (*umbra.Client, error) {
	return umbra.New(umbra.Config{
		BaseURL: cfg.Issuer, APIBaseURL: cfg.Endpoint + "/api/v1",
		ClientID: "umbra-cli", RedirectURI: "http://127.0.0.1:43827/auth/callback",
		TokenStore: store,
		HTTPClient: &http.Client{Timeout: 2 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	})
}

const service = "cc.umbrae.umbra-cli"

type keyringStore struct{ cfg config }

type credential struct {
	Config config
	Token  umbra.TokenSet
}

func (s keyringStore) Load(context.Context) (*umbra.TokenSet, error) {
	raw, err := keyring.Get(service, "session")
	if errors.Is(err, keyring.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read system keyring: %w", err)
	}
	var entry credential
	if err := json.Unmarshal([]byte(raw), &entry); err != nil {
		return nil, errors.New("invalid credential in system keyring")
	}
	if entry.Config != s.cfg {
		return nil, errors.New("server changed, run umbra login again")
	}
	return &entry.Token, nil
}

func (s keyringStore) Save(_ context.Context, token *umbra.TokenSet) error {
	data, err := json.Marshal(credential{s.cfg, *token})
	if err != nil {
		return err
	}
	return keyring.Set(service, "session", string(data))
}

func (s keyringStore) Clear(context.Context) error {
	err := keyring.Delete(service, "session")
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}
