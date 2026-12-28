# Security

## Reporting a problem

Use **Report a vulnerability** on the Security tab if this repository offers it, or contact the owner
directly. Please do not open a public issue. Only the latest version gets fixes.

## Requirements and how they are tested

All tests run in CI and before every build.

| Requirement | Measure | Test |
|---|---|---|
| Other computers cannot reach the app | Both servers listen on `127.0.0.1` | `TestListensOnLoopback` |
| Websites cannot reach it through a made-up host name | Requests with another `Host` are refused | `TestOnlyLocalHostnames` |
| Websites cannot change anything | Every change needs the `X-Dashboard` header | `TestWritingNeedsHeader`, `TestOpenSession` |
| Websites cannot load the screens in a hidden frame | `frame-ancestors` | `TestFraming` |
| The phone can only read, and open a session from the list | Separate port without the settings routes | `TestPhoneCannotReachSettings`, `TestOpenSession` |
| Prompts, commands and full paths never appear on a screen | Only descriptions and file names are kept | `TestClaude` |
| The app only installs the intended `adb` | Fixed version and checksum | `TestInstallADB`, weekly `scripts/controleer-adb.sh` |
| On a Linux server, only the administrator can change settings or control the phone | `-no-settings`, own user, `adb` on a private socket | `linux/test-installatie.sh` |
| No known vulnerabilities | Pinned dependencies | `govulncheck` in CI and weekly |

## Known risks

The owner still has to confirm that these risks are acceptable. Proposed review date: 2027-06-28.

| Risk | Why it remains |
|---|---|
| On Windows, Mac and a Linux desktop, other accounts on the same computer can reach the app and `adb` | The app is meant for a computer you use yourself. The Linux service does shield both |
| Everyone with an account on a Linux server can read the metrics on port 8765 | The phone needs this port, and there is no sign-in. It shows hardware data only |
| On Ubuntu 22.04 and Debian 11, every account on the server can control the phone through `adb` | Their `adb` 28 cannot use a private socket. The wizard warns about it |
| While `--settings` is running, other accounts on the server can use the settings window | It is temporary and started by the administrator |
| The Windows and Mac programs are not signed | Certificates cost money. `SHA256SUMS` shows whether a download is intact |
| An `adb` that the app installed earlier is not updated | The app only installs `adb` when it is missing |
