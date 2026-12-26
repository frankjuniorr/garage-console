# Security Policy

## Reporting a vulnerability

Report privately through GitHub's
[security advisories](https://github.com/frankjuniorr/garage-console/security/advisories/new). Do not open a
public issue. Include the affected component (API, web, CLI), the version and how to reproduce it.

## Scope and assumptions

Garage Console is meant for a **trusted network** (LAN / VPN) behind a TLS reverse proxy. It has a single
login and no roles: whoever signs in administers the whole Garage cluster. Do not expose it to the internet.

The API holds the Garage admin token. Keep the admin port (3903) reachable only from where the API runs.

## Verifying the images

```sh
cosign verify ghcr.io/frankjuniorr/garage-console-api:<version> \
  --certificate-identity-regexp '^https://github\.com/frankjuniorr/github-pipelines/\.github/workflows/docker-publish\.yml@' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-github-workflow-repository frankjuniorr/garage-console
```
