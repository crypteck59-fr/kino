#!/bin/sh
# Installe ou met à jour Mon lecteur sur le NAS. À lancer par le propriétaire : ssh -t nas, puis
#   sh /DATA/AppData/mon-lecteur/installer-nas.sh
# (le dossier mon-lecteur doit déjà contenir app/lecteur-serveur, docker-compose.yml et config.exemple.json).
set -e
D=/DATA/AppData/mon-lecteur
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
sudo docker compose -p mon-lecteur -f docker-compose.yml up -d --force-recreate
echo "Mon lecteur tourne : http://192.168.1.23:8097/api/sante"
