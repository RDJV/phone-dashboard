# shellcheck shell=bash disable=SC2034
# Vertaling voor installeer.sh, met de Engelse tekst als sleutel.
declare -A V=(
    ["Error"]="Feil"
    ["[Y/n]"]="[J/n]"
    ["no more input"]="ingen mer inndata"
    ["run this script with sudo:"]="kjør dette skriptet med sudo:"
    ["this script needs systemd"]="dette skriptet krever systemd"
    ["Remove the program, service and settings of $NAAM?"]="Fjerne programmet, tjenesten og innstillingene til $NAAM?"
    ["Removed. adb was left in place."]="Fjernet. adb er fortsatt installert."
    ["1. Install the program"]="1. Installer programmet"
    ["unsupported processor type:"]="prosessortypen støttes ikke:"
    ["missing; extract the whole archive:"]="mangler; pakk ut hele arkivet:"
    ["Done"]="Ferdig"
    ["2. Check adb"]="2. Kontroller adb"
    ["adb is needed to talk to the phone. Install it now?"]="adb trengs for å snakke med telefonen. Installere det nå?"
    ["it does not work without adb"]="det virker ikke uten adb"
    ["unknown package manager; install adb yourself and run this script again"]="ukjent pakkebehandler; installer adb selv og kjør skriptet på nytt"
    ["adb was not found after installation"]="adb ble ikke funnet etter installasjonen"
    ["Found"]="Funnet"
    ["3. Connect the phone"]="3. Koble til telefonen"
    ["Another phone is still waiting for permission. Continue anyway?"]="En annen telefon venter fortsatt på tillatelse. Fortsette likevel?"
    ["Phone found: tap Allow on its screen."]="Telefonen er funnet: trykk på Tillat på skjermen."
    ["The phone is not responding: unplug the cable and connect it again."]="Telefonen svarer ikke: trekk ut kabelen og koble den til igjen."
    ["No phone found yet."]="Ingen telefon funnet ennå."
    ["Press Enter to search again (Ctrl+C stops)"]="Trykk Enter for å søke på nytt (Ctrl+C stopper)"
    ["4. Choose metrics"]="4. Velg målinger"
    ["Reading sensors..."]="Leser sensorer..."
    ["no metrics found"]="ingen målinger funnet"
    ["none"]="ingen"
    ["is not in the list."]="står ikke i listen."
    ["is not one you chose."]="er ikke blant dem du valgte."
    ["Phone"]="Telefon"
    ["Use this phone as a screen?"]="Bruke denne telefonen som skjerm?"
    ["Name"]="Navn"
    ["Type the numbers in the order you want to see them, separated by spaces."]="Skriv numrene i den rekkefølgen du vil se dem, med mellomrom mellom."
    ["Which of those large"]="Hvilke av dem stort"
    ["no phone set up"]="ingen telefon er satt opp"
    ["5. Start the service"]="5. Start tjenesten"
    ["the service does not start; see:"]="tjenesten starter ikke; se:"
    ["Done with the phone? Turn off USB debugging and revoke its authorisations. If you turned off Auto Blocker, turn it back on."]="Ferdig med telefonen? Slå av USB-feilsøking og trekk tilbake autorisasjonene. Hvis du slo av Auto Blocker, slå den på igjen."
    ["not installed yet; run this script without options first"]="ikke installert ennå; kjør først dette skriptet uten valg"
    ["The settings window is available until you press Ctrl+C. The service then starts again."]="Innstillingsvinduet er tilgjengelig til du trykker Ctrl+C. Deretter starter tjenesten igjen."
    ["While it is available, other accounts on this server can use it too."]="Så lenge det er tilgjengelig, kan også andre kontoer på denne serveren bruke det."
    ["On your own computer (stop the app there first, it uses the same ports):"]="På din egen datamaskin (avslutt først appen der, den bruker de samme portene):"
    ["Note: this adb cannot use its own socket. Other accounts on this server can reach the phone through port 5037."]="Merk: denne adb-versjonen kan ikke bruke en egen socket. Andre kontoer på denne serveren kan nå telefonen via port 5037."
)
uitleg_telefoon() { cat <<'T'
På telefonen (Android 5 eller nyere):
  a. Innstillinger > Om telefonen > Programvareinformasjon:
     trykk 7 ganger på Delversjonsnummer.
     (Pixel, OnePlus: Om telefonen > Delversjonsnummer. Xiaomi: trykk på MIUI-/OS-versjonen.)
  b. Slå på «USB-feilsøking» i Utvikleralternativer.
     Grå på en Samsung? Slå av Auto Blocker i Sikkerhet og personvern.
  c. Koble telefonen til denne serveren med en datakabel og lås den opp.
  d. Kryss av for «Tillat alltid» og trykk på Tillat.
T
}
uitleg_klaar() { cat <<T

Ferdig. Dashbordet åpnes på telefonen og starter fra nå av sammen med serveren.
Trykk på skjermen for fullskjerm.

Slik endrer du det senere:
  - kjør dette skriptet på nytt, eller
  - åpne innstillingsvinduet en stund, for eksempel for å endre fargene:
      sudo bash $0 --settings

Status:     systemctl status $NAAM
Meldinger:  journalctl -u $NAAM
Fjerne:     sudo bash $0 --remove
T
}
