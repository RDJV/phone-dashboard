# De app in de Play Store zetten

Alles hieronder staat klaar. De winkelpagina en de formulieren vul je in de [Play Console](https://play.google.com/console)
in, zodra Google je account heeft goedgekeurd. De regels zijn nagekeken op 28 december 2026.

| Map of bestand | Waarvoor |
|---|---|
| `teksten/<taal>.txt` | Naam (max. 30 tekens), korte beschrijving (max. 80) en volledige beschrijving |
| `beeld/` | Pictogram, bannerafbeelding en schermafbeeldingen, gemaakt met het voorbeeld in de app |
| `../PRIVACY.md` | Privacyverklaring; moet op `main` staan voordat je de app indient |
| `android/uit/phone-dashboard.aab` | De app zelf; zie "De app bouwen" in de README |

De vier telefoonbeelden zijn genoeg. Tabletbeelden zijn niet verplicht, maar Google vraagt er minstens vier als je ze
toevoegt; er staan er nu twee klaar.

## 1. App maken

- Naam: Phone Dashboard: PC monitor. Standaardtaal: Engels (Verenigde Staten). Soort: app. Gratis.
  Een gratis app kun je later niet betaald maken.

## 2. Ondertekening: doe dit vóór de eerste release

Kies bij Play-app-ondertekening voor **je eigen sleutel** en niet voor een sleutel die Google maakt. Alleen dan is de
app uit de Play Store dezelfde als die van GitHub, en kunnen mensen van de ene naar de andere bijwerken. Na een release
in de open test of productie kan dit niet meer worden veranderd. De Play Console legt uit hoe je de sleutel versleuteld
overdraagt. Hij staat in de keystore onder de naam `app`.

## 3. App-inhoud

| Vraag | Antwoord |
|---|---|
| Privacybeleid | `https://github.com/RDJV/phone-dashboard/blob/main/PRIVACY.md` |
| Advertenties | Nee |
| Toegang tot de app | Alles is zonder inloggen te bekijken. Zet de tekst hieronder erbij |
| Doelgroep | 18 jaar en ouder. De app is niet voor kinderen gemaakt |
| Gegevensveiligheid | De app verzamelt en deelt geen gegevens |
| Overheids-app, financiële functies, gezondheid, nieuws | Nee |
| Categorie | Tools |

Bij gegevensveiligheid telt als verzamelen wat de app van het toestel af stuurt. De app stuurt alleen verzoeken om het
scherm, en welke sessie is aangetikt, via een versleutelde verbinding naar de computer van de gebruiker zelf. De
ontwikkelaar kan daar niet bij. Google noemt Bluetooth niet apart; lees de vragen dus zelf goed na.

Tekst voor de beoordelaar:

> No sign-in is needed. The app is a companion screen for our free program for Windows and Mac and normally shows data that the
> user's own computer sends over Bluetooth. To review it without a computer, open the app and tap "View an example".
> This shows the same screen with made-up data; swipe to change page. If Android asks for access to nearby devices,
> you can refuse: the example works without it. The program is available at
> https://github.com/RDJV/phone-dashboard/releases/latest

## 4. Testen

Een persoonlijk account dat na 13 november 2023 is gemaakt, moet eerst een gesloten test doen met minstens 12 testers,
die 14 dagen achter elkaar aangemeld blijven. Daarna vraag je toegang tot productie aan. Elke tester heeft een
Google-account nodig en meldt zich aan via de link uit de Play Console.

## 5. Bijwerken

Elke nieuwe versie heeft een hoger nummer in `VERSION` nodig. De Play Store weigert een versie die er al staat.
