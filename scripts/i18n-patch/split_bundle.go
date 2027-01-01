package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/umbramux/umbramux/pkg/contract"
)

const (
	defaultMaxChunkBytes = 30720
	softRedlineBytes     = 20480
)

type coreShardDoc struct {
	Meta          contract.LocalePackMeta         `json:"meta"`
	ScopeVersions map[string]int                  `json:"scope_versions"`
	CLI           map[string]contract.LocaleEntry `json:"cli"`
	UI            map[string]contract.LocaleEntry `json:"ui"`
	Regex         [][2]string                     `json:"regex"`
}

type prefixesShardDoc struct {
	Prefixes [][2]string `json:"prefixes"`
}

type phrasesShardDoc struct {
	Phrases map[string]contract.LocaleEntry `json:"phrases"`
}

type genericShardDoc struct {
	Meta          *contract.LocalePackMeta        `json:"meta,omitempty"`
	ScopeVersions map[string]int                  `json:"scope_versions,omitempty"`
	CLI           map[string]contract.LocaleEntry `json:"cli,omitempty"`
	UI            map[string]contract.LocaleEntry `json:"ui,omitempty"`
	Phrases       map[string]contract.LocaleEntry `json:"phrases,omitempty"`
	Prefixes      [][2]string                     `json:"prefixes,omitempty"`
	Regex         [][2]string                     `json:"regex,omitempty"`
}

type splitReport struct {
	Code       string
	ShardCount int
	MaxBytes   int
	MinBytes   int
	TotalBytes int
}

func encodeJSONPretty(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func splitLocalePack(locDir, code string, maxBytes int) (splitReport, error) {
	if code == "en-US" {
		return splitReport{}, fmt.Errorf("en-US is the root master file and is not split")
	}
	if maxBytes <= 0 {
		maxBytes = defaultMaxChunkBytes
	}
	packPath := filepath.Join(locDir, code+".json")
	doc, err := readPack(packPath)
	if err != nil {
		return splitReport{}, err
	}

	outDir := filepath.Join(locDir, "src", code)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return splitReport{}, err
	}
	existing, err := os.ReadDir(outDir)
	if err != nil {
		return splitReport{}, err
	}
	for _, e := range existing {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			if rmErr := os.Remove(filepath.Join(outDir, e.Name())); rmErr != nil {
				return splitReport{}, rmErr
			}
		}
	}

	type namedBytes struct {
		name string
		raw  []byte
	}
	var shards []namedBytes

	core := coreShardDoc{
		Meta:          doc.Meta,
		ScopeVersions: doc.ScopeVersions,
		CLI:           doc.CLI,
		UI:            doc.UI,
		Regex:         doc.Regex,
	}
	coreRaw, err := encodeJSONPretty(core)
	if err != nil {
		return splitReport{}, err
	}
	shards = append(shards, namedBytes{name: "00_core.json", raw: coreRaw})

	if len(doc.Prefixes) > 0 {
		prefRaw, err := encodeJSONPretty(prefixesShardDoc{Prefixes: doc.Prefixes})
		if err != nil {
			return splitReport{}, err
		}
		if len(prefRaw) <= maxBytes {
			shards = append(shards, namedBytes{name: "01_prefixes.json", raw: prefRaw})
		} else {
			pChunks, err := chunkPrefixes(doc.Prefixes, maxBytes)
			if err != nil {
				return splitReport{}, err
			}
			for i, raw := range pChunks {
				shards = append(shards, namedBytes{name: fmt.Sprintf("01_prefixes_%02d.json", i+1), raw: raw})
			}
		}
	}

	phChunks, err := chunkPhrases(doc.Phrases, maxBytes)
	if err != nil {
		return splitReport{}, err
	}
	for i, raw := range phChunks {
		shards = append(shards, namedBytes{name: fmt.Sprintf("02_phrases_%02d.json", i+1), raw: raw})
	}

	rep := splitReport{Code: code, ShardCount: len(shards)}
	for i, s := range shards {
		if err := os.WriteFile(filepath.Join(outDir, s.name), s.raw, 0o644); err != nil {
			return splitReport{}, err
		}
		n := len(s.raw)
		rep.TotalBytes += n
		if i == 0 || n < rep.MinBytes {
			rep.MinBytes = n
		}
		if n > rep.MaxBytes {
			rep.MaxBytes = n
		}
	}
	return rep, nil
}

func chunkPrefixes(pairs [][2]string, maxBytes int) ([][]byte, error) {
	var out [][]byte
	var cur [][2]string
	for _, p := range pairs {
		cand := append(append([][2]string(nil), cur...), p)
		raw, err := encodeJSONPretty(prefixesShardDoc{Prefixes: cand})
		if err != nil {
			return nil, err
		}
		if len(raw) > maxBytes && len(cur) > 0 {
			prevRaw, err := encodeJSONPretty(prefixesShardDoc{Prefixes: cur})
			if err != nil {
				return nil, err
			}
			out = append(out, prevRaw)
			cur = [][2]string{p}
		} else {
			cur = cand
		}
	}
	if len(cur) > 0 {
		raw, err := encodeJSONPretty(prefixesShardDoc{Prefixes: cur})
		if err != nil {
			return nil, err
		}
		out = append(out, raw)
	}
	return out, nil
}

