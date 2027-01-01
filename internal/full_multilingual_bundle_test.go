package internal_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/umbramux/umbramux/i18n"
	"github.com/umbramux/umbramux/internal/version"
	"github.com/umbramux/umbramux/locales"
	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/webui"
)

func TestFullMultilingualPacksBinaryIsolationAndCompleteDocsRefresh(t *testing.T) {
	mf := version.GetManifest()
	if mf.Master != contract.Master {
		t.Fatalf("expected Master %s, got %q", contract.Master, mf.Master)
	}

	builtins := locales.BuiltinCodes()
	if len(builtins) != 3 || builtins[0] != "en-US" || builtins[1] != "zh-CN" || builtins[2] != "zh-TW" {
		t.Fatalf("compiled binary must embed ONLY en-US, zh-CN, and zh-TW, got %v", builtins)
	}
	for _, extCode := range []string{"ja-JP", "ru-RU", "fa-IR", "hbo"} {
		if _, embedded := locales.ReadRaw(extCode); embedded {
			t.Fatalf("external locale %s must NOT be embedded in Go binary", extCode)
		}
	}

	uiH := webui.EmbeddedHandler()
	for _, bcode := range []string{"en-US", "zh-CN", "zh-TW"} {
		rr := httptest.NewRecorder()
		uiH.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/locales/"+bcode+".json", nil))
		if rr.Code != http.StatusOK || !strings.Contains(rr.Header().Get("Content-Type"), "application/json") {
			t.Fatalf("expected embedded %s.json JSON response, got %d %s", bcode, rr.Code, rr.Header().Get("Content-Type"))
		}
	}
	hboRR := httptest.NewRecorder()
	uiH.ServeHTTP(hboRR, httptest.NewRequest(http.MethodGet, "/locales/hbo.json", nil))
	if strings.Contains(hboRR.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("embedded Web UI must NEVER serve hidden /locales/hbo.json as JSON")
	}

	repoRoot := filepath.Clean("..")
	locDir := filepath.Join(repoRoot, "locales")

	enPack, ok := locales.LoadBuiltin("en-US")
	if !ok {
		t.Fatalf("failed to load builtin en-US")
	}
	activeScopes := contract.ActiveScopeVersions()

	allCodes := []string{
		"en-US", "zh-CN", "zh-TW", "ru-RU", "fa-IR", "ar-SA",
		"tr-TR", "ja-JP", "ko-KR", "vi-VN", "th-TH", "id-ID",
		"ms-MY", "hi-IN", "es-419", "pt-BR", "de-DE", "fr-FR",
		"hbo",
	}

	tmpData := t.TempDir()
	tmpLocDir := contract.NewLayout(tmpData).LocalesDir()
	if err := os.MkdirAll(tmpLocDir, 0o755); err != nil {
		t.Fatal(err)
	}

	for _, code := range allCodes {
		pPath := filepath.Join(locDir, code+".json")
		raw, err := os.ReadFile(pPath)
		if err != nil {
			t.Fatalf("missing locale pack %s: %v", pPath, err)
		}
		if len(raw) > 2<<20 {
			t.Fatalf("locale pack %s exceeds 2 MiB limit (%d bytes)", code, len(raw))
		}

		wantDir := contract.LocaleDir(code)
		wantFB := "en-US"
		if code == "zh-TW" {
			wantFB = "zh-CN"
		} else if code == "ms-MY" {
			wantFB = "id-ID"
		}

		doc, st := contract.ValidateLocalePackBytes(raw, pPath, wantDir, wantFB)
		if !st.Loaded || st.Status != "loaded" {
			t.Fatalf("pack %s failed 5-level validation: %+v", code, st)
		}
		if st.SkippedKeys != 0 || len(st.TrippedSurfaces) != 0 || len(st.TrippedScopes) != 0 {
			t.Fatalf("pack %s has guard errors: skipped=%d surfaces=%v scopes=%v", code, st.SkippedKeys, st.TrippedSurfaces, st.TrippedScopes)
		}
		if st.Dir != wantDir || st.Fallback != wantFB || !contract.IsValidSemVer(st.PackVersion) {
			t.Fatalf("pack %s metadata mismatch: dir=%q(want %q) fb=%q(want %q) ver=%q", code, st.Dir, wantDir, st.Fallback, wantFB, st.PackVersion)
		}
		if (code == "en-US" || code == "zh-CN" || code == "zh-TW") && st.PackVersion != contract.Master {
			t.Fatalf("builtin track-1 pack %s pack_version=%q, want %q", code, st.PackVersion, contract.Master)
		}
		for sc, wantVer := range activeScopes {
			if doc.ScopeVersions[sc] != wantVer {
				t.Fatalf("pack %s scope_versions[%q]=%d want %d", code, sc, doc.ScopeVersions[sc], wantVer)
			}
		}

		if len(doc.CLI) != len(enPack.CLI) {
			t.Fatalf("pack %s CLI key count=%d, want %d", code, len(doc.CLI), len(enPack.CLI))
		}
		if len(doc.UI) != len(enPack.UI) {
			t.Fatalf("pack %s UI key count=%d, want %d", code, len(doc.UI), len(enPack.UI))
		}

		if code == "en-US" {
			continue
		}

		for k, base := range enPack.CLI {
			ent, exists := doc.CLI[k]
			if !exists || strings.TrimSpace(ent.Text) == "" {
				t.Fatalf("pack %s missing CLI key %q", code, k)
			}
			wantHash := contract.SourceTextHash(base.Text)
			if ent.Hash != wantHash {
				t.Fatalf("pack %s CLI %q hash=%q want %q", code, k, ent.Hash, wantHash)
			}
			if !contract.PlaceholdersMatch(base.Text, ent.Text) {
				t.Fatalf("pack %s CLI %q placeholder mismatch", code, k)
			}
		}
		for k, base := range enPack.UI {
			ent, exists := doc.UI[k]
			if !exists || strings.TrimSpace(ent.Text) == "" {
				t.Fatalf("pack %s missing UI key %q", code, k)
			}
			wantHash := contract.SourceTextHash(base.Text)
			if ent.Hash != wantHash {
				t.Fatalf("pack %s UI %q hash=%q want %q", code, k, ent.Hash, wantHash)
			}
			if !contract.PlaceholdersMatch(base.Text, ent.Text) {
				t.Fatalf("pack %s UI %q placeholder mismatch", code, k)
			}
		}

		if len(doc.Phrases) < 1000 {
			t.Fatalf("pack %s phrase count=%d below minimum 1000", code, len(doc.Phrases))
		}
		for pk, ent := range doc.Phrases {
			wantHash := contract.SourceTextHash(pk)
			if ent.Hash != wantHash {
				t.Fatalf("pack %s phrase %q hash=%q want %q", code, pk, ent.Hash, wantHash)
			}
			if !contract.PlaceholdersMatch(pk, ent.Text) {
				t.Fatalf("pack %s phrase %q placeholder mismatch", code, pk)
			}
		}
		if len(doc.Prefixes) < 150 {
			t.Fatalf("pack %s prefixes count=%d expected >=150", code, len(doc.Prefixes))
		}
		if len(doc.Regex) < 28 {
			t.Fatalf("pack %s regex count=%d expected >=28", code, len(doc.Regex))
		}
		for _, pair := range doc.Regex {
			if _, rErr := regexp.Compile(pair[0]); rErr != nil {
				t.Fatalf("pack %s invalid regex %q: %v", code, pair[0], rErr)
			}
		}

		if err := os.WriteFile(filepath.Join(tmpLocDir, code+".json"), raw, 0o644); err != nil {
			t.Fatal(err)
		}
		gotM10 := i18n.TWithDataDir(code, "m_10", tmpData)
		if gotM10 == "" || gotM10 == enPack.CLI["m_10"].Text {
			t.Fatalf("pack %s failed live CLI resolution for m_10: got %q", code, gotM10)
		}
		gst := i18n.GuardStatus(code, tmpData)
		if !gst.Loaded || gst.DriftBlockedKeys != 0 || len(gst.TrippedScopes) != 0 || len(gst.TrippedSurfaces) != 0 {
			t.Fatalf("pack %s live GuardStatus unhealthy: %+v", code, gst)
		}
		var roundTrip map[string]any
		if err := json.Unmarshal(raw, &roundTrip); err != nil {
			t.Fatalf("pack %s invalid JSON: %v", code, err)
		}
	}

	pkgRaw, err := os.ReadFile(filepath.Join(repoRoot, "scripts", "package.sh"))
	if err != nil {
		t.Fatal(err)
	}
	pkgStr := string(pkgRaw)
	if !strings.Contains(pkgStr, `if [[ "${base}" == "hbo.json" ]]; then`) || !strings.Contains(pkgStr, `for bcode in en-US zh-CN zh-TW; do`) {
		t.Fatalf("scripts/package.sh must exclude hbo.json from public release bundle and bundle only en-US/zh-CN/zh-TW into umbramux-ui")
	}

	for _, engDoc := range []string{
		"README.md",
		"GOVERNANCE.md",
		"REPO_MAP.md",
		"umbramux-core/README.md",
		"umbramux-core/OPERATIONS.md",
		"umbramux-core/docs/ports-and-tls.md",
		"umbramux-core/docs/security-and-ipc.md",
		"umbramux-core/docs/spec-v1.md",
	} {
		b, rErr := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(engDoc)))
		if rErr != nil {
			t.Fatalf("read %s: %v", engDoc, rErr)
		}
		if !strings.Contains(string(b), "0.6.") && !strings.Contains(string(b), contract.Master) {
			t.Fatalf("English manual %s missing current or 0.6.x version marker", engDoc)
		}
	}

	publicI18nCodes := []string{
		"zh-CN", "zh-TW", "ru-RU", "fa-IR", "ar-SA", "tr-TR",
		"ja-JP", "ko-KR", "vi-VN", "th-TH", "id-ID", "ms-MY",
		"hi-IN", "es-419", "pt-BR", "de-DE", "fr-FR",
	}
	for _, code := range publicI18nCodes {
		rel := filepath.Join(repoRoot, "docs", "i18n", "README."+code+".md")
		raw, rErr := os.ReadFile(rel)
		if rErr != nil {
			t.Fatalf("read %s: %v", rel, rErr)
		}
		txt := string(raw)
		if !strings.Contains(txt, "v0.6.4") && !strings.Contains(txt, "v"+contract.Master) {
			t.Fatalf("docs/i18n/README.%s.md not synced to v0.6.4 or v%s", code, contract.Master)
		}
		if strings.Contains(txt, "README.hbo.md") {
			t.Fatalf("public docs/i18n/README.%s.md must NEVER link to hidden README.hbo.md", code)
		}
		if !strings.Contains(txt, "../../README.md") {
			t.Fatalf("docs/i18n/README.%s.md missing link to root ../../README.md", code)
		}
		for _, peer := range publicI18nCodes {
			if peer == code {
				continue
			}
			if !strings.Contains(txt, "README."+peer+".md") {
				t.Fatalf("docs/i18n/README.%s.md missing 18-language nav link to README.%s.md", code, peer)
			}
		}
		if (code == "fa-IR" || code == "ar-SA") && !strings.Contains(txt, `dir="rtl"`) {
			t.Fatalf("RTL guide docs/i18n/README.%s.md missing dir=\"rtl\"", code)
		}
	}

	hboDoc, err := os.ReadFile(filepath.Join(repoRoot, "docs", "i18n", "README.hbo.md"))
	if err != nil {
		t.Fatalf("missing hidden docs/i18n/README.hbo.md: %v", err)
	}
	hboStr := string(hboDoc)
	if !strings.Contains(hboStr, "v0.6.4") || !strings.Contains(hboStr, `dir="rtl"`) || !strings.Contains(hboStr, "הערת תחזוקה") || !strings.Contains(hboStr, "../../README.md") {
		t.Fatalf("hidden docs/i18n/README.hbo.md missing required RTL content")
	}
}
