# MailCreel

**Un serveur SMTP de test avec interface web.** Il capture tous les mails que votre application envoie, sans jamais les livrer.

Un seul binaire Go · image d'environ 17 Mo · `linux/amd64` et `linux/arm64` · exécutée en utilisateur non-root

Code source, documentation complète et issues : **https://github.com/MailCreel/Mailcreel**

## Démarrage rapide

```bash
docker run --rm -p 127.0.0.1:1025:1025 -p 127.0.0.1:8025:8025 gtlstudios/mailcreel
```

- Interface web : <http://localhost:8025>
- Serveur SMTP : `localhost:1025` (sans TLS ni authentification requis)

Pointez l'envoi de mails de votre application vers `localhost:1025`, puis lisez les mails dans le navigateur, en temps réel.

> Les ports sont publiés sur `127.0.0.1` volontairement : MailCreel n'a **pas d'authentification**. Ne l'exposez jamais sur Internet.

## Docker Compose

```yaml
services:
  mailcreel:
    image: gtlstudios/mailcreel:latest
    ports:
      - "127.0.0.1:1025:1025"
      - "127.0.0.1:8025:8025"
    environment:
      MAILCREEL_DB: /data/mailcreel.db   # retirer pour garder les mails en mémoire seulement
    volumes:
      - mailcreel-data:/data
    restart: unless-stopped

volumes:
  mailcreel-data:
```

Depuis un autre service du même compose, l'hôte SMTP est simplement `mailcreel`, port `1025`.

## Fonctionnalités

- Serveur SMTP qui accepte tout (AUTH PLAIN/LOGIN avec n'importe quels identifiants), **STARTTLS** inclus
- Aperçu HTML fidèle dans une iframe isolée (scripts bloqués) : vues bureau, tablette et mobile
- Texte, en-têtes, source brute, pièces jointes téléchargeables, export `.eml`
- Lu / non lu, recherche, filtre par destinataire, thème sombre et clair
- API REST et flux temps réel (SSE) pour vos tests automatisés
- Release optionnelle : renvoyer un mail capturé vers une vraie adresse via un relais SMTP

## Tags

| Tag | Contenu |
|---|---|
| `latest` | dernière version publiée |
| `0.1.0` | version précise (reproductible) |

## Configuration

Variables d'environnement (chacune existe aussi en flag) :

| Variable | Défaut | Rôle |
|---|---|---|
| `MAILCREEL_SMTP` | `:1025` | adresse d'écoute SMTP |
| `MAILCREEL_HTTP` | `:8025` | adresse d'écoute de l'interface et de l'API |
| `MAILCREEL_DB` | *(vide = mémoire)* | fichier SQLite pour conserver les mails |
| `MAILCREEL_MAX` | `500` | nombre de mails conservés (`0` = illimité) |
| `MAILCREEL_MAX_SIZE` | `26214400` | taille maximale d'un mail, en octets |
| `MAILCREEL_NO_TLS` | | désactive STARTTLS |
| `MAILCREEL_RELAY` | | `hôte:port` d'un relais SMTP : active la release (désactivée par défaut) |

Autres options (certificat TLS, identifiants du relais…) : voir le [README](https://github.com/MailCreel/Mailcreel#configuration).

### Conserver les mails entre deux redémarrages

```bash
docker run --rm -p 127.0.0.1:1025:1025 -p 127.0.0.1:8025:8025 \
  -v mailcreel-data:/data -e MAILCREEL_DB=/data/mailcreel.db \
  gtlstudios/mailcreel
```

L'image s'exécute en utilisateur non-root (`65534`) : utilisez un **volume nommé** comme ci-dessus.

## Sécurité

MailCreel est un **outil de développement**. Il n'a pas d'authentification : toute personne qui atteint le port 8025 peut lire et supprimer les mails capturés, et renvoyer des mails si la release est activée. Les scripts contenus dans un mail ne s'exécutent jamais. Pour signaler une faille, voir la [politique de sécurité](https://github.com/MailCreel/Mailcreel/security/policy).

## Licence

[MIT](https://github.com/MailCreel/Mailcreel/blob/main/LICENSE)
