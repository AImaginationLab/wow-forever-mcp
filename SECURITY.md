# Security policy

## Reporting a vulnerability

Please report vulnerabilities privately through GitHub's
[private vulnerability reporting](https://docs.github.com/en/code-security/security-advisories/guidance-on-reporting-and-writing-information-about-vulnerabilities/privately-reporting-a-security-vulnerability):
open the repository's **Security** tab and choose **Report a vulnerability**.

Do not open a public issue for a vulnerability, and never include real API
credentials or access tokens in a report.

We aim to acknowledge reports within a week and will credit reporters who
want to be credited.

## Supported versions

Only the latest release receives security fixes.

## Scope

In scope: anything that could leak the Blizzard client secret or access
token, make the server contact a host other than the Blizzard API, write
anything but MCP messages to stdout, or bypass input validation, size caps or
rate limits. Also in scope: a panel that renders game or player text as HTML,
or loads anything from outside the server. The security model is described in
[DESIGN.md](DESIGN.md) and the README.
