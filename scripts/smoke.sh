#!/usr/bin/env bash
# Test de fumée : lance l'image, envoie un mail par SMTP et vérifie l'API et l'UI.
# Usage : scripts/smoke.sh [image]   (défaut : mailcreel)
set -euo pipefail

IMAGE="${1:-mailcreel}"
NAME="mailcreel-smoke-$$"
SMTP_PORT="${SMTP_PORT:-12525}"
HTTP_PORT="${HTTP_PORT:-18025}"

cleanup() { docker rm -f "$NAME" >/dev/null 2>&1 || true; }
trap cleanup EXIT

docker run -d --name "$NAME" -p "$SMTP_PORT:1025" -p "$HTTP_PORT:8025" "$IMAGE" >/dev/null

for _ in $(seq 1 30); do
  curl -fs "http://localhost:$HTTP_PORT/api/config" >/dev/null 2>&1 && break
  sleep 0.5
done
curl -fs "http://localhost:$HTTP_PORT/api/config" >/dev/null || { echo "✗ l'API ne répond pas"; docker logs "$NAME"; exit 1; }

printf 'From: Alice <alice@test.local>\r\nTo: bob@test.local\r\nSubject: Test de fumée\r\n\r\nBonjour\r\n' |
  curl -fs --url "smtp://localhost:$SMTP_PORT" --mail-from alice@test.local --mail-rcpt bob@test.local -T -

stats=$(curl -fs "http://localhost:$HTTP_PORT/api/stats")
echo "$stats" | grep -q '"total":1' || { echo "✗ mail non reçu : $stats"; exit 1; }
echo "$stats" | grep -q '"unread":1' || { echo "✗ le mail devrait être non lu : $stats"; exit 1; }
# Les sorties sont capturées avant grep : « curl | grep -q » échoue au hasard avec pipefail (SIGPIPE).
list=$(curl -fs "http://localhost:$HTTP_PORT/api/messages")
echo "$list" | grep -q 'Test de fumée' || { echo "✗ sujet absent de la liste"; exit 1; }

ui=$(curl -fs "http://localhost:$HTTP_PORT/")
echo "$ui" | grep -q 'MailCreel' || { echo "✗ UI non servie"; exit 1; }

# STARTTLS annoncé dans la réponse EHLO
exec 3<>"/dev/tcp/localhost/$SMTP_PORT"
printf 'EHLO smoke\r\nQUIT\r\n' >&3
ehlo=$(cat <&3)   # le serveur ferme la connexion après QUIT
exec 3<&-
echo "$ehlo" | grep -q STARTTLS || { echo "✗ STARTTLS non annoncé"; exit 1; }

echo "✓ smoke OK ($IMAGE)"
