package umbra

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestMarketCatalogAndAuthor(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/market/lunabox/plugins", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Umbra-Client-Id") != "umbra-cli" || r.Header.Get("Authorization") != "" || r.URL.Query().Get("q") != "a+b" || r.URL.Query().Get("category") != "metadata" || r.URL.Query().Get("page") != "2" {
			t.Error("unexpected public query or authorization")
		}
		fmt.Fprint(w, `{"code":0,"data":{"items":[{"id":"example","market":"lunabox"}],"total":1}}`)
	})
	mux.HandleFunc("POST /api/v1/market/author/plugins", func(w http.ResponseWriter, r *http.Request) {
		var claim ClaimPluginInput
		if err := json.NewDecoder(r.Body).Decode(&claim); err != nil || claim.Market != "lunabox" || claim.PluginKey != "example" || r.Header.Get("Authorization") != "Bearer author" {
			t.Error("invalid claim")
		}
		fmt.Fprint(w, `{"code":0,"data":{"id":9,"market":"lunabox","plugin_key":"example","status":"pending"}}`)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	store := NewMemoryTokenStore()
	if err := store.Save(t.Context(), &TokenSet{AccessToken: "author"}); err != nil {
		t.Fatal(err)
	}
	c, err := New(Config{BaseURL: server.URL, ClientID: "umbra-cli", RedirectURI: "http://127.0.0.1:43827/auth/callback", TokenStore: store})
	if err != nil {
		t.Fatal(err)
	}
	page, err := c.Market.Search(t.Context(), "lunabox", "a+b", "metadata", 2)
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != "example" {
		t.Fatalf("catalog: %+v %v", page, err)
	}
	p, err := c.Market.Claim(t.Context(), ClaimPluginInput{Market: "lunabox", PluginKey: "example", Categories: []string{"metadata"}})
	if err != nil || p.ID != 9 || p.Status != "pending" {
		t.Fatalf("claim: %+v %v", p, err)
	}
}

func TestMarketUploadRejectsRedirectAndInvalidReceipt(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.FormValue("market") != "lunabox" || r.Header.Get("Authorization") != "Bearer umbra_mpt_test" {
			t.Error("unexpected market or token")
		}
		if r.URL.Path == "/api/v1/market/author/plugins/1/versions" {
			http.Redirect(w, r, "/other", http.StatusTemporaryRedirect)
			return
		}
		fmt.Fprint(w, `{"code":0,"data":{"plugin_id":2,"status":"published","version":"1.0.0","sha256":"wrong"}}`)
	}))
	defer server.Close()
	c, err := New(Config{BaseURL: server.URL, ClientID: "umbra-cli", RedirectURI: "http://127.0.0.1:43827/auth/callback"})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []uint64{1, 2} {
		_, err = c.Market.Upload(t.Context(), UploadPluginInput{Market: "lunabox", PluginID: id, Version: "1.0.0", Package: []byte("test"), PublishToken: "umbra_mpt_test"})
		if err == nil {
			t.Fatalf("invalid upload succeeded for plugin %d", id)
		}
	}
	if requests.Load() != 2 {
		t.Fatal("upload followed redirect or retried")
	}
}
