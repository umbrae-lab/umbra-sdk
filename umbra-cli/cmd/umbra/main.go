// Command umbra manages one Umbra author session and project-scoped uploads.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"time"

	umbra "github.com/Umbrae-Labs/umbra-sdk/umbra-go"
)

// Release builds set version with -ldflags "-X main.version=...".
var version = "dev"

const usage = `Usage: umbra <command> [--json] [--non-interactive]

  --version
  login | whoami | logout
  market list
  market categories --market KEY
  market search --market KEY [--category KEY] [--page N] [QUERY]
  plugin list
  plugin claim --market KEY --plugin KEY --categories a,b [--reason TEXT] [--repository URL]
  plugin link --market KEY --plugin KEY [--relink]
  plugin info | plugin status | plugin versions
  plugin withdraw VERSION
  plugin validate FILE.zip
  plugin publish FILE.zip [--changelog TEXT] [--dry-run]

Only login opens a browser. Run link in the project root. Publishing always
uses ./umbra.json. Set UMBRA_PUBLISH_TOKEN for upload-only authentication.`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	status := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(status)
}

type failure struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	HTTP    int    `json:"httpStatus,omitempty"`
	API     int    `json:"apiCode,omitempty"`
}

func run(ctx context.Context, args []string, out, stderr io.Writer) int {
	structured := slices.Contains(args, "--json")
	noninteractive := slices.Contains(args, "--non-interactive")
	args = slices.DeleteFunc(args, func(s string) bool { return s == "--json" || s == "--non-interactive" })
	if len(args) == 1 && (args[0] == "--version" || args[0] == "version") {
		if structured {
			_ = json.NewEncoder(out).Encode(map[string]any{"success": true, "data": map[string]string{"version": version}})
		} else {
			fmt.Fprintln(out, version)
		}
		return 0
	}
	if len(args) == 0 || slices.Contains(args, "--help") || args[0] == "help" || args[0] == "-h" {
		if structured {
			_ = json.NewEncoder(out).Encode(map[string]any{"success": true, "data": usage})
		} else {
			fmt.Fprintln(out, usage)
		}
		return 0
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	data, err := execute(ctx, args, noninteractive)
	if err != nil {
		f := failure{Code: "command_failed", Message: err.Error()}
		switch {
		case errors.Is(err, errBindingMismatch):
			f.Code = "binding_mismatch"
		case errors.Is(err, errVersionConflict):
			f.Code = "version_conflict"
		}
		var apiErr *umbra.UmbraError
		if errors.As(err, &apiErr) {
			f.Code = string(apiErr.Kind)
			f.HTTP = apiErr.HTTPStatus
			f.API = apiErr.Code
			if apiErr.Code == 6006 {
				f.Code = "version_conflict"
			}
			if apiErr.Kind == umbra.ErrAuth {
				f.Message = "authorization failed, run umbra login"
			}
		}
		if structured {
			_ = json.NewEncoder(out).Encode(map[string]any{"success": false, "error": f})
		} else {
			fmt.Fprintln(stderr, f.Message)
		}
		return 1
	}
	enc := json.NewEncoder(out)
	if structured {
		data = map[string]any{"success": true, "data": data}
	} else {
		enc.SetIndent("", "  ")
	}
	if err := enc.Encode(data); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func execute(ctx context.Context, args []string, noninteractive bool) (any, error) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, err
	}
	client, err := cfg.client(keyringStore{cfg})
	if err != nil {
		return nil, err
	}
	if len(args) == 1 {
		switch args[0] {
		case "login":
			if noninteractive {
				return nil, errors.New("login requires a browser")
			}
			if _, err := client.Auth.Login(ctx); err != nil {
				return nil, err
			}
			return client.Market.Author(ctx)
		case "whoami":
			return client.Market.Author(ctx)
		case "logout":
			return "signed out", client.Auth.Logout(ctx)
		}
		return nil, errors.New("unknown or incomplete command, see umbra --help")
	}
	return command(ctx, client.Market, args)
}

