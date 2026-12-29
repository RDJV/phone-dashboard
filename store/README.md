# Putting the app in the Play Store

Everything below is ready. Fill in the store page and the forms in the [Play Console](https://play.google.com/console)
once Google has approved your account. The rules were checked on 28 December 2026.

| Folder or file | What for |
|---|---|
| `texts/<language>.txt` | Name (30 characters at most), short description (80 at most) and full description |
| `images/` | Icon, feature graphic and screenshots, made with the example in the app |
| `../PRIVACY.md` | Privacy policy; must be on `main` before you submit the app |
| `android/out/phone-dashboard.aab` | The app itself; see [Development](../README.md#development) for how to build it |

The four phone screenshots are enough. Tablet screenshots are optional, but Google asks for at least four if you add
them; two are ready now.

## 1. Create the app

- Name: Phone Dashboard: PC monitor. Default language: English (United States). Type: app. Free.
  A free app cannot be made paid later.

## 2. Signing: do this before the first release

For Play App Signing, choose **your own key** and not a key that Google makes. Only then is the app from the Play Store
the same as the one from GitHub, and can people update from one to the other. After a release in open testing or
production this can no longer be changed. The Play Console explains how to hand over the key encrypted. It is in the
keystore under the name `app`.

## 3. App content

| Question | Answer |
|---|---|
| Privacy policy | `https://github.com/RDJV/phone-dashboard/blob/main/PRIVACY.md` |
| Ads | No |
| App access | Everything can be viewed without signing in. Add the text below |
| Target audience | 18 and over. The app was not made for children |
| Data safety | The app does not collect or share any data |
| Government app, financial features, health, news | No |
| Category | Tools |

For data safety, collecting means what the app sends off the device. The app only sends requests for the screen, and
which session was tapped, over an encrypted connection to the user's own computer. The developer cannot reach that.
Google does not mention Bluetooth separately, so read the questions carefully yourself.

Text for the reviewer:

> No sign-in is needed. The app is a companion screen for our free program for Windows and Mac and normally shows data that the
> user's own computer sends over Bluetooth. To review it without a computer, open the app and tap "View an example".
> This shows the same screen with made-up data; swipe to change page. If Android asks for access to nearby devices,
> you can refuse: the example works without it. The camera is only used to scan the QR code that the program shows for pairing. The program is available at
> https://github.com/RDJV/phone-dashboard/releases/latest

## 4. Testing

A personal account created after 13 November 2023 first has to run a closed test with at least 12 testers who stay
signed up for 14 days in a row. After that you apply for access to production. Every tester needs a Google account and
signs up through the link from the Play Console.

## 5. Updating

Every new version needs a higher number in `VERSION`. The Play Store refuses a version that is already there.
