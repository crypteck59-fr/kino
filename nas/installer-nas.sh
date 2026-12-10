#!/bin/sh
# Installe ou met à jour Kino sur le NAS. À lancer par le propriétaire : ssh -t nas, puis
#   sh /DATA/AppData/kino/installer-nas.sh
# (le dossier kino doit déjà contenir app/lecteur-serveur, docker-compose.yml et config.exemple.json).
set -e
D=/DATA/AppData/kino
cd "$D"
mkdir -p data
chmod +x app/lecteur-serveur
if [ ! -f data/config.json ]; then
  cp config.exemple.json data/config.json
  printf "Clé API TMDB (themoviedb.org, Entrée pour plus tard) : "
  stty -echo 2>/dev/null; read CLE; stty echo 2>/dev/null; echo
  if [ -n "$CLE" ]; then
    sed -i "s|\"tmdb_cle\": \"\"|\"tmdb_cle\": \"$CLE\"|" data/config.json
  fi
  chmod 600 data/config.json
fi
sudo docker compose -p kino -f docker-compose.yml up -d --force-recreate
echo "Kino tourne : http://192.168.1.23:8097/api/sante"
