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
| The phone can only read, open a line from a list and hide lines of the list of sessions | Separate port without the settings routes | `TestPhoneCannotReachSettings`, `TestOpenSession`, `TestOpenPull`, `TestHideFromScreen` |
| For a pull request, the computer only opens pages on github.com that are in a list on the screen | The phone sends a code; the app makes the address itself and ignores addresses in the answer of GitHub | `TestOpenPull` |
| For a merge request, the computer only opens pages on the GitLab server of the user | The same. The server comes from the settings of the GitLab CLI; the answer of GitLab only decides on http or https and a folder on that same server | `TestOpenMerge`, `TestMergeAddress` |
| Prompts, commands and full paths never appear on a screen | Only descriptions and file names are kept | `TestClaude` |
| Reporting permission requests keeps nothing but the session id and the time | The hook ignores the rest of what Claude Code sends | `TestSaveAsk` |
| The settings of Claude Code change only when the user turns that on, and only by one hook | Everything else in the file stays; a file the app cannot read is left alone | `TestWithHook`, `TestClaudeHook` |
| The app only installs the intended `adb` | Fixed version and checksum | `TestInstallADB`, weekly `scripts/check-adb.sh` |
| On a Linux server, only the administrator can change settings or control the phone | `-no-settings`, own user, `adb` on a private socket | `linux/test-install.sh` |
| Over Bluetooth, a phone reaches only its own screen and not the settings | The same routes as port 8765, with the device filled in by the computer. No port is opened | `TestBluetoothReach` |
| The computer only connects over Bluetooth to a device that the user paired and chose | The address must be in the settings and in the paired list of Windows or macOS. While a QR code is on the screen, other paired phones are called too, but get nothing without the token from the code | `TestBluetoothNeverCallsUnpaired`, `TestBluetoothSettings`, `TestStrangersGetNothing` |
| A QR code links one phone, and only while the user shows it | A random token that works once, for five minutes at most. The system still asks to confirm the pairing on both devices | `TestCodeEnds`, `TestStrangersGetNothing`, `TestCodeMovesPhone` |
| The token of a QR code only goes to the computer that the code came from, also when several computers are connected | The app compares the Bluetooth address | `ComputersTest`, run by `android/build.sh` |
| The Android app uses the camera only to scan the QR code | Android asks when the user taps the button. Pictures stay in memory, and the app has no internet permission | No automatic test; checked by reading `Scanner.java` |
| Others nearby cannot read along over Bluetooth | The phone demands pairing and encryption from the system, and so does a Windows computer. A Mac only checks that the phone is paired | No automatic test; checked by reading `btDial`, `macDial` and `Link.java` |
| The Android app cannot send anything over the internet | It does not ask for the internet permission | `android/build.sh` stops if it does |
| An update of the Android app comes from this project | Permanent signing key, kept in the repository secrets | `android/build.sh` compares it with `android/key.sha256` |
| The program only updates to a release of this project, also if someone gets into the GitHub account | The release is built again and signed on the owner's computer, with a key that is not on GitHub. The signature covers the version, so an old release cannot pose as a new one | `TestUpdateOnlyOffersSignedNewer`, `TestUpdateInstall`, `scripts/test-update.sh` |
| No known vulnerabilities | Pinned dependencies; ZXing in the Android app with a fixed checksum, but not covered by the test | `govulncheck` in CI and weekly |

## Known risks

The owner accepted these risks on 2026-12-28. Next review: 2027-06-28.

| Risk | Why it remains |
|---|---|
| On Windows, Mac and a Linux desktop, other accounts on the same computer can reach the app and `adb` | The app is meant for a computer you use yourself. The Linux service does shield both |
| Everyone with an account on a Linux server can read the metrics on port 8765 | The phone needs this port, and there is no sign-in. It shows hardware data only |
| On Ubuntu 22.04 and Debian 11, every account on the server can control the phone through `adb` | Their `adb` 28 cannot use a private socket. The wizard warns about it |
| While `--settings` is running, other accounts on the server can use the settings window | It is temporary and started by the administrator |
| The Windows and Mac programs are not signed | Certificates cost money. `SHA256SUMS` shows whether a download is intact |
| An `adb` that the app installed earlier is not updated | The app only installs `adb` when it is missing |

### New with Bluetooth

The owner accepted these risks too on 2026-12-28, with the same review date.

| Risk | Why it remains |
|---|---|
| Every device that is paired with the phone can connect to the app and show its own page there | The phone cannot tell which paired device is your computer. Such a page can only reach the device that sent it |
| Another app on the phone with Bluetooth access can pose as the app, read the dashboard, hide lines of the list and open a session or pull request on the computer | The computer recognises the phone, not the app. Prompts, commands and settings stay out of reach |
| Everyone who can change the repository can use the signing key | GitHub needs it to build a release. The key is not readable for visitors or pull requests from forks |
| A lost signing key means that nobody can update the app any more | Android demands the same key. The owner has to keep a backup outside GitHub |

### New with updates

The owner chose this approach on 2026-12-28, with the same review date.

| Risk | Why it remains |
|---|---|
| GitHub sees the IP address of computers that check for a new version | The check asks only for the latest version number and can be turned off |
| A lost update key means that everyone has to download the next version by hand | Programs accept no other key. The owner has to keep a backup |
| Someone who controls the GitHub account can hold back updates | The program then sees no new version. It never installs a false one |