func chunkPhrases(phrases map[string]contract.LocaleEntry, maxBytes int) ([][]byte, error) {
	if len(phrases) == 0 {
		return nil, nil
	}
	keys := make([]string, 0, len(phrases))
	for k := range phrases {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	overhead := len("{\n  \"phrases\": {\n  }\n}\n")
	var out [][]byte
	cur := map[string]contract.LocaleEntry{}
	est := overhead

	flush := func() error {
		if len(cur) == 0 {
			return nil
		}
		raw, err := encodeJSONPretty(phrasesShardDoc{Phrases: cur})
		if err != nil {
			return err
		}
		out = append(out, raw)
		cur = map[string]contract.LocaleEntry{}
		est = overhead
		return nil
	}

	for _, k := range keys {
		ent := phrases[k]
		entryBytes, err := estimatePhraseEntryBytes(k, ent)
		if err != nil {
			return nil, err
		}
		if len(cur) > 0 && est+entryBytes > maxBytes-512 {
			cur[k] = ent
			exact, err := encodeJSONPretty(phrasesShardDoc{Phrases: cur})
			if err != nil {
				return nil, err
			}
			if len(exact) <= maxBytes {
				est = len(exact)
				continue
			}
			delete(cur, k)
			if err := flush(); err != nil {
				return nil, err
			}
			cur[k] = ent
			exactSingle, err := encodeJSONPretty(phrasesShardDoc{Phrases: cur})
			if err != nil {
				return nil, err
			}
			est = len(exactSingle)
			continue
		}
		cur[k] = ent
		est += entryBytes
	}
	if err := flush(); err != nil {
		return nil, err
	}
	return out, nil
}

func estimatePhraseEntryBytes(k string, ent contract.LocaleEntry) (int, error) {
	raw, err := encodeJSONPretty(map[string]contract.LocaleEntry{k: ent})
	if err != nil {
		return 0, err
	}
	return len(raw) + 12, nil
}

func bundleLocalePack(locDir, code string, enPack localePackDoc, write bool) (localePackDoc, error) {
	if code == "en-US" {
		return enPack, nil
	}
	srcDir := filepath.Join(locDir, "src", code)
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return localePackDoc{}, fmt.Errorf("read %s: %w", srcDir, err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		return localePackDoc{}, fmt.Errorf("no shard JSON files found in %s", srcDir)
	}

	merged := localePackDoc{
		ScopeVersions: map[string]int{},
		CLI:           map[string]contract.LocaleEntry{},
		UI:            map[string]contract.LocaleEntry{},
		Phrases:       map[string]contract.LocaleEntry{},
	}
	hasMeta := false
	for _, name := range names {
		raw, err := os.ReadFile(filepath.Join(srcDir, name))
		if err != nil {
			return localePackDoc{}, err
		}
		var sh genericShardDoc
		if err := json.Unmarshal(raw, &sh); err != nil {
			return localePackDoc{}, fmt.Errorf("parse shard %s: %w", name, err)
		}
		if sh.Meta != nil {
			merged.Meta = *sh.Meta
			hasMeta = true
		}
		for k, v := range sh.ScopeVersions {
			merged.ScopeVersions[k] = v
		}
		for k, v := range sh.CLI {
			if _, dup := merged.CLI[k]; dup {
				return localePackDoc{}, fmt.Errorf("duplicate cli key %q in %s", k, name)
			}
			merged.CLI[k] = v
		}
		for k, v := range sh.UI {
			if _, dup := merged.UI[k]; dup {
				return localePackDoc{}, fmt.Errorf("duplicate ui key %q in %s", k, name)
			}
			merged.UI[k] = v
		}
		for k, v := range sh.Phrases {
			if _, dup := merged.Phrases[k]; dup {
				return localePackDoc{}, fmt.Errorf("duplicate phrase key %q in %s", k, name)
			}
			merged.Phrases[k] = v
		}
		if len(sh.Prefixes) > 0 {
			merged.Prefixes = append(merged.Prefixes, sh.Prefixes...)
		}
		if len(sh.Regex) > 0 {
			merged.Regex = append(merged.Regex, sh.Regex...)
		}
	}
	if !hasMeta {
		return localePackDoc{}, fmt.Errorf("missing meta shard in %s", srcDir)
	}

	targetPath := filepath.Join(locDir, code+".json")
	if err := validateStampedPack(targetPath, code, merged, enPack); err != nil {
		return localePackDoc{}, err
	}
	if write {
		if err := stampAndWrite(targetPath, code, merged, enPack); err != nil {
			return localePackDoc{}, err
		}
	}
	return merged, nil
}
