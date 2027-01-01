package api

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	announcementMinPoll      = 180 * time.Minute
	announcementMaxPoll      = 240 * time.Minute
	defaultCooldownHours     = 24
	minCooldownHours         = 12
	maxCooldownHours         = 168
	maxAnnouncementBytes     = 32 << 10
	maxHeaderScanLines       = 4
	maxHeaderLineBytes       = 256
	maxUnreadAnnouncements   = 3
	maxDismissedNoticeIDs    = 20
	maxNoticeIDLen           = 48
	announcementVaultMagic   = "UMXNV1:"
	announcementVaultMaxSize = 256 << 10
)

type AnnouncementMeta struct {
	HasHeader       bool   `json:"has_header"`
	BaseMode        int    `json:"base_mode"`
	BaseTier        string `json:"base_tier"`
	OverrideApplied bool   `json:"override_applied"`
	OverrideMode    int    `json:"override_mode,omitempty"`
	OverrideTier    string `json:"override_tier,omitempty"`
	Mode            int    `json:"mode"`
	Tier            string `json:"tier"`
	Affected        string `json:"affected,omitempty"`
	Published       string `json:"published,omitempty"`
	ID              string `json:"id,omitempty"`
	VersionMatched  bool   `json:"version_matched"`
	Body            string `json:"-"`
}

type StoredUnreadNotice struct {
	ID         string `json:"id"`
	Mode       int    `json:"mode"`
	Tier       string `json:"tier"`
	Published  string `json:"published,omitempty"`
	Affected   string `json:"affected,omitempty"`
	Markdown   string `json:"markdown"`
	ReceivedAt string `json:"received_at"`
}

type announcementAlertState struct {
	LastSecurityPopupAt string               `json:"last_security_popup_at,omitempty"`
	LastGeneralPopupAt  string               `json:"last_general_popup_at,omitempty"`
	DismissedIDs        []string             `json:"dismissed_ids,omitempty"`
	UnreadQueue         []StoredUnreadNotice `json:"unread_queue,omitempty"`
}

type AnnouncementDecision struct {
	ShouldPopup      bool   `json:"should_popup"`
	ShouldBlink      bool   `json:"should_blink"`
	Emergency        bool   `json:"emergency"`
	UnreadCount      int    `json:"unread_count"`
	ActiveID         string `json:"active_id,omitempty"`
	ActiveTier       string `json:"active_tier,omitempty"`
	CooldownActive   bool   `json:"cooldown_active"`
	CooldownUntil    string `json:"cooldown_until,omitempty"`
	SuppressedReason string `json:"suppressed_reason,omitempty"`
}

func NormalizeAnnouncementLevel(raw int) int {
	if raw == 0 {
		return 3
	}
	if raw < 1 {
		return 1
	}
	if raw > 4 {
		return 4
	}
	return raw
}

func NormalizeAnnouncementCooldownHours(raw int) int {
	if raw == 0 {
		return defaultCooldownHours
	}
	if raw < minCooldownHours {
		return minCooldownHours
	}
	if raw > maxCooldownHours {
		return maxCooldownHours
	}
	return raw
}

func randomAnnouncementPollInterval() time.Duration {
	span := int64(announcementMaxPoll - announcementMinPoll)
	if span <= 0 {
		return announcementMinPoll
	}
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 210 * time.Minute
	}
	offset := int64(binary.BigEndian.Uint64(b[:]) % uint64(span+1))
	return announcementMinPoll + time.Duration(offset)
}

type parsedHeaderRow struct {
	hasMode   bool
	mode      int
	hasTier   bool
	tier      string
	affected  string
	published string
	id        string
}

func parseHeaderLine(line string) (parsedHeaderRow, bool) {
	var row parsedHeaderRow
	if len(line) > maxHeaderLineBytes || !strings.HasPrefix(line, "[") {
		return row, false
	}
	tokens, ok := extractBracketTokens(line)
	if !ok || len(tokens) == 0 {
		return row, false
	}
	applied := false
	for _, tok := range tokens {
		k, v, found := strings.Cut(tok, ":")
		if !found {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(k))
		val := strings.TrimSpace(v)
		switch key {
		case "mode":
			if m, err := strconv.Atoi(val); err == nil && m >= 1 && m <= 4 {
				row.hasMode = true
				row.mode = m
				applied = true
			}
		case "tier":
			lv := strings.ToLower(val)
			if lv == "security" || lv == "general" {
				row.hasTier = true
				row.tier = lv
				applied = true
			}
		case "affected":
			if isValidAffectedSpec(val) {
				row.affected = val
				applied = true
			}
		case "published":
			if isValidDateYYYYMMDD(val) {
				row.published = val
				applied = true
			}
		case "id":
			if isValidNoticeID(val) {
				row.id = val
				applied = true
			}
		}
	}
	return row, applied
}

