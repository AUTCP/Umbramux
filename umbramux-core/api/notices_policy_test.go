package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestNoticesTwoLineHeaderAndPrecedence(t *testing.T) {
	raw := "[mode:3] [tier:general] [published:2027-01-01] [id:SEC-2027-01]\n" +
		"[affected:<=0.9.6] [mode:4] [tier:security]\n\n" +
		"### Security Update\nPlease upgrade."

	oldMeta := ParseAnnouncement(raw, "0.9.6", "20270101")
	if !oldMeta.HasHeader || !oldMeta.OverrideApplied || oldMeta.Mode != 4 || oldMeta.Tier != "security" {
		t.Fatalf("expected legacy 0.9.6 to escalate to mode 4 security, got %+v", oldMeta)
	}
	olderMeta := ParseAnnouncement(raw, "0.6.4", "20260601")
	if !olderMeta.OverrideApplied || olderMeta.Mode != 4 || olderMeta.Tier != "security" {
		t.Fatalf("expected older 0.6.4 to escalate to mode 4 security, got %+v", olderMeta)
	}
	newMeta := ParseAnnouncement(raw, "0.9.7", "20270102")
	if newMeta.OverrideApplied || newMeta.Mode != 3 || newMeta.Tier != "general" {
		t.Fatalf("expected patched 0.9.7 to remain at base mode 3 general, got %+v", newMeta)
	}
	if strings.Contains(oldMeta.Body, "[mode:") || !strings.Contains(oldMeta.Body, "Please upgrade.") {
		t.Fatalf("header lines must be stripped from body: %q", oldMeta.Body)
	}

	silentRaw := "[mode:1] [tier:general] [id:SILENT-1]\n\nQuiet archive."
	silentMeta := ParseAnnouncement(silentRaw, "0.9.6", "20270101")
	dec := EvaluateAnnouncementAlert(silentMeta, true, 4, 24, announcementAlertState{}, time.Now().UTC())
	if dec.ShouldPopup || dec.ShouldBlink || dec.SuppressedReason != "mode_1_silent" {
		t.Fatalf("maintainer mode:1 must suppress popup and blink even on user level 4: %+v", dec)
	}
}

func TestNoticesLevelsIndependentCooldownsAndUnreadCap(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	secMeta := AnnouncementMeta{ID: "SEC-1", Mode: 4, Tier: "security", Body: "Critical fix"}
	genMeta := AnnouncementMeta{ID: "GEN-1", Mode: 3, Tier: "general", Body: "Holiday greeting"}
	lowMeta := AnnouncementMeta{ID: "LOW-1", Mode: 2, Tier: "general", Body: "Minor release"}

	if dec := EvaluateAnnouncementAlert(secMeta, true, 1, 24, announcementAlertState{}, now); dec.ShouldPopup || !dec.ShouldBlink {
		t.Fatalf("level 1 must never popup but still blink: %+v", dec)
	}
	if dec := EvaluateAnnouncementAlert(genMeta, true, 2, 24, announcementAlertState{}, now); dec.ShouldPopup || !dec.ShouldBlink {
		t.Fatalf("level 2 must not popup mode 3 general: %+v", dec)
	}
	if dec := EvaluateAnnouncementAlert(secMeta, true, 2, 24, announcementAlertState{}, now); !dec.ShouldPopup || !dec.Emergency {
		t.Fatalf("level 2 must popup mode 4 security: %+v", dec)
	}
	if dec := EvaluateAnnouncementAlert(lowMeta, true, 3, 24, announcementAlertState{}, now); dec.ShouldPopup || !dec.ShouldBlink {
		t.Fatalf("level 3 default must not popup mode 2: %+v", dec)
	}
	if dec := EvaluateAnnouncementAlert(lowMeta, true, 4, 24, announcementAlertState{}, now); !dec.ShouldPopup {
		t.Fatalf("level 4 must popup mode 2: %+v", dec)
	}

	state := announcementAlertState{
		LastGeneralPopupAt: now.Add(-2 * time.Hour).Format(time.RFC3339),
	}
	if dec := EvaluateAnnouncementAlert(genMeta, true, 3, 24, state, now); dec.ShouldPopup || !dec.CooldownActive {
		t.Fatalf("general cooldown must suppress general popup: %+v", dec)
	}
	if dec := EvaluateAnnouncementAlert(secMeta, true, 3, 24, state, now); !dec.ShouldPopup {
		t.Fatalf("general cooldown must NOT block independent security popup: %+v", dec)
	}

	if NormalizeAnnouncementCooldownHours(0) != 24 || NormalizeAnnouncementCooldownHours(-10) != 12 || NormalizeAnnouncementCooldownHours(999) != 168 {
		t.Fatalf("cooldown hours clamping failed")
	}

	var q []StoredUnreadNotice
	q = upsertUnreadQueue(q, nil, AnnouncementMeta{ID: "G1", Mode: 2, Tier: "general", Body: "1"}, now)
	q = upsertUnreadQueue(q, nil, AnnouncementMeta{ID: "S1", Mode: 4, Tier: "security", Body: "2"}, now.Add(time.Minute))
	q = upsertUnreadQueue(q, nil, AnnouncementMeta{ID: "G2", Mode: 3, Tier: "general", Body: "3"}, now.Add(2*time.Minute))
	q = upsertUnreadQueue(q, nil, AnnouncementMeta{ID: "G3", Mode: 3, Tier: "general", Body: "4"}, now.Add(3*time.Minute))
	if len(q) != 3 {
		t.Fatalf("expected unread queue capped at 3, got %d", len(q))
	}
	foundSec := false
	for _, it := range q {
		if it.ID == "S1" {
			foundSec = true
		}
	}
	if !foundSec {
		t.Fatalf("security notice must be retained when evicting oldest general item: %+v", q)
	}
}

