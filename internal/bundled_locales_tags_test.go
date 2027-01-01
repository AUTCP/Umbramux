package internal_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/webui"
)

func TestA2BundledLocalesStatusTagsAndAetherHandleFix(t *testing.T) {
	dataDir := t.TempDir()
	locDir := contract.NewLayout(dataDir).LocalesDir()
	if err := os.MkdirAll(locDir, 0o755); err != nil {
		t.Fatal(err)
	}

	repoRoot := filepath.Clean("..")
	for _, code := range []string{"zh-CN", "ja-JP", "ms-MY", "hbo"} {
		raw, err := os.ReadFile(filepath.Join(repoRoot, "locales", code+".json"))
		if err != nil {
			t.Fatalf("read repo locale %s: %v", code, err)
		}
		if err := os.WriteFile(filepath.Join(locDir, code+".json"), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	ann := contract.AnnotatedLocales(dataDir)
	if len(ann) != 20 {
		t.Fatalf("expected 20 AnnotatedLocales slots, got %d", len(ann))
	}
	byCode := map[string]contract.LocaleSlot{}
	for _, s := range ann {
		if s.Code == "aether" || s.EasterEgg {
			t.Fatalf("fake Aether language slot must never appear in AnnotatedLocales(): %+v", s)
		}
		byCode[s.Code] = s
	}
	hboSlot := byCode["hbo"]
	wantHboOutdated := hboSlot.PackVersion != contract.Master
	wantHboLabel := "(Renew : v" + hboSlot.PackVersion + " · Plugin · Latest)"
	if wantHboOutdated {
		wantHboLabel = "(Renew : v" + hboSlot.PackVersion + " · Stagnate · compatible)"
	}
	if hboSlot.Index != 19 || !hboSlot.Installed || hboSlot.Outdated != wantHboOutdated || hboSlot.Dir != "rtl" || hboSlot.StatusLabel != wantHboLabel {
		t.Fatalf("unexpected hbo slot 19: %+v (want label %q)", hboSlot, wantHboLabel)
	}

	en := byCode["en-US"]
	if !en.Installed || en.Outdated || en.PackVersion != contract.Master || en.StatusLabel != "(Renew : v"+contract.Master+" · Root Language)" {
		t.Fatalf("unexpected en-US slot: %+v", en)
	}
	zhTW := byCode["zh-TW"]
	if !zhTW.Installed || zhTW.Outdated || zhTW.PackVersion != contract.Master || zhTW.StatusLabel != "(Renew : v"+contract.Master+" · Plugin Follow · Latest)" {
		t.Fatalf("unexpected zh-TW slot: %+v", zhTW)
	}

	zhCN := byCode["zh-CN"]
	if !zhCN.Installed || zhCN.Outdated || zhCN.PackVersion != contract.Master ||
		zhCN.StatusLabel != "(Renew : v"+contract.Master+" · Plugin Follow · Latest)" ||
		strings.Contains(zhCN.Name, "(External pack)") {
		t.Fatalf("unexpected zh-CN slot: %+v", zhCN)
	}

	ja := byCode["ja-JP"]
	wantJaOutdated := ja.PackVersion != contract.Master
	wantJaLabel := "(Renew : v" + ja.PackVersion + " · Plugin · Latest)"
	if wantJaOutdated {
		wantJaLabel = "(Renew : v" + ja.PackVersion + " · Stagnate · compatible)"
	}
	if !ja.Installed || ja.Outdated != wantJaOutdated || ja.StatusLabel != wantJaLabel {
		t.Fatalf("unexpected ja-JP slot: %+v (want label %q)", ja, wantJaLabel)
	}

	ms := byCode["ms-MY"]
	wantMsOutdated := ms.PackVersion != contract.Master
	wantMsLabel := "(Renew : v" + ms.PackVersion + " · Plugin · Latest)"
	if wantMsOutdated {
		wantMsLabel = "(Renew : v" + ms.PackVersion + " · Stagnate · compatible)"
	}
	if !ms.Installed || ms.Outdated != wantMsOutdated || ms.StatusLabel != wantMsLabel {
		t.Fatalf("unexpected ms-MY slot: %+v (want label %q)", ms, wantMsLabel)
	}

	fr := byCode["fr-FR"]
	if fr.Installed || fr.StatusLabel != "(Plugin · Not installed)" {
		t.Fatalf("unexpected uninstalled fr-FR slot: %+v", fr)
	}

	if err := os.WriteFile(filepath.Join(locDir, "de-DE.json"), []byte("{corrupt"), 0o644); err != nil {
		t.Fatal(err)
	}
	ann2 := contract.AnnotatedLocales(dataDir)
	for _, s := range ann2 {
		if s.Code == "de-DE" {
			if s.Installed || s.StatusLabel != "(Plugin · Invalid)" {
				t.Fatalf("unexpected corrupt de-DE slot: %+v", s)
			}
		}
	}

	_, hboSt := contract.LoadExternalLocalePack(dataDir, "hbo")
	if !hboSt.Loaded || hboSt.Dir != "rtl" {
		t.Fatalf("expected bundled hbo.json to load cleanly in RTL mode: %+v", hboSt)
	}
	hboTag := contract.FormatExternalStatusTag(hboSt, contract.Master)
	wantHboTag := "(Renew : v" + hboSt.PackVersion + " · Plugin · Latest)"
	if hboSt.PackVersion != contract.Master {
		wantHboTag = "(Renew : v" + hboSt.PackVersion + " · Stagnate · compatible)"
	}
	if hboTag != wantHboTag {
		t.Fatalf("unexpected hbo status tag: %q (want %q)", hboTag, wantHboTag)
	}

	pkgRaw, err := os.ReadFile(filepath.Join(repoRoot, "scripts", "package.sh"))
	if err != nil {
		t.Fatal(err)
	}
	pkgStr := string(pkgRaw)
	if !strings.Contains(pkgStr, `mkdir -p "${tdir}/umbramux-ui/locales"`) || !strings.Contains(pkgStr, `cp "${lf}" "${tdir}/umbramux-ui/locales/${base}"`) {
		t.Fatalf("scripts/package.sh must bundle external locale JSONs (incl. unlisted pack) into umbramux-ui/locales/ outside assets/")
	}

	instRaw, err := os.ReadFile(filepath.Join(repoRoot, "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	instStr := string(instRaw)
	if !strings.Contains(instStr, "install_bundled_locales()") || !strings.Contains(instStr, `if [[ "${base}" == "custom.json" ]]`) || !strings.Contains(instStr, `"${base}" == "zh-CN.json"`) {
		t.Fatalf("install.sh must install bundled locales while preserving custom.json, custom/, and Track 1 built-ins")
	}
	if !strings.Contains(instStr, "Root Language") || !strings.Contains(instStr, "Plugin Follow · Latest") || !strings.Contains(instStr, "Stagnate · compatible") {
		t.Fatalf("install.sh must display Root Language, Plugin Follow · Latest, and Stagnate · compatible tags and legend")
	}
	if !strings.Contains(instStr, "19|") || !strings.Contains(instStr, "שלום, זרע אברהם") || strings.Contains(instStr, "AETHER_EOF") {
		t.Fatalf("install.sh must replace slot 19 with Hebrew and greeting, and drop fake Aether language menu")
	}
	if !strings.Contains(instStr, "ancient-hebrew|biblical-hebrew") {
		t.Fatalf("install.sh must retain full Hebrew trigger list")
	}

	for _, rel := range []string{"cli/menu.go", "webui/assets/tab-settings-locale.js"} {
		b, rErr := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(rel)))
		if rErr != nil {
			t.Fatal(rErr)
		}
		txt := string(b)
		if strings.Contains(txt, "original working name") || strings.Contains(txt, "original project name") || strings.Contains(txt, "最初想給本專案起的名字") || strings.Contains(txt, "最初的项目命名灵感") {
			t.Fatalf("%s still contains incorrect Aether project-name text", rel)
		}
	}

	st := newTestStack(t)
	st.srv.SetUIHandler(webui.EmbeddedHandler())
	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/languages", nil)
	req.Header.Set("Authorization", "Bearer "+st.cfg.GetAPIToken())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	rawBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	var payload struct {
		Languages []contract.LocaleSlot `json:"languages"`
	}
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Languages) != 20 || !strings.Contains(payload.Languages[0].StatusLabel, "Root Language") {
		t.Fatalf("GET /languages missing AnnotatedLocales status labels: %+v", payload.Languages[0])
	}

	uiH := webui.EmbeddedHandler()
	rr := httptest.NewRecorder()
	uiH.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/tab-settings.js", nil))
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "slot.status_label") || !strings.Contains(rr.Body.String(), `id="cfg-ui-lang" dir="ltr" data-i18n-skip`) {
		t.Fatalf("tab-settings.js must render English-only status_label with dir=ltr and data-i18n-skip on locale selects")
	}
}
