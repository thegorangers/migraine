# Security Policy

## Supported Versions

| Version | Supported |
|---|---|
| 1.0.x | ✅ |
| 0.5.x | ✅ (early access) |
| < 0.5 | ❌ |

## Reporting a Vulnerability

Email `security@thegorangers.com` (private). Acknowledgement within 48h. Public disclosure happens after a fix is shipped, with a 30-day grace period for users to upgrade.

**Do NOT open public GitHub issues for security reports.**

## Scope

In scope: the migration runtime, the changelog parser, the lint rules, and the CLI surface.

Out of scope: database-engine bugs (forward those upstream to PostgreSQL) and the security of your own CI integration.
