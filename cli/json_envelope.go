package cli

import (
	"encoding/json"
	"os"
	"strings"
)

type CLIEnvelope struct {
	OK        bool   `json:"ok"`
	Data      any    `json:"data,omitempty"`
	ErrorCode string `json:"error_code,omitempty"`
	Hint      string `json:"hint,omitempty"`
}

func hasJSONFlag(args []string) bool {
	for _, a := range args {
		if a == "--json" || a == "-json" {
			return true
		}
	}
	return false
}

func stripJSONFlag(args []string) []string {
	out := make([]string, 0, len(args))
	for _, a := range args {
		if a == "--json" || a == "-json" {
			continue
		}
		out = append(out, a)
	}
	return out
}

func EncodeJSONEnvelope(env CLIEnvelope) ([]byte, error) {
	return json.MarshalIndent(env, "", "  ")
}

func emitJSONOK(data any) {
	printJSON(CLIEnvelope{OK: true, Data: data})
}

func emitJSONErr(exitCode int, code, hint string, data any) {
	c := strings.TrimSpace(code)
	if c == "" {
		c = "CLI_ERROR"
	}
	printJSON(CLIEnvelope{
		OK:        false,
		Data:      data,
		ErrorCode: c,
		Hint:      strings.TrimSpace(hint),
	})
	if exitCode <= 0 {
		exitCode = 1
	}
	os.Exit(exitCode)
}
