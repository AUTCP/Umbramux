package cli

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/exporter"
)

func runFleetCmd(app *App, args []string) {
	jsonMode := hasJSONFlag(args)
	clean := stripJSONFlag(args)
	if len(clean) == 0 {
		msg := "usage: umbramux fleet <topology|sub|apply|cert-push> [flags] [--json]"
		if jsonMode {
			emitJSONErr(1, "MISSING_ARG", msg, nil)
		}
		log.Fatal(msg)
	}
	switch clean[0] {
	case "topology", "ls":
		servers := app.Store.ListServers()
		out := make([]map[string]any, 0, len(servers))
		for _, srv := range servers {
			out = append(out, map[string]any{
				"id":                    srv.ID,
				"name":                  srv.Name,
				"is_local":              srv.IsLocal,
				"role":                  srv.Role,
				"region":                srv.Region,
				"tags":                  srv.Tags,
				"healthy":               srv.Healthy,
				"disclosure_level":      srv.DisclosureLevel,
				"reverse_control_scope": srv.ReverseControlScope,
				"token_scope":           srv.TokenScope,
			})
		}
		if jsonMode {
			emitJSONOK(out)
			return
		}
		printJSON(out)

	case "sub":
		fs := flag.NewFlagSet("fleet sub", flag.ContinueOnError)
		format := fs.String("format", "v2rayn", "")
		targets := fs.String("targets", "all", "")
		if err := fs.Parse(clean[1:]); err != nil {
			if jsonMode {
				emitJSONErr(1, "INVALID_FLAGS", err.Error(), nil)
			}
			log.Fatal(err)
		}
		resp, err := fleetLocalDaemonCall(app, http.MethodGet, "/api/v1/admin/fleet/sub/"+url.PathEscape(*format)+"?json=1&targets="+url.QueryEscape(*targets), nil)
		if err != nil {
			ct, body, rErr := exporter.RenderSubscription(*format, app.Store.ListNodes())
			if rErr != nil {
				if jsonMode {
					emitJSONErr(2, "SUB_RENDER_FAILED", rErr.Error(), nil)
				}
				must(rErr)
			}
			fallback := map[string]any{"format": *format, "targets": []string{"local"}, "content_type": ct, "body": body, "offline_fallback": true}
			if jsonMode {
				emitJSONOK(fallback)
				return
			}
			fmt.Print(body)
			return
		}
		if jsonMode {
			emitJSONOK(resp)
			return
		}
		if bodyStr, ok := resp["body"].(string); ok {
			fmt.Print(bodyStr)
			return
		}
		printJSON(resp)

	case "apply":
		fs := flag.NewFlagSet("fleet apply", flag.ContinueOnError)
		filePath := fs.String("file", "", "")
		targets := fs.String("targets", "all", "")
		dryRun := fs.Bool("dry-run", false, "")
		strict := fs.Bool("strict", true, "")
		if err := fs.Parse(clean[1:]); err != nil {
			if jsonMode {
				emitJSONErr(1, "INVALID_FLAGS", err.Error(), nil)
			}
			log.Fatal(err)
		}
		if strings.TrimSpace(*filePath) == "" {
			msg := "usage: umbramux fleet apply --file <spec.json> --targets <all|tag:...|id> [--dry-run] [--strict] [--json]"
			if jsonMode {
				emitJSONErr(1, "MISSING_ARG", msg, nil)
			}
			log.Fatal(msg)
		}
		raw, err := os.ReadFile(*filePath)
		if err != nil {
			if jsonMode {
				emitJSONErr(2, "READ_FAILED", err.Error(), nil)
			}
			must(err)
		}
		var doc any
		if err := json.Unmarshal(raw, &doc); err != nil {
			if jsonMode {
				emitJSONErr(2, "INVALID_JSON", err.Error(), nil)
			}
			must(err)
		}
		resp, err := fleetLocalDaemonCall(app, http.MethodPost, "/api/v1/admin/fleet/batch-apply", map[string]any{
			"targets":  *targets,
			"document": doc,
			"dry_run":  *dryRun,
			"strict":   *strict,
		})
		if err != nil {
			if jsonMode {
				emitJSONErr(2, "FLEET_APPLY_FAILED", err.Error(), resp)
			}
			must(err)
		}
		if jsonMode {
			emitJSONOK(resp)
			return
		}
		printJSON(resp)

	case "cert-push":
		fs := flag.NewFlagSet("fleet cert-push", flag.ContinueOnError)
		domain := fs.String("domain", "", "")
		targets := fs.String("targets", "all", "")
		if err := fs.Parse(clean[1:]); err != nil {
			if jsonMode {
				emitJSONErr(1, "INVALID_FLAGS", err.Error(), nil)
			}
			log.Fatal(err)
		}
		if strings.TrimSpace(*domain) == "" {
			msg := "usage: umbramux fleet cert-push --domain <domain> --targets <all|tag:...|id> [--json]"
			if jsonMode {
				emitJSONErr(1, "MISSING_ARG", msg, nil)
			}
			log.Fatal(msg)
		}
		resp, err := fleetLocalDaemonCall(app, http.MethodPost, "/api/v1/admin/fleet/certs/distribute", map[string]any{
			"domain":  *domain,
			"targets": *targets,
		})
		if err != nil {
			if jsonMode {
				emitJSONErr(2, "FLEET_CERT_PUSH_FAILED", err.Error(), resp)
			}
			must(err)
		}
		if jsonMode {
			emitJSONOK(resp)
			return
		}
		printJSON(resp)

	default:
		msg := fmt.Sprintf("unknown fleet subcommand %q (use topology|sub|apply|cert-push)", clean[0])
		if jsonMode {
			emitJSONErr(1, "UNKNOWN_SUBCOMMAND", msg, nil)
		}
		log.Fatal(msg)
	}
}

func fleetLocalDaemonCall(app *App, method, path string, payload any) (map[string]any, error) {
	sec, err := config.LoadOrCreateIPCSecret(app.Cfg.DataDir)
	if err != nil {
		return nil, err
	}
	listen := strings.TrimSpace(app.Cfg.EffectiveListenAddr())
	if listen == "" {
		listen = "127.0.0.1:8080"
	}
	if host, port, sErr := net.SplitHostPort(listen); sErr == nil {
		if host == "" || host == "0.0.0.0" || host == "::" || host == "*" {
			listen = net.JoinHostPort("127.0.0.1", port)
		}
	} else if strings.HasPrefix(listen, ":") {
		listen = "127.0.0.1" + listen
	}
	scheme := "http"
	if app.Cfg.UsesTLS() {
		scheme = "https"
	}
	var rdr io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, scheme+"://"+listen+path, rdr)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+sec)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{Timeout: 45 * time.Second}
	if scheme == "https" {
		client.Transport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return out, fmt.Errorf("daemon returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return out, nil
}
