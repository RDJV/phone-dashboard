# shellcheck shell=bash disable=SC2034
# Translation for install.sh, with the English text as the key.
declare -A V=(
    ["Error"]="Fout"
    ["[Y/n]"]="[J/n]"
    ["no more input"]="geen invoer meer"
    ["run this script with sudo:"]="start dit script met sudo:"
    ["this script needs systemd"]="dit script heeft systemd nodig"
    ["Remove the program, service and settings of $NAME?"]="Programma, service en instellingen van $NAME verwijderen?"
    ["Removed. adb was left in place."]="Verwijderd. adb is blijven staan."
    ["1. Install the program"]="1. Programma klaarzetten"
    ["unsupported processor type:"]="processortype wordt niet ondersteund:"
    ["missing; extract the whole archive:"]="ontbreekt; pak het hele archief uit:"
    ["Done"]="Klaar"
    ["2. Check adb"]="2. adb controleren"
    ["adb is needed to talk to the phone. Install it now?"]="adb is nodig om met de telefoon te praten. Nu installeren?"
    ["it does not work without adb"]="zonder adb werkt het niet"
    ["unknown package manager; install adb yourself and run this script again"]="onbekende pakketbeheerder; installeer adb zelf en start dit script opnieuw"
    ["adb was not found after installation"]="adb is na installatie niet gevonden"
    ["Found"]="Gevonden"
    ["3. Connect the phone"]="3. Telefoon aansluiten"
    ["Another phone is still waiting for permission. Continue anyway?"]="Een andere telefoon wacht nog op toestemming. Toch doorgaan?"
    ["Phone found: tap Allow on its screen."]="Telefoon gevonden: tik op het scherm op Toestaan."
    ["The phone is not responding: unplug the cable and connect it again."]="De telefoon reageert niet: maak de kabel los en weer vast."
    ["No phone found yet."]="Nog geen telefoon gevonden."
    ["Press Enter to search again (Ctrl+C stops)"]="Druk op Enter om opnieuw te zoeken (Ctrl+C stopt)"
    ["4. Choose metrics"]="4. Metrics kiezen"
    ["Reading sensors..."]="Sensoren uitlezen..."
    ["no metrics found"]="geen metrics gevonden"
    ["none"]="geen"
    ["is not in the list."]="staat niet in de lijst."
    ["is not one you chose."]="heb je niet gekozen."
    ["Phone"]="Telefoon"
    ["Use this phone as a screen?"]="Deze telefoon als scherm gebruiken?"
    ["Name"]="Naam"
    ["Type the numbers in the order you want to see them, separated by spaces."]="Typ de nummers in de volgorde waarin je ze wilt zien, met spaties ertussen."
    ["Which of those large"]="Welke daarvan groot"
    ["no phone set up"]="geen telefoon ingesteld"
    ["5. Start the service"]="5. Service starten"
    ["the service does not start; see:"]="de service start niet; bekijk:"
    ["Done with the phone? Turn off USB debugging and revoke its authorisations. If you turned off Auto Blocker, turn it back on."]="Klaar met de telefoon? Zet USB-foutopsporing uit en trek de autorisaties in. Heb je Auto Blocker uitgezet, zet die dan weer aan."
    ["not installed yet; run this script without options first"]="nog niet geïnstalleerd; start dit script eerst zonder opties"
    ["The settings window is available until you press Ctrl+C. The service then starts again."]="Het instellingenscherm staat open tot je op Ctrl+C drukt. Daarna start de service weer."
    ["While it is available, other accounts on this server can use it too."]="Zolang het open staat, kunnen andere accounts op deze server er ook bij."
    ["On your own computer (stop the app there first, it uses the same ports):"]="Op je eigen computer (stop daar eerst de app, die gebruikt dezelfde poorten):"
    ["Note: this adb cannot use its own socket. Other accounts on this server can reach the phone through port 5037."]="Let op: deze adb kan geen eigen socket gebruiken. Andere accounts op deze server kunnen via poort 5037 bij de telefoon."
)
help_phone() { cat <<'T'
Op de telefoon (Android 5 of nieuwer):
  a. Instellingen > Info telefoon > Software-info: tik 7 keer op Buildnummer.
     (Pixel, OnePlus: Over de telefoon > Buildnummer. Xiaomi: tik op MIUI-/OS-versie.)
  b. Zet in Ontwikkelaarsopties "USB-foutopsporing" aan.
     Grijs op een Samsung? Zet Auto Blocker uit bij Beveiliging en privacy.
  c. Sluit de telefoon met een datakabel aan op deze server en ontgrendel hem.
  d. Vink "Altijd toestaan" aan en tik op Toestaan.
T
}
help_done() { cat <<T

Klaar. Het dashboard opent op de telefoon en start voortaan mee met de server.
Tik op het scherm voor volledig scherm.

Later aanpassen:
  - dit script opnieuw draaien, of
  - het instellingenscherm tijdelijk openzetten, bijvoorbeeld voor de kleuren:
      sudo bash $0 --settings

Status:      systemctl status $NAME
Meldingen:   journalctl -u $NAME
Verwijderen: sudo bash $0 --remove
T
}
