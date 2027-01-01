package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/umbramux/umbramux/pkg/contract"
)

type localePackDoc struct {
	Meta          contract.LocalePackMeta         `json:"meta"`
	ScopeVersions map[string]int                  `json:"scope_versions"`
	CLI           map[string]contract.LocaleEntry `json:"cli"`
	UI            map[string]contract.LocaleEntry `json:"ui"`
	Phrases       map[string]contract.LocaleEntry `json:"phrases"`
	Prefixes      [][2]string                     `json:"prefixes"`
	Regex         [][2]string                     `json:"regex"`
}

type patchDoc struct {
	CLI      map[string]string `json:"cli,omitempty"`
	UI       map[string]string `json:"ui,omitempty"`
	Phrases  map[string]string `json:"phrases,omitempty"`
	Prefixes [][2]string       `json:"prefixes,omitempty"`
	Regex    [][2]string       `json:"regex,omitempty"`
}

func main() {
	rootDir := flag.String("root", ".", "repository root containing locales/")
	langCode := flag.String("lang", "zh-TW", "target locale code to patch, stamp, split, bundle, or diff")
	patchPath := flag.String("patch", "", "path to JSON patch file to merge into -lang")
	stampTrack1 := flag.Bool("stamp-track1", false, "stamp only Track 1 embedded packs (en-US.json, zh-CN.json, and zh-TW.json)")
	stampAll := flag.Bool("stamp-all", false, "stamp every locale JSON under locales/")
	syncZHCN := flag.Bool("sync-zh-cn", false, "derive and stamp locales/zh-CN.json from locales/zh-TW.json")
	overridesPath := flag.String("overrides", "", "optional JSON override file for -sync-zh-cn (defaults to locales/zh-CN.overrides.json if present)")
	dryRun := flag.Bool("dry-run", false, "validate without writing output files when used with -sync-zh-cn or -bundle")
	splitOne := flag.Bool("split", false, "Layer A: split -lang locale JSON into ~30KB shards under locales/src/<lang>/")
	splitAll := flag.Bool("split-all", false, "Layer A: split all 18 non-English locale JSONs into ~30KB shards under locales/src/")
	bundleOne := flag.Bool("bundle", false, "Layer A: bundle locales/src/<lang>/*.json back into locales/<lang>.json")
	bundleAll := flag.Bool("bundle-all", false, "Layer A: bundle all locales/src/<lang>/ shards back into locales/<lang>.json")
	maxChunkBytes := flag.Int("max-chunk-bytes", defaultMaxChunkBytes, "Layer A target max shard size in bytes (default 30720 = 30KB, rounding down)")
	diffMode := flag.Bool("diff", false, "Layer B: extract Track-1 incremental delta for -lang against en-US with 20KB soft-redline notice")
	extraPhrasesPath := flag.String("extra-phrases", "", "Layer B: optional newline-delimited list of new English phrase keys to include in -diff")
	outPath := flag.String("out", "", "Layer B: optional output file path for -diff JSON payload")
	allowTrack2 := flag.Bool("allow-track2", false, "Layer B: explicitly allow -diff on Track-2 languages (maintainer override only)")
	flag.Parse()

	locDir := filepath.Join(*rootDir, "locales")
	enPath := filepath.Join(locDir, "en-US.json")
	enPack, err := readPack(enPath)
	if err != nil {
		fatalf("read %s: %v", enPath, err)
	}

	if *patchPath != "" {
		patch, err := readPatch(*patchPath)
		if err != nil {
			fatalf("read patch %s: %v", *patchPath, err)
		}
		targetCode := strings.TrimSpace(*langCode)
		if targetCode == "" {
			fatalf("-lang must not be empty")
		}
		targetPath := filepath.Join(locDir, targetCode+".json")
		doc, err := readPack(targetPath)
		if err != nil {
			fatalf("read %s: %v", targetPath, err)
		}
		mergePatch(&doc, patch)
		if targetCode == "en-US" {
			enPack = doc
		}
		if err := stampAndWrite(targetPath, targetCode, doc, enPack); err != nil {
			fatalf("stamp %s: %v", targetCode, err)
		}
		fmt.Printf("Patched and stamped %s\n", filepath.ToSlash(targetPath))
		if !*stampTrack1 && !*stampAll && !*syncZHCN {
			return
		}
	}

	if *syncZHCN {
		twPath := filepath.Join(locDir, "zh-TW.json")
		twDoc, err := readPack(twPath)
		if err != nil {
			fatalf("read %s: %v", twPath, err)
		}
		ovFile := strings.TrimSpace(*overridesPath)
		if ovFile == "" {
			ovFile = filepath.Join(locDir, "zh-CN.overrides.json")
		}
		ov, err := readZHOverrides(ovFile)
		if err != nil {
			fatalf("read overrides %s: %v", ovFile, err)
		}
		cnDoc := convertPackTWToCN(twDoc, ov)
		cnPath := filepath.Join(locDir, "zh-CN.json")
		if *dryRun {
			if err := validateStampedPack(cnPath, "zh-CN", cnDoc, enPack); err != nil {
				fatalf("dry-run sync zh-CN: %v", err)
			}
			fmt.Printf("Dry-run synced zh-CN from zh-TW (%s, cli=%d ui=%d phrases=%d)\n", contract.Master, len(cnDoc.CLI), len(cnDoc.UI), len(cnDoc.Phrases))
		} else {
			if err := stampAndWrite(cnPath, "zh-CN", cnDoc, enPack); err != nil {
				fatalf("sync zh-CN: %v", err)
			}
			fmt.Printf("Synced and stamped %s (%s)\n", filepath.ToSlash(cnPath), contract.Master)
		}
		if !*stampTrack1 && !*stampAll {
			return
		}
	}

	if *splitAll || *splitOne {
		var splitTargets []string
		if *splitAll {
			entries, err := os.ReadDir(locDir)
			if err != nil {
				fatalf("read locales dir: %v", err)
			}
			for _, e := range entries {
				if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") && e.Name() != "en-US.json" {
					splitTargets = append(splitTargets, strings.TrimSuffix(e.Name(), ".json"))
				}
			}
			sort.Strings(splitTargets)
		} else {
			splitTargets = []string{strings.TrimSpace(*langCode)}
		}
		for _, code := range splitTargets {
			rep, err := splitLocalePack(locDir, code, *maxChunkBytes)
			if err != nil {
				fatalf("split %s: %v", code, err)
			}
			fmt.Printf("Split %-6s -> %d shards (min=%.1fKB max=%.1fKB total=%.1fKB)\n",
				rep.Code, rep.ShardCount, float64(rep.MinBytes)/1024.0, float64(rep.MaxBytes)/1024.0, float64(rep.TotalBytes)/1024.0)
		}
		if !*bundleAll && !*bundleOne && !*diffMode && !*stampTrack1 && !*stampAll {
			return
		}
	}

	if *bundleAll || *bundleOne {
		var bundleTargets []string
		if *bundleAll {
			srcRoot := filepath.Join(locDir, "src")
			entries, err := os.ReadDir(srcRoot)
			if err != nil {
				fatalf("read %s: %v", srcRoot, err)
			}
			for _, e := range entries {
				if e.IsDir() && e.Name() != "en-US" {
					bundleTargets = append(bundleTargets, e.Name())
				}
			}
			sort.Strings(bundleTargets)
		} else {
			bundleTargets = []string{strings.TrimSpace(*langCode)}
		}
		for _, code := range bundleTargets {
			doc, err := bundleLocalePack(locDir, code, enPack, !*dryRun)
			if err != nil {
				fatalf("bundle %s: %v", code, err)
			}
			verb := "Bundled"
			if *dryRun {
				verb = "Dry-run bundled"
			}
			fmt.Printf("%s %-6s (cli=%d ui=%d phrases=%d prefixes=%d regex=%d)\n",
				verb, code, len(doc.CLI), len(doc.UI), len(doc.Phrases), len(doc.Prefixes), len(doc.Regex))
		}
		if !*diffMode && !*stampTrack1 && !*stampAll {
			return
		}
	}

	if *diffMode {
		extras, err := readExtraPhraseList(*extraPhrasesPath)
		if err != nil {
			fatalf("read extra phrases: %v", err)
		}
		rep, err := computeTrack1Diff(locDir, *langCode, enPack, extras, *allowTrack2)
		if err != nil {
			fatalf("diff %s: %v", *langCode, err)
		}
		if strings.TrimSpace(*outPath) != "" {
			if err := os.WriteFile(*outPath, rep.PatchPayload, 0o644); err != nil {
				fatalf("write diff output %s: %v", *outPath, err)
			}
		}
		fmt.Printf("Diff %-6s: cli=%d ui=%d phrases=%d delta=%d bytes (%.1f KB) [soft-redline=20.0 KB]\n",
			rep.Lang, rep.CLIKeys, rep.UIKeys, rep.PhraseKeys, rep.DeltaBytes, float64(rep.DeltaBytes)/1024.0)
		if rep.SoftRedline {
			fmt.Printf("[SOFT REDLINE NOTICE] Delta for %s is %.1f KB (> 20.0 KB). Finish current edits normally and notify the maintainer in chat so locale bloat can be planned before ~30 KB.\n",
				rep.Lang, float64(rep.DeltaBytes)/1024.0)
		}
		if !*stampTrack1 && !*stampAll {
			return
		}
	}

	var targets []string
	if *stampAll {
		entries, err := os.ReadDir(locDir)
		if err != nil {
			fatalf("read locales dir: %v", err)
		}
		targets = append(targets, "en-US")
		var rest []string
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") && e.Name() != "en-US.json" {
				rest = append(rest, strings.TrimSuffix(e.Name(), ".json"))
			}
		}
		sort.Strings(rest)
		targets = append(targets, rest...)
	} else if *stampTrack1 {
		targets = []string{"en-US", "zh-CN", "zh-TW"}
	} else {
		code := strings.TrimSpace(*langCode)
		if code == "" {
			fatalf("specify -patch, -stamp-track1, -stamp-all, or -lang")
		}
		targets = []string{code}
	}

	for _, code := range targets {
		p := filepath.Join(locDir, code+".json")
		doc, err := readPack(p)
		if err != nil {
			fatalf("read %s: %v", p, err)
		}
		if code == "en-US" {
			doc.Meta.PackVersion = contract.Master
			doc.ScopeVersions = contract.ActiveScopeVersions()
			enPack = doc
			if err := writePack(p, doc); err != nil {
				fatalf("write %s: %v", p, err)
			}
			fmt.Printf("Stamped %s (%s)\n", code, contract.Master)
			continue
		}
		if err := stampAndWrite(p, code, doc, enPack); err != nil {
			fatalf("stamp %s: %v", code, err)
		}
		fmt.Printf("Stamped %s (%s)\n", code, contract.Master)
	}
}

