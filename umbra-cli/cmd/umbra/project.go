package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"

	umbra "github.com/Umbrae-Labs/umbra-sdk/umbra-go"
	"golang.org/x/mod/semver"
)

const projectFile = "umbra.json"

type binding struct {
	Market    string `json:"market"`
	PluginKey string `json:"pluginKey"`
	PluginID  uint64 `json:"pluginId"`
}

var (
	errBindingMismatch = errors.New("project binding mismatch")
	errVersionConflict = errors.New("version conflict")
	validKey           = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)
	validMarket        = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,62}[a-z0-9]$`)
)

func (b binding) valid() bool {
	return b.PluginID > 0 && validKey.MatchString(b.PluginKey) && validMarket.MatchString(b.Market) && b.Market != "dev" && b.Market != "author"
}

func readBinding() (binding, error) {
	var b binding
	if err := readJSON(projectFile, &b); err != nil {
		return b, fmt.Errorf("run umbra plugin link in the project directory: %w", err)
	}
	if !b.valid() {
		return b, errors.New("invalid market, pluginKey or pluginId in umbra.json")
	}
	return b, nil
}

func link(ctx context.Context, m *umbra.MarketClient, market, key string, relink bool) (binding, error) {
	plugins, err := m.Plugins(ctx)
	if err != nil {
		return binding{}, err
	}
	b := binding{Market: market, PluginKey: key}
	for _, p := range plugins {
		if p.Market == market && p.PluginKey == key {
			if b.PluginID != 0 {
				return binding{}, errors.New("ambiguous author plugin")
			}
			b.PluginID = p.ID
		}
	}
	if !b.valid() {
		return binding{}, errors.New("no matching author plugin in the specified market")
	}
	if _, err := os.Lstat(projectFile); err == nil {
		current, readErr := readBinding()
		if readErr == nil && current == b {
			return b, nil
		}
		if !relink {
			return binding{}, errors.New("existing binding differs; use plugin link --relink to replace it")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return binding{}, err
	}
	tmp, err := os.CreateTemp(".", ".umbra-*.tmp")
	if err != nil {
		return binding{}, err
	}
	defer os.Remove(tmp.Name())
	enc := json.NewEncoder(tmp)
	enc.SetIndent("", "  ")
	err = enc.Encode(b)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return binding{}, err
	}
	if relink {
		err = os.Rename(tmp.Name(), projectFile)
	} else {
		// Never overwrite a binding created by another command.
		err = os.Link(tmp.Name(), projectFile)
	}
	return b, err
}

func (b binding) verify(ctx context.Context, m *umbra.MarketClient) (*umbra.AuthorPlugin, error) {
	p, err := m.Plugin(ctx, b.PluginID)
	if err != nil {
		return nil, err
	}
	if p.Market != b.Market || p.PluginKey != b.PluginKey || p.ID != b.PluginID {
		return nil, fmt.Errorf("%w: verify market, pluginKey and pluginId against the server", errBindingMismatch)
	}
	return p, nil
}

func canonical(s string) string {
	if strings.HasPrefix(s, "v") {
		return s
	}
	return "v" + s
}

func readLimited(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("exceeds %d bytes", limit)
	}
	return data, err
}

func inspect(data []byte, pluginKey string) (string, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", err
	}
	if len(z.File) > 2000 {
		return "", errors.New("too many ZIP entries")
	}
	files := map[string]*zip.File{}
	var size uint64
	for _, f := range z.File {
		name := strings.ReplaceAll(f.Name, "\\", "/")
		if name == "" || strings.HasPrefix(name, "/") || (len(name) > 1 && name[1] == ':') || strings.Contains("/"+name+"/", "/../") || f.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("unsafe ZIP entry")
		}
		if f.UncompressedSize64 > (128<<20)-size {
			return "", errors.New("unpacked ZIP exceeds 128 MiB")
		}
		size += f.UncompressedSize64
		if f.FileInfo().IsDir() {
			continue
		}
		name = path.Clean(name)
		if files[name] != nil {
			return "", fmt.Errorf("duplicate ZIP entry %q", name)
		}
		files[name] = f
	}
	f := files["plugin.json"]
	if f == nil {
		return "", errors.New("missing plugin.json at ZIP root")
	}
	r, err := f.Open()
	if err != nil {
		return "", err
	}
	defer r.Close()
	raw, err := readLimited(r, 1<<20)
	if err != nil {
		return "", err
	}
	var manifest struct {
		ID      string            `json:"id"`
		Version string            `json:"version"`
		API     int               `json:"apiVersion"`
		Name    map[string]string `json:"name"`
		Main    string            `json:"main"`
		Icon    string            `json:"icon"`
	}
	if err = json.Unmarshal(raw, &manifest); err != nil {
		return "", err
	}
	if manifest.ID != pluginKey {
		return "", fmt.Errorf("%w: plugin.json id differs from umbra.json pluginKey", errBindingMismatch)
	}
	if !semver.IsValid(canonical(manifest.Version)) || len(manifest.Version) > 64 {
		return "", errors.New("invalid plugin version")
	}
	if manifest.API != 1 || len(manifest.Name) == 0 {
		return "", errors.New("expected apiVersion 1 and a localized name")
	}
	manifest.Main = strings.ReplaceAll(strings.TrimSpace(manifest.Main), "\\", "/")
	manifest.Icon = strings.ReplaceAll(strings.TrimSpace(manifest.Icon), "\\", "/")
	if manifest.Main == "" {
		manifest.Main = "main.js"
	}
	if files[path.Clean(manifest.Main)] == nil || strings.Contains(manifest.Main, "..") {
		return "", errors.New("invalid or missing plugin entry point")
	}
	if manifest.Icon != "" {
		icon := files[path.Clean(manifest.Icon)]
		ext := strings.ToLower(path.Ext(manifest.Icon))
		if icon == nil || strings.Contains(manifest.Icon, "..") || icon.UncompressedSize64 > 512<<10 || (ext != ".png" && ext != ".webp" && ext != ".svg") {
			return "", errors.New("invalid or missing plugin icon")
		}
	}
	return manifest.Version, nil
}

type preview struct {
	binding
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
	Checks  string `json:"checks"`
}

type receipt struct {
	Market    string `json:"market"`
	PluginKey string `json:"pluginKey"`
	*umbra.PluginVersion
}

func publish(ctx context.Context, m *umbra.MarketClient, file, changelog string, localOnly, dryRun bool) (any, error) {
	b, err := readBinding()
	if err != nil {
		return nil, err
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := readLimited(f, 32<<20)
	if err != nil {
		return nil, err
	}
	version, err := inspect(data, b.PluginKey)
	if err != nil {
		return nil, err
	}
	if !utf8.ValidString(changelog) || utf8.RuneCountInString(changelog) > 10000 {
		return nil, errors.New("changelog must contain at most 10000 UTF-8 characters")
	}
	plan := preview{b, version, fmt.Sprintf("%x", sha256.Sum256(data)), "local"}
	if localOnly {
		return plan, nil
	}
	token, provided := os.LookupEnv("UMBRA_PUBLISH_TOKEN")
	if provided {
		if !strings.HasPrefix(token, "umbra_mpt_") || len(token) == len("umbra_mpt_") {
			return nil, errors.New("invalid UMBRA_PUBLISH_TOKEN")
		}
	} else {
		p, err := b.verify(ctx, m)
		if err != nil {
			return nil, err
		}
		if p.Status != "pending" && p.Status != "listed" && p.Status != "unlisted" {
			return nil, fmt.Errorf("plugin status %q prevents publication", p.Status)
		}
		for _, v := range p.Versions {
			if semver.Compare(canonical(version), canonical(v.Version)) <= 0 {
				return nil, fmt.Errorf("%w: version must exceed %s (%s)", errVersionConflict, v.Version, v.Status)
			}
		}
		plan.Checks = "local_and_author"
	}
	if dryRun {
		return plan, nil
	}
	v, err := m.Upload(ctx, umbra.UploadPluginInput{Market: b.Market, PluginID: b.PluginID, Version: version, Package: data, Changelog: changelog, PublishToken: token})
	if err != nil {
		return nil, err
	}
	return receipt{b.Market, b.PluginKey, v}, nil
}
