# Putting the app in the Play Store

Fill in the store page and the forms in the [Play Console](https://play.google.com/console). The rules were checked on
29 December 2026.

| Folder or file | What for |
|---|---|
| `texts/<language>.txt` | Name (30 characters at most), short description (80 at most) and full description |
| `images/` | Icon, feature graphic and screenshots, made with the example in the app |
| `../PRIVACY.md` | Privacy policy; must be on `main` before you submit the app |
| `android/out/phone-dashboard.aab` | The app itself; see [Development](../README.md#development) for how to build it |

The four phone screenshots are enough. Tablet screenshots are optional, but Google asks for at least four if you add
them; two are ready now.

## 1. Create the app

- Google first wants to see that you have a real phone with Android 10 or newer. If Home in the Play Console shows that
  task, do it with the Play Console app on the phone.
- Name: Phone Dashboard: PC monitor. Default language: English (United States). Type: app. Free.
  A free app cannot be made paid later. Package name: `io.github.rdjv.phonedashboard`.
- Google shows your legal name, your country and your developer email address in the store.
- Google tries to register the package name by itself (**Android developer verification**). The app was on GitHub first, so
  it can ask you to prove that the key is yours. You then get a text for `assets/adi-registration.properties` in an APK
  that is signed with the permanent key.

## 2. Signing: do this before the first release

Google makes a key of its own unless you change that. Use **your own key**, the one that also signs the app on GitHub:
only then can people update from the app from GitHub to the one from the Play Store and back. After a release in open
testing or production this can no longer be changed.

1. In the menu of the app, go to **Protected with Play** > **Play Store protection** > **Manage Play app signing** and
   click **Change key**.
2. Choose to provide a copy of your app signing key, and download Google's encryption key there.
3. Encrypt your key with Google's `pepk.jar`, which you can download on the same page. It asks for the password:

   ```
   java -jar pepk.jar --keystore=phone-dashboard.keystore --alias=app --output=play-key.zip \
       --include-cert --rsa-aes-encryption --encryption-key-path=encryption_public_key.pem
   ```

4. Upload `play-key.zip`. Skip the new upload key, which is optional: `android/build.sh` signs the `.aab` with your own
   key too.
5. Check that the SHA-256 fingerprint on that page is the one in `android/key.sha256`.

Google cannot replace this key if you lose it, so keep a copy of the keystore and its password in another place.

## 3. App content

| Question | Answer |
|---|---|
| Privacy policy | `https://github.com/RDJV/phone-dashboard/blob/main/PRIVACY.md` |
| Ads | No |
| App access | Everything can be viewed without signing in. Add the text below |
| Target audience | 18 and over. The app was not made for children |
| Data safety | The app does not collect or share any data |
| Government app, financial features, health, news | No |
| Content rating | Fill in the questionnaire. Category: utility or other app. No violence, sex, gambling, contact between users or purchases |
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

Start with an internal test: that works right away, also before the store page and the forms are complete.

Turn off **Automatic protection** in every release, under the optimizations of the app bundle. It checks that the app
comes from Google Play, while this app is also on GitHub. It also needs Android 7 (API 24), so Google refuses the `.aab`
while it is on. Google turns it on again for the next release.

A personal account created after 13 November 2023 first has to run a closed test with at least 12 testers who stay
signed up for 14 days in a row. Ask a few more, because someone who leaves early does not count, and Google looks at
whether they really use the app. After that you apply for access to production. Google asks what the testers said and
what you changed. Every tester needs a Google account and signs up through the link from the Play Console.

## 5. Updating

Every new version needs a higher number in `VERSION`. The Play Store refuses a version that is already there.
