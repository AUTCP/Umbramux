package internal_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/umbramux/umbramux/internal/version"
	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/webui"
)

func TestAppRuntimeCenterFourSubtabsAndSandboxTierUI(t *testing.T) {
	mf := version.GetManifest()
	if mf.Master != contract.Master {
		t.Fatalf("expected Master %s, got %q", contract.Master, mf.Master)
	}

	uiHandler := webui.Handler()
	for _, tc := range []struct {
		path string
		want []string
	}{
		{
			path: "/",
			want: []string{"v" + contract.Master, "App &amp; Runtime Center"},
		},
		{
			path: "/app-core.js",
			want: []string{
				`sites: "templates"`,
				`supplementFilter: "all"`,
				`composerEditionFilter: "all"`,
				"App & Runtime Center",
			},
		},
		{
			path: "/app.js",
			want: []string{contract.Master},
		},
		{
			path: "/tab-apps.js",
			want: []string{
				"renderSitesSubTemplates",
				"renderSitesSubSettings",
				"switchSitesSubTab",
				"app-subnav",
				"/runtime/supplement",
				"/runtime/settings",
				"saveRuntimeCoreSettings",
				"addCustomCoreURL",
				"ltr-tech",
			},
		},
		{
			path: "/tab-apps-store.js",
			want: []string{
				"renderSitesSubThirdParty",
				"app-gate-card",
				"app-risk-banner",
				"/appstore/sources",
				"/appstore/disclaimer/accept",
				"/appstore/scan-compose",
				"confirmAcceptAppStoreDisclaimer",
				"runComposeSecurityScan",
				"addCustomStoreSource",
			},
		},
		{
			path: "/tab-apps-composer.js",
			want: []string{
				"renderSitesSubComposer",
				"sup-mod-grid",
				"/runtime/supplement/pull",
				"pullSelectedSupplements",
				"upgradeEditionToFullNow",
			},
		},
		{
			path: "/tab-docker.js",
			want: []string{
				"sb-pkg-full",
				"renderSandboxPkgPresetsHTML",
				"badge-dashed",
				"ltr-tech",
			},
		},
		{
			path: "/styles.css",
			want: []string{".ltr-tech", "unicode-bidi: isolate"},
		},
		{
			path: "/styles-views.css",
			want: []string{
				".app-subnav",
				".app-subtab-btn",
				".app-gate-card",
				".app-risk-banner",
				".sup-mod-grid",
				".sup-mod-card",
				".sb-pkg-full",
			},
		},
		{
			path: "/locales/zh-TW.json",
			want: []string{
				"App & Runtime Center",
				"1. Template Apps",
				"2. Third-Party Apps",
				"3. Custom Composer & Supplement",
				"4. Runtime & Sources",
				"Kernel & Component Supplement Assistant",
				"Compose Static Security & Permission Scanner",
				"C/C++ Build Toolchain",
				"Database CLI Clients",
			},
		},
	} {
		rr := httptest.NewRecorder()
		uiHandler.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("GET %s returned %d", tc.path, rr.Code)
		}
		body := rr.Body.String()
		for _, tok := range tc.want {
			if !strings.Contains(body, tok) {
				t.Fatalf("Web UI asset %s missing expected token %q", tc.path, tok)
			}
		}
	}
}
