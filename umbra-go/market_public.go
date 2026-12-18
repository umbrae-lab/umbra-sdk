package umbra

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"
)

// MarketConfig binds a public client to one tenant. URLs are base URLs,
// without /api/v1 or /market. CDNURL defaults to BaseURL.
type MarketConfig struct {
	BaseURL, CDNURL, Market string
	// ClientID is a public application identifier, not a credential. ClientVersion is optional.
	ClientID, ClientVersion string
	HTTPClient              *http.Client
	UserAgent               string
}

// PublicMarketClient is independent of OAuth, devices and author operations.
type PublicMarketClient struct {
	api         *apiClient
	market, cdn string
	mu          sync.Mutex
	cache       map[string]marketDocument
}

type marketDocument struct {
	etag string
	raw  []byte
}

var pluginKey = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)

func marketURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" || u.ForceQuery {
		return nil, invalidInput("invalid market URL")
	}
	host := u.Hostname()
	if u.Scheme != "https" && !(u.Scheme == "http" && (host == "localhost" || host == "127.0.0.1" || host == "::1")) {
		return nil, invalidInput("market URLs require HTTPS except on loopback")
	}
	return u, nil
}

var marketClientID = regexp.MustCompile(`^[A-Za-z0-9._:+-]{1,128}$`)
var marketClientVersion = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$`)

var marketSDKVersion = func() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if dep.Path == "github.com/Umbrae-Labs/umbra-sdk/umbra-go" && dep.Replace == nil && dep.Version != "" {
				return strings.TrimPrefix(dep.Version, "v")
			}
		}
	}
	return "dev"
}()

func marketHeaders(id, version string) http.Header {
	h := make(http.Header)
	h.Set("X-Umbra-Client-Id", id)
	if version != "" {
		h.Set("X-Umbra-Client-Version", version)
	}
	h.Set("X-Umbra-SDK", "umbra-go")
	h.Set("X-Umbra-SDK-Version", marketSDKVersion)
	return h
}

func NewMarketClient(cfg MarketConfig) (*PublicMarketClient, error) {
	if !marketKey.MatchString(cfg.Market) || cfg.Market == "author" || cfg.Market == "dev" {
		return nil, invalidInput("invalid market")
	}
	if !marketClientID.MatchString(cfg.ClientID) || (cfg.ClientVersion != "" && !marketClientVersion.MatchString(cfg.ClientVersion)) {
		return nil, invalidInput("invalid market client ID or version")
	}
	if cfg.CDNURL == "" {
		cfg.CDNURL = cfg.BaseURL
	}
	for _, base := range []string{cfg.BaseURL, cfg.CDNURL} {
		if _, err := marketURL(base); err != nil {
			return nil, err
		}
	}
	h := http.Client{Timeout: 2 * time.Minute}
	if cfg.HTTPClient != nil {
		h = *cfg.HTTPClient
	}
	h.Jar = nil
	h.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if cfg.UserAgent == "" {
		cfg.UserAgent = "umbra-go"
	}
	api := &apiClient{headers: marketHeaders(cfg.ClientID, cfg.ClientVersion), http: &h, baseURL: joinURL(cfg.BaseURL, "api/v1/market/"+cfg.Market), userAgent: cfg.UserAgent}
	return &PublicMarketClient{api: api, market: cfg.Market, cdn: strings.TrimRight(cfg.CDNURL, "/"), cache: make(map[string]marketDocument)}, nil
}

type MarketQuery struct {
	Query, Category, Sort string
	Page, PageSize        int
}

func (q MarketQuery) values() url.Values {
	v := queryNonEmpty(map[string]string{"q": q.Query, "category": q.Category, "sort": q.Sort})
	if q.Page > 0 {
		v.Set("page", strconv.Itoa(q.Page))
	}
	if q.PageSize > 0 {
		v.Set("page_size", strconv.Itoa(q.PageSize))
	}
	return v
}

func (c *PublicMarketClient) Categories(ctx context.Context) ([]MarketCategory, error) {
	var out marketList[MarketCategory]
	err := c.api.get(ctx, "categories", nil, &out)
	return out.Items, err
}

func (c *PublicMarketClient) Banners(ctx context.Context) ([]MarketBanner, error) {
	var out marketList[MarketBanner]
	err := c.api.get(ctx, "banners", nil, &out)
	return out.Items, err
}

func (c *PublicMarketClient) ListPlugins(ctx context.Context, q MarketQuery) (*PluginPage, error) {
	var out PluginPage
	if err := c.api.get(ctx, "plugins", q.values(), &out); err != nil {
		return nil, err
	}
	for _, p := range out.Items {
		if p.Market != c.market {
			return nil, invalidInput("plugin market mismatch")
		}
	}
	return &out, nil
}

func (c *PublicMarketClient) GetPlugin(ctx context.Context, id string) (*PublicPluginDetail, error) {
	if !pluginKey.MatchString(id) {
		return nil, invalidInput("invalid plugin key")
	}
	var out PublicPluginDetail
	if err := c.api.get(ctx, "plugins/"+id, nil, &out); err != nil {
		return nil, err
	}
	if out.Market != c.market || out.ID != id {
		return nil, invalidInput("plugin identity mismatch")
	}
	return &out, nil
}

func (c *PublicMarketClient) ListCollections(ctx context.Context, q MarketQuery) (*CollectionPage, error) {
	var out CollectionPage
	q.Category = ""
	if err := c.api.get(ctx, "collections", q.values(), &out); err != nil {
		return nil, err
	}
	for _, p := range out.Items {
		if p.Market != c.market {
			return nil, invalidInput("collection market mismatch")
		}
	}
	return &out, nil
}

func (c *PublicMarketClient) GetCollection(ctx context.Context, id string) (*PublicCollectionDetail, error) {
	if !pluginKey.MatchString(id) {
		return nil, invalidInput("invalid collection key")
	}
	var out PublicCollectionDetail
	if err := c.api.get(ctx, "collections/"+id, nil, &out); err != nil {
		return nil, err
	}
	if out.Market != c.market || out.ID != id {
		return nil, invalidInput("collection identity mismatch")
	}
	return &out, nil
}

// RecordInstall returns false without error for an already counted installation.
func (c *PublicMarketClient) RecordInstall(ctx context.Context, id, version, installationID string) (bool, error) {
	if !pluginKey.MatchString(id) {
		return false, invalidInput("invalid plugin key")
	}
	var out struct {
		Counted bool `json:"counted"`
	}
	err := c.api.post(ctx, "plugins/"+id+"/installs", map[string]string{"installation_id": installationID, "version": version}, &out)
	return out.Counted, err
}

func (c *PublicMarketClient) fetch(ctx context.Context, endpoint string, limit int64, cached marketDocument, headers http.Header) (marketDocument, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return marketDocument{}, err
	}
	if headers != nil {
		req.Header = headers.Clone()
	}
	req.Header.Set("User-Agent", c.api.userAgent)
	if cached.etag != "" {
		req.Header.Set("If-None-Match", cached.etag)
	}
	res, err := c.api.http.Do(req)
	if err != nil {
		return marketDocument{}, wrapNetwork(err)
	}
	defer res.Body.Close()
	if res.StatusCode == 304 && cached.etag != "" {
		return cached, nil
	}
	if res.StatusCode != 200 {
		res.Body = io.NopCloser(io.LimitReader(res.Body, 64<<10))
		if err := decodeEnvelope(res, nil); err != nil {
			return marketDocument{}, err
		}
		return marketDocument{}, invalidInput("unexpected download status")
	}
	if res.ContentLength > limit {
		return marketDocument{}, invalidInput("market response exceeds size limit")
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return marketDocument{}, err
	}
	if int64(len(raw)) > limit {
		return marketDocument{}, invalidInput("market response exceeds size limit")
	}
	return marketDocument{res.Header.Get("ETag"), raw}, nil
}

func (c *PublicMarketClient) document(ctx context.Context, name string, decode func([]byte) error) error {
	c.mu.Lock()
	old := c.cache[name]
	c.mu.Unlock()
	doc, err := c.fetch(ctx, c.cdn+"/market/"+c.market+"/v1/"+name+".json", 32<<20, old, nil)
	if err != nil {
		return err
	}
	if err := decode(doc.raw); err != nil {
		return err
	}
	c.mu.Lock()
	if doc.etag != "" {
		c.cache[name] = doc
	} else {
		delete(c.cache, name)
	}
	c.mu.Unlock()
	return nil
}

func (c *PublicMarketClient) FetchIndex(ctx context.Context) (*MarketIndex, error) {
	var out MarketIndex
	err := c.document(ctx, "index", func(raw []byte) error {
		if err := json.Unmarshal(raw, &out); err != nil {
			return err
		}
		if out.Schema != 1 || out.Tenant != c.market || out.Plugins == nil || out.Collections == nil {
			return invalidInput("invalid market index")
		}
		for _, p := range out.Plugins {
			if !pluginKey.MatchString(p.ID) || p.Versions == nil {
				return invalidInput("invalid market index entry")
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *PublicMarketClient) FetchRevocations(ctx context.Context) (*MarketRevocations, error) {
	var out MarketRevocations
	err := c.document(ctx, "revocations", func(raw []byte) error {
		if err := json.Unmarshal(raw, &out); err != nil {
			return err
		}
		if out.Schema != 1 || out.Tenant != c.market || out.Items == nil {
			return invalidInput("invalid revocation document")
		}
		for _, item := range out.Items {
			if !pluginKey.MatchString(item.ID) || len(item.Versions) == 0 || (item.Action != "disable" && item.Action != "warn") {
				return invalidInput("invalid revocation")
			}
			for _, v := range item.Versions {
				if v != "*" && parseVersion(v) == nil {
					return invalidInput("invalid revoked version")
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// DownloadCollection returns the raw export ZIP. The service publishes no
// digest for this aggregate. For installation resolve and verify each member.
func (c *PublicMarketClient) DownloadCollection(ctx context.Context, id string) ([]byte, error) {
	if !pluginKey.MatchString(id) {
		return nil, invalidInput("invalid collection key")
	}
	target := joinURL(c.api.baseURL, "collections/"+id+"/download")
	if CurrentMarketPlatform.Valid() {
		target += "?platform=" + string(CurrentMarketPlatform)
	}
	doc, err := c.fetch(ctx, target, 257<<20, marketDocument{}, c.api.headers)
	if err != nil {
		return nil, err
	}
	if len(doc.raw) < 4 || string(doc.raw[:4]) != "PK\x03\x04" {
		return nil, invalidInput("invalid collection ZIP")
	}
	return doc.raw, nil
}

// DownloadVerified rechecks revocations and releases bytes only after verification.
func (c *PublicMarketClient) DownloadVerified(ctx context.Context, selected ResolvedVersion) ([]byte, error) {
	v := selected.Version
	if !v.SupportsPlatform(CurrentMarketPlatform) {
		return nil, invalidInput("incompatible plugin platform")
	}
	if selected.Market != c.market || !pluginKey.MatchString(selected.ID) || parseVersion(v.Version) == nil || v.Size == 0 || v.Size > 32<<20 || len(v.SHA256) != 64 {
		return nil, invalidInput("invalid selected version")
	}
	if _, err := marketURL(v.URL); err != nil || !strings.HasPrefix(v.URL, c.cdn+"/") {
		return nil, invalidInput("package URL outside configured CDN")
	}
	rev, err := c.FetchRevocations(ctx)
	if err != nil {
		return nil, err
	}
	if r := rev.Match(selected.ID, v.Version); r != nil && (r.Action == "disable" || selected.Warning == nil || r.Reason != selected.Warning.Reason) {
		return nil, invalidInput("revocation changed; resolve the version again")
	}
	doc, err := c.fetch(ctx, v.URL, int64(v.Size), marketDocument{}, nil)
	if err != nil {
		return nil, err
	}
	if uint64(len(doc.raw)) != v.Size || !strings.EqualFold(fmt.Sprintf("%x", sha256.Sum256(doc.raw)), v.SHA256) {
		return nil, invalidInput("package size or SHA-256 mismatch")
	}
	return doc.raw, nil
}
