<img src="logo/logo.svg" alt="" width="96">

# Phone Dashboard

Turns Android phones and tablets into live status screens for your computer, over USB or Bluetooth.
It shows:

- **Hardware:** GPU, CPU, memory, network, disks, temperatures and fans
- **Claude Code:** which sessions and subagents are working on what, token use, skills and plan limits
- **GitHub and GitLab:** your open pull requests or merge requests and their checks, such as GitHub Actions or a GitLab pipeline

For each device you choose the metrics, their order, which ones are large, and the colours. You can
connect several devices at once. The app runs on Windows, Mac and Linux servers, in English, Dutch,
German, French, Spanish, Italian, Norwegian and Swedish.

This is an unofficial hobby project. It is not made, sponsored or endorsed by Anthropic or Microsoft.

![A tablet showing GPU temperature, CPU load and other hardware metrics on the left, and Claude Code sessions, tokens and skills on the right](docs/screenshot.png)

*Tablet view with sample data. A phone splits the same content over several pages.
[See a live example](https://rdjv.github.io/phone-dashboard/demo.html) in your browser, with made-up data.*

## Requirements

- A phone or tablet with Android 5 or newer
- One of these connections:
  - **USB**, on Windows, Mac and Linux: a cable that carries data (many only charge)
  - **Bluetooth**, on Windows and Mac: see [Without a cable](#without-a-cable-over-bluetooth)
- For USB, `adb`, Google's tool for talking to the phone:
  - Windows: click **Install adb** in the settings window the first time. Nothing else is needed. An
    `adb` you already have is used instead.
  - Mac: `brew install --cask android-platform-tools`
  - Linux: the setup wizard installs it for you

## Getting started

1. Download the file for your system from the [download page](https://rdjv.github.io/phone-dashboard/) or the
   [latest release](../../releases/latest), and start the app:
   - **Windows:** run `phone-dashboard.exe`. It is not signed, so Windows can warn you the first
     time. Compare the file with `SHA256SUMS`, then choose More info > Run anyway.
   - **Mac (Apple Silicon):** extract `phone-dashboard-mac.zip` and open the app. It is
     not signed. If macOS blocks it, go to System Settings > Privacy & Security and choose
     "Open Anyway".
   - **Linux server:** see [Linux server](#linux-server).
2. Click **Connect a phone** and follow the steps for your brand. They cover developer options, USB
   debugging and common problems.
3. Select the phone on the left and turn on **Use as screen**. The dashboard opens in the phone's
   browser.
4. Tap the phone once for full screen.

Closing the window does not stop the app. Start it again to get the window back, or click
**Stop program** to quit.

The app is made and used on Windows. The Mac version was tried on a Mac with an M5 chip, and the Linux
service only in automated tests. Reports about either are welcome.

## Without a cable, over Bluetooth

This needs Windows or a Mac, with Bluetooth. The phone shows the dashboard in the Phone Dashboard app
instead of the browser. The app is only a screen: it does nothing without this program on your computer.
Choose **View an example** in the app to see what it looks like with made-up data.

1. Put the app on the phone, in one of two ways:
   - **With the cable, once:** connect the phone as described above, select it, and choose
     **Set up Bluetooth** > **Install the app**.
   - **Without USB debugging:** on the phone, download `phone-dashboard.apk` from the
     [latest release](../../releases/latest) and open it. Android asks whether you trust the source. Play
     Protect can block the app because it does not come from the Play Store; the cable is then the easier way.
2. Pair the phone and the computer in their own Bluetooth settings. Keep the Bluetooth screen open on the
   phone, and confirm on both within half a minute if the codes are the same.
3. Choose the phone in the list: under **Set up Bluetooth** for a phone you already use, or under **Connect a
   phone** for a new one.
4. Open the app on the phone. The computer connects by itself, usually within a minute.

On Windows, a phone that you [added yourself](#without-a-phone-at-hand) can also connect with a QR code:

1. Select it, click **Connect with a QR code**, and tap **Scan the QR code** in the app on the phone. No app yet? Scan
   the code with the camera of the phone to get to the download.
2. Windows shows a notification. Click it, and confirm on both devices if the codes are the same.

The code works once, for five minutes. This is new in 0.19.0, and the phone needs that version of
the app too. It was tried with an LG Velvet. Reports about other phones are welcome.

On a Mac, macOS asks whether Phone Dashboard may use Bluetooth when you get to this list. If you said no, turn it on
under System Settings > Privacy & Security > Bluetooth. After an update macOS can ask again, because the app is not
signed.

Good to know:

- While the cable is connected with USB debugging on, USB goes first. Unplug it to use Bluetooth.
- The connection comes back by itself after you walk away and return, or turn Bluetooth off and on.
- The app must stay open on the phone. The screen stays on while the computer is connected, so keep an
  eye on the battery.
- Two or more computers can use the same phone: choose the phone in Phone Dashboard on each of them. A small square then
  appears at the bottom left of the phone. Its number is the computer that you see; tap it to go to the next one.
  - The app remembers your choice. If that computer is gone for half a minute, another one takes its place until it returns.
  - This needs version 0.24.0 or newer of the app on the phone. In older versions the computers keep taking over the
    connection from each other.
- Tried on Android 7 and 13. On Android 16 the app itself was tried, in an emulator, but not the Bluetooth
  connection. Reports are welcome.

## Without a phone at hand

Click **Add a phone** on the left. You can then choose the metrics and colours, and see them in the preview, before you
connect anything. Later, connect a real phone to it over Bluetooth. A phone on the cable always gets its own place in
the list.

## Using the screen

- If not everything fits, the metrics are split over pages. Swipe or tap to change page, or set
  **Change pages** to do it every 10 to 60 seconds.
- Large metrics get a chart. Under **Charts**, choose the last few minutes, the last hour or the last 24 hours.
  - The hour and the day also show the lowest and highest value. A gap means that nothing was measured, for example
    because the computer was off.
  - For these two, the app keeps measuring every 10 seconds when no screen is connected, as long as **Use as screen**
    is on for that device. It then measures only what the charts need.
  - The measurements are kept in memory only, so the charts start again when the app restarts.
- Choose a colour theme or set the main, secondary, text and background colours yourself. Orange and
  red are reserved for high values, such as temperatures and plan limits.
- **App settings** at the top changes the colours of the settings window itself: automatic (light or dark, like your
  computer), the same as the selected device, or your own colours. Colours that are hard to read are
  adjusted slightly there, so the window always stays usable.
- No phone or tablet at hand? Click **Show on this computer** under the preview. See
  [On the computer itself](#on-the-computer-itself).
- The phone stays awake while it is connected and in use as a screen.
- Choose the language at the top of the settings window. The first time, the app follows your browser.

## On the computer itself

**Show on this computer** opens the dashboard of the selected device in a small window. The device does
not have to be connected, as long as the app has seen it before and you have set it up.

The window opens in the shape of the preview: choose **Phone** or **Tablet** above it, and **Rotate** for
upright. A phone shows metrics and lists on separate pages, a tablet shows them together. The window keeps
that layout at any size. To switch, choose the other shape and click the button again.

On Windows and Mac the window has no title bar:

- Drag it anywhere to move it, and drag an edge to resize it. It remembers its place per device
  and shape.
- It stays on top of other windows. Move the mouse over it for the pin that turns this off, and the
  button to close it.
- Click to change page. Click a session with an icon to open it.

On Linux it is a normal browser window that does not stay on top.

## What runs on the computer

In Task Manager on Windows you see:

| Name | What it is |
|---|---|
| Phone Dashboard | The app itself. It has no window and keeps running when you close the settings |
| Phone Dashboard, once per open window | The settings window and each dashboard window. They close together with the app |
| Microsoft Edge WebView2 | Part of Windows that draws the contents of those windows |
| adb | Google's tool for the phone. Other Android programs share it, so it keeps its own name, and it keeps running when the app stops |

For a moment you can also see `nvidia-smi` (GPU values), `claude` (plan limits), `gh` (pull requests) and `glab` (merge requests). Without WebView2 the
settings open in Microsoft Edge or your browser instead.

In Activity Monitor on a Mac you see `phone-dashboard`, once more for each open window. The app is in the Dock
only while a window is open. Quitting from the Dock or with Cmd-Q closes that window; the app itself keeps running
until you click **Stop program**.

## Metrics

| | Windows | Mac | Linux |
|---|---|---|---|
| CPU load, memory, network, disks, clock, uptime | yes | yes | yes |
| NVIDIA GPU: temperature, load, VRAM, power, fan, clock speed | yes | n/a | yes |
| Mac GPU load and memory | n/a | yes | n/a |
| CPU or chip temperature and separate sensors | via LibreHardwareMonitor | yes | yes |

LibreHardwareMonitor is optional and only adds CPU temperature, fan speeds and other sensors on
Windows. Start it as administrator and choose Options > Remote Web Server > Run (port 8085).

### Claude Code

The app reads the session files of Claude Code on this computer (`~/.claude/projects`, or
`projects` inside `CLAUDE_CONFIG_DIR`).

| Metric | Shows |
|---|---|
| Who is working on what | Running sessions with their subagents, task and current step |
| Tokens by agent, model and project | Today's use |
| Skills | How often each skill was used today |
| Tokens today, Output today, From cache today, Tokens 7 days | Totals |
| Sessions working, Subagents working | Number active now |
| 5-hour limit, Weekly limit, Limits | Percentage of your plan used, and when it resets |

- **Tap a session** with an icon to open that chat on the computer: `< >` opens VS Code, a speech
  bubble opens the Claude app. For VS Code, the window with the right project comes forward first. VS Code
  asks for permission the first time.
  Sessions in a terminal have no icon and cannot be opened. Opening in the Claude app uses a link that
  Anthropic does not document, so an update can break it.
- **Scroll** the list when it does not fit. The line below it shows how many more there are; tap it to go down.
- **Hide a line** with the small button with the eye. It is then gone from all screens. Hiding a session also
  hides its subagents.
  - A session that waits for you comes back when something new happens in it.
  - A session that is working comes back when it is done or needs you, not at every step.
  - Tap **hidden** at the top of the list to show everything again. That also happens when the app restarts.
- **When Claude needs you**, a bar appears at the top of every page of that screen, and the session moves to the top
  of the list. Tap the bar to open the session. The bar goes away when you answer or tap it. It is shown on
  screens that have **Who is working on what**.
  - Questions and plans always work.
  - Requests for permission are off at first. Turn on **Also show when Claude asks for permission** under the
    metrics of the device. See [Permission requests](#permission-requests).
- **Tokens** are input + output + cache writes. Cache reads are counted separately.
- **Working** means that something was added to the session in the last 10 minutes, and that it does not wait for you.
- **Plan limits** are only fetched if you put one of those metrics on a screen. The app then runs
  `claude -p "/usage"` in the background every 5 minutes, which costs no tokens. This needs a recent
  Claude Code, standalone or from the VS Code extension, signed in with a subscription. The app
  itself does not read your credentials.

#### Permission requests

Claude Code does not write to its session files that it is waiting for permission, but it can start a program at that
moment: a [hook](https://code.claude.com/docs/en/hooks). The switch adds one to `settings.json` of Claude Code
(in `~/.claude`, or in `CLAUDE_CONFIG_DIR`) and leaves the rest of that file as it is. Turning it off removes it again,
so do that before you delete the app.

- The hook starts this program, which saves only the session id and the time, in the folder `phone-dashboard` next to
  `settings.json`. It cannot approve or block anything.
- The bar appears about six seconds after the request, because Claude Code waits that long itself.
- In VS Code and the Claude app this needs Claude Code 2.1.233 or newer.
- The app sees your answer only when the step is done. After you approve something that takes long, the bar can stay
  until then. Tap it to hide it.
- After 30 minutes without an answer, the request disappears from the screen.

**Privacy:** commands, prompts and file contents are never shown. Session titles, project and file
names, and the short descriptions Claude gives its own steps are.

**Not visible:** chats on claude.ai and in the Claude app, cloud sessions, and Claude Code inside WSL or
on another computer. The Linux service runs as its own user and cannot see these files either.

The session file format is internal to Claude Code and can change with an update.

### Pull requests on GitHub

This needs the [GitHub CLI](https://cli.github.com) on the computer. Install it and sign in once with `gh auth login`.
The app itself does not read your credentials.

| Metric | Shows |
|---|---|
| Pull requests | The open pull requests that you made, at most 20. Those with failed checks come first, then those with running checks |
| Checks of a pull request | Every job with its state and how long it took |
| Pull requests with running checks, Pull requests with failed checks | Numbers |

- **Which pull request:** the checks are those of the pull request that changed last. To follow one in particular, choose
  it under the metrics of the device, at **Show the checks of**. It stays there after it is merged, until you choose
  another. The choice applies to all screens.
- **Colours:** the dot of a line is green when the checks passed, yellow while they are running and red when they failed. It is
  grey for a job that waits or was skipped, and when there are no checks. These colours do not follow the theme.
- **Approved** is in green on the line of a pull request once a reviewer approved it, and nobody who may approve still asks for
  changes. If the repository requires a number of approvals, all of them must be there.
- **Merged or closed** pull requests disappear from the list the next time the app asks GitHub. Only one that you chose at
  **Show the checks of** stays, with **Merged** or **Closed** on its line.
- **Tap a pull request** to open it in the browser on the computer. Tap a job to open that job.
- **How often:** the app asks GitHub every 30 seconds while a check is running, and otherwise every 2 minutes. It only
  does so if you put one of these metrics on a screen.
- **Cancelled** jobs count as failed, because they also block a pull request. A job that ran again counts once.
- **Privacy:** titles of pull requests, and names of repositories and jobs, appear on the screen, also those of private
  repositories.

**Not visible:** pull requests that others made, such as those of Dependabot, runs that do not belong to a pull request,
and GitHub Enterprise Server. The Linux service does not have these metrics, because it runs as its own user.

### Merge requests on GitLab

This works the same way as GitHub above, with the [GitLab CLI](https://docs.gitlab.com/cli) on the computer, both on Windows
and Mac. Install it and sign in once with `glab auth login`. The app itself does not read your credentials.

| Metric | Shows |
|---|---|
| Merge requests | The open merge requests that you made, at most 20. Those with a failed pipeline come first, then those with a running one |
| Pipeline of a merge request | Every job of the latest pipeline, at most 100, with its state and how long it took |
| Merge requests with a running pipeline, Merge requests with a failed pipeline | Numbers |

- **Your own server:** the app asks the default server of the GitLab CLI, which is gitlab.com unless you change it. The
  settings window shows which one that is. For another one, run `glab config set --global host gitlab.example.com`. The app
  follows one server at a time.
- **Approved** means that someone approved the merge request and that it has all the approvals it needs.
- **Failed, but allowed:** a job that may fail does not make the pipeline fail.
- **Waiting for someone to start it:** a manual job. If the rest of the pipeline waits for it, the merge request says so too.
- **Another pipeline** that a job starts is one line. A tap on it opens the pipeline of the merge request.

**Not visible:** merge requests that others made, also if they are assigned to you, and pipelines that do not belong to a merge request.

## New versions

The settings window shows a bar when there is a new version.

- **Windows and Mac:** click **Update**. The program downloads the new version, checks that it comes from this project,
  replaces itself and starts again. Your settings stay. If the new version does not start, the previous one comes back.
  On a Mac the app must be in the Applications folder, and macOS can ask for access to Bluetooth again.
- **Linux server:** download the new file and run the wizard again, as described below. The service does not check for
  new versions and cannot replace itself.
- **Android app:** if the app on a device is older than the program, the settings window says so at that device. Connect
  the cable and click **Update the app**.

The program asks GitHub for the latest version when it starts and then once a day. It installs nothing by itself. Turn
this off under **App settings**; **Check now** keeps working.

Versions up to 0.16.0 do not have this yet, so download the next version yourself.

## Linux server

Requires systemd and an x64 or arm64 processor. Download `phone-dashboard-linux.tar.gz` from the
[latest release](../../releases/latest), copy it to the server and run:

    tar xzf phone-dashboard-linux.tar.gz
    sudo bash phone-dashboard/install.sh

The wizard installs `adb`, waits for the phone, lets you choose metrics and sets up a systemd service
that starts with the server. It follows the system language; use
`sudo TD_LANG=en bash phone-dashboard/install.sh` to force English. The other codes are `nl`, `de`,
`fr`, `es`, `it`, `nb` and `sv`.

| To | Run |
|---|---|
| Change your choices | the wizard again |
| Open the settings window for a while | `sudo bash phone-dashboard/install.sh --settings` |
| Uninstall, including settings | `sudo bash phone-dashboard/install.sh --remove` |
| See the status | `systemctl status phone-dashboard` |
| Read the log | `journalctl -u phone-dashboard` |

The service keeps the settings window closed, because every account on the server could use it. With
`--settings` it is available until you press Ctrl+C, for example to change the colours. Stop the app on
your own computer first, because it uses the same ports. Then run this command there and browse to
`http://localhost:8790`:

    ssh -L 8790:localhost:8790 -L 8765:localhost:8765 user@server

## Settings and log

`config.json` and `log.txt` are stored together. Up to 0.13.0 these folders were called
`telefoon-dashboard`; the app and the Linux wizard move them for you.

| System | Folder |
|---|---|
| Windows | `%AppData%\phone-dashboard` |
| Mac | `~/Library/Application Support/phone-dashboard` |
| Linux service | `/var/lib/phone-dashboard` |
| Linux, started by hand | `~/.config/phone-dashboard` |

`log.txt` is kept when the app restarts. Above 1 MB it is renamed to `log.1.txt` at the next start.

On Windows and Mac, the folder `windows` next to `config.json` holds the place of each window. On Windows,
`%LocalAppData%\phone-dashboard\webview2` holds the browser data of the windows.

On Windows, **Install adb** puts `adb` in `%LocalAppData%\phone-dashboard\platform-tools`.

## Network and security

Both web servers listen on localhost only, so other computers on your network cannot reach them. Bluetooth
opens no port on the computer.

| Port | Used for |
|---|---|
| 8765 | The phone screen, and the only port passed on to the phone. It can only read, open a session or pull request from a list on the computer, and hide lines of the list of sessions |
| 8790 | The settings window. The Linux service does not open this port |

If a port is taken, the app tries the next eight (up to 8773 and 8798).

Other accounts on the same computer can reach these ports. `adb` also listens on port 5037 without
asking who you are, so any account on the computer can control a connected phone through it. The Linux
service avoids this by giving `adb` a socket that only the service can open. That needs `adb` 29 or newer.
Ubuntu 22.04 and Debian 11 have an older version; the wizard then warns you and uses port 5037.

Over Bluetooth, the computer only connects to devices that you paired and chose yourself, and the connection is
encrypted. While a QR code is on the screen it also calls your other paired phones, but they get nothing until they
have scanned the code. The phone can reach the same as over the cable: its own screen, not the settings. The app has no
internet access, and Bluetooth does not need USB debugging.

USB debugging gives a computer a lot of control over the phone. Only allow your own computer. An old
phone without personal data is the safest choice. When you no longer use the dashboard:

1. Turn off USB debugging.
2. Revoke the USB debugging authorisations in Developer options.
3. Turn Auto Blocker back on, if you turned it off on a Samsung.

[PRIVACY.md](PRIVACY.md) says what happens with your data: nothing is collected. [SECURITY.md](SECURITY.md) lists the security requirements, how each one is tested and the known risks.

### Check a download

Releases on GitHub contain a `SHA256SUMS` file. Put it in the same folder as your download and run:

    sha256sum -c --ignore-missing SHA256SUMS

On Windows, compare the output of `Get-FileHash phone-dashboard.exe` with the file. The programs are
not signed by Apple or Microsoft. `SHA256SUMS.sig` is for the program itself: it only updates to a release with a valid
signature.

## Command line

| Option | Effect |
|---|---|
| `-no-window` | Start without opening the settings window |
| `-no-settings` | Keep the settings window and its port closed altogether |
| `-config <path>` | Use another `config.json`; the log goes in the same folder |
| `-version` | Print the version |
| `-licenses` | Print the licences. They are also under **Connect a phone** in the settings window |

These commands are meant for computers without a screen. The Linux wizard uses them too.

| Command | Effect |
|---|---|
| `phones` | List connected phones: id, state, serial number, model |
| `metrics` | List metrics: id, default choice (`-` no, `x` yes, `G` large), group, name, value |
| `set -config <path> -serial <serial> -items <ids> [-big <ids>] [-name <name>]` | Set up a phone; separate metric ids with commas |

Restart the app after `set`; it reads the settings only at startup.

## Development

Written in Go, with plain HTML and JavaScript for the two screens. You need the Go version from
`go.mod` or newer.

| Task | Command |
|---|---|
| Test | `go test ./...` |
| Build for Windows | `.\build.ps1` |
| Build the Android app | `android/build.sh` (in Git Bash on Windows) |
| Build for all systems | `./build.sh` (in Git Bash on Windows) |
| Check whether the built-in `adb` version is still current | `scripts/check-adb.sh` |
| Release | raise `VERSION`, merge, then push a tag such as `v0.10.0`. When GitHub is done, run `scripts/sign-release.sh v0.10.0`; the top of that script says what it needs |

Both build scripts run the tests first and leave the previous build alone if anything fails.
`build.sh` replaces the whole `dist/` folder, so do not keep other files there. Stop the app before
building: Windows locks a running `.exe`.

The Android app needs no Gradle. Its only dependency is ZXing, which reads the QR code; the build downloads a fixed
version and checks it. `android/build.sh` uses a JDK (17 or newer, in `JAVA_HOME`) and the Android SDK
with platform 36 and build-tools 36.1.0 (in `ANDROID_HOME`). Build it before the other builds, because the
Windows program carries the app along to install it over the cable. Without the app everything else still
builds.

Android only updates an app that is signed with the same key. A release takes that key from the repository
secrets `ANDROID_KEYSTORE` (the keystore in base64) and `ANDROID_KEYSTORE_PASS`, and stops if it does not match
`android/key.sha256`. Your own builds use a test key, so remove the app from the phone before you switch
between the two. In a fork, use your own key, replace the fingerprint and change the package name.

Programs only update to a release that is signed with a second key, which is not on GitHub. `scripts/sign-release.sh`
builds the release again on your own computer and signs it only if every file is identical. Until then, nobody is offered
that version. In a fork, make your own key with `go run ./tools/sign -new <file>` and change the address in `update.go`.

Set `BUNDLETOOL` to the path of Google's `bundletool-all-1.18.3.jar` to also make `android/out/phone-dashboard.aab`,
the format for the Play Store. The texts and pictures for the store are in `store/`.

GitHub Actions runs the tests on Windows, Mac and Linux for every pull request, opens the Mac app, lets the Windows and Mac programs update themselves, installs the Linux
service for real, and checks for known vulnerabilities. A weekly run repeats the vulnerability check and
looks for a newer `adb`. `scripts/protect-main.sh` makes these checks mandatory for `main`; on a private
repository that needs GitHub Pro.

After adding or updating a package, run `go run ./tools/licenses`. A test fails if you forget.

If you add or change a text, update it in every `web/lang/*.json` or `linux/lang/*.sh` file too.
`go test ./...` reports what is missing. That also goes for the Android app, in `android/res/values*/strings.xml`, and
the download page, in `docs/index.html`.

The example on the download page is the real phone screen with made-up data. After a change in `web/display.html`,
`web/lang/` or `docs/demo.js`, run `go test -run TestDemoPage . -update`. A test fails if you forget.

| File | Contains |
|---|---|
| `main.go`, `log.go` | Startup, ports and log; a second start only opens the window |
| `metrics.go`, `lhm.go`, `proc.go`, `platform_*.go` | Measurements, with the differences per system |
| `history.go` | The measurements of the last day, for the charts |
| `claude.go` | Reads the Claude Code session files |
| `pulls.go` | Pull requests and their checks: when to ask, and what is on the screen |
| `github.go`, `gitlab.go` | Fetch them from GitHub through `gh`, and from GitLab through `glab` |
| `open.go` | Opens a session in VS Code or the Claude app, or a pull request in the browser |
| `usage.go` | Fetches the plan limits |
| `permission.go` | The hook that reports permission requests, and the change in the settings of Claude Code |
| `phones.go` | Phones, through `adb` |
| `bluetooth.go`, `bluetooth_windows.go`, `bluetooth_darwin.go` | The Bluetooth connection, and the parts for Windows and Mac |
| `pairing.go` | Phones that you add yourself, and linking them with a QR code |
| `android/` | The Android app that shows the dashboard over Bluetooth. `Computers.java` keeps the connections with the computers |
| `store/` | Texts, pictures and steps for the Play Store |
| `docs/` | The [download page](https://rdjv.github.io/phone-dashboard/), in all languages. GitHub Pages publishes this folder from `main` |
| `docs/demo.js`, `docs/demo.html` | The example on that page: the made-up data, and the page that `demo_test.go` makes with it |
| `update.go`, `internal/release/`, `update.pub` | Updates the program, and checks the signature of a release |
| `tools/sign/`, `scripts/sign-release.sh` | Signs a release |
| `adb_install.go` | Downloads `adb` on Windows; the version and checksum are in `platform_windows.go` |
| `server.go`, `config.go` | Web server and settings |
| `window.go`, `window_windows.go`, `window_darwin.go` | The app's own windows on Windows and Mac |
| `cocoa_darwin.go` | Talks to macOS, without a C compiler |
| `cli.go`, `linux/install.sh` | Commands and the wizard for servers |
| `lang.go` | Languages. The code holds the English texts |
| `web/lang/*.json`, `linux/lang/*.sh` | The other languages, with the English text as key |
| `web/settings.html`, `web/display.html` | The settings window and the phone screen |
| `logo/` | The logo. The `.ico` (Windows) and `.icns` (Mac) are made from `logo.svg` |
| `tools/winres/` | Puts the name, version and logo in the Windows program |
| `tools/pack/` | Makes the Mac and Linux archives |
| `tools/licenses/` | Collects the licences of the packages in `THIRD-PARTY-LICENSES.txt` |

## Licence

[MIT](LICENSE). The programs also contain other people's work, listed in
[THIRD-PARTY-LICENSES.txt](THIRD-PARTY-LICENSES.txt).

Claude is a trademark of Anthropic, and Visual Studio Code of Microsoft. Other names belong to their owners.
They are only used here to say what the app works with.
