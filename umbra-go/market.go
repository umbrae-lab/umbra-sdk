package umbra

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// MarketClient uses the platform OAuth session for author operations.
// Public catalog requests omit credentials. Publish tokens only authorize uploads.
type MarketClient struct{ api *apiClient }

type Market struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

type MarketAuthor struct {
	UserID      uint64 `json:"user_id"`
	Username    string `json:"username"`
	Nickname    string `json:"nickname"`
	Status      string `json:"status"`
	PluginCount int    `json:"plugin_count"`
}

type MarketCategory struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Icon  string `json:"icon"`
}

type AuthorPlugin struct {
	ID            uint64          `json:"id"`
	Market        string          `json:"market"`
	PluginKey     string          `json:"plugin_key"`
	Status        string          `json:"status"`
	Categories    []string        `json:"categories"`
	LatestVersion string          `json:"latest_version"`
	ReviewNote    string          `json:"review_note,omitempty"`
	Versions      []PluginVersion `json:"versions,omitempty"`
}

type PluginVersion struct {
	PluginID   uint64 `json:"plugin_id"`
	Version    string `json:"version"`
	Status     string `json:"status"`
	SHA256     string `json:"sha256"`
	Changelog  string `json:"changelog,omitempty"`
	ReviewNote string `json:"review_note,omitempty"`
}

type ClaimPluginInput struct {
	Market     string   `json:"market"`
	PluginKey  string   `json:"id"`
	Categories []string `json:"categories"`
	Reason     string   `json:"reason,omitempty"`
	Repository string   `json:"repository,omitempty"`
}

type marketList[T any] struct {
	Items []T `json:"items"`
}

const authorPath = "/market/author"

func (m *MarketClient) Author(ctx context.Context) (*MarketAuthor, error) {
	var out MarketAuthor
	if err := m.api.get(ctx, authorPath+"/me", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (m *MarketClient) Markets(ctx context.Context) ([]Market, error) {
	var out marketList[Market]
	err := m.api.get(ctx, authorPath+"/markets", nil, &out)
	return out.Items, err
}

func (m *MarketClient) Plugins(ctx context.Context) ([]AuthorPlugin, error) {
	var out marketList[AuthorPlugin]
	err := m.api.get(ctx, authorPath+"/plugins", nil, &out)
	return out.Items, err
}

func (m *MarketClient) Plugin(ctx context.Context, id uint64) (*AuthorPlugin, error) {
	var out AuthorPlugin
	if err := m.api.get(ctx, fmt.Sprintf("%s/plugins/%d", authorPath, id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (m *MarketClient) Claim(ctx context.Context, input ClaimPluginInput) (*AuthorPlugin, error) {
	var out AuthorPlugin
	if err := m.api.post(ctx, authorPath+"/plugins", input, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Withdraw removes an author-owned pending version from the review queue.
func (m *MarketClient) Withdraw(ctx context.Context, pluginID uint64, version string) error {
	if pluginID == 0 || version == "" || version == "." || version == ".." || strings.ContainsAny(version, "/\\") {
		return invalidInput("invalid plugin ID or version")
	}
	return m.api.delete(ctx, fmt.Sprintf("%s/plugins/%d/versions/%s", authorPath, pluginID, url.PathEscape(version)), nil, nil)
}

var marketKey = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,62}[a-z0-9]$`)

func (m *MarketClient) publicGet(ctx context.Context, market, path string, q url.Values, out any) error {
	if !marketKey.MatchString(market) || market == "author" || market == "dev" {
		return invalidInput("invalid market key")
	}
	api := *m.api
	api.auth = nil
	return api.get(ctx, "/market/"+market+path, q, out)
}

func (m *MarketClient) Categories(ctx context.Context, market string) ([]MarketCategory, error) {
	var out marketList[MarketCategory]
	err := m.publicGet(ctx, market, "/categories", nil, &out)
	return out.Items, err
}

type PublicPlugin struct {
	ID            string            `json:"id"`
	Market        string            `json:"market"`
	Name          map[string]string `json:"name"`
	Description   map[string]string `json:"description"`
	Author        string            `json:"author"`
	Categories    []string          `json:"categories"`
	LatestVersion string            `json:"latest_version"`
}

type PluginPage struct {
	Items    []PublicPlugin `json:"items"`
	Total    int            `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"page_size"`
}

func (m *MarketClient) Search(ctx context.Context, market, query, category string, page int) (*PluginPage, error) {
	q := queryNonEmpty(map[string]string{"q": query, "category": category})
	if page > 0 {
		q.Set("page", fmt.Sprint(page))
	}
	var out PluginPage
	if err := m.publicGet(ctx, market, "/plugins", q, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

type UploadPluginInput struct {
	Market       string
	PluginID     uint64
	Version      string
	Package      []byte
	Changelog    string
	PublishToken string `json:"-"` // Empty selects the platform OAuth session.
}

// Upload sends the original ZIP once. A transport error can mean an unknown
// outcome, so callers should check the version before retrying.
func (m *MarketClient) Upload(ctx context.Context, in UploadPluginInput) (*PluginVersion, error) {
	if !marketKey.MatchString(in.Market) || in.PluginID == 0 || in.Version == "" || len(in.Package) == 0 || len(in.Package) > 32<<20 {
		return nil, invalidInput("invalid market, plugin ID, version or ZIP size")
	}
	token := in.PublishToken
	if token == "" {
		session, err := m.api.auth.Token(ctx)
		if err != nil {
			return nil, err
		}
		token = session.AccessToken
	} else if !strings.HasPrefix(token, "umbra_mpt_") {
		return nil, invalidInput("invalid publish token")
	}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	if err := w.WriteField("market", in.Market); err != nil {
		return nil, err
	}
	if err := w.WriteField("changelog", in.Changelog); err != nil {
		return nil, err
	}
	file, err := w.CreateFormFile("package", "plugin.zip")
	if err != nil {
		return nil, err
	}
	if _, err = file.Write(in.Package); err != nil {
		return nil, err
	}
	if err = w.Close(); err != nil {
		return nil, err
	}
	endpoint := joinURL(m.api.baseURL, fmt.Sprintf("%s/plugins/%d/versions", authorPath, in.PluginID))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("User-Agent", m.api.userAgent)
	req.Header.Set("Authorization", "Bearer "+token)
	client := *m.api.http
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := client.Do(req)
	if err != nil {
		return nil, wrapNetwork(err)
	}
	defer res.Body.Close()
	var out PluginVersion
	if err = decodeEnvelope(res, &out); err != nil {
		return nil, err
	}
	if out.PluginID != in.PluginID || out.Version != in.Version || out.SHA256 != fmt.Sprintf("%x", sha256.Sum256(in.Package)) || (out.Status != "published" && out.Status != "pending") {
		return nil, fmt.Errorf("unexpected upload receipt; check the author portal before retrying")
	}
	return &out, nil
}
