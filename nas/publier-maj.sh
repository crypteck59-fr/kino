#!/bin/sh
# Publie une version des applis sur le NAS : les applis Kino la proposeront toutes seules.
# Depuis le PC (Git Bash), après avoir construit l'installateur et l'APK :
#   sh nas/publier-maj.sh 0.5.0
# Copie dist/Installer Kino <v>.exe et dist/Kino TV <v>.apk dans /DATA/AppData/kino/data/maj/
# et écrit maj.json. Les anciennes versions sont retirées (on garde la dernière).
set -e
v="$1"
[ -n "$v" ] || { echo "usage : sh nas/publier-maj.sh <version>"; exit 1; }
cd "$(dirname "$0")/.."
exe="dist/Installer Kino $v.exe"
apk="dist/Kino TV $v.apk"
[ -f "$exe" ] || { echo "manque $exe"; exit 1; }
[ -f "$apk" ] || { echo "manque $apk"; exit 1; }
ssh nas 'mkdir -p /DATA/AppData/kino/data/maj && cd /DATA/AppData/kino/data/maj && rm -f *.exe *.apk *.nouveau'
scp -q "$exe" "nas:/DATA/AppData/kino/data/maj/Installer Kino $v.exe"
scp -q "$apk" "nas:/DATA/AppData/kino/data/maj/Kino TV $v.apk"
printf '{\n  "windows": {"version": "%s", "fichier": "Installer Kino %s.exe"},\n  "android": {"version": "%s", "fichier": "Kino TV %s.apk"}\n}\n' "$v" "$v" "$v" "$v" \
  | ssh nas 'cat > /DATA/AppData/kino/data/maj/maj.json'
ssh nas 'ls -l /DATA/AppData/kino/data/maj'
echo "Version $v publiée."
