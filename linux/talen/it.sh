# shellcheck shell=bash disable=SC2034
# Vertaling voor installeer.sh, met de Engelse tekst als sleutel.
declare -A V=(
    ["Error"]="Errore"
    ["[Y/n]"]="[S/n]"
    ["no more input"]="nessun altro input"
    ["run this script with sudo:"]="esegui questo script con sudo:"
    ["this script needs systemd"]="questo script richiede systemd"
    ["Remove the program, service and settings of $NAAM?"]="Rimuovere il programma, il servizio e le impostazioni di $NAAM?"
    ["Removed. adb was left in place."]="Rimosso. adb è rimasto installato."
    ["1. Install the program"]="1. Installa il programma"
    ["unsupported processor type:"]="tipo di processore non supportato:"
    ["missing; extract the whole archive:"]="manca; estrai l’intero archivio:"
    ["Done"]="Fatto"
    ["2. Check adb"]="2. Controlla adb"
    ["adb is needed to talk to the phone. Install it now?"]="adb serve per comunicare con il telefono. Installarlo ora?"
    ["it does not work without adb"]="senza adb non funziona"
    ["unknown package manager; install adb yourself and run this script again"]="gestore di pacchetti sconosciuto; installa adb tu e riesegui questo script"
    ["adb was not found after installation"]="adb non è stato trovato dopo l’installazione"
    ["Found"]="Trovato"
    ["3. Connect the phone"]="3. Collega il telefono"
    ["Another phone is still waiting for permission. Continue anyway?"]="Un altro telefono è ancora in attesa di autorizzazione. Continuare comunque?"
    ["Phone found: tap Allow on its screen."]="Telefono trovato: tocca Consenti sullo schermo."
    ["The phone is not responding: unplug the cable and connect it again."]="Il telefono non risponde: scollega il cavo e ricollegalo."
    ["No phone found yet."]="Ancora nessun telefono trovato."
    ["Press Enter to search again (Ctrl+C stops)"]="Premi Invio per cercare di nuovo (Ctrl+C per uscire)"
    ["4. Choose metrics"]="4. Scegli le metriche"
    ["Reading sensors..."]="Lettura dei sensori..."
    ["no metrics found"]="nessuna metrica trovata"
    ["none"]="nessuna"
    ["is not in the list."]="non è nell’elenco."
    ["is not one you chose."]="non è tra quelle scelte."
    ["Phone"]="Telefono"
    ["Use this phone as a screen?"]="Usare questo telefono come schermo?"
    ["Name"]="Nome"
    ["Type the numbers in the order you want to see them, separated by spaces."]="Scrivi i numeri nell’ordine in cui vuoi vederli, separati da spazi."
    ["Which of those large"]="Quali in grande"
    ["no phone set up"]="nessun telefono configurato"
    ["5. Start the service"]="5. Avvia il servizio"
    ["the service does not start; see:"]="il servizio non si avvia; vedi:"
    ["Done with the phone? Turn off USB debugging and revoke its authorisations. If you turned off Auto Blocker, turn it back on."]="Hai finito con il telefono? Disattiva il debug USB e revoca le autorizzazioni. Se avevi disattivato Auto Blocker, riattivalo."
    ["not installed yet; run this script without options first"]="non ancora installato; esegui prima questo script senza opzioni"
    ["The settings window is available until you press Ctrl+C. The service then starts again."]="La finestra delle impostazioni è disponibile finché non premi Ctrl+C. Poi il servizio si riavvia."
    ["While it is available, other accounts on this server can use it too."]="Finché è disponibile, anche altri account su questo server possono usarla."
    ["On your own computer (stop the app there first, it uses the same ports):"]="Sul tuo computer (chiudi prima l’app lì, usa le stesse porte):"
    ["Note: this adb cannot use its own socket. Other accounts on this server can reach the phone through port 5037."]="Attenzione: questo adb non può usare un socket proprio. Altri account su questo server possono raggiungere il telefono tramite la porta 5037."
)
uitleg_telefoon() { cat <<'T'
Sul telefono (Android 5 o successivo):
  a. Impostazioni > Informazioni sul telefono > Informazioni software:
     tocca 7 volte Versione build (o Numero build).
     (Pixel, OnePlus: Informazioni sul telefono > Numero build.
     Xiaomi: tocca la versione MIUI o del sistema operativo.)
  b. Attiva «Debug USB» in Opzioni sviluppatore.
     È in grigio su un Samsung? Disattiva Auto Blocker in Sicurezza e privacy.
  c. Collega il telefono a questo server con un cavo dati e sbloccalo.
  d. Spunta «Consenti sempre» e tocca Consenti.
T
}
uitleg_klaar() { cat <<T

Fatto. La dashboard si apre sul telefono e d’ora in poi si avvia con il server.
Tocca lo schermo per passare a schermo intero.

Per modificare le scelte in seguito:
  - esegui di nuovo questo script, oppure
  - apri per un po’ la finestra delle impostazioni, per esempio per cambiare i colori:
      sudo bash $0 --settings

Stato:     systemctl status $NAAM
Messaggi:  journalctl -u $NAAM
Rimuovi:   sudo bash $0 --remove
T
}
