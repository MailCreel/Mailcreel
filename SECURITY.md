# Politique de sécurité

## Signaler une vulnérabilité

Merci de **ne pas** ouvrir d'issue publique pour une faille de sécurité.

Utilisez le signalement privé de GitHub : onglet **Security** du dépôt → **Report a vulnerability**.
Indiquez la version concernée, les étapes pour reproduire et l'impact estimé. Nous accusons réception sous
quelques jours et vous tenons informé de la correction.

## Ce que MailCreel est — et n'est pas

MailCreel est un **outil de développement et de test**. Il est conçu pour tourner sur votre machine ou sur un
réseau de confiance, pas pour être exposé sur Internet.

- **Aucune authentification** : toute personne qui atteint le port 8025 peut lire, supprimer les mails, et — si
  la release est activée — les renvoyer vers un vrai SMTP depuis votre relais. Le SMTP accepte n'importe quels
  identifiants.
- **Les mails capturés peuvent contenir des données sensibles** (liens de réinitialisation, jetons, données
  personnelles). Traitez la base SQLite (`-db`) comme un fichier sensible.
- Conseils de déploiement : publiez les ports sur `127.0.0.1`
  (`-p 127.0.0.1:8025:8025`), ne l'exposez pas à Internet, et laissez la release désactivée sur un réseau partagé.

## Mesures en place

- **Aperçu HTML isolé** : le corps du mail est servi avec une politique CSP restrictive
  (`default-src 'none'`, `sandbox`) et affiché dans une iframe `sandbox` : les scripts d'un mail ne s'exécutent
  jamais. Les images distantes se chargent encore (un mail peut donc contenir un pixel de suivi).
- **Pièces jointes** servies en téléchargement forcé, avec `X-Content-Type-Options: nosniff`.
- **Release** : désactivée par défaut ; les destinataires d'origine sont ignorés, il faut saisir explicitement les
  destinataires réels ; les identifiants du relais ne sont jamais exposés par l'API.
- **Image Docker** minimale (`scratch`), exécutée en utilisateur non-root, sans shell.

## Versions prises en charge

Seule la dernière version publiée reçoit des correctifs de sécurité.
