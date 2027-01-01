package config

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

const (
	TokenScopeReadOnly = "readonly"
	TokenScopeSpecOnly = "spec-only"
	TokenScopeFull     = "full"

	scopedHashAlgoV2 = "sha256-v2"
	maxActiveTokens  = 128
	maxStoredTokens  = 256
)

type ScopedToken struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Scope       string     `json:"scope"`
	BoundPeerID string     `json:"bound_peer_id,omitempty"`
	HashAlgo    string     `json:"hash_algo,omitempty"`
	Salt        string     `json:"salt,omitempty"`
	Hash        string     `json:"hash,omitempty"`
	Mask        string     `json:"mask"`
	Revoked     bool       `json:"revoked,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	LastUsedAt  *time.Time `json:"last_used_at,omitempty"`
}

func NormalizeTokenScope(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case TokenScopeReadOnly, "read", "ro":
		return TokenScopeReadOnly, true
	case TokenScopeSpecOnly, "spec", "managed":
		return TokenScopeSpecOnly, true
	case TokenScopeFull, "admin", "root":
		return TokenScopeFull, true
	default:
		return "", false
	}
}

func hashScopedTokenFast(plain, salt string) string {
	sum := sha256.Sum256([]byte(salt + ":" + plain))
	return hex.EncodeToString(sum[:])
}

func isScopedTokenPrefix(tok string) bool {
	return strings.HasPrefix(tok, "umx_ro_") || strings.HasPrefix(tok, "umx_sp_") || strings.HasPrefix(tok, "umx_fl_")
}

func cloneScopedTokens(in []ScopedToken) []ScopedToken {
	if len(in) == 0 {
		return nil
	}
	out := make([]ScopedToken, len(in))
	for i, t := range in {
		cp := t
		if t.LastUsedAt != nil {
			tm := *t.LastUsedAt
			cp.LastUsedAt = &tm
		}
		out[i] = cp
	}
	return out
}

func maskScopedToken(plain string) string {
	if len(plain) <= 12 {
		return "****"
	}
	return plain[:8] + "..." + plain[len(plain)-4:]
}

func (c *Config) CreateScopedToken(name, rawScope string) (ScopedToken, string, error) {
	return c.CreateScopedTokenForPeer(name, rawScope, "")
}

func (c *Config) CreateScopedTokenForPeer(name, rawScope, boundPeerID string) (ScopedToken, string, error) {
	scope, ok := NormalizeTokenScope(rawScope)
	if !ok {
		return ScopedToken{}, "", fmt.Errorf("invalid token scope %q (use readonly, spec-only, or full)", rawScope)
	}
	cleanName := strings.TrimSpace(name)
	if cleanName == "" {
		cleanName = scope + "-" + RandomHex(2)
	}
	prefix := "umx_ro_"
	if scope == TokenScopeSpecOnly {
		prefix = "umx_sp_"
	} else if scope == TokenScopeFull {
		prefix = "umx_fl_"
	}
	idHex := RandomHex(4)
	plain := prefix + idHex + RandomHex(16)
	salt := RandomHex(16)
	hash := hashScopedTokenFast(plain, salt)
	rec := ScopedToken{
		ID:          "tok-" + idHex,
		Name:        cleanName,
		Scope:       scope,
		BoundPeerID: strings.TrimSpace(boundPeerID),
		HashAlgo:    scopedHashAlgoV2,
		Salt:        salt,
		Hash:        hash,
		Mask:        maskScopedToken(plain),
		CreatedAt:   time.Now().UTC(),
	}
	err := c.Update(func(cfg *Config) error {
		activeCount := 0
		for _, t := range cfg.ScopedTokens {
			if !t.Revoked {
				activeCount++
			}
		}
		if activeCount >= maxActiveTokens {
			return fmt.Errorf("maximum %d active scoped tokens reached; revoke unused tokens first", maxActiveTokens)
		}
		if len(cfg.ScopedTokens) >= maxStoredTokens {
			kept := make([]ScopedToken, 0, len(cfg.ScopedTokens))
			for _, t := range cfg.ScopedTokens {
				if !t.Revoked {
					kept = append(kept, t)
				}
			}
			cfg.ScopedTokens = kept
		}
		cfg.ScopedTokens = append(cfg.ScopedTokens, rec)
		return nil
	})
	if err != nil {
		return ScopedToken{}, "", err
	}
	pub := rec
	pub.Salt = ""
	pub.Hash = ""
	return pub, plain, nil
}

func (c *Config) ListScopedTokens() []ScopedToken {
	snap := c.Snapshot()
	out := make([]ScopedToken, 0, len(snap.ScopedTokens))
	for _, t := range snap.ScopedTokens {
		t.Salt = ""
		t.Hash = ""
		out = append(out, t)
	}
	return out
}

func (c *Config) RevokeScopedToken(id string) error {
	target := strings.TrimSpace(id)
	if target == "" {
		return fmt.Errorf("token id is required")
	}
	return c.Update(func(cfg *Config) error {
		found := false
		for i := range cfg.ScopedTokens {
			if cfg.ScopedTokens[i].ID == target {
				cfg.ScopedTokens[i].Revoked = true
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("scoped token %q not found", target)
		}
		return nil
	})
}

func verifySingleScopedToken(st ScopedToken, tok string) bool {
	if st.Revoked || st.Hash == "" || st.Salt == "" {
		return false
	}
	var cand string
	if st.HashAlgo == scopedHashAlgoV2 {
		cand = hashScopedTokenFast(tok, st.Salt)
	} else {
		cand = HashPassword(tok, st.Salt)
	}
	return subtle.ConstantTimeCompare([]byte(cand), []byte(st.Hash)) == 1
}

func (c *Config) touchScopedTokenUsed(id string) {
	now := time.Now().UTC()
	_ = c.Update(func(cfg *Config) error {
		for i := range cfg.ScopedTokens {
			if cfg.ScopedTokens[i].ID == id {
				t := now
				cfg.ScopedTokens[i].LastUsedAt = &t
				return nil
			}
		}
		return nil
	})
}

func (c *Config) AuthenticateBearer(token string) (scope string, tokenID string, ok bool) {
	scope, tokenID, _, ok = c.AuthenticateBearerDetail(token)
	return scope, tokenID, ok
}

func (c *Config) AuthenticateBearerDetail(token string) (scope string, tokenID string, boundPeerID string, ok bool) {
	tok := strings.TrimSpace(token)
	if tok == "" {
		return "", "", "", false
	}
	if isScopedTokenPrefix(tok) {
		snap := c.Snapshot()
		if len(tok) >= 15 {
			candID := "tok-" + strings.ToLower(tok[7:15])
			for _, st := range snap.ScopedTokens {
				if st.ID != candID {
					continue
				}
				if verifySingleScopedToken(st, tok) {
					if st.LastUsedAt == nil || time.Since(*st.LastUsedAt) > 5*time.Minute {
						c.touchScopedTokenUsed(st.ID)
					}
					return st.Scope, st.ID, st.BoundPeerID, true
				}
				return "", "", "", false
			}
		}
		for _, st := range snap.ScopedTokens {
			if st.HashAlgo == scopedHashAlgoV2 {
				continue
			}
			if verifySingleScopedToken(st, tok) {
				if st.LastUsedAt == nil || time.Since(*st.LastUsedAt) > 5*time.Minute {
					c.touchScopedTokenUsed(st.ID)
				}
				return st.Scope, st.ID, st.BoundPeerID, true
			}
		}
		return "", "", "", false
	}
	if c.VerifyToken(tok) {
		return TokenScopeFull, "root", "", true
	}
	return "", "", "", false
}