func sanitizeAnnouncementText(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		if r == '\n' || r == '\t' {
			b.WriteRune(r)
			continue
		}
		if r == '\r' {
			continue
		}
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func validateAnnouncementURL(rawURL string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return errors.New("invalid announcement URL")
	}
	if !strings.EqualFold(u.Scheme, "https") || u.User != nil {
		return errors.New("announcement URL must use https without credentials")
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host != "github.com" && host != "raw.githubusercontent.com" {
		return errors.New("announcement host must be github.com or raw.githubusercontent.com")
	}
	if !strings.HasSuffix(u.Path, "/notices/announcement.md") || strings.Contains(u.Path, "..") {
		return errors.New("announcement path must end with /notices/announcement.md")
	}
	return nil
}

func validateAnnouncementUTF8(data []byte) error {
	if !utf8.Valid(data) {
		return errors.New("announcement payload must be valid UTF-8 text")
	}
	return nil
}

func ParseAnnouncement(raw, localVersion, localBuildDate string) AnnouncementMeta {
	normalized := sanitizeAnnouncementText(strings.ReplaceAll(raw, "\r\n", "\n"))
	lines := strings.Split(normalized, "\n")
	meta := AnnouncementMeta{
		BaseMode: 1,
		BaseTier: "general",
		Mode:     1,
		Tier:     "general",
	}

	var headerIdxs []int
	var rows []parsedHeaderRow
	scanLimit := len(lines)
	if scanLimit > maxHeaderScanLines {
		scanLimit = maxHeaderScanLines
	}

	for i := 0; i < scanLimit && len(rows) < 2; i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			if len(rows) > 0 {
				break
			}
			continue
		}
		row, ok := parseHeaderLine(line)
		if !ok {
			break
		}
		rows = append(rows, row)
		headerIdxs = append(headerIdxs, i)
	}

	if len(rows) >= 1 {
		meta.HasHeader = true
		r1 := rows[0]
		if r1.hasMode {
			meta.BaseMode = r1.mode
		}
		if r1.hasTier {
			meta.BaseTier = r1.tier
		} else if meta.BaseMode == 4 {
			meta.BaseTier = "security"
		}
		meta.Published = r1.published
		meta.ID = r1.id
		meta.Affected = r1.affected
		meta.Mode = meta.BaseMode
		meta.Tier = meta.BaseTier
	}

	if len(rows) == 2 {
		r2 := rows[1]
		if r2.affected != "" {
			meta.Affected = r2.affected
		}
		if r2.published != "" && meta.Published == "" {
			meta.Published = r2.published
		}
		if r2.id != "" && meta.ID == "" {
			meta.ID = r2.id
		}
		condMatched := MatchesAffectedSpec(r2.affected, r2.published, localVersion, localBuildDate)
		meta.VersionMatched = condMatched
		if condMatched {
			meta.OverrideApplied = true
			if r2.hasMode {
				meta.OverrideMode = r2.mode
				meta.Mode = r2.mode
			}
			if r2.hasTier {
				meta.OverrideTier = r2.tier
				meta.Tier = r2.tier
			} else if meta.Mode == 4 {
				meta.OverrideTier = "security"
				meta.Tier = "security"
			}
		}
	} else {
		meta.VersionMatched = MatchesAffectedSpec(meta.Affected, meta.Published, localVersion, localBuildDate)
		if meta.Affected != "" && !meta.VersionMatched {
			meta.Mode = 1
		}
	}

	if len(headerIdxs) > 0 {
		skip := map[int]bool{}
		for _, idx := range headerIdxs {
			skip[idx] = true
		}
		var bodyLines []string
		for i, l := range lines {
			if !skip[i] {
				bodyLines = append(bodyLines, l)
			}
		}
		meta.Body = strings.TrimSpace(strings.Join(bodyLines, "\n"))
	} else {
		meta.Body = strings.TrimSpace(normalized)
	}

	if meta.ID == "" && meta.Body != "" {
		sum := sha256.Sum256([]byte(meta.Body))
		meta.ID = "auto-" + hex.EncodeToString(sum[:6])
	}
	return meta
}

