package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	umbra "github.com/Umbrae-Labs/umbra-sdk/umbra-go"
	"github.com/zalando/go-keyring"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func project(t *testing.T, h http.HandlerFunc) keyringStore {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("UMBRA_PUBLISH_TOKEN", "")
	check(t, os.Unsetenv("UMBRA_PUBLISH_TOKEN"))
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	check(t, os.Mkdir(filepath.Join(dir, "umbra"), 0700))
	check(t, os.WriteFile(filepath.Join(dir, "umbra", "config.json"), []byte(fmt.Sprintf(`{"endpoint":%q}`, srv.URL)), 0600))
	keyring.MockInit()
	cfg, err := loadConfig()
	check(t, err)
	s := keyringStore{cfg}
	check(t, s.Save(t.Context(), &umbra.TokenSet{AccessToken: "test-author"}))
	return s
}

func invoke(t *testing.T, ok bool, args ...string) string {
	t.Helper()
	var out, stderr bytes.Buffer
	exit := run(t.Context(), append(args, "--json", "--non-interactive"), &out, &stderr)
	var result struct {
		Success bool `json:"success"`
	}
	check(t, json.Unmarshal(out.Bytes(), &result))
	if (exit == 0) != ok || result.Success != ok || stderr.Len() != 0 || strings.Contains(out.String(), "test-author") || strings.Contains(out.String(), "umbra_mpt_secret") {
		t.Fatalf("%v exit=%d stdout=%s stderr=%s", args, exit, out.String(), stderr.String())
	}
	return out.String()
}

func makeZip(t *testing.T, id, version string) []byte {
	return zipManifest(t, fmt.Sprintf(`{"id":%q,"version":%q,"name":{"en":"Example"},"apiVersion":1}`, id, version))
}

func zipManifest(t *testing.T, raw string) []byte {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	file, err := z.Create("plugin.json")
	check(t, err)
	_, err = io.WriteString(file, raw)
	check(t, err)
	_, err = z.Create("main.js")
	check(t, err)
	check(t, z.Close())
	check(t, os.WriteFile("plugin.zip", buf.Bytes(), 0600))
	return buf.Bytes()
}

const bound = `{"market":"lunabox","pluginKey":"example","pluginId":42}`

func TestPluginPlatforms(t *testing.T) {
	project(t, nil)
	check(t, os.WriteFile(projectFile, []byte(bound), 0600))
	const template = `{"id":"example","version":"1.0.0","name":{"en":"Demo"},"apiVersion":1,"platforms":%s}`
	for _, value := range []string{"null", "[]", `"darwin"`, `["darwin-x64"]`, `["darwin-arm64","darwin-arm64"]`} {
		zipManifest(t, fmt.Sprintf(template, value))
		if !strings.Contains(invoke(t, false, "plugin", "validate", "plugin.zip"), "platforms") {
			t.Fatalf("expected platform error for %s", value)
		}
	}
	const targets = `["darwin-arm64","linux-amd64"]`
	zipManifest(t, fmt.Sprintf(template, targets))
	if !strings.Contains(invoke(t, true, "plugin", "validate", "plugin.zip"), targets) {
		t.Fatal("missing platforms in preview")
	}
}

func TestBindingAndPublish(t *testing.T) {
	var uploads atomic.Int32
	var mismatch atomic.Bool
	project(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-author" {
			t.Error("missing OAuth credential")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/market/author/plugins":
			fmt.Fprint(w, `{"code":0,"data":{"items":[{"id":21,"market":"other","plugin_key":"example"},{"id":42,"market":"lunabox","plugin_key":"example"}]}}`)
		case "GET /api/v1/market/author/plugins/42":
			market := "lunabox"
			if mismatch.Load() {
				market = "other"
			}
			fmt.Fprintf(w, `{"code":0,"data":{"id":42,"market":%q,"plugin_key":"example","status":"listed","versions":[{"version":"1.10.0","status":"rejected"}]}}`, market)
		case "POST /api/v1/market/author/plugins/42/versions":
			uploads.Add(1)
			if r.FormValue("market") != "lunabox" || r.FormValue("changelog") != "new" {
				t.Error("invalid multipart data")
			}
			file, _, err := r.FormFile("package")
			if err != nil {
				t.Error(err)
				return
			}
			defer file.Close()
			data, err := io.ReadAll(file)
			if err != nil {
				t.Error(err)
				return
			}
			fmt.Fprintf(w, `{"code":0,"data":{"plugin_id":42,"version":"1.11.0","status":"pending","sha256":"%x"}}`, sha256.Sum256(data))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	})
	pub := []string{"plugin", "publish", "plugin.zip"}
	invoke(t, false, pub...)
	invoke(t, true, "plugin", "link", "--market", "lunabox", "--plugin", "example")
	invoke(t, false, "plugin", "link", "--market", "other", "--plugin", "example")
	b, err := readBinding()
	check(t, err)
	if b != (binding{"lunabox", "example", 42}) {
		t.Fatal(b)
	}
	makeZip(t, "different", "1.11.0")
	invoke(t, false, pub...)
	makeZip(t, "example", "1.9.0")
	invoke(t, false, pub...)
	makeZip(t, "example", "1.10.0+build")
	invoke(t, false, pub...)
	makeZip(t, "example", "1.11.0")
	invoke(t, false, append(pub, "--market", "other")...)
	mismatch.Store(true)
	invoke(t, false, pub...)
	mismatch.Store(false)
	invoke(t, true, append(pub, "--dry-run")...)
	if uploads.Load() != 0 {
		t.Fatal("unexpected upload")
	}
	output := invoke(t, true, append(pub, "--changelog", "new")...)
	if uploads.Load() != 1 || !strings.Contains(output, "pending") {
		t.Fatal(output)
	}
	invoke(t, true, "plugin", "link", "--market", "other", "--plugin", "example", "--relink")
	b, err = readBinding()
	check(t, err)
	if b.PluginID != 21 {
		t.Fatal(b)
	}
}

