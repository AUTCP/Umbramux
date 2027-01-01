package engine

import (
	"crypto/tls"
	"testing"
)

func TestEnforceStrictSNI(t *testing.T) {
	if err := enforceStrictSNI(&tls.ClientHelloInfo{ServerName: ""}, "203.0.113.10", nil); err != nil {
		t.Fatalf("pure IP binding should not lock out empty SNI, got %v", err)
	}
	if err := enforceStrictSNI(&tls.ClientHelloInfo{ServerName: ""}, "panel.example.com", nil); err == nil {
		t.Fatalf("domain-bound StrictSNI must reject empty SNI")
	}
	if err := enforceStrictSNI(&tls.ClientHelloInfo{ServerName: "wrong.example.com"}, "panel.example.com", nil); err == nil {
		t.Fatalf("domain-bound StrictSNI must reject mismatched SNI")
	}
	if err := enforceStrictSNI(&tls.ClientHelloInfo{ServerName: "panel.example.com"}, "panel.example.com", nil); err != nil {
		t.Fatalf("exact domain match should pass StrictSNI, got %v", err)
	}
	if err := enforceStrictSNI(&tls.ClientHelloInfo{ServerName: "api.example.com"}, "", []string{"*.example.com"}); err != nil {
		t.Fatalf("wildcard domain match should pass StrictSNI, got %v", err)
	}
	if err := enforceStrictSNI(&tls.ClientHelloInfo{ServerName: "a.b.example.com"}, "", []string{"*.example.com"}); err == nil {
		t.Fatalf("multi-label subdomain must not match single-label wildcard")
	}
}