func readPack(path string) (localePackDoc, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return localePackDoc{}, err
	}
	var doc localePackDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return localePackDoc{}, err
	}
	if doc.CLI == nil {
		doc.CLI = map[string]contract.LocaleEntry{}
	}
	if doc.UI == nil {
		doc.UI = map[string]contract.LocaleEntry{}
	}
	if doc.Phrases == nil {
		doc.Phrases = map[string]contract.LocaleEntry{}
	}
	return doc, nil
}

func readPatch(path string) (patchDoc, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return patchDoc{}, err
	}
	var p patchDoc
	if err := json.Unmarshal(raw, &p); err != nil {
		return patchDoc{}, err
	}
	return p, nil
}

func mergePatch(doc *localePackDoc, p patchDoc) {
	for k, v := range p.CLI {
		doc.CLI[k] = contract.LocaleEntry{Text: v}
	}
	for k, v := range p.UI {
		doc.UI[k] = contract.LocaleEntry{Text: v}
	}
	for k, v := range p.Phrases {
		doc.Phrases[k] = contract.LocaleEntry{Text: v}
	}
	if len(p.Prefixes) > 0 {
		idx := map[string]int{}
		for i, pair := range doc.Prefixes {
			idx[pair[0]] = i
		}
		for _, pair := range p.Prefixes {
			if pos, ok := idx[pair[0]]; ok {
				doc.Prefixes[pos] = pair
			} else {
				idx[pair[0]] = len(doc.Prefixes)
				doc.Prefixes = append(doc.Prefixes, pair)
			}
		}
	}
	if len(p.Regex) > 0 {
		idx := map[string]int{}
		for i, pair := range doc.Regex {
			idx[pair[0]] = i
		}
		for _, pair := range p.Regex {
			if pos, ok := idx[pair[0]]; ok {
				doc.Regex[pos] = pair
			} else {
				idx[pair[0]] = len(doc.Regex)
				doc.Regex = append(doc.Regex, pair)
			}
		}
	}
}

