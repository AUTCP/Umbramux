package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/umbramux/umbramux/pkg/contract"
)

type replaceRule struct {
	re  *regexp.Regexp
	rep string
}

func main() {
	rootDir := flag.String("root", ".", "repository root")
	flag.Parse()
	args := flag.Args()
	if len(args) < 1 || len(args) > 2 {
		fatalf("usage: bump-version [-root .] <semver> [YYYYMMDD]")
	}
	newVer := strings.TrimPrefix(strings.TrimSpace(args[0]), "v")
	if !contract.IsValidSemVer(newVer) {
		fatalf("invalid pure 3-part SemVer: %q", newVer)
	}
	newDate := contract.BuildDate
	if len(args) == 2 {
		newDate = strings.TrimSpace(args[1])
	}
	if !contract.IsValidBuildDate(newDate) {
		fatalf("invalid 8-digit build date YYYYMMDD: %q", newDate)
	}

	const sv = `[0-9]+\.[0-9]+\.[0-9]+(?:-(?:alpha|beta|rc|dev|pre)(?:\.[0-9]+)?)?`
	updates := []struct {
		rel   string
		rules []replaceRule
	}{
		{
			rel: "pkg/contract/version.go",
			rules: []replaceRule{
				{regexp.MustCompile(`const Master = "` + sv + `"`), `const Master = "` + newVer + `"`},
				{regexp.MustCompile(`const BuildDate = "[0-9]{8}"`), `const BuildDate = "` + newDate + `"`},
			},
		},
		{
			rel: "pkg/contract/contract_test.go",
			rules: []replaceRule{
				{regexp.MustCompile(`if Master != "` + sv + `"`), `if Master != "` + newVer + `"`},
				{regexp.MustCompile(`expected Master=` + sv), `expected Master=` + newVer},
				{regexp.MustCompile(`BuildDate != "[0-9]{8}"`), `BuildDate != "` + newDate + `"`},
				{regexp.MustCompile(`DisplayVersion\(\) != "v` + sv + ` \([0-9]{8}\)"`), `DisplayVersion() != "v` + newVer + ` (` + newDate + `)"`},
			},
		},
		{
			rel: "webui/assets/index.html",
			rules: []replaceRule{
				{regexp.MustCompile(`id="sidebar-version"([^>]*)>v` + sv + `</div>`), `id="sidebar-version"${1}>v` + newVer + `</div>`},
			},
		},
		{
			rel: "webui/assets/app.js",
			rules: []replaceRule{
				{regexp.MustCompile(`(data|me)\.version \|\| "` + sv + `"`), `${1}.version || "` + newVer + `"`},
			},
		},
		{
			rel: "install.sh",
			rules: []replaceRule{
				{regexp.MustCompile(`echo "v` + sv + `"`), `echo "v` + newVer + `"`},
				{regexp.MustCompile(`"pack_version": "` + sv + `"`), `"pack_version": "` + newVer + `"`},
				{regexp.MustCompile(`\(Renew : v` + sv + ` · Root Language\)`), `(Renew : v` + newVer + ` · Root Language)`},
				{regexp.MustCompile(`\(Renew : v` + sv + ` · Plugin Follow · Latest\)`), `(Renew : v` + newVer + ` · Plugin Follow · Latest)`},
			},
		},
		{
			rel: "locales/en-US.json",
			rules: []replaceRule{
				{regexp.MustCompile(`"pack_version": "` + sv + `"`), `"pack_version": "` + newVer + `"`},
			},
		},
		{
			rel: "locales/zh-CN.json",
			rules: []replaceRule{
				{regexp.MustCompile(`"pack_version": "` + sv + `"`), `"pack_version": "` + newVer + `"`},
			},
		},
		{
			rel: "locales/zh-TW.json",
			rules: []replaceRule{
				{regexp.MustCompile(`"pack_version": "` + sv + `"`), `"pack_version": "` + newVer + `"`},
			},
		},
	}

	for _, u := range updates {
		full := filepath.Join(*rootDir, filepath.FromSlash(u.rel))
		raw, err := os.ReadFile(full)
		if err != nil {
			fatalf("read %s: %v", u.rel, err)
		}
		orig := string(raw)
		cur := orig
		for _, r := range u.rules {
			if !r.re.MatchString(cur) {
				fatalf("pattern %s not found in %s", r.re.String(), u.rel)
			}
			cur = r.re.ReplaceAllString(cur, r.rep)
		}
		if cur != orig {
			if err := os.WriteFile(full, []byte(cur), 0o644); err != nil {
				fatalf("write %s: %v", u.rel, err)
			}
			fmt.Printf("Updated %s -> %s (%s)\n", u.rel, newVer, newDate)
		} else {
			fmt.Printf("Unchanged %s (already %s / %s)\n", u.rel, newVer, newDate)
		}
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "bump-version: "+format+"\n", args...)
	os.Exit(1)
}
