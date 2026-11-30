<div align="center">

<img src="docs/logo.svg" width="96" height="96" alt="MailCreel">

# MailCreel

**Un serveur SMTP de test avec interface web.**<br>
Il capture tous les mails que votre application envoie, sans jamais les livrer.

Un seul binaire Go · image Docker de ~17 Mo · aucune dépendance

[Démarrage rapide](#démarrage-rapide) ·
[Brancher son appli](#brancher-son-application) ·
[Configuration](#configuration) ·
[API](#api) ·
[Sécurité](#sécurité)

</div>

---

## Pourquoi MailCreel ?

En développement, envoyer de vrais mails est risqué (vrais clients, spam, quotas) et lent. MailCreel se fait passer
pour un serveur SMTP : votre application « envoie » ses mails vers lui, et vous les lisez dans le navigateur, tels que
le destinataire les verrait.

- **Rien ne sort jamais** : aucun relais, sauf si vous demandez explicitement une [release](#release-renvoyer-un-mail-pour-de-vrai).
- **Léger** : binaire statique unique, UI embarquée, image `scratch` d'environ 17 Mo, quelques Mo de mémoire.
- **Temps réel** : les mails apparaissent dans l'interface dès leur réception.

## Fonctionnalités

- **Serveur SMTP** sur le port 1025 : accepte tout (AUTH PLAIN/LOGIN avec n'importe quels identifiants), **STARTTLS** inclus.
- **Aperçu fidèle** : HTML en iframe isolée (scripts bloqués), images `cid:` intégrées, vues **bureau / tablette / mobile**.
- **Toutes les vues** d'un mail : aperçu, texte, en-têtes, source brute, pièces jointes téléchargeables, export `.eml`.
- **Boîte de réception** : lu / non lu, recherche (objet, expéditeur, destinataires, corps), filtre par destinataire.
- **Thème sombre et clair**, interface responsive, raccourcis clavier (`/` ou `⌘K` pour chercher, `Échap` pour revenir).
- **API REST** pour vos tests automatisés, et flux SSE pour réagir à l'arrivée d'un mail.
- **Release** optionnelle : renvoyer un mail capturé vers une vraie adresse via un relais SMTP de votre choix.
- **Persistance** optionnelle dans un fichier SQLite ; sinon tout reste en mémoire.

## Démarrage rapide

### Docker

```bash
docker run --rm -p 127.0.0.1:1025:1025 -p 127.0.0.1:8025:8025 ghcr.io/mailcreel/mailcreel
```

Ouvrez <http://localhost:8025>. Le serveur SMTP écoute sur `localhost:1025`.

> Les ports sont publiés sur `127.0.0.1` volontairement : MailCreel n'a pas d'authentification, voir [Sécurité](#sécurité).

### Docker Compose

```bash
docker compose up -d
```

Le [`docker-compose.yml`](docker-compose.yml) fourni persiste les mails dans un volume. Depuis un autre service du
même compose, l'hôte SMTP est simplement `mailcreel`, port `1025`.

### Binaire

Téléchargez l'archive de votre plateforme depuis les [Releases](../../releases), puis :

```bash
./mailcreel
```

Ou avec Go 1.26+ :

```bash
go install github.com/MailCreel/Mailcreel/cmd/mailcreel@latest
```

Ou depuis les sources :

```bash
git clone https://github.com/MailCreel/Mailcreel.git
cd mailcreel
make run        # ou : go run ./cmd/mailcreel
```

### Envoyer un premier mail

```bash
curl --url smtp://localhost:1025 --mail-from alice@exemple.test --mail-rcpt bob@exemple.test -T - <<'EOF'
From: Alice <alice@exemple.test>
To: Bob <bob@exemple.test>
Subject: Bonjour
Content-Type: text/plain; charset=utf-8

Un premier mail de test.
EOF
```

## Brancher son application

Pointez l'envoi de mails de votre appli vers `localhost:1025`, **sans TLS ni authentification** (ils sont acceptés
mais inutiles).

<details>
<summary><b>Node.js — Nodemailer</b></summary>

```js
const transport = nodemailer.createTransport({ host: "localhost", port: 1025, secure: false, ignoreTLS: true });
```
</details>

<details>
<summary><b>Python — smtplib / Django</b></summary>

```python
import smtplib
with smtplib.SMTP("localhost", 1025) as s:
    s.sendmail("alice@exemple.test", ["bob@exemple.test"], "Subject: Bonjour\n\nCorps du mail")
```

Django (`settings.py`) :
```python
EMAIL_HOST = "localhost"
EMAIL_PORT = 1025
```
</details>

<details>
<summary><b>PHP — Laravel / Symfony</b></summary>

Laravel (`.env`) :
```ini
MAIL_MAILER=smtp
MAIL_HOST=localhost
MAIL_PORT=1025
MAIL_ENCRYPTION=null
```

Symfony (`.env`) :
```ini
MAILER_DSN=smtp://localhost:1025
```
</details>

<details>
<summary><b>Ruby on Rails</b></summary>

```ruby
config.action_mailer.delivery_method = :smtp
config.action_mailer.smtp_settings = { address: "localhost", port: 1025 }
```
</details>

<details>
<summary><b>Java — Spring Boot</b></summary>

```properties
spring.mail.host=localhost
spring.mail.port=1025
```
</details>

<details>
<summary><b>Go</b></summary>

```go
err := smtp.SendMail("localhost:1025", nil, "alice@exemple.test", []string{"bob@exemple.test"}, msg)
```
</details>

Dans un conteneur qui doit joindre MailCreel sur la machine hôte, utilisez `host.docker.internal` (Docker Desktop)
ou le nom du service si vous êtes dans le même réseau Compose.

## Configuration

Chaque option existe en flag **et** en variable d'environnement (le flag l'emporte).

| Flag | Variable | Défaut | Rôle |
|---|---|---|---|
| `-smtp` | `MAILCREEL_SMTP` | `:1025` | adresse d'écoute SMTP |
| `-http` | `MAILCREEL_HTTP` | `:8025` | adresse d'écoute de l'UI et de l'API |
| `-db` | `MAILCREEL_DB` | *(vide = mémoire)* | fichier SQLite pour conserver les mails |
| `-max` | `MAILCREEL_MAX` | `500` | nombre de mails conservés, les plus anciens sont supprimés (`0` = illimité) |
| `-max-size` | `MAILCREEL_MAX_SIZE` | `26214400` | taille maximale d'un mail, en octets (25 Mo) |
| `-tls-cert` / `-tls-key` | `MAILCREEL_TLS_CERT` / `_KEY` | *(auto-signé)* | certificat PEM pour STARTTLS |
| `-no-tls` | `MAILCREEL_NO_TLS` | | désactive STARTTLS |
| `-version` | | | affiche la version et quitte |

Les options de la [release](#release-renvoyer-un-mail-pour-de-vrai) sont détaillées plus bas.

### Conserver les mails entre deux redémarrages

```bash
docker run --rm -p 127.0.0.1:1025:1025 -p 127.0.0.1:8025:8025 \
  -v mailcreel-data:/data -e MAILCREEL_DB=/data/mailcreel.db \
  ghcr.io/mailcreel/mailcreel
```

L'image s'exécute en utilisateur non-root (`65534`) : utilisez un **volume nommé** comme ci-dessus. Avec un dossier
monté depuis l'hôte, il doit être accessible en écriture à cet utilisateur.

### STARTTLS

Proposé par défaut avec un certificat **auto-signé** généré à chaque démarrage. Un client qui vérifie les certificats
le refusera : désactivez la vérification pour ce serveur de test, ou fournissez votre certificat avec `-tls-cert` et
`-tls-key`. Avec curl : `--ssl-reqd -k`. Dans la plupart des cas, il suffit de ne pas utiliser TLS en local.

## Release : renvoyer un mail pour de vrai

Désactivée par défaut. Elle permet d'envoyer **réellement** un mail capturé vers une vraie adresse, par exemple
pour vérifier le rendu dans Gmail ou Outlook. Elle s'active en configurant un relais SMTP :

| Flag | Variable | Rôle |
|---|---|---|
| `-relay` | `MAILCREEL_RELAY` | `hôte:port` du relais. Port 465 = TLS implicite, sinon STARTTLS si le relais le propose |
| `-relay-user` | `MAILCREEL_RELAY_USER` | identifiant (AUTH PLAIN) |
| `-relay-pass` | `MAILCREEL_RELAY_PASS` | mot de passe — préférez la variable d'environnement au flag, visible dans la liste des processus |
| `-relay-from` | `MAILCREEL_RELAY_FROM` | force l'expéditeur d'enveloppe (souvent exigé par le relais) |
| `-relay-insecure` | `MAILCREEL_RELAY_INSECURE` | accepte un certificat invalide côté relais |

```bash
docker run --rm -p 127.0.0.1:1025:1025 -p 127.0.0.1:8025:8025 \
  -e MAILCREEL_RELAY=smtp.exemple.com:587 \
  -e MAILCREEL_RELAY_USER=moi -e MAILCREEL_RELAY_PASS="$RELAY_PASS" \
  ghcr.io/mailcreel/mailcreel
```

Un bouton « Relayer vers un vrai SMTP » apparaît alors dans un mail ouvert. Garde-fous : les destinataires d'origine
sont **ignorés**, il faut saisir explicitement les destinataires réels (50 au maximum), puis confirmer. Un relais en
échec de certificat n'est **jamais** dégradé en connexion non chiffrée.

> ⚠️ Toute personne qui atteint l'interface peut utiliser la release. N'activez-la jamais sur un réseau partagé.

## API

Tout ce que fait l'interface passe par une API JSON, utilisable dans vos tests automatisés.

| Méthode | Route | Description |
|---|---|---|
| `GET` | `/api/messages?q=&unread=1&to=&limit=&start=` | liste, recherche, non lus, destinataire exact |
| `GET` | `/api/messages/{id}` | détail : en-têtes, texte, pièces jointes |
| `PATCH` | `/api/messages/{id}` | `{"read": true}` ou `{"read": false}` |
| `DELETE` | `/api/messages/{id}` | supprime un mail |
| `GET` | `/api/messages/{id}/raw` | source `.eml` (`?download=1` pour télécharger) |
| `GET` | `/api/messages/{id}/html` | corps HTML isolé (scripts bloqués, `cid:` réécrits) |
| `GET` | `/api/messages/{id}/attachments/{n}` | pièce jointe n° `n` (à partir de 0) |
| `POST` | `/api/messages/{id}/release` | `{"to":["x@y.z"]}` — envoie réellement via le relais |
| `POST` | `/api/messages/read-all` | marque tout comme lu |
| `DELETE` | `/api/messages` | vide la boîte |
| `GET` | `/api/stats` | `{total, unread, recipients:[{addr, count}]}` |
| `GET` | `/api/config` | `{release, relay, smtp, version}` — jamais d'identifiants |
| `GET` | `/api/events` | flux SSE : `new`, `update`, `delete`, `clear` |

### Exemple : attendre un mail dans un test

```bash
# vide la boîte, déclenche l'envoi, puis vérifie la réception
curl -X DELETE localhost:8025/api/messages
./declencher-mon-envoi.sh
curl -s 'localhost:8025/api/messages?to=jeanne@exemple.test' | jq '.messages[0].subject'
```

## Sécurité

MailCreel est un **outil de développement** : il n'a **pas d'authentification**.

- Publiez les ports sur `127.0.0.1` (`-p 127.0.0.1:8025:8025`) et n'exposez jamais l'interface sur Internet.
- Les mails capturés peuvent contenir des données sensibles : traitez le fichier `-db` comme tel.
- Les scripts d'un mail ne s'exécutent jamais (CSP `sandbox` + iframe `sandbox`). Les images distantes, elles, se
  chargent : un mail peut contenir un pixel de suivi.

Pour signaler une faille : voir [SECURITY.md](SECURITY.md).

## Développement

```bash
make run      # lance l'appli
make test     # tests avec détecteur de data races
make smoke    # construit l'image et teste SMTP + API + UI de bout en bout
make help     # toutes les commandes
```

Voir [CONTRIBUTING.md](CONTRIBUTING.md) pour l'organisation du code et le processus de contribution.

**Stack** : Go, [go-smtp](https://github.com/emersion/go-smtp), [go-message](https://github.com/emersion/go-message),
SQLite pur Go ([modernc.org/sqlite](https://modernc.org/sqlite)), interface en HTML/CSS/JS sans framework ni build.

## Pistes d'évolution

- Serveur POP3
- Étiquettes sur les mails
- Vérification de compatibilité HTML/CSS par client de messagerie
- Authentification optionnelle de l'interface

## Licence

[MIT](LICENSE)
