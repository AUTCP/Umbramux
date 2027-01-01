package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/umbramux/umbramux/cli"
	"github.com/umbramux/umbramux/pkg/contract"
)

func TestZeroDepRescueAndCheatsheet(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte("{corrupted"), 0o600); err != nil {
		t.Fatal(err)
	}
	rep := cli.ScanDiskLayout(dir)
	if !rep.ConfigExists || rep.ConfigValidJSON {
		t.Fatalf("expected corrupted config.json detection, got %+v", rep)
	}
	guide := cli.RenderRescueGuide(dir, "zh-TW")
	if !strings.Contains(guide, "umbramux raw reset-config config") || !strings.Contains(guide, "components") {
		t.Fatalf("unexpected rescue guide output:\n%s", guide)
	}
	sheet := cli.RenderCommandCheatsheet("zh-TW")
	if !strings.Contains(sheet, contract.DisplayVersion()) || !strings.Contains(sheet, "umbramux verify") {
		t.Fatalf("expected unified display version %s and umbramux verify in cheatsheet:\n%s", contract.DisplayVersion(), sheet)
	}
}