func TestTokenIsUploadOnly(t *testing.T) {
	var calls atomic.Int32
	project(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "POST" || r.URL.Path != "/api/v1/market/author/plugins/42/versions" || r.Header.Get("Authorization") != "Bearer umbra_mpt_secret" || r.FormValue("market") != "lunabox" {
			t.Error("unexpected token request")
		}
		w.WriteHeader(http.StatusConflict)
		fmt.Fprint(w, `{"code":6006,"msg":"version conflict"}`)
	})
	check(t, os.WriteFile(projectFile, []byte(bound), 0600))
	makeZip(t, "example", "1.0.0")
	t.Setenv("UMBRA_PUBLISH_TOKEN", "")
	invoke(t, false, "plugin", "publish", "plugin.zip")
	t.Setenv("UMBRA_PUBLISH_TOKEN", "umbra_mpt_secret")
	invoke(t, true, "plugin", "validate", "plugin.zip")
	if !strings.Contains(invoke(t, true, "plugin", "publish", "--dry-run", "plugin.zip"), `"checks":"local"`) {
		t.Fatal("expected local preview")
	}
	result := invoke(t, false, "plugin", "publish", "plugin.zip")
	if calls.Load() != 1 || !strings.Contains(result, `"apiCode":6006`) {
		t.Fatal(result)
	}
}

func TestSessionScopeAndLogout(t *testing.T) {
	store := project(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/market/author/me":
			fmt.Fprint(w, `{"code":0,"data":{"username":"alice","user_id":1}}`)
		case "/oauth2/revoke":
			w.WriteHeader(http.StatusOK)
		default:
			t.Error(r.URL.Path)
		}
	})
	if !strings.Contains(invoke(t, true, "whoami"), "alice") {
		t.Fatal("missing identity")
	}
	other := keyringStore{config{Endpoint: "https://example.org"}}
	if _, err := other.Load(t.Context()); err == nil {
		t.Fatal("reused credentials on a different origin")
	}
	invoke(t, false, "login")
	invoke(t, true, "logout")
	token, err := store.Load(t.Context())
	check(t, err)
	if token != nil {
		t.Fatal("credential persisted after logout")
	}
	invoke(t, false, "whoami")
}

func TestWithdrawOnlyBoundPendingVersion(t *testing.T) {
	var deletes atomic.Int32
	project(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/market/author/plugins/42":
			fmt.Fprint(w, `{"code":0,"data":{"id":42,"market":"lunabox","plugin_key":"example","versions":[{"version":"1.0.0","status":"published"},{"version":"1.2.0","status":"pending"}]}}`)
		case "DELETE /api/v1/market/author/plugins/42/versions/1.2.0":
			deletes.Add(1)
			fmt.Fprint(w, `{"code":0}`)
		default:
			t.Error(r.URL.Path)
		}
	})
	check(t, os.WriteFile(projectFile, []byte(bound), 0600))
	invoke(t, false, "plugin", "withdraw", "1.0.0")
	invoke(t, true, "plugin", "withdraw", "1.2.0")
	if deletes.Load() != 1 {
		t.Fatalf("withdrawals=%d", deletes.Load())
	}
}

func TestVersionWithoutConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	check(t, os.Mkdir(filepath.Join(dir, "umbra"), 0700))
	check(t, os.WriteFile(filepath.Join(dir, "umbra", "config.json"), []byte("invalid"), 0600))
	var out bytes.Buffer
	if run(t.Context(), []string{"--version"}, &out, &out) != 0 || out.String() != version+"\n" {
		t.Fatal(out.String())
	}
	if !strings.Contains(invoke(t, true, "version"), `"version":"`+version+`"`) {
		t.Fatal("missing version in JSON")
	}
}
