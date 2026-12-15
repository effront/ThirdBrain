# Security Policy

## Supported versions

| Version | Supported |
|---------|-----------|
| main    | Yes       |

Only the latest release on the main branch receives security updates.

## Reporting a vulnerability

If you discover a security vulnerability in Third Brain Sec, please report
it responsibly.

**Email:** security@effront.com.br

**What to include:**

- Description of the vulnerability
- Steps to reproduce or proof of concept
- Affected component(s) and version(s)
- Potential impact assessment

**What NOT to include:**

- Do not open public GitHub issues for security vulnerabilities
- Do not include exploit code in public channels

## Scope

The following are in scope for security reports:

- Authentication and authorization bypass
- Cross-workspace data leakage
- SQL injection or query manipulation
- Credential or secret exposure
- Prompt injection leading to unauthorized state changes
- Memory poisoning via agent notes
- Evidence integrity or provenance tampering
- Denial of service against the MCP server
- Supply chain vulnerabilities in dependencies

## Response timeline

| Phase                  | Target     |
|------------------------|------------|
| Acknowledgment         | 48 hours   |
| Initial triage         | 5 business days |
| Patch for critical/high| 14 days    |
| Public disclosure      | Coordinated, after fix is available |

## Disclosure policy

We follow coordinated disclosure. We will work with the reporter to agree
on a disclosure timeline. We will credit reporters who wish to be credited
in the release notes.

## Security design

Third Brain Sec follows a deny-by-default, least-privilege architecture.
See THREAT-MODEL.md for the threat model and PRD section 10 for detailed
security controls.