func prepareStampedPack(code string, doc, enPack localePackDoc) (localePackDoc, error) {
	doc.Meta.Code = code
	doc.Meta.Dir = contract.LocaleDir(code)
	if code == "zh-TW" {
		doc.Meta.Fallback = "zh-CN"
	} else if code == "ms-MY" {
		doc.Meta.Fallback = "id-ID"
	} else {
		doc.Meta.Fallback = "en-US"
	}
	doc.Meta.PackVersion = contract.Master
	doc.ScopeVersions = contract.ActiveScopeVersions()

	for k, base := range enPack.CLI {
		ent, ok := doc.CLI[k]
		if !ok || strings.TrimSpace(ent.Text) == "" {
			return doc, fmt.Errorf("missing cli key %q", k)
		}
		if !contract.PlaceholdersMatch(base.Text, ent.Text) {
			return doc, fmt.Errorf("cli placeholder mismatch %q: en=%q got=%q", k, base.Text, ent.Text)
		}
		doc.CLI[k] = contract.LocaleEntry{Text: ent.Text, Hash: contract.SourceTextHash(base.Text)}
	}
	for k := range doc.CLI {
		if _, ok := enPack.CLI[k]; !ok {
			delete(doc.CLI, k)
		}
	}

	for k, base := range enPack.UI {
		ent, ok := doc.UI[k]
		if !ok || strings.TrimSpace(ent.Text) == "" {
			return doc, fmt.Errorf("missing ui key %q", k)
		}
		if !contract.PlaceholdersMatch(base.Text, ent.Text) {
			return doc, fmt.Errorf("ui placeholder mismatch %q: en=%q got=%q", k, base.Text, ent.Text)
		}
		doc.UI[k] = contract.LocaleEntry{Text: ent.Text, Hash: contract.SourceTextHash(base.Text)}
	}
	for k := range doc.UI {
		if _, ok := enPack.UI[k]; !ok {
			delete(doc.UI, k)
		}
	}

	for k, ent := range doc.Phrases {
		if strings.TrimSpace(k) == "" || strings.TrimSpace(ent.Text) == "" {
			delete(doc.Phrases, k)
			continue
		}
		if !contract.PlaceholdersMatch(k, ent.Text) {
			return doc, fmt.Errorf("phrase placeholder mismatch %q -> %q", k, ent.Text)
		}
		doc.Phrases[k] = contract.LocaleEntry{Text: ent.Text, Hash: contract.SourceTextHash(k)}
	}

	for i, pair := range doc.Regex {
		if _, err := regexp.Compile(pair[0]); err != nil {
			return doc, fmt.Errorf("invalid regex[%d] %q: %v", i, pair[0], err)
		}
	}
	return doc, nil
}

