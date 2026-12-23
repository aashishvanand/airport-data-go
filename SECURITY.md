# Security Policy

## Supported Versions

Only the latest release of `airport-data-go` receives security updates.

## Reporting a Vulnerability

Please do not open a public issue. Report the problem privately through GitHub:
[Report a vulnerability](https://github.com/aashishvanand/airport-data-go/security/advisories/new).

Include the version, what an attacker could do, and steps or code that reproduce it.
Please allow reasonable time for a fix before you disclose the problem publicly.

The library makes no network requests and reads no files at run time, apart from the
system's time zone database. Typical reports would be input that causes a panic or
excessive CPU or memory use.
