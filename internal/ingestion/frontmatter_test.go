package ingestion

import "testing"

func TestParseFrontmatter(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantNil    bool
		wantID     string
		wantTitle  string
		wantCWEID  string
		wantCVSS   string
		wantVRTID  string
		wantSev    string
		wantModule string
		wantBody   string
	}{
		{
			name: "full AnarCry frontmatter",
			input: `---
id: command_injection
title: "OS Command Injection"
module: "cmdinjection"
severity: "CRITICAL"
cwe_id: "CWE-78"
cwe_title: "Improper Neutralization of Special Elements used in an OS Command"
cvss_vector: "AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H"
vrt_id: "injection.remote_code_execution.command_injection"
---

## Summary
Entrada do usuario e passada para um shell do sistema operacional sem sanitizacao.

## Impact
- Execucao remota de codigo no servidor (RCE).`,
			wantNil:    false,
			wantID:     "command_injection",
			wantTitle:  "OS Command Injection",
			wantCWEID:  "CWE-78",
			wantCVSS:   "AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H",
			wantVRTID:  "injection.remote_code_execution.command_injection",
			wantSev:    "CRITICAL",
			wantModule: "cmdinjection",
			wantBody:   "## Summary\nEntrada do usuario e passada para um shell do sistema operacional sem sanitizacao.\n\n## Impact\n- Execucao remota de codigo no servidor (RCE).",
		},
		{
			name:     "no frontmatter",
			input:    "## Just a heading\n\nSome body text.",
			wantNil:  true,
			wantBody: "## Just a heading\n\nSome body text.",
		},
		{
			name:     "empty frontmatter with body",
			input:    "---\n---\nSome body content.",
			wantNil:  true,
			wantBody: "---\n---\nSome body content.",
		},
		{
			name: "frontmatter only no body",
			input: `---
id: test_only
title: "Test"
cwe_id: "CWE-1"
---`,
			wantNil:   false,
			wantID:    "test_only",
			wantTitle: "Test",
			wantCWEID: "CWE-1",
			wantBody:  "",
		},
		{
			name:     "horizontal rule not treated as frontmatter",
			input:    "Some intro text.\n\n---\n\nMore text below the rule.",
			wantNil:  true,
			wantBody: "Some intro text.\n\n---\n\nMore text below the rule.",
		},
		{
			name: "partial frontmatter",
			input: `---
id: partial_test
severity: "HIGH"
---

Body here.`,
			wantNil:  false,
			wantID:   "partial_test",
			wantSev:  "HIGH",
			wantBody: "Body here.",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fm, body := ParseFrontmatter(tt.input)

			if tt.wantNil {
				if fm != nil {
					t.Fatalf("expected nil Frontmatter, got %+v", fm)
				}
				if body != tt.wantBody {
					t.Errorf("body mismatch\ngot:  %q\nwant: %q", body, tt.wantBody)
				}
				return
			}

			if fm == nil {
				t.Fatal("expected non-nil Frontmatter, got nil")
			}

			assertField(t, "ID", fm.ID, tt.wantID)
			assertField(t, "Title", fm.Title, tt.wantTitle)
			assertField(t, "CWEID", fm.CWEID, tt.wantCWEID)
			assertField(t, "CVSS", fm.CVSS, tt.wantCVSS)
			assertField(t, "VRTID", fm.VRTID, tt.wantVRTID)
			assertField(t, "Severity", fm.Severity, tt.wantSev)
			assertField(t, "Module", fm.Module, tt.wantModule)

			if body != tt.wantBody {
				t.Errorf("body mismatch\ngot:  %q\nwant: %q", body, tt.wantBody)
			}
		})
	}
}

func assertField(t *testing.T, field, got, want string) {
	t.Helper()
	if want == "" {
		return
	}
	if got != want {
		t.Errorf("%s: got %q, want %q", field, got, want)
	}
}
