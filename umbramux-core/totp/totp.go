package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	DefaultPeriod        = 30
	DefaultDigits        = 6
	DefaultSkew          = 1
	DefaultRecoveryCount = 8
)

var b32NoPad = base32.StdEncoding.WithPadding(base32.NoPadding)

func GenerateSecret() (string, error) {
	buf := make([]byte, 20)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate totp secret: %w", err)
	}
	return b32NoPad.EncodeToString(buf), nil
}

func NormalizeSecret(secret string) string {
	s := strings.TrimSpace(secret)
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "-", "")
	s = strings.ToUpper(s)
	return strings.TrimRight(s, "=")
}

func DecodeSecret(secret string) ([]byte, error) {
	norm := NormalizeSecret(secret)
	if norm == "" {
		return nil, fmt.Errorf("empty totp secret")
	}
	key, err := b32NoPad.DecodeString(norm)
	if err != nil {
		return nil, fmt.Errorf("invalid base32 totp secret: %w", err)
	}
	if len(key) < 10 {
		return nil, fmt.Errorf("totp secret too short (%d bytes)", len(key))
	}
	return key, nil
}

func CodeForCounter(key []byte, counter uint64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(msg[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	binCode := (uint32(sum[offset]&0x7f) << 24) |
		(uint32(sum[offset+1]) << 16) |
		(uint32(sum[offset+2]) << 8) |
		uint32(sum[offset+3])
	return fmt.Sprintf("%06d", binCode%1000000)
}

func CodeAt(secret string, ts time.Time) (string, error) {
	key, err := DecodeSecret(secret)
	if err != nil {
		return "", err
	}
	unixSec := ts.UTC().Unix()
	if unixSec < 0 {
		return "", fmt.Errorf("timestamp before unix epoch")
	}
	return CodeForCounter(key, uint64(unixSec/DefaultPeriod)), nil
}

func NormalizeCode(code string) string {
	s := strings.TrimSpace(code)
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "-", "")
	return s
}

func isSixDigits(s string) bool {
	if len(s) != DefaultDigits {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func VerifyCode(secret, code string, now time.Time, skewSteps int, lastUsedStep int64) (int64, bool) {
	clean := NormalizeCode(code)
	if !isSixDigits(clean) {
		return 0, false
	}
	key, err := DecodeSecret(secret)
	if err != nil {
		return 0, false
	}
	if skewSteps < 0 {
		skewSteps = DefaultSkew
	}
	curStep := now.UTC().Unix() / DefaultPeriod
	for delta := -skewSteps; delta <= skewSteps; delta++ {
		step := curStep + int64(delta)
		if step < 0 {
			continue
		}
		if lastUsedStep > 0 && step <= lastUsedStep {
			continue
		}
		expected := CodeForCounter(key, uint64(step))
		if subtle.ConstantTimeCompare([]byte(clean), []byte(expected)) == 1 {
			return step, true
		}
	}
	return 0, false
}

func BuildOTPAuthURI(issuer, account, secret string) string {
	issuer = strings.TrimSpace(issuer)
	if issuer == "" {
		issuer = "Umbramux"
	}
	account = strings.TrimSpace(account)
	if account == "" {
		account = "admin"
	}
	normSecret := NormalizeSecret(secret)
	label := url.PathEscape(issuer) + ":" + url.PathEscape(account)
	q := url.Values{}
	q.Set("secret", normSecret)
	q.Set("issuer", issuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", "6")
	q.Set("period", "30")
	return "otpauth://totp/" + label + "?" + q.Encode()
}

func NormalizeRecoveryCode(input string) string {
	s := strings.TrimSpace(input)
	s = strings.ReplaceAll(s, "-", "")
	s = strings.ReplaceAll(s, " ", "")
	return strings.ToUpper(s)
}

func HashRecoveryCode(code, salt string) string {
	norm := NormalizeRecoveryCode(code)
	sum := sha256.Sum256([]byte(salt + ":totp-recovery:" + norm))
	return hex.EncodeToString(sum[:])
}

func GenerateRecoveryCodes(count int) (plain []string, salt string, hashes []string, err error) {
	if count <= 0 {
		count = DefaultRecoveryCount
	}
	saltBuf := make([]byte, 16)
	if _, err := rand.Read(saltBuf); err != nil {
		return nil, "", nil, fmt.Errorf("generate recovery salt: %w", err)
	}
	salt = hex.EncodeToString(saltBuf)
	plain = make([]string, 0, count)
	hashes = make([]string, 0, count)
	seen := make(map[string]struct{}, count)
	for len(plain) < count {
		var b [4]byte
		if _, err := rand.Read(b[:]); err != nil {
			return nil, "", nil, fmt.Errorf("generate recovery code: %w", err)
		}
		raw := strings.ToUpper(hex.EncodeToString(b[:]))
		if _, dup := seen[raw]; dup {
			continue
		}
		seen[raw] = struct{}{}
		formatted := raw[:4] + "-" + raw[4:]
		plain = append(plain, formatted)
		hashes = append(hashes, HashRecoveryCode(formatted, salt))
	}
	return plain, salt, hashes, nil
}

func VerifyAndConsumeRecoveryCode(input, salt string, hashes []string) ([]string, bool) {
	norm := NormalizeRecoveryCode(input)
	if len(norm) != 8 || strings.TrimSpace(salt) == "" || len(hashes) == 0 {
		return hashes, false
	}
	got := HashRecoveryCode(norm, salt)
	matchedIdx := -1
	for i, want := range hashes {
		if subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1 && matchedIdx < 0 {
			matchedIdx = i
		}
	}
	if matchedIdx < 0 {
		return hashes, false
	}
	remaining := make([]string, 0, len(hashes)-1)
	remaining = append(remaining, hashes[:matchedIdx]...)
	remaining = append(remaining, hashes[matchedIdx+1:]...)
	return remaining, true
}
