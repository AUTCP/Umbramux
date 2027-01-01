package locales

import (
	"embed"
	"encoding/json"
	"io/fs"
	"strings"

	"github.com/umbramux/umbramux/pkg/contract"
)

//go:embed en-US.json zh-CN.json zh-TW.json
var embeddedLocales embed.FS

type PackMeta = contract.LocalePackMeta

type Pack struct {
	Meta          PackMeta                        `json:"meta"`
	ScopeVersions map[string]int                  `json:"scope_versions,omitempty"`
	CLI           map[string]contract.LocaleEntry `json:"cli"`
	UI            map[string]contract.LocaleEntry `json:"ui"`
	Phrases       map[string]contract.LocaleEntry `json:"phrases"`
	Prefixes      [][2]string                     `json:"prefixes"`
	Regex         [][2]string                     `json:"regex"`
}

func (p Pack) CLIText(key string) (string, bool) {
	e, ok := p.CLI[key]
	return e.Text, ok
}

func (p Pack) UIText(key string) (string, bool) {
	e, ok := p.UI[key]
	return e.Text, ok
}

func FS() fs.FS {
	return embeddedLocales
}

func BuiltinCodes() []string {
	return []string{"en-US", "zh-CN", "zh-TW"}
}

func ReadRaw(code string) ([]byte, bool) {
	canon := contract.CanonicalLocaleCode(code)
	switch canon {
	case "en-US", "zh-CN", "zh-TW":
		raw, err := embeddedLocales.ReadFile(canon + ".json")
		if err != nil {
			return nil, false
		}
		return raw, true
	default:
		return nil, false
	}
}

func LoadBuiltin(code string) (Pack, bool) {
	raw, ok := ReadRaw(code)
	if !ok {
		return Pack{}, false
	}
	var p Pack
	if err := json.Unmarshal(raw, &p); err != nil {
		return Pack{}, false
	}
	if p.CLI == nil {
		p.CLI = map[string]contract.LocaleEntry{}
	}
	if p.UI == nil {
		p.UI = map[string]contract.LocaleEntry{}
	}
	if p.Phrases == nil {
		p.Phrases = map[string]contract.LocaleEntry{}
	}
	if strings.TrimSpace(p.Meta.Code) == "" {
		p.Meta.Code = contract.CanonicalLocaleCode(code)
	}
	if strings.TrimSpace(p.Meta.Dir) == "" {
		p.Meta.Dir = contract.LocaleDir(p.Meta.Code)
	}
	return p, true
}
