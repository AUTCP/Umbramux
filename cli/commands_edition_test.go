package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestJSONEnvelopeContract(t *testing.T) {
	okBytes, err := EncodeJSONEnvelope(CLIEnvelope{OK: true, Data: map[string]any{"count": 13}})
	if err != nil {
		t.Fatalf("EncodeJSONEnvelope OK: %v", err)
	}
	var parsedOK map[string]any
	if err := json.Unmarshal(okBytes, &parsedOK); err != nil {
		t.Fatalf("invalid OK JSON: %v", err)
	}
	if parsedOK["ok"] != true {
		t.Fatalf("expected ok=true, got %+v", parsedOK)
	}

	errBytes, err := EncodeJSONEnvelope(CLIEnvelope{
		OK:        false,
		ErrorCode: "MODULE_IN_USE",
		Hint:      "stop running instances or re-run with --force",
	})
	if err != nil {
		t.Fatalf("EncodeJSONEnvelope ERR: %v", err)
	}
	var parsedErr CLIEnvelope
	if err := json.Unmarshal(errBytes, &parsedErr); err != nil {
		t.Fatalf("invalid ERR JSON: %v", err)
	}
	if parsedErr.OK || parsedErr.ErrorCode != "MODULE_IN_USE" || !strings.Contains(parsedErr.Hint, "--force") {
		t.Fatalf("unexpected error envelope: %+v", parsedErr)
	}

	if !hasJSONFlag([]string{"preview", "--kernel", "xray", "--json"}) {
		t.Fatal("hasJSONFlag failed to detect --json")
	}
	stripped := stripJSONFlag([]string{"preview", "--json", "--kernel", "xray"})
	if len(stripped) != 3 || hasJSONFlag(stripped) {
		t.Fatalf("stripJSONFlag unexpected result: %+v", stripped)
	}
}
