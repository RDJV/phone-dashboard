#!/usr/bin/env bash
# Installeert de service echt, controleert dat andere accounts nergens bij kunnen, en verwijdert hem
# weer. Een nagemaakte telefoon vervangt het toestel; de adb-server is echt.
# Dit verandert het systeem en is daarom alleen voor CI.
set -euo pipefail
[[ ${CI:-} == true ]] || { echo "alleen voor CI; dit script installeert een service" >&2; exit 1; }
cd "$(dirname "$0")/.."
# Geen grep -q na een pijp: die stopt eerder, en met pipefail kan een lek dan goed lijken.
NAAM=phone-dashboard
DATA=/var/lib/$NAAM
werk=$(mktemp -d)
fout() { echo "FOUT: $*" >&2; sudo journalctl -u "$NAAM" -n 30 --no-pager >&2 || true; exit 1; }
goed() { echo "ok: $*"; }
wacht() { # wacht tot een opdracht slaagt, hooguit 15 seconden
    for _ in {1..30}; do "$@" &>/dev/null && return; sleep 0.5; done
    return 1
}

CGO_ENABLED=0 go build -trimpath -buildvcs=false -o "$werk/$NAAM-amd64" .
cp -R linux/installeer.sh linux/talen "$werk/"
sudo apt-get update -qq
sudo apt-get install -y -qq adb >/dev/null
echte=$(command -v adb)
# Alle opdrachten gaan naar de echte adb; alleen de lijst krijgt er een telefoon bij.
sudo tee /usr/local/bin/adb >/dev/null <<S
#!/bin/sh
case "\$*" in
    "devices -l") $echte devices -l; printf 'NEP123  device usb:1-1 model:Testtelefoon\n' ;;
    "-s NEP123 "*) exit 0 ;;
    *) exec $echte "\$@" ;;
esac
S
sudo chmod 755 /usr/local/bin/adb
hash -r

# Enter op elke vraag kiest de standaard.
(yes '' || true) | sudo TD_LANG=en CI=true timeout 120 bash "$werk/installeer.sh" || fout "installeren"
systemctl is-active --quiet "$NAAM" || fout "de service draait niet"
goed "geïnstalleerd en gestart"

wacht curl -fsS http://localhost:8765/stats/x || fout "het telefoonscherm antwoordt niet"
goed "telefoonscherm bereikbaar"
if curl -s -m 3 http://localhost:8790/api/ping; then fout "poort 8790 staat open"; fi
goed "instellingenscherm dicht"

wacht sudo test -S "$DATA/adb.sock" || fout "adb gebruikt geen eigen socket"
if ss -Hltn 'sport = :5037' | grep . >/dev/null; then fout "adb luistert op poort 5037"; fi
goed "adb luistert alleen op de eigen socket"
# Eerst bewijzen dat de socket werkt voor de service zelf, anders zegt de weigering hieronder niets.
sudo -u "$NAAM" env HOME="$DATA" ADB_SERVER_SOCKET="localfilesystem:$DATA/adb.sock" "$echte" devices | grep 'List of devices' >/dev/null ||
    fout "de service zelf kan niet bij adb"
if sudo -u nobody env HOME="$werk" ADB_SERVER_SOCKET="localfilesystem:$DATA/adb.sock" timeout 20 "$echte" devices 2>&1 | grep 'List of devices' >/dev/null; then
    fout "een ander account kan bij adb"
fi
goed "ander account kan niet bij adb"
if sudo -u nobody cat "$DATA/config.json" &>/dev/null; then fout "een ander account leest de instellingen"; fi
goed "ander account kan de instellingen niet lezen"

# Tijdelijk het instellingenscherm openzetten en weer sluiten.
sudo TD_LANG=en bash "$werk/installeer.sh" --settings &
wacht curl -fsS http://localhost:8790/api/ping || fout "--settings opent het instellingenscherm niet"
curl -fsS -X POST -H 'X-Dashboard: 1' http://localhost:8790/api/quit || fout "stoppen lukt niet"
wait $! || fout "--settings eindigt met een fout"
wacht systemctl is-active --quiet "$NAAM" || fout "de service start niet opnieuw na --settings"
if curl -s -m 3 http://localhost:8790/api/ping; then fout "poort 8790 blijft open na --settings"; fi
goed "--settings opent en sluit het instellingenscherm"

echo y | sudo TD_LANG=en bash "$werk/installeer.sh" --remove
if [[ -e /usr/local/bin/$NAAM || -e /etc/systemd/system/$NAAM.service ]] || sudo test -e "$DATA" || id "$NAAM" &>/dev/null; then
    fout "er is iets achtergebleven"
fi
goed "alles verwijderd"

# Een installatie van vóór 0.14.0 heette anders. De instellingen en de adb-sleutel moeten meeverhuizen.
OUD=telefoon-dashboard
sudo useradd --system --user-group --home-dir "/var/lib/$OUD" --shell /usr/sbin/nologin "$OUD"
sudo install -d -o "$OUD" -g "$OUD" -m 750 "/var/lib/$OUD" "/var/lib/$OUD/.android"
echo '{"lang":"en","devices":{"oud":{"serial":"OUD1","name":"Oud toestel","items":[]}}}' | sudo -u "$OUD" tee "/var/lib/$OUD/config.json" >/dev/null
echo sleutel | sudo -u "$OUD" tee "/var/lib/$OUD/.android/merk" >/dev/null
printf '[Service]\nUser=%s\nExecStart=/bin/sleep 1000\n[Install]\nWantedBy=multi-user.target\n' "$OUD" | sudo tee "/etc/systemd/system/$OUD.service" >/dev/null
sudo systemctl daemon-reload
sudo systemctl enable --now "$OUD"
(yes '' || true) | sudo TD_LANG=en CI=true timeout 120 bash "$werk/installeer.sh" >/dev/null || fout "installeren over de oude naam heen"
systemctl is-active --quiet "$NAAM" || fout "de service draait niet na de nieuwe naam"
if [[ -e /etc/systemd/system/$OUD.service ]] || sudo test -e "/var/lib/$OUD" || id "$OUD" &>/dev/null; then fout "de oude naam is niet opgeruimd"; fi
sudo grep 'Oud toestel' "$DATA/config.json" >/dev/null || fout "de instellingen zijn niet meeverhuisd"
[[ $(sudo stat -c %U "$DATA/.android/merk") == "$NAAM" ]] || fout "de adb-sleutel is niet meeverhuisd"
echo y | sudo TD_LANG=en bash "$werk/installeer.sh" --remove >/dev/null
goed "installatie met de oude naam is meeverhuisd"

# Een adb die geen eigen socket kan gebruiken, zoals versie 28: dan poort 5037, met een waarschuwing.
sudo sed -i '2i [ -z "$ADB_SERVER_SOCKET" ] || exit 255' /usr/local/bin/adb
(yes '' || true) | sudo TD_LANG=en CI=true timeout 120 bash "$werk/installeer.sh" | tee "$werk/oud.log" >/dev/null || fout "installeren met een oude adb"
grep -q 'cannot use its own socket' "$werk/oud.log" || fout "geen waarschuwing bij een oude adb"
if grep -q ADB_SERVER_SOCKET "/etc/systemd/system/$NAAM.service"; then fout "de service gebruikt een socket die niet werkt"; fi
wacht curl -fsS http://localhost:8765/stats/x || fout "de service werkt niet met een oude adb"
goed "oude adb: terug naar poort 5037, met waarschuwing"
echo y | sudo TD_LANG=en bash "$werk/installeer.sh" --remove >/dev/null
