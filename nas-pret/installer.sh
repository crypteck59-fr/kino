#!/bin/sh
# Installation de Kino Serveur sur un NAS, en une commande (à lancer dans ce dossier, avec les droits administrateur) :
#   sudo sh installer.sh
set -e
cd "$(dirname "$0")"
ICI="$(pwd)"

if ! command -v docker >/dev/null 2>&1; then
  echo "Docker n'est pas installé sur ce NAS (Container Manager / Container Station)."
  exit 1
fi

echo "Kino Serveur : installation dans $ICI"
printf "Dossier de tes films, séries et BD sur le NAS (ex. /volume1/Medias) : "
read -r MEDIAS
if [ -z "$MEDIAS" ] || [ ! -d "$MEDIAS" ]; then
  echo "Dossier introuvable : $MEDIAS"
  exit 1
fi

mkdir -p "$ICI/data"
chmod +x "$ICI"/app/lecteur-serveur-* 2>/dev/null || true
# Chemins complets dans la recette (certains NAS ne comprennent pas « ./ »).
sed -e "s#- \./app:/app:ro#- $ICI/app:/app:ro#" \
    -e "s#- \./data:/data#- $ICI/data:/data#" \
    -e "s#- /volume1/Medias:/media:ro#- $MEDIAS:/media:ro#" \
    docker-compose.yml > docker-compose.local.yml

if docker compose version >/dev/null 2>&1; then
  docker compose -p kino -f docker-compose.local.yml up -d
else
  docker-compose -p kino -f docker-compose.local.yml up -d
fi

ADRESSE="$(hostname -I 2>/dev/null | awk '{print $1}')"
echo
echo "C'est lancé ! Dans une minute ou deux, ouvre dans ton navigateur :"
echo "   http://${ADRESSE:-adresse-du-NAS}:8097"
echo "et laisse-toi guider."
