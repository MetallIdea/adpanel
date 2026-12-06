package firewall

import (
	"strings"
	"testing"
)

func TestParseStatusNumbered_Active(t *testing.T) {
	output := `Status: active

     To                         Action      From
     --                         ------      ----
[ 1] 22/tcp                     ALLOW IN    Anywhere
[ 2] 80/tcp                     ALLOW IN    Anywhere
[ 3] 443/tcp                    ALLOW IN    Anywhere`

	result, err := ParseStatusNumbered(output)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Status != StatusActive {
		t.Errorf("status = %q, want %q", result.Status, StatusActive)
	}
	if len(result.Rules) != 3 {
		t.Fatalf("rules count = %d, want 3", len(result.Rules))
	}

	r1 := result.Rules[0]
	if r1.ID != 1 || r1.Port != "22/tcp" || r1.Protocol != "tcp" || r1.Action != "allow" || r1.Direction != "in" || r1.Source != "Anywhere" {
		t.Errorf("rule 1: ID=%d Port=%s Proto=%s Action=%s Dir=%s Src=%s", r1.ID, r1.Port, r1.Protocol, r1.Action, r1.Direction, r1.Source)
	}
}

func TestParseStatusNumbered_Inactive(t *testing.T) {
	output := `Status: inactive`

	result, err := ParseStatusNumbered(output)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Status != StatusInactive {
		t.Errorf("status = %q, want %q", result.Status, StatusInactive)
	}
	if len(result.Rules) != 0 {
		t.Errorf("rules count = %d, want 0", len(result.Rules))
	}
}

func TestParseStatusNumbered_IPv6(t *testing.T) {
	output := `Status: active

     To                         Action      From
     --                         ------      ----
[ 1] 22/tcp (v6)                ALLOW IN    Anywhere (v6)`

	result, err := ParseStatusNumbered(output)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.Rules) != 1 {
		t.Fatalf("rules count = %d, want 1", len(result.Rules))
	}
	r := result.Rules[0]
	if r.Port != "22/tcp (v6)" || r.Protocol != "tcp" || r.Direction != "in" || r.Source != "Anywhere (v6)" {
		t.Errorf("IPv6 rule: Port=%s Proto=%s Dir=%s Src=%s", r.Port, r.Protocol, r.Direction, r.Source)
	}
}

func TestParseStatusNumbered_Comment(t *testing.T) {
	output := `Status: active

     To                         Action      From
     --                         ------      ----
[ 1] 22/tcp                     ALLOW IN    Anywhere  # SSH port`

	result, err := ParseStatusNumbered(output)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.Rules) != 1 {
		t.Fatalf("rules count = %d, want 1", len(result.Rules))
	}
	if result.Rules[0].Comment != "SSH port" {
		t.Errorf("Comment = %q, want %q", result.Rules[0].Comment, "SSH port")
	}
}

func TestParseStatusNumbered_EmptyOutput(t *testing.T) {
	_, err := ParseStatusNumbered("")
	if err == nil {
		t.Fatal("expected error for empty output, got nil")
	}
	if !strings.Contains(err.Error(), "empty") {
		t.Errorf("error = %q, want 'empty'", err.Error())
	}
}

func TestParseStatusNumbered_InvalidFormat(t *testing.T) {
	_, err := ParseStatusNumbered("garbage output")
	if err == nil {
		t.Fatal("expected error for unknown format, got nil")
	}
	// Ошибка содержит "parse status" или "unknown format"
	if !strings.Contains(err.Error(), "parse status") && !strings.Contains(err.Error(), "unknown format") {
		t.Errorf("error = %q, want 'parse status' or 'unknown format'", err.Error())
	}
}

func TestParseStatusNumbered_InvalidDirection(t *testing.T) {
	output := `Status: active

     To                         Action      From
     --                         ------      ----
[ 1] 80/tcp                     ALLOW BOTH    Anywhere`

	_, err := ParseStatusNumbered(output)
	if err == nil {
		t.Fatal("expected error for invalid direction, got nil")
	}
	if !strings.Contains(err.Error(), "invalid direction") && !strings.Contains(err.Error(), "invalid source") {
		t.Errorf("error = %q, want 'invalid direction' or 'invalid source'", err.Error())
	}
}
