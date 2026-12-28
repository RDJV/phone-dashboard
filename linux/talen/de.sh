# shellcheck shell=bash disable=SC2034
# Vertaling voor installeer.sh, met de Engelse tekst als sleutel.
declare -A V=(
    ["Error"]="Fehler"
    ["[Y/n]"]="[J/n]"
    ["no more input"]="keine Eingabe mehr"
    ["run this script with sudo:"]="starte dieses Skript mit sudo:"
    ["this script needs systemd"]="dieses Skript braucht systemd"
    ["Remove the program, service and settings of $NAAM?"]="Programm, Dienst und Einstellungen von $NAAM entfernen?"
    ["Removed. adb was left in place."]="Entfernt. adb ist noch installiert."
    ["1. Install the program"]="1. Programm installieren"
    ["unsupported processor type:"]="nicht unterstützter Prozessortyp:"
    ["missing; extract the whole archive:"]="fehlt; entpacke das ganze Archiv:"
    ["Done"]="Fertig"
    ["2. Check adb"]="2. adb prüfen"
    ["adb is needed to talk to the phone. Install it now?"]="adb wird für die Verbindung mit dem Telefon gebraucht. Jetzt installieren?"
    ["it does not work without adb"]="ohne adb funktioniert es nicht"
    ["unknown package manager; install adb yourself and run this script again"]="unbekannter Paketmanager; installiere adb selbst und starte dieses Skript erneut"
    ["adb was not found after installation"]="adb wurde nach der Installation nicht gefunden"
    ["Found"]="Gefunden"
    ["3. Connect the phone"]="3. Telefon anschließen"
    ["Another phone is still waiting for permission. Continue anyway?"]="Ein anderes Telefon wartet noch auf Erlaubnis. Trotzdem fortfahren?"
    ["Phone found: tap Allow on its screen."]="Telefon gefunden: Tippe auf dem Bildschirm auf Zulassen."
    ["The phone is not responding: unplug the cable and connect it again."]="Das Telefon reagiert nicht: Zieh das Kabel ab und schließ es wieder an."
    ["No phone found yet."]="Noch kein Telefon gefunden."
    ["Press Enter to search again (Ctrl+C stops)"]="Enter drücken, um erneut zu suchen (Strg+C beendet)"
    ["4. Choose metrics"]="4. Messwerte auswählen"
    ["Reading sensors..."]="Sensoren werden ausgelesen..."
    ["no metrics found"]="keine Messwerte gefunden"
    ["none"]="keine"
    ["is not in the list."]="steht nicht in der Liste."
    ["is not one you chose."]="hast du nicht ausgewählt."
    ["Phone"]="Telefon"
    ["Use this phone as a screen?"]="Dieses Telefon als Anzeige verwenden?"
    ["Name"]="Name"
    ["Type the numbers in the order you want to see them, separated by spaces."]="Gib die Nummern in der gewünschten Reihenfolge ein, getrennt durch Leerzeichen."
    ["Which of those large"]="Welche davon groß"
    ["no phone set up"]="kein Telefon eingerichtet"
    ["5. Start the service"]="5. Dienst starten"
    ["the service does not start; see:"]="der Dienst startet nicht; siehe:"
    ["Done with the phone? Turn off USB debugging and revoke its authorisations. If you turned off Auto Blocker, turn it back on."]="Fertig mit dem Telefon? Schalte USB-Debugging aus und widerrufe die Autorisierungen. Falls du Auto Blocker ausgeschaltet hast, schalte ihn wieder ein."
    ["not installed yet; run this script without options first"]="noch nicht installiert; starte dieses Skript zuerst ohne Optionen"
    ["The settings window is available until you press Ctrl+C. The service then starts again."]="Das Einstellungsfenster ist erreichbar, bis du Strg+C drückst. Danach startet der Dienst wieder."
    ["While it is available, other accounts on this server can use it too."]="Solange es erreichbar ist, können auch andere Konten auf diesem Server es benutzen."
    ["On your own computer (stop the app there first, it uses the same ports):"]="Auf deinem eigenen Computer (beende dort zuerst die App, sie nutzt dieselben Ports):"
    ["Note: this adb cannot use its own socket. Other accounts on this server can reach the phone through port 5037."]="Achtung: Dieses adb kann keinen eigenen Socket verwenden. Andere Konten auf diesem Server können das Telefon über Port 5037 erreichen."
)
uitleg_telefoon() { cat <<'T'
Auf dem Telefon (Android 5 oder neuer):
  a. Einstellungen > Telefoninfo > Softwareinformationen: 7-mal auf Buildnummer tippen.
     (Pixel, OnePlus: Über das Telefon > Build-Nummer. Xiaomi: auf MIUI-/OS-Version tippen.)
  b. Schalte in den Entwickleroptionen „USB-Debugging“ ein.
     Ausgegraut auf einem Samsung? Schalte Auto Blocker unter Sicherheit und Datenschutz aus.
  c. Schließ das Telefon mit einem Datenkabel an diesen Server an und entsperre es.
  d. Setze das Häkchen bei „Immer zulassen“ und tippe auf Zulassen.
T
}
uitleg_klaar() { cat <<T

Fertig. Das Dashboard öffnet sich auf dem Telefon und startet ab jetzt mit dem Server.
Tippe auf den Bildschirm für Vollbild.

Später ändern:
  - dieses Skript erneut starten, oder
  - das Einstellungsfenster vorübergehend öffnen, zum Beispiel für die Farben:
      sudo bash $0 --settings

Status:     systemctl status $NAAM
Meldungen:  journalctl -u $NAAM
Entfernen:  sudo bash $0 --remove
T
}
