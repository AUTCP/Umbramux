package certs

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/store"
)

type recordingRunner struct {
	calls [][]string
}

func (r *recordingRunner) Run(_ context.Context, _ string, name string, args ...string) (string, error) {
	full := append([]string{name}, args...)
	r.calls = append(r.calls, full)
	return "ok", nil
}

func (r *recordingRunner) Stream(_ context.Context, _ string, _, _ io.Writer, name string, args ...string) error {
	full := append([]string{name}, args...)
	r.calls = append(r.calls, full)
	return nil
}

func TestIssueACMEPublicIPShortlivedProfileAndValidation(t *testing.T) {
	dir := t.TempDir()
	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	runner := &recordingRunner{}
	mgr := NewManager(cfg, st, runner)

	if _, _, err := mgr.IssueACME(context.Background(), ACMERequest{
		Domain:    "192.168.1.10",
		Challenge: "standalone",
	}); err == nil {
		t.Fatalf("expected private IP to be rejected")
	}

	if _, _, err := mgr.IssueACME(context.Background(), ACMERequest{
		Domain:      "203.0.113.10",
		Challenge:   "dns",
		DNSProvider: "dns_cf",
	}); err == nil {
		t.Fatalf("expected DNS-01 challenge for IP to be rejected")
	}

	cert, _, err := mgr.IssueACME(context.Background(), ACMERequest{
		Domain: "203.0.113.10",
	})
	if err != nil {
		t.Fatalf("IssueACME for public IP failed: %v", err)
	}
	if cert.Domain != "203.0.113.10" || cert.Provider != "acme" {
		t.Fatalf("unexpected cert metadata: %+v", cert)
	}
	if len(runner.calls) != 2 {
		t.Fatalf("expected 2 docker calls (issue + install-cert), got %d", len(runner.calls))
	}
	issueArgs := strings.Join(runner.calls[0], " ")
	for _, want := range []string{"-p 80:80", "--certificate-profile shortlived", "--days 3", "--standalone", "-d 203.0.113.10"} {
		if !strings.Contains(issueArgs, want) {
			t.Fatalf("issue command missing %q: %s", want, issueArgs)
		}
	}
	installArgs := strings.Join(runner.calls[1], " ")
	if strings.Contains(installArgs, "-p 80:80") {
		t.Fatalf("install-cert command must not bind port 80: %s", installArgs)
	}

	statuses := mgr.ListWithStatus()
	if len(statuses) != 1 {
		t.Fatalf("expected 1 cert status, got %d", len(statuses))
	}
	if statuses[0].ExpiringSoon {
		t.Fatalf("fresh 6-day IP cert should not immediately report ExpiringSoon=true (days_left=%d)", statuses[0].DaysLeft)
	}
}