func encodePack(doc localePackDoc) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func validateStampedPack(path, code string, doc, enPack localePackDoc) error {
	stamped, err := prepareStampedPack(code, doc, enPack)
	if err != nil {
		return err
	}
	raw, err := encodePack(stamped)
	if err != nil {
		return err
	}
	_, st := contract.ValidateLocalePackBytes(raw, path, stamped.Meta.Dir, stamped.Meta.Fallback)
	if !st.Loaded || st.SkippedKeys > 0 || st.DriftBlockedKeys > 0 || len(st.TrippedSurfaces) > 0 || len(st.TrippedScopes) > 0 {
		return fmt.Errorf("guard validation failed: %+v", st)
	}
	return nil
}

func stampAndWrite(path, code string, doc, enPack localePackDoc) error {
	stamped, err := prepareStampedPack(code, doc, enPack)
	if err != nil {
		return err
	}
	raw, err := encodePack(stamped)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return err
	}
	_, st := contract.ValidateLocalePackBytes(raw, path, stamped.Meta.Dir, stamped.Meta.Fallback)
	if !st.Loaded || st.SkippedKeys > 0 || st.DriftBlockedKeys > 0 || len(st.TrippedSurfaces) > 0 || len(st.TrippedScopes) > 0 {
		return fmt.Errorf("guard validation failed: %+v", st)
	}
	return nil
}

func writePack(path string, doc localePackDoc) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "i18n-patch: "+format+"\n", args...)
	os.Exit(1)
}