func command(ctx context.Context, m *umbra.MarketClient, args []string) (any, error) {
	cmd := strings.Join(args[:2], " ")
	rest := args[2:]
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var market, key, categories, reason, repository, category, notes string
	var dryRun, relink bool
	var page int
	switch cmd {
	case "market categories", "market search", "plugin link", "plugin claim":
		fs.StringVar(&market, "market", "", "market key")
		if cmd == "plugin link" || cmd == "plugin claim" {
			fs.StringVar(&key, "plugin", "", "plugin key")
		}
		if cmd == "plugin link" {
			fs.BoolVar(&relink, "relink", false, "replace an existing binding")
		}
		if cmd == "plugin claim" {
			fs.StringVar(&categories, "categories", "", "comma-separated categories")
			fs.StringVar(&reason, "reason", "", "application reason")
			fs.StringVar(&repository, "repository", "", "repository URL")
		}
		if cmd == "market search" {
			fs.StringVar(&category, "category", "", "category key")
			fs.IntVar(&page, "page", 1, "page number")
		}
	case "plugin publish":
		for i, arg := range rest {
			if (arg == "--changelog" || arg == "-changelog") && i+1 < len(rest) && strings.HasPrefix(rest[i+1], "-") {
				return nil, errors.New("use --changelog=TEXT for notes starting with a dash")
			}
		}
		fs.BoolVar(&dryRun, "dry-run", false, "check without uploading")
		fs.StringVar(&notes, "changelog", "", "release notes")
	case "market list", "plugin list", "plugin info", "plugin status", "plugin versions", "plugin validate", "plugin withdraw":
	default:
		return nil, errors.New("unknown command, see umbra --help")
	}
	// Accept either ZIP/QUERY first or flags first. Reject all extra arguments.
	var positional []string
	if len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
		positional = append(positional, rest[0])
		rest = rest[1:]
	}
	if err := fs.Parse(rest); err != nil {
		return nil, err
	}
	positional = append(positional, fs.Args()...)
	if fs.Lookup("market") != nil && (!validMarket.MatchString(market) || market == "author" || market == "dev") {
		return nil, errors.New("a valid --market is required")
	}
	if fs.Lookup("plugin") != nil && !validKey.MatchString(key) {
		return nil, errors.New("a valid --plugin is required")
	}
	switch cmd {
	case "plugin validate", "plugin publish":
		if len(positional) != 1 {
			return nil, errors.New("expected one ZIP file")
		}
		return publish(ctx, m, positional[0], notes, cmd == "plugin validate", dryRun)
	case "market search":
		if len(positional) > 1 || page < 1 {
			return nil, errors.New("expected an optional query and a positive page number")
		}
		return m.Search(ctx, market, strings.Join(positional, ""), category, page)
	}
	if cmd == "plugin withdraw" {
		if len(positional) != 1 {
			return nil, errors.New("specify one pending version to withdraw")
		}
		b, err := readBinding()
		if err != nil {
			return nil, err
		}
		p, err := b.verify(ctx, m)
		if err != nil {
			return nil, err
		}
		for _, v := range p.Versions {
			if v.Version == positional[0] && v.Status == "pending" {
				if err := m.Withdraw(ctx, p.ID, v.Version); err != nil {
					return nil, err
				}
				return map[string]any{"plugin": b, "withdrawn": v.Version}, nil
			}
		}
		return nil, errors.New("pending version not found")
	}
	if len(positional) != 0 {
		return nil, errors.New("unexpected arguments")
	}
	switch cmd {
	case "market list":
		return m.Markets(ctx)
	case "market categories":
		return m.Categories(ctx, market)
	case "plugin list":
		return m.Plugins(ctx)
	case "plugin link":
		return link(ctx, m, market, key, relink)
	case "plugin claim":
		if categories == "" {
			return nil, errors.New("--categories is required")
		}
		return m.Claim(ctx, umbra.ClaimPluginInput{Market: market, PluginKey: key, Categories: strings.Split(categories, ","), Reason: reason, Repository: repository})
	default:
		b, err := readBinding()
		if err != nil {
			return nil, err
		}
		p, err := b.verify(ctx, m)
		if err != nil {
			return nil, err
		}
		if cmd == "plugin versions" {
			return p.Versions, nil
		}
		return p, nil
	}
}
