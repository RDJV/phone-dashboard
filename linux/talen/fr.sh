# shellcheck shell=bash disable=SC2034
# Vertaling voor installeer.sh, met de Engelse tekst als sleutel.
declare -A V=(
    ["Error"]="Erreur"
    ["[Y/n]"]="[O/n]"
    ["no more input"]="plus aucune saisie"
    ["run this script with sudo:"]="lancez ce script avec sudo :"
    ["this script needs systemd"]="ce script a besoin de systemd"
    ["Remove the program, service and settings of $NAAM?"]="Supprimer le programme, le service et les réglages de $NAAM ?"
    ["Removed. adb was left in place."]="Supprimé. adb est resté installé."
    ["1. Install the program"]="1. Installer le programme"
    ["unsupported processor type:"]="type de processeur non pris en charge :"
    ["missing; extract the whole archive:"]="absent ; extrayez toute l’archive :"
    ["Done"]="Terminé"
    ["2. Check adb"]="2. Vérifier adb"
    ["adb is needed to talk to the phone. Install it now?"]="adb est nécessaire pour communiquer avec le téléphone. L’installer maintenant ?"
    ["it does not work without adb"]="cela ne fonctionne pas sans adb"
    ["unknown package manager; install adb yourself and run this script again"]="gestionnaire de paquets inconnu ; installez adb vous-même et relancez ce script"
    ["adb was not found after installation"]="adb est introuvable après l’installation"
    ["Found"]="Trouvé"
    ["3. Connect the phone"]="3. Connecter le téléphone"
    ["Another phone is still waiting for permission. Continue anyway?"]="Un autre téléphone attend encore l’autorisation. Continuer quand même ?"
    ["Phone found: tap Allow on its screen."]="Téléphone trouvé : appuyez sur Autoriser sur son écran."
    ["The phone is not responding: unplug the cable and connect it again."]="Le téléphone ne répond pas : débranchez le câble et rebranchez-le."
    ["No phone found yet."]="Aucun téléphone trouvé pour l’instant."
    ["Press Enter to search again (Ctrl+C stops)"]="Appuyez sur Entrée pour chercher à nouveau (Ctrl+C pour arrêter)"
    ["4. Choose metrics"]="4. Choisir les mesures"
    ["Reading sensors..."]="Lecture des capteurs..."
    ["no metrics found"]="aucune mesure trouvée"
    ["none"]="aucune"
    ["is not in the list."]="n’est pas dans la liste."
    ["is not one you chose."]="ne fait pas partie de votre choix."
    ["Phone"]="Téléphone"
    ["Use this phone as a screen?"]="Utiliser ce téléphone comme écran ?"
    ["Name"]="Nom"
    ["Type the numbers in the order you want to see them, separated by spaces."]="Saisissez les numéros dans l’ordre d’affichage souhaité, séparés par des espaces."
    ["Which of those large"]="Lesquelles en grand"
    ["no phone set up"]="aucun téléphone configuré"
    ["5. Start the service"]="5. Démarrer le service"
    ["the service does not start; see:"]="le service ne démarre pas ; consultez :"
    ["Done with the phone? Turn off USB debugging and revoke its authorisations. If you turned off Auto Blocker, turn it back on."]="Vous n’utilisez plus le téléphone ? Désactivez le débogage USB et révoquez ses autorisations. Si vous aviez désactivé Auto Blocker, réactivez-le."
    ["not installed yet; run this script without options first"]="pas encore installé ; lancez d’abord ce script sans option"
    ["The settings window is available until you press Ctrl+C. The service then starts again."]="La fenêtre des réglages reste accessible jusqu’à ce que vous appuyiez sur Ctrl+C. Le service redémarre ensuite."
    ["While it is available, other accounts on this server can use it too."]="Tant qu’elle est accessible, les autres comptes de ce serveur peuvent aussi l’utiliser."
    ["On your own computer (stop the app there first, it uses the same ports):"]="Sur votre propre ordinateur (arrêtez-y d’abord l’application, elle utilise les mêmes ports) :"
    ["Note: this adb cannot use its own socket. Other accounts on this server can reach the phone through port 5037."]="Attention : cet adb ne peut pas utiliser son propre socket. Les autres comptes de ce serveur peuvent atteindre le téléphone par le port 5037."
)
uitleg_telefoon() { cat <<'T'
Sur le téléphone (Android 5 ou plus récent) :
  a. Paramètres > À propos du téléphone > Informations sur le logiciel :
     appuyez 7 fois sur Numéro de build (ou Numéro de version).
     (Pixel, OnePlus : À propos du téléphone > Numéro de build.
     Xiaomi : appuyez sur la version de MIUI ou de l’OS.)
  b. Activez « Débogage USB » dans Options pour les développeurs.
     Grisé sur un Samsung ? Désactivez Auto Blocker dans Sécurité et confidentialité.
  c. Reliez le téléphone à ce serveur avec un câble de données et déverrouillez-le.
  d. Cochez « Toujours autoriser » et appuyez sur Autoriser.
T
}
uitleg_klaar() { cat <<T

Terminé. Le tableau de bord s’ouvre sur le téléphone et démarre désormais avec le serveur.
Touchez l’écran pour passer en plein écran.

Pour modifier vos choix plus tard :
  - relancez ce script, ou
  - ouvrez temporairement la fenêtre des réglages, par exemple pour changer les couleurs :
      sudo bash $0 --settings

État :      systemctl status $NAAM
Messages :  journalctl -u $NAAM
Supprimer : sudo bash $0 --remove
T
}
