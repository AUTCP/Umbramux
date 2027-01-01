package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestConvertTWToCNGlossaryAndChars(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{
			in:   "設定健康診斷與跨版本升級自動修復 (Config Doctor)",
			want: "配置健康诊断与跨版本升级自动修复 (Config Doctor)",
		},
		{
			in:   "重新執行初始化精靈 (版本規模 / 面板模式 / 節點)",
			want: "重新执行初始化向导 (版本规模 / 面板模式 / 节点)",
		},
		{
			in:   "伺服器憑證與預設範本（映像檔匯入 / 匯出）",
			want: "服务器证书与默认模板（镜像导入 / 导出）",
		},
		{
			in:   "請檢查 `zh-TW.json` 與 %s（共 %d 個通訊埠），詳見 https://example.com/docs?lang=zh-TW",
			want: "请检查 `zh-TW.json` 与 %s（共 %d 个端口），详见 https://example.com/docs?lang=zh-TW",
		},
		{
			in:   "兩步驟驗證已啟用，目前快取狀態：{{status}}，編號 $1",
			want: "两步验证已启用，当前缓存状态：{{status}}，编号 $1",
		},
		{
			in:   "繁體中文（台灣）",
			want: "繁體中文（台灣）",
		},
	}

	for _, tc := range cases {
		got := convertTWToCN(tc.in)
		if got != tc.want {
			t.Errorf("convertTWToCN(%q)\n got: %q\nwant: %q", tc.in, got, tc.want)
		}
	}
}

func TestConvertRealZHTWPackDryRun(t *testing.T) {
	repoRoot := filepath.Join("..", "..")
	enPack, err := readPack(filepath.Join(repoRoot, "locales", "en-US.json"))
	if err != nil {
		t.Fatalf("read en-US.json: %v", err)
	}
	twPack, err := readPack(filepath.Join(repoRoot, "locales", "zh-TW.json"))
	if err != nil {
		t.Fatalf("read zh-TW.json: %v", err)
	}
	cnPack := convertPackTWToCN(twPack, nil)
	if cnPack.Meta.Code != "zh-CN" {
		t.Fatalf("expected meta.code=zh-CN, got %q", cnPack.Meta.Code)
	}
	if cnPack.Meta.Fallback != "en-US" {
		t.Fatalf("expected meta.fallback=en-US, got %q", cnPack.Meta.Fallback)
	}
	if err := validateStampedPack(filepath.Join(repoRoot, "locales", "zh-CN.json"), "zh-CN", cnPack, enPack); err != nil {
		t.Fatalf("validateStampedPack failed: %v", err)
	}
	if len(cnPack.CLI) != len(twPack.CLI) || len(cnPack.UI) != len(twPack.UI) || len(cnPack.Phrases) != len(twPack.Phrases) {
		t.Fatalf("entry count mismatch: cli=%d/%d ui=%d/%d phrases=%d/%d",
			len(cnPack.CLI), len(twPack.CLI), len(cnPack.UI), len(twPack.UI), len(cnPack.Phrases), len(twPack.Phrases))
	}

	forbiddenTrad := []rune{'與', '設', '憑', '證', '網', '點', '啟', '碼', '語', '單', '範', '換', '數', '檢', '請', '時', '選', '儲', '節', '統', '鎖', '徑', '態', '掃', '環', '產', '裝', '製', '複', '議', '項', '顯', '僅', '級', '號', '載', '預', '風', '確', '組', '連', '備', '刪', '協', '專', '層', '庫', '強', '無', '疊', '稱', '編', '認', '險', '驗'}
	checkText := func(section, key, val string) {
		if strings.Contains(val, "繁體中文（台灣）") {
			return
		}
		for _, r := range forbiddenTrad {
			if strings.ContainsRune(val, r) {
				t.Errorf("%s[%q] still contains unconverted traditional rune %c: %q", section, key, r, val)
				return
			}
		}
	}
	for k, ent := range cnPack.CLI {
		checkText("cli", k, ent.Text)
	}
	for k, ent := range cnPack.UI {
		checkText("ui", k, ent.Text)
	}
	for k, ent := range cnPack.Phrases {
		checkText("phrases", k, ent.Text)
	}
}