func TestNoticesEncryptedVaultAnd32KiBCap(t *testing.T) {
	secret := "test-api-token|/opt/umbramux"
	in := announcementCacheEntry{
		Markdown:  "Top secret notice content",
		SourceURL: "notices/announcement.md",
		FetchedAt: "2027-01-01T00:00:00Z",
	}
	sealed, err := sealNoticeVault(in, secret)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(sealed), announcementVaultMagic) {
		t.Fatalf("expected vault magic prefix")
	}
	if strings.Contains(string(sealed), "Top secret notice content") {
		t.Fatalf("vault output must not contain plaintext")
	}
	var out announcementCacheEntry
	if err := openNoticeVault(sealed, secret, &out); err != nil {
		t.Fatalf("open valid vault failed: %v", err)
	}
	if out.Markdown != in.Markdown {
		t.Fatalf("vault roundtrip mismatch: %q != %q", out.Markdown, in.Markdown)
	}

	tampered := append([]byte(nil), sealed...)
	tampered[len(tampered)-1] ^= 0x01
	var bad announcementCacheEntry
	if err := openNoticeVault(tampered, secret, &bad); err == nil {
		t.Fatalf("tampered vault must fail authentication")
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("A", maxAnnouncementBytes+1)))
	}))
	defer ts.Close()
	if _, err := fetchAnnouncementMarkdown(context.Background(), ts.Client(), ts.URL); err == nil {
		t.Fatalf("expected >32KiB announcement to be rejected")
	}

	badHostURL := (&url.URL{Scheme: "https", Host: "ads.example", Path: "/notices/announcement.md"}).String()
	if err := validateAnnouncementURL(badHostURL); err == nil {
		t.Fatalf("third-party host must be rejected")
	}
	badPathURL := (&url.URL{Scheme: "https", Host: "raw.githubusercontent.com", Path: "/AUTCP/Umbramux/main/evil.js"}).String()
	if err := validateAnnouncementURL(badPathURL); err == nil {
		t.Fatalf("non-announcement path must be rejected")
	}
	okURL := (&url.URL{Scheme: "https", Host: "raw.githubusercontent.com", Path: "/AUTCP/Umbramux/main/notices/announcement.md"}).String()
	if err := validateAnnouncementURL(okURL); err != nil {
		t.Fatalf("official announcement host and path should pass: %v", err)
	}

	ansiPayload := "Hello \x1b]52;c;ZXZpbA==\x07\x1b[2JWorld\x00!"
	cleaned := sanitizeAnnouncementText(ansiPayload)
	if strings.ContainsRune(cleaned, 0x1b) || strings.ContainsRune(cleaned, 0x00) || strings.ContainsRune(cleaned, 0x07) {
		t.Fatalf("ANSI escape and control chars must be stripped: %q", cleaned)
	}
	if err := validateAnnouncementUTF8([]byte{0xff, 0xfe, 0xfd}); err == nil {
		t.Fatalf("invalid UTF-8 binary payload must be rejected")
	}

	state := announcementAlertState{
		UnreadQueue: []StoredUnreadNotice{
			{ID: "SEC-UNREAD", Mode: 4, Tier: "security", Markdown: "Urgent"},
		},
	}
	silentLatest := AnnouncementMeta{ID: "NEW-1", Mode: 1, Tier: "general", Body: "Quiet"}
	dec := EvaluateAnnouncementAlert(silentLatest, true, 3, 24, state, time.Now().UTC())
	if !dec.ShouldPopup || dec.ActiveID != "SEC-UNREAD" || dec.ActiveTier != "security" {
		t.Fatalf("expected ActiveID/ActiveTier to match winning unread security alert, got %+v", dec)
	}
}
