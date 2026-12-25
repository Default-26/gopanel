# Security Policy

## Reporting a vulnerability

Please **do not** open a public issue for security problems.

Instead, report it privately through GitHub:
[Report a vulnerability](https://github.com/Default-26/gopanel/security/advisories/new)
(Security tab → "Report a vulnerability").

Include what you found, how to reproduce it, and the impact you see. You'll
get a reply as soon as possible, and credit in the fix unless you'd rather
stay anonymous.

## Supported versions

Only the latest release on `main` is supported.

## Known limitations (by design)

These are documented trade-offs, not vulnerabilities:

- The panel UI is plain HTTP and must stay bound to `127.0.0.1`. Anyone who
  can reach the panel and log in can upload code and effectively control the
  server.
- `panel.json` contains the admin password and site environment variables;
  protect it like a credential file.
- Windows Server 2012 and Go 1.20 are end-of-life and receive no security
  updates.
