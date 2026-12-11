# Code signing policy

Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by
[SignPath Foundation](https://signpath.org).

> **Status:** KOGGE Chat has applied to the SignPath Foundation open-source programme.
> Until the application is approved, releases are not yet signed.

## What is signed

Only Windows release artifacts built from this public repository
([PD3RAH/kogge-chat](https://github.com/PD3RAH/kogge-chat)) by the GitHub Actions workflow
[`.github/workflows/build.yml`](.github/workflows/build.yml):

- `KOGGE-Chat-Setup-<version>.exe` — the installer
- `KOGGEChat.exe` — the program inside the installer

Nothing built on a private machine is signed. The program uses only the Go standard library;
no third-party binaries are included.

## Team roles

KOGGE Chat is maintained by one person.

| Role | Member |
|---|---|
| Author (committer) | [Richard A. Hendriksen, PD3RAH](https://github.com/PD3RAH) |
| Reviewer | [Richard A. Hendriksen, PD3RAH](https://github.com/PD3RAH) — reviews every pull request from others before it is merged |
| Approver | [Richard A. Hendriksen, PD3RAH](https://github.com/PD3RAH) — approves every signing request by hand |

Multi-factor authentication is enabled for GitHub and SignPath.

## Privacy

KOGGE Chat has no telemetry and no account. It only connects to other systems for these
functions, each of which can be switched off under *Settings*:

| Function | Default | What is sent | Where |
|---|---|---|---|
| Update check | on | only a request for one small file (`versie.json`), with the program version | koggemode.org |
| Reporting to the station map | **off** | your call sign, locator, band and the stations you hear | koggemode.org |
| Feedback form | only when you send it | what you type, and a screenshot if you add one | koggemode.org |
| Log upload to eQSL / QRZ | **off** | the contacts you log | eqsl.cc / qrz.com |

Full privacy policy: <https://koggemode.org/privacy.html>. The installer points to it as well.
The web interface listens on 127.0.0.1 only and cannot be reached from the network.
