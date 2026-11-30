# Contribuer à MailCreel

Merci de l'intérêt que vous portez au projet ! Les issues et les pull requests sont les bienvenues.

## Avant de commencer

- Pour un bug : ouvrez une issue avec la version (`mailcreel -version`), la façon de lancer l'appli
  (Docker, binaire), un mail ou une séquence SMTP qui reproduit le problème, et ce que vous attendiez.
- Pour une nouvelle fonctionnalité : ouvrez d'abord une issue pour en discuter. MailCreel reste volontairement
  **petit** : un binaire unique, une image minimale, aucune dépendance runtime.
- Une faille de sécurité ? Ne créez **pas** d'issue publique, voir [SECURITY.md](SECURITY.md).

## Environnement de développement

Prérequis : Go (version indiquée dans `go.mod`). Docker est optionnel, utile pour l'image et le test de fumée.

```bash
make run      # lance l'appli : SMTP :1025, UI :8025
make test     # tests avec détecteur de data races
make vet fmt  # analyse statique et formatage
make smoke    # construit l'image et teste SMTP + API + UI de bout en bout
```

Sans `make`, les commandes équivalentes sont `go run ./cmd/mailcreel`, `go test -race ./...`, `go vet ./...`
et `gofmt -w .`.

## Organisation du code

| Dossier | Rôle |
|---|---|
| `cmd/mailcreel` | point d'entrée : flags, variables d'environnement, arrêt propre |
| `internal/smtpd` | serveur SMTP (accepte tout, ne relaie rien) |
| `internal/mailmsg` | parsing MIME : corps texte/HTML, pièces jointes, images `cid:` |
| `internal/store` | stockage SQLite pur Go (sans CGO) |
| `internal/web` | API HTTP, flux temps réel (SSE) et interface web embarquée (`ui/index.html`) |
| `internal/relay` | « release » : renvoi d'un mail vers un vrai SMTP |
| `internal/tlsutil` | certificat STARTTLS (auto-signé ou fourni) |

L'interface est un seul fichier HTML/CSS/JS **sans étape de build ni dépendance** (hors polices Google Fonts).
Gardez-la ainsi.

## Pull requests

1. Une PR = un sujet. Branchez depuis `main`.
2. Ajoutez ou adaptez les tests : tout comportement nouveau doit être couvert.
3. `make test vet fmt` doit passer sans erreur ; la CI le vérifie aussi.
4. Gardez `CGO_ENABLED=0` : pas de dépendance qui exige CGO, afin de conserver l'image `scratch`.
5. Toute modification touchant l'aperçu HTML, la release ou l'authentification doit expliquer son impact sécurité
   dans la description.
6. Mettez le [README.md](README.md) à jour si une option, une route d'API ou un comportement change.

## Commits

Messages courts et à l'impératif, en français ou en anglais (« Ajoute le filtre par destinataire »).

## Licence

En contribuant, vous acceptez que votre contribution soit publiée sous licence [MIT](LICENSE).
