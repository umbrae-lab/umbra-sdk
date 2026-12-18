package umbra

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func TestMarketPlatforms(t *testing.T) {
	other := DarwinARM64
	if other == CurrentMarketPlatform {
		other = WindowsAMD64
	}
	v := MarketVersion{Version: "2.0.0", APIVersion: 1, Platforms: []MarketPlatform{other}}
	host := MarketHost{APIVersion: 1}
	rev := MarketRevocations{Tenant: "lunabox"}
	if !v.SupportsPlatform(other) || rev.SelectVersion("example", []MarketVersion{v}, host) != nil {
		t.Fatal("expected version restricted to the other host")
	}
	fallback := MarketVersion{Version: "1.0.0", APIVersion: 1}
	if best := rev.SelectVersion("example", []MarketVersion{v, fallback}, host); best == nil || best.Version.Version != "1.0.0" {
		t.Fatal("expected compatible older version")
	}
	client := mockMarket(t, nil)
	if _, err := client.DownloadVerified(t.Context(), ResolvedVersion{Version: v}); err == nil || !strings.Contains(err.Error(), "platform") {
		t.Fatalf("expected platform error, got %v", err)
	}
}

type fixture struct {
	Index       MarketIndex
	Revocations MarketRevocations
	Plugin      PublicPlugin
	Collection  PublicCollection
	Member      CollectionPluginItem
	Payload     string
}

func mockMarket(t *testing.T, change func(*fixture)) *PublicMarketClient {
	t.Helper()
	raw, err := os.ReadFile("../testdata/market.json")
	if err != nil {
		t.Fatal(err)
	}
	var data fixture
	var revRequests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("X-Umbra-Signature") != "" {
			t.Error("unexpected credentials")
		}
		send := func(v any) { _ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "msg": "ok", "data": v}) }
		if strings.HasPrefix(r.URL.Path, "/api/") {
			if r.Header.Get("X-Umbra-Client-Id") != "lunabox-desktop" || r.Header.Get("X-Umbra-Client-Version") != "2.1.0" || r.Header.Get("X-Umbra-SDK") != "umbra-go" || r.Header.Get("X-Umbra-SDK-Version") == "" {
				t.Error("missing market headers")
			}
		} else if r.Header.Get("X-Umbra-Client-Id") != "" || r.Header.Get("X-Umbra-SDK") != "" {
			t.Error("unexpected CDN headers")
		}
		switch r.URL.Path {
		case "/market/lunabox/v1/index.json":
			_ = json.NewEncoder(w).Encode(data.Index)
		case "/market/lunabox/v1/revocations.json":
			if revRequests.Add(1) > 1 {
				if r.Header.Get("If-None-Match") != `"r8"` {
					t.Error("missing ETag")
				}
				w.WriteHeader(304)
				return
			}
			w.Header().Set("ETag", `"r8"`)
			_ = json.NewEncoder(w).Encode(data.Revocations)
		case "/api/v1/market/lunabox/categories":
			send(marketList[MarketCategory]{[]MarketCategory{{Key: "metadata", Enabled: true}}})
		case "/api/v1/market/lunabox/banners":
			send(marketList[MarketBanner]{[]MarketBanner{{ImageURL: "image", LinkURL: "/starter"}}})
		case "/api/v1/market/lunabox/plugins":
			q := r.URL.Query()
			if q.Get("page_size") != "7" || q.Get("q") != "a+b" || q.Get("sort") != "updated" || q.Get("category") != "metadata" || q.Get("page") != "2" {
				t.Error(q)
			}
			send(PluginPage{Items: []PublicPlugin{data.Plugin}, Total: 1})
		case "/api/v1/market/lunabox/plugins/example":
			versions := append([]MarketVersion{}, data.Index.Plugins[0].Versions...)
			versions[0].Changelog = "notes"
			versions = append(versions, MarketVersion{Version: "0.9.0", APIVersion: 1})
			send(PublicPluginDetail{data.Plugin, versions})
		case "/api/v1/market/lunabox/collections":
			send(CollectionPage{Items: []PublicCollection{data.Collection}, Total: 1})
		case "/api/v1/market/lunabox/collections/starter":
			send(PublicCollectionDetail{data.Collection, []CollectionPluginItem{data.Member}})
		case "/api/v1/market/lunabox/collections/starter/download":
			if CurrentMarketPlatform.Valid() && r.URL.Query().Get("platform") != string(CurrentMarketPlatform) {
				t.Error("missing target platform")
			}
			fmt.Fprint(w, data.Payload)
		case "/example.zip":
			fmt.Fprint(w, data.Payload)
		case "/api/v1/market/lunabox/plugins/example/installs":
			var m map[string]string
			if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&m) != nil || m["installation_id"] != "installation" || m["version"] != "1.0.0" {
				t.Error("invalid install event")
			}
			send(map[string]bool{"counted": false})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	if err := json.Unmarshal([]byte(strings.ReplaceAll(string(raw), "CDN_ROOT", server.URL)), &data); err != nil {
		t.Fatal(err)
	}
	if change != nil {
		change(&data)
	}
	c, err := NewMarketClient(MarketConfig{BaseURL: server.URL, Market: "lunabox", ClientID: "lunabox-desktop", ClientVersion: "2.1.0"})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestMarketClientID(t *testing.T) {
	for _, id := range []string{"", "bad id", strings.Repeat("a", 129)} {
		if _, err := NewMarketClient(MarketConfig{BaseURL: "https://example.test", Market: "lunabox", ClientID: id}); err == nil {
			t.Fatal("invalid client ID accepted")
		}
	}
}

