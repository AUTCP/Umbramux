package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/umbramux/umbramux/pkg/contract"
)

type diffReport struct {
	Lang         string
	CLIKeys      int
	UIKeys       int
	PhraseKeys   int
	DeltaBytes   int
	SoftRedline  bool
	PatchPayload []byte
}

func computeTrack1Diff(locDir, code string, enPack localePackDoc, extraPhrases []string, allowTrack2 bool) (diffReport, error) {
	canon := strings.TrimSpace(code)
	if canon == "" {
		canon = "zh-TW"
	}
	if canon == "en-US" {
		return diffReport{}, fmt.Errorf("en-US is the root master language and does not use B-layer translation diff")
	}
	if canon != "zh-TW" && canon != "zh-CN" && !allowTrack2 {
		return diffReport{}, fmt.Errorf("B-layer diff is restricted to Track 1 (zh-TW/zh-CN); pass -allow-track2 explicitly for %s", canon)
	}

	targetPath := filepath.Join(locDir, canon+".json")
	doc, err := readPack(targetPath)
	if err != nil {
		return diffReport{}, err
	}

	delta := patchDoc{
		CLI:     map[string]string{},
		UI:      map[string]string{},
		Phrases: map[string]string{},
	}

	cliKeys := make([]string, 0, len(enPack.CLI))
	for k := range enPack.CLI {
		cliKeys = append(cliKeys, k)
	}
	sort.Strings(cliKeys)
	for _, k := range cliKeys {
		base := enPack.CLI[k]
		wantHash := contract.SourceTextHash(base.Text)
		ent, ok := doc.CLI[k]
		if !ok || strings.TrimSpace(ent.Text) == "" || ent.Hash != wantHash {
			delta.CLI[k] = base.Text
		}
	}

	uiKeys := make([]string, 0, len(enPack.UI))
	for k := range enPack.UI {
		uiKeys = append(uiKeys, k)
	}
	sort.Strings(uiKeys)
	for _, k := range uiKeys {
		base := enPack.UI[k]
		wantHash := contract.SourceTextHash(base.Text)
		ent, ok := doc.UI[k]
		if !ok || strings.TrimSpace(ent.Text) == "" || ent.Hash != wantHash {
			delta.UI[k] = base.Text
		}
	}

	for _, pk := range extraPhrases {
		pk = strings.TrimSpace(pk)
		if pk == "" {
			continue
		}
		wantHash := contract.SourceTextHash(pk)
		ent, ok := doc.Phrases[pk]
		if !ok || strings.TrimSpace(ent.Text) == "" || ent.Hash != wantHash {
			delta.Phrases[pk] = pk
		}
	}

	if len(delta.CLI) == 0 {
		delta.CLI = nil
	}
	if len(delta.UI) == 0 {
		delta.UI = nil
	}
	if len(delta.Phrases) == 0 {
		delta.Phrases = nil
	}

	raw, err := encodeJSONPretty(delta)
	if err != nil {
		return diffReport{}, err
	}

	rep := diffReport{
		Lang:         canon,
		CLIKeys:      len(delta.CLI),
		UIKeys:       len(delta.UI),
		PhraseKeys:   len(delta.Phrases),
		DeltaBytes:   len(raw),
		SoftRedline:  len(raw) > softRedlineBytes,
		PatchPayload: raw,
	}
	return rep, nil
}

func readExtraPhraseList(path string) ([]string, error) {
	if strings.TrimSpace(path) == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(raw), "\n")
	var out []string
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln != "" {
			out = append(out, ln)
		}
	}
	return out, nil
}
