# shellcheck shell=bash disable=SC2034
# Vertaling voor installeer.sh, met de Engelse tekst als sleutel.
declare -A V=(
    ["Error"]="Fel"
    ["[Y/n]"]="[J/n]"
    ["no more input"]="ingen mer indata"
    ["run this script with sudo:"]="kör det här skriptet med sudo:"
    ["this script needs systemd"]="det här skriptet kräver systemd"
    ["Remove the program, service and settings of $NAAM?"]="Ta bort programmet, tjänsten och inställningarna för $NAAM?"
    ["Removed. adb was left in place."]="Borttaget. adb finns kvar."
    ["1. Install the program"]="1. Installera programmet"
    ["unsupported processor type:"]="processortypen stöds inte:"
    ["missing; extract the whole archive:"]="saknas; packa upp hela arkivet:"
    ["Done"]="Klart"
    ["2. Check adb"]="2. Kontrollera adb"
    ["adb is needed to talk to the phone. Install it now?"]="adb behövs för att prata med telefonen. Installera det nu?"
    ["it does not work without adb"]="det fungerar inte utan adb"
    ["unknown package manager; install adb yourself and run this script again"]="okänd pakethanterare; installera adb själv och kör skriptet igen"
    ["adb was not found after installation"]="adb hittades inte efter installationen"
    ["Found"]="Hittades"
    ["3. Connect the phone"]="3. Anslut telefonen"
    ["Another phone is still waiting for permission. Continue anyway?"]="En annan telefon väntar fortfarande på tillåtelse. Fortsätta ändå?"
    ["Phone found: tap Allow on its screen."]="Telefonen hittades: tryck på Tillåt på skärmen."
    ["The phone is not responding: unplug the cable and connect it again."]="Telefonen svarar inte: dra ur kabeln och anslut den igen."
    ["No phone found yet."]="Ingen telefon hittad än."
    ["Press Enter to search again (Ctrl+C stops)"]="Tryck på Enter för att söka igen (Ctrl+C avbryter)"
    ["4. Choose metrics"]="4. Välj mätvärden"
    ["Reading sensors..."]="Läser av sensorer..."
    ["no metrics found"]="inga mätvärden hittades"
    ["none"]="inga"
    ["is not in the list."]="finns inte i listan."
    ["is not one you chose."]="är inte ett av dem du valde."
    ["Phone"]="Telefon"
    ["Use this phone as a screen?"]="Använda den här telefonen som skärm?"
    ["Name"]="Namn"
    ["Type the numbers in the order you want to see them, separated by spaces."]="Skriv numren i den ordning du vill se dem, med mellanslag emellan."
    ["Which of those large"]="Vilka av dem stort"
    ["no phone set up"]="ingen telefon har ställts in"
    ["5. Start the service"]="5. Starta tjänsten"
    ["the service does not start; see:"]="tjänsten startar inte; se:"
    ["Done with the phone? Turn off USB debugging and revoke its authorisations. If you turned off Auto Blocker, turn it back on."]="Klar med telefonen? Stäng av USB-felsökning och återkalla auktoriseringarna. Om du stängde av Auto Blocker, slå på den igen."
    ["not installed yet; run this script without options first"]="inte installerat än; kör först det här skriptet utan alternativ"
    ["The settings window is available until you press Ctrl+C. The service then starts again."]="Inställningsfönstret är tillgängligt tills du trycker på Ctrl+C. Därefter startar tjänsten igen."
    ["While it is available, other accounts on this server can use it too."]="Så länge det är tillgängligt kan även andra konton på servern använda det."
    ["On your own computer (stop the app there first, it uses the same ports):"]="På din egen dator (avsluta först appen där, den använder samma portar):"
    ["Note: this adb cannot use its own socket. Other accounts on this server can reach the phone through port 5037."]="Obs: den här adb-versionen kan inte använda en egen socket. Andra konton på servern kan nå telefonen via port 5037."
)
uitleg_telefoon() { cat <<'T'
På telefonen (Android 5 eller senare):
  a. Inställningar > Om telefonen > Programvaruinformation:
     tryck 7 gånger på Versionsnummer.
     (Pixel, OnePlus: Om telefonen > Versionsnummer. Xiaomi: tryck på MIUI-/OS-versionen.)
  b. Slå på ”USB-felsökning” i Utvecklaralternativ.
     Grå på en Samsung? Stäng av Auto Blocker i Säkerhet och integritet.
  c. Anslut telefonen till den här servern med en datakabel och lås upp den.
  d. Markera ”Tillåt alltid” och tryck på Tillåt.
T
}
uitleg_klaar() { cat <<T

Klart. Dashboarden öppnas på telefonen och startar från och med nu med servern.
Tryck på skärmen för helskärm.

Så ändrar du det senare:
  - kör det här skriptet igen, eller
  - öppna inställningsfönstret en stund, till exempel för att ändra färgerna:
      sudo bash $0 --settings

Status:       systemctl status $NAAM
Meddelanden:  journalctl -u $NAAM
Ta bort:      sudo bash $0 --remove
T
}
