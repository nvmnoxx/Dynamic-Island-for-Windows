# Security Policy

## Supported versions

Only the latest release gets security fixes. Dynamic Island updates itself (**Settings → Updates**), so keeping it up to date is the easiest way to stay safe.

| Version        | Supported |
| -------------- | --------- |
| Latest release | Yes       |
| Older releases | No        |

## Reporting a vulnerability

Please **don't** report security problems in public issues.

Report them privately instead: open the **Security** tab of this repository and click **[Report a vulnerability](https://github.com/nvmnoxx/Dynamic-Island-for-Windows/security/advisories/new)**. Only the maintainer can see your report.

Please include:

- the Dynamic Island version (shown in **Settings → Updates**) and your Windows version
- what the problem is and what an attacker could do with it
- the steps to reproduce it, or a proof of concept

## What happens next

This is a free project maintained by one person, so there are no guaranteed response times, but every report is read. A fix comes out as a new release, and the island offers it to everyone through the built-in updater. After the fix is out, the report can be published as a security advisory, with credit to you if you want it.

## Scope

The most important parts are:

- **Updates:** the program downloads a new `.exe` only from this repository's GitHub releases, over HTTPS, and checks its size, its header and its SHA-256 checksum before replacing itself.
- **Discord connection:** the Client Secret and the access tokens are stored only on your PC, encrypted by Windows (DPAPI), in `%APPDATA%\Dynamic Island\discord.dat`.
- **Notification replies:** a reply must never be sent to a different chat than the one it answers.

Not considered vulnerabilities:

- The Windows SmartScreen warning. The program isn't code-signed, see the [README](README.md#download).
- Problems that need an attacker to already control your PC or your Windows account.
