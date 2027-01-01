package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSplitAndBundleLosslessAndUnder30KB(t *testing.T) {
	repoRoot := filepath.Clean("../..")
	srcLocDir := filepath.Join(repoRoot, "locales")
	tmpLocDir := t.TempDir()

	for _, name := range []string{"en-US.json", "zh-TW.json", "zh-CN.json"} {
		raw, err := os.ReadFile(filepath.Join(srcLocDir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(tmpLocDir, name), raw, 0o644); err != nil {
			t.Fatalf("copy %s: %v", name, err)
		}
	}

	enPack, err := readPack(filepath.Join(tmpLocDir, "en-US.json"))
	if err != nil {
		t.Fatal(err)
	}

	for _, code := range []string{"zh-TW", "zh-CN"} {
		origBytes, err := os.ReadFile(filepath.Join(tmpLocDir, code+".json"))
		if err != nil {
			t.Fatal(err)
		}
		rep, err := splitLocalePack(tmpLocDir, code, defaultMaxChunkBytes)
		if err != nil {
			t.Fatalf("split %s: %v", code, err)
		}
		if rep.ShardCount < 4 {
			t.Fatalf("expected >=4 shards for %s, got %d", code, rep.ShardCount)
		}
		if rep.MaxBytes > defaultMaxChunkBytes {
			t.Fatalf("%s shard max bytes %d exceeded 30KB cap %d", code, rep.MaxBytes, defaultMaxChunkBytes)
		}

		if _, err := bundleLocalePack(tmpLocDir, code, enPack, true); err != nil {
			t.Fatalf("bundle %s: %v", code, err)
		}
		rebuiltBytes, err := os.ReadFile(filepath.Join(tmpLocDir, code+".json"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(origBytes, rebuiltBytes) {
			t.Fatalf("round-trip mismatch for %s (orig=%d rebuilt=%d)", code, len(origBytes), len(rebuiltBytes))
		}
	}
}

func TestDiffTrack1ScopeAndSoftRedlineNonBlocking(t *testing.T) {
	repoRoot := filepath.Clean("../..")
	locDir := filepath.Join(repoRoot, "locales")
	enPack, err := readPack(filepath.Join(locDir, "en-US.json"))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := computeTrack1Diff(locDir, "ja-JP", enPack, nil, false); err == nil {
		t.Fatalf("expected B-layer diff to reject Track-2 ja-JP without -allow-track2")
	}

	cleanRep, err := computeTrack1Diff(locDir, "zh-TW", enPack, nil, false)
	if err != nil {
		t.Fatalf("unexpected diff error for synced zh-TW: %v", err)
	}
	if cleanRep.CLIKeys != 0 || cleanRep.UIKeys != 0 || cleanRep.SoftRedline {
		t.Fatalf("expected zero delta and no soft redline on synced zh-TW, got %+v", cleanRep)
	}

	var bigExtras []string
	for i := 0; i < 320; i++ {
		bigExtras = append(bigExtras, "Synthetic long UI message number "+strings.Repeat("x", 60)+string(rune('A'+(i%26)))+string(rune('0'+(i%10))))
	}
	overRep, err := computeTrack1Diff(locDir, "zh-TW", enPack, bigExtras, false)
	if err != nil {
		t.Fatalf("soft redline must not fail diff execution: %v", err)
	}
	if !overRep.SoftRedline || overRep.DeltaBytes <= softRedlineBytes {
		t.Fatalf("expected soft redline notice when delta > 20KB, got bytes=%d redline=%v", overRep.DeltaBytes, overRep.SoftRedline)
	}
}
