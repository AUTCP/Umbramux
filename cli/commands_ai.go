package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/umbramux/umbramux/umbramux-core/spec"
)

func runAICmd(app *App, args []string) {
	jsonMode := hasJSONFlag(args)
	clean := stripJSONFlag(args)
	if len(clean) == 0 {
		msg := "usage: umbramux ai <bundle|guide> [--redact] [--no-redact] [--json]"
		if jsonMode {
			emitJSONErr(1, "MISSING_ARG", msg, nil)
		}
		log.Fatal(msg)
	}
	switch clean[0] {
	case "guide":
		if jsonMode {
			emitJSONOK(map[string]any{"guide": spec.AIGuideText})
			return
		}
		fmt.Print(spec.AIGuideText)
	case "bundle":
		fs := flag.NewFlagSet("ai bundle", flag.ContinueOnError)
		redactFlag := fs.Bool("redact", true, "")
		noRedact := fs.Bool("no-redact", false, "")
		outFile := fs.String("out", "", "")
		if err := fs.Parse(clean[1:]); err != nil {
			if jsonMode {
				emitJSONErr(1, "INVALID_FLAGS", err.Error(), nil)
			}
			log.Fatal(err)
		}
		redact := *redactFlag && !*noRedact
		bundle := spec.BuildAIBundle(app.Cfg, app.Store, app.PortMgr, app.Monitor, redact)
		if strings.TrimSpace(*outFile) != "" {
			raw, err := json.MarshalIndent(bundle, "", "  ")
			if err != nil {
				if jsonMode {
					emitJSONErr(2, "ENCODE_FAILED", err.Error(), nil)
				}
				must(err)
			}
			if err := os.WriteFile(*outFile, raw, 0600); err != nil {
				if jsonMode {
					emitJSONErr(2, "WRITE_FAILED", err.Error(), nil)
				}
				must(err)
			}
			if jsonMode {
				emitJSONOK(map[string]any{"written": *outFile, "redacted": redact})
				return
			}
			fmt.Printf("Wrote AI bundle (%v redacted) to %s\n", redact, *outFile)
			return
		}
		if jsonMode {
			emitJSONOK(bundle)
			return
		}
		printJSON(bundle)
	default:
		msg := fmt.Sprintf("unknown ai subcommand %q (use bundle|guide)", clean[0])
		if jsonMode {
			emitJSONErr(1, "UNKNOWN_SUBCOMMAND", msg, nil)
		}
		log.Fatal(msg)
	}
}

func runTokenCmd(app *App, args []string) {
	jsonMode := hasJSONFlag(args)
	clean := stripJSONFlag(args)
	if len(clean) == 0 || clean[0] == "ls" || clean[0] == "list" {
		list := app.Cfg.ListScopedTokens()
		if jsonMode {
			emitJSONOK(list)
			return
		}
		printJSON(list)
		return
	}
	switch clean[0] {
	case "create", "add":
		fs := flag.NewFlagSet("token create", flag.ContinueOnError)
		name := fs.String("name", "ai-agent", "")
		scope := fs.String("scope", "readonly", "")
		peerID := fs.String("peer-id", "", "")
		if err := fs.Parse(clean[1:]); err != nil {
			if jsonMode {
				emitJSONErr(1, "INVALID_FLAGS", err.Error(), nil)
			}
			log.Fatal(err)
		}
		rec, plain, err := app.Cfg.CreateScopedTokenForPeer(*name, *scope, *peerID)
		if err != nil {
			if jsonMode {
				emitJSONErr(2, "TOKEN_CREATE_FAILED", err.Error(), nil)
			}
			must(err)
		}
		res := map[string]any{"token": rec, "secret": plain, "show_once": true}
		if jsonMode {
			emitJSONOK(res)
			return
		}
		printJSON(res)
	case "revoke", "rm", "del":
		if len(clean) < 2 || strings.TrimSpace(clean[1]) == "" {
			msg := "usage: umbramux token revoke <token-id> [--json]"
			if jsonMode {
				emitJSONErr(1, "MISSING_ARG", msg, nil)
			}
			log.Fatal(msg)
		}
		if err := app.Cfg.RevokeScopedToken(clean[1]); err != nil {
			if jsonMode {
				emitJSONErr(2, "TOKEN_REVOKE_FAILED", err.Error(), nil)
			}
			must(err)
		}
		res := map[string]any{"revoked": true, "id": clean[1]}
		if jsonMode {
			emitJSONOK(res)
			return
		}
		printJSON(res)
	default:
		msg := fmt.Sprintf("unknown token subcommand %q (use ls|create|revoke)", clean[0])
		if jsonMode {
			emitJSONErr(1, "UNKNOWN_SUBCOMMAND", msg, nil)
		}
		log.Fatal(msg)
	}
}