func extractBracketTokens(line string) ([]string, bool) {
	var tokens []string
	i := 0
	for i < len(line) {
		for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
			i++
		}
		if i >= len(line) {
			break
		}
		if line[i] != '[' {
			return nil, false
		}
		end := strings.IndexByte(line[i+1:], ']')
		if end < 0 {
			return nil, false
		}
		tok := strings.TrimSpace(line[i+1 : i+1+end])
		if tok != "" {
			tokens = append(tokens, tok)
		}
		i = i + 1 + end + 1
		if len(tokens) > 8 {
			return nil, false
		}
	}
	return tokens, true
}

func isValidNoticeID(s string) bool {
	if len(s) == 0 || len(s) > maxNoticeIDLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.'
		if !ok {
			return false
		}
	}
	return true
}

func isValidDateYYYYMMDD(s string) bool {
	if len(s) != 10 || s[4] != '-' || s[7] != '-' {
		return false
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func isValidAffectedSpec(s string) bool {
	ls := strings.ToLower(strings.TrimSpace(s))
	if ls == "all" || ls == "*" {
		return true
	}
	ver := ls
	for _, pfx := range []string{"<=", "<", "="} {
		if strings.HasPrefix(ver, pfx) {
			ver = strings.TrimPrefix(ver, pfx)
			break
		}
	}
	ver = strings.TrimPrefix(ver, "v")
	_, ok := parseSimpleSemVer(ver)
	return ok
}

func parseSimpleSemVer(s string) ([3]int, bool) {
	var out [3]int
	core := strings.TrimPrefix(strings.TrimSpace(s), "v")
	if idx := strings.IndexAny(core, "-+"); idx >= 0 {
		core = core[:idx]
	}
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i := 0; i < 3; i++ {
		if len(parts[i]) == 0 || len(parts[i]) > 6 {
			return out, false
		}
		v, err := strconv.Atoi(parts[i])
		if err != nil || v < 0 {
			return out, false
		}
		out[i] = v
	}
	return out, true
}

func compareSimpleSemVer(a, b [3]int) int {
	for i := 0; i < 3; i++ {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	return 0
}

func MatchesAffectedSpec(affected, published, localVersion, localBuildDate string) bool {
	aff := strings.ToLower(strings.TrimSpace(affected))
	if aff != "" && aff != "all" && aff != "*" {
		localSV, lok := parseSimpleSemVer(localVersion)
		if !lok {
			return false
		}
		op := "<="
		targetStr := aff
		for _, pfx := range []string{"<=", "<", "="} {
			if strings.HasPrefix(targetStr, pfx) {
				op = pfx
				targetStr = strings.TrimPrefix(targetStr, pfx)
				break
			}
		}
		targetSV, tok := parseSimpleSemVer(targetStr)
		if !tok {
			return false
		}
		cmp := compareSimpleSemVer(localSV, targetSV)
		switch op {
		case "<=":
			return cmp <= 0
		case "<":
			return cmp < 0
		case "=":
			return cmp == 0
		default:
			return false
		}
	}
	if published != "" && len(localBuildDate) == 8 {
		pubCompact := strings.ReplaceAll(published, "-", "")
		if pubCompact < localBuildDate {
			return false
		}
	}
	return true
}

func minModeForLevel(level int) int {
	switch NormalizeAnnouncementLevel(level) {
	case 1:
		return 99
	case 2:
		return 4
	case 3:
		return 3
	case 4:
		return 2
	default:
		return 3
	}
}

func containsNoticeID(list []string, id string) bool {
	if id == "" {
		return false
	}
	for _, item := range list {
		if item == id {
			return true
		}
	}
	return false
}

func appendDismissedNoticeID(list []string, id string) []string {
	if id == "" || containsNoticeID(list, id) {
		return list
	}
	out := append(list, id)
	if len(out) > maxDismissedNoticeIDs {
		out = out[len(out)-maxDismissedNoticeIDs:]
	}
	return out
}

func upsertUnreadQueue(queue []StoredUnreadNotice, dismissed []string, meta AnnouncementMeta, now time.Time) []StoredUnreadNotice {
	if meta.ID == "" || strings.TrimSpace(meta.Body) == "" || meta.Mode <= 1 {
		return queue
	}
	if containsNoticeID(dismissed, meta.ID) {
		return queue
	}
	for i := range queue {
		if queue[i].ID == meta.ID {
			queue[i].Mode = meta.Mode
			queue[i].Tier = meta.Tier
			queue[i].Published = meta.Published
			queue[i].Affected = meta.Affected
			queue[i].Markdown = meta.Body
			return queue
		}
	}
	item := StoredUnreadNotice{
		ID:         meta.ID,
		Mode:       meta.Mode,
		Tier:       meta.Tier,
		Published:  meta.Published,
		Affected:   meta.Affected,
		Markdown:   meta.Body,
		ReceivedAt: now.UTC().Format(time.RFC3339),
	}
	out := append([]StoredUnreadNotice{item}, queue...)
	if len(out) > maxUnreadAnnouncements {
		dropIdx := len(out) - 1
		for i := len(out) - 1; i >= 0; i-- {
			if out[i].Tier != "security" || out[i].Mode < 4 {
				dropIdx = i
				break
			}
		}
		out = append(out[:dropIdx], out[dropIdx+1:]...)
	}
	return out
}

func removeFromUnreadQueue(queue []StoredUnreadNotice, id string) []StoredUnreadNotice {
	if id == "" {
		return queue
	}
	out := make([]StoredUnreadNotice, 0, len(queue))
	for _, item := range queue {
		if item.ID != id {
			out = append(out, item)
		}
	}
	return out
}

func deriveNoticeVaultKey(secret string) []byte {
	sum := sha256.Sum256([]byte("umbramux:notice-vault:v1:" + strings.TrimSpace(secret)))
	return sum[:]
}

func sealNoticeVault(v any, secret string) ([]byte, error) {
	plain, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(deriveNoticeVaultKey(secret))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	sealed := gcm.Seal(nonce, nonce, plain, []byte(announcementVaultMagic))
	encoded := announcementVaultMagic + base64.RawStdEncoding.EncodeToString(sealed)
	return []byte(encoded), nil
}

func openNoticeVault(raw []byte, secret string, out any) error {
	if len(raw) == 0 || len(raw) > announcementVaultMaxSize {
		return errors.New("invalid vault size")
	}
	s := strings.TrimSpace(string(raw))
	if !strings.HasPrefix(s, announcementVaultMagic) {
		return errors.New("invalid vault header")
	}
	payload, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(s, announcementVaultMagic))
	if err != nil {
		return err
	}
	block, err := aes.NewCipher(deriveNoticeVaultKey(secret))
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	if len(payload) < gcm.NonceSize() {
		return errors.New("truncated vault payload")
	}
	nonce := payload[:gcm.NonceSize()]
	ciphertext := payload[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, []byte(announcementVaultMagic))
	if err != nil {
		return err
	}
	return json.Unmarshal(plain, out)
}

func EvaluateAnnouncementAlert(
	meta AnnouncementMeta,
	enabled bool,
	popupLevel int,
	cooldownHours int,
	state announcementAlertState,
	now time.Time,
) AnnouncementDecision {
	unreadCount := len(state.UnreadQueue)
	dec := AnnouncementDecision{
		UnreadCount: unreadCount,
		Emergency:   meta.Mode == 4 && meta.Tier == "security",
	}
	if !enabled {
		dec.SuppressedReason = "disabled"
		return dec
	}

	activeMode := meta.Mode
	activeTier := meta.Tier
	activeID := meta.ID
	hasActive := strings.TrimSpace(meta.Body) != "" && meta.Mode >= 2 && !containsNoticeID(state.DismissedIDs, meta.ID)

	for _, item := range state.UnreadQueue {
		if item.Mode >= 4 && item.Tier == "security" {
			dec.Emergency = true
		}
		if !hasActive || item.Mode > activeMode {
			activeMode = item.Mode
			activeTier = item.Tier
			activeID = item.ID
			hasActive = true
		}
	}

	if unreadCount > 0 || hasActive {
		dec.ShouldBlink = true
	}

	if !hasActive {
		if meta.Mode <= 1 {
			dec.SuppressedReason = "mode_1_silent"
		} else if containsNoticeID(state.DismissedIDs, meta.ID) {
			dec.SuppressedReason = "dismissed"
		} else {
			dec.SuppressedReason = "empty"
		}
		return dec
	}

	dec.ActiveID = activeID
	dec.ActiveTier = activeTier
	if activeMode >= minModeForLevel(popupLevel) {
		cdDur := time.Duration(NormalizeAnnouncementCooldownHours(cooldownHours)) * time.Hour
		var lastStr string
		if activeTier == "security" {
			lastStr = state.LastSecurityPopupAt
		} else {
			lastStr = state.LastGeneralPopupAt
		}
		if lastStr != "" {
			if lastAt, err := time.Parse(time.RFC3339, lastStr); err == nil {
				until := lastAt.Add(cdDur)
				if now.Before(until) {
					dec.CooldownActive = true
					dec.CooldownUntil = until.UTC().Format(time.RFC3339)
					dec.SuppressedReason = "cooldown"
					return dec
				}
			}
		}
		dec.ShouldPopup = true
	}
	return dec
}