func TestPublicMarket(t *testing.T) {
	ctx := t.Context()
	c := mockMarket(t, nil)
	if cats, err := c.Categories(ctx); err != nil || cats[0].Key != "metadata" {
		t.Fatal(err)
	}
	if banners, err := c.Banners(ctx); err != nil || banners[0].LinkURL != "/starter" {
		t.Fatal(err)
	}
	page, err := c.ListPlugins(ctx, MarketQuery{Query: "a+b", Category: "metadata", Sort: "updated", Page: 2, PageSize: 7})
	if err != nil || page.Items[0].Installs != 7 {
		t.Fatal(err)
	}
	if p, err := c.GetPlugin(ctx, "example"); err != nil || p.Versions[0].Changelog != "notes" {
		t.Fatal(err)
	}
	if page, err := c.ListCollections(ctx, MarketQuery{}); err != nil || page.Items[0].PluginCount != 1 {
		t.Fatal(err)
	}
	if p, err := c.GetCollection(ctx, "starter"); err != nil || !p.Plugins[0].Available {
		t.Fatal(err)
	}
	if raw, err := c.DownloadCollection(ctx, "starter"); err != nil || len(raw) != 8 {
		t.Fatal(err)
	}
	if counted, err := c.RecordInstall(ctx, "example", "1.0.0", "installation"); err != nil || counted {
		t.Fatal(err)
	}
	host := MarketHost{APIVersion: 1, Version: "2.1.5-beta"}
	v, err := c.ResolveVersion(ctx, "example", host)
	if err != nil || v == nil || v.Version.Version != "1.10.0-rc.10" || v.Warning == nil {
		t.Fatalf("%+v %v", v, err)
	}
	if raw, err := c.DownloadVerified(ctx, *v); err != nil || string(raw) != "PK\x03\x04test" {
		t.Fatal(err)
	}
	updates, err := c.CheckUpdates(ctx, map[string]string{"example": "1.9.9", "local": "1.0.0"}, host)
	if err != nil || updates["example"].Update == nil || updates["local"].Revocation.Action != "disable" {
		t.Fatal(updates, err)
	}
	for _, bad := range []MarketVersion{
		{Version: "1.10.0", URL: v.Version.URL, Size: 8, SHA256: v.Version.SHA256},
		{Version: "1.0.0", URL: v.Version.URL, Size: 8, SHA256: strings.Repeat("0", 64)},
		{Version: "1.0.0", URL: v.Version.URL, Size: 7, SHA256: v.Version.SHA256},
	} {
		v.Version = bad
		if _, err := c.DownloadVerified(ctx, *v); err == nil {
			t.Fatal("unsafe version accepted")
		}
	}
}

func TestMarketFallbackAndIsolation(t *testing.T) {
	ctx := context.Background()
	host := MarketHost{Version: "2.1.0", APIVersion: 1}
	c := mockMarket(t, func(f *fixture) {
		p := &f.Index.Plugins[0]
		p.Versions = make([]MarketVersion, 20)
		for i := range p.Versions {
			p.Versions[i] = MarketVersion{Version: fmt.Sprintf("3.0.%d", i), APIVersion: 2}
		}
	})
	u, err := c.CheckUpdates(ctx, map[string]string{"example": "0.1.0"}, host)
	if err != nil || u["example"].Update.Version.Version != "0.9.0" {
		t.Fatal(u, err)
	}
	if _, err := c.GetPlugin(ctx, "../author"); err == nil {
		t.Fatal("accepted invalid key")
	}
	for _, change := range []func(*fixture){
		func(f *fixture) { f.Index.Tenant = "other" },
		func(f *fixture) { f.Revocations.Revision++ },
		func(f *fixture) { f.Revocations.Schema = 2 },
	} {
		if _, err := mockMarket(t, change).CheckUpdates(ctx, nil, host); err == nil {
			t.Fatal("invalid snapshot accepted")
		}
	}
}
