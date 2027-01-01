# Privacy

*Last changed: 2 January 2027.*

This statement covers the Android app **Phone Dashboard** and the program with the same name for Windows, Mac
and Linux.

**In short: we collect nothing.** There is no account, no advertising, no tracking and no server of ours.

## The Android app

- The app shows a screen that your own computer sends over an encrypted Bluetooth connection.
- It has no internet permission. It cannot send anything to us or to anyone else on the internet.
- It does not store what it shows. It only remembers the Bluetooth address of the computer that you chose last. It does
  not read contacts, photos, location or other data on your phone.
- To your computer it only sends requests for the next screen, and which session or pull request you tapped to open.
- **Nearby devices (Bluetooth):** Android asks for this permission so that your computer can connect. The app uses
  it for nothing else.
- **Camera:** Android asks for this permission when you choose to scan the QR code of your computer. The app looks for
  the code in the picture and does not store or send any pictures. You can refuse and pair without the code.
- The example in the app uses made-up data.
- The address of the download page opens in your browser, and only when you tap it. **Send link to your computer** opens
  the share menu of Android with that address; you choose the app that sends it.
- The QR code holds the Bluetooth address of your computer and a code that works once. If you scan it with another app,
  it opens the download page on GitHub. Browsers do not send that part to GitHub, but can keep it in their history.

## The program on your computer

- It reads the measurements of the computer and, if you use Claude Code, its session files. This stays on your
  computer and goes only to the screens that you connect.
- It stores your settings and a log on your own computer. The README says where.
- If you turn on that it shows when Claude asks for permission, it adds a hook to the settings of Claude Code on your
  computer. The hook saves which session asked and when, not what for. Turning it off removes both.
- It uses the internet for two things: to download Google's `adb`, when you click the button for that, and to ask GitHub
  for the latest version, when it starts and once a day. It sends nothing about you or your computer, but GitHub sees
  your IP address. You can turn the check off under App settings. It downloads a new version only when you click Update.
- For plan limits it starts Claude Code on your computer, which contacts Anthropic itself.
- If you put pull requests on a screen, it starts the GitHub CLI on your computer. That asks GitHub, with your own account,
  for your open pull requests, their checks and whether they are approved. The app does not read your credentials and keeps the answer in memory only.
  If you choose one pull request to follow, its name is stored in your settings.
- Merge requests work the same way, through the GitLab CLI. That asks gitlab.com, or the GitLab server that you have set there.
  The app turns off the usage data of the GitLab CLI for these questions.

## Others

If you install the app from Google Play, download it from GitHub or open the download page, which is on GitHub too,
Google or GitHub processes data about that under their own privacy policy. If you turned on sharing of diagnostics in Android, Google can show us anonymous
crash reports.

## Removing your data

We have no data about you. Uninstall the app to remove it from your phone. To remove the settings on your computer,
delete the folder that the README mentions.

## Questions

Open an issue at <https://github.com/RDJV/phone-dashboard/issues>, or use the contact address on the Google Play
page. Issues are public, so do not put personal data in them.
