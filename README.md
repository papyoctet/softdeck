# SoftDeck

[![Nombre de téléchargements](https://img.shields.io/github/downloads/papyoctet/softdeck/total?label=t%C3%A9l%C3%A9chargements&color=4d8dff)](https://github.com/papyoctet/softdeck/releases)

Transforme une vieille tablette Android en panneau de touches pour piloter un PC Windows ou Linux, par câble USB ou par le réseau.

**[Essayer la démo dans le navigateur](https://papyoctet.github.io/softdeck/demo/)** · **Télécharger : [Windows](https://github.com/papyoctet/softdeck/releases/latest/download/SoftDeck.exe), [Linux](https://github.com/papyoctet/softdeck/releases/latest/download/softdeck-linux), [appli Android seule](https://github.com/papyoctet/softdeck/releases/latest/download/SoftDeck.apk)** · [Page du projet](https://papyoctet.github.io/softdeck/)

![Les 32 touches sur la tablette](docs/img/tablette.png)

## Ce que ça fait

- **Des touches à ta façon** : volume, micro, musique, raccourcis clavier, applications, sites, texte, commandes, verrouillage, mode avion. Grille de 2 × 2 à 10 × 6, sur autant de pages que tu veux.
- **L'état du PC en direct** : processeur, carte graphique, mémoire, réseau et disques.
- **La musique en cours** : pochette, titre, temps écoulé et commandes Spotify, sans compte à relier.
- **Un curseur Discord / jeux** : il règle le volume de chaque application, donc il marche avec n'importe quel casque.
- **Un éditeur sur le PC** : touches et pages se déplacent, et la tablette suit chaque changement aussitôt.
- **Câble ou réseau** : le câble est préféré, et la tablette passe seule de l'un à l'autre.

![La page PC et son](docs/img/pc-et-son.png)
![L'éditeur sur le PC](docs/img/editeur.png)

## Ce qui a été testé

| | État |
|---|---|
| Windows 11 | Testé |
| Tablette Android 8.1, en USB et en Wi-Fi | Testé |
| Bazzite (KDE) | Testé |
| Autres Linux | Pas encore testés, les retours sont bienvenus |

L'appli Android demande Android 5.0 ou plus.

## Installer sur le PC

Les programmes sont dans la [dernière version](https://github.com/papyoctet/softdeck/releases/latest), avec leurs empreintes SHA-256. L'appli Android est déjà incluse dans chacun.

**Windows** : range `SoftDeck.exe` dans un dossier fixe et lance-le. Il n'est pas signé, donc Windows peut afficher un avertissement. À la question du pare-feu, autorise seulement les réseaux privés (inutile si tu n'utilises que le câble).

**Linux** :

```sh
chmod +x softdeck-linux && ./softdeck-linux -install
```

SoftDeck se range dans `~/.local/bin`, s'ajoute au menu et démarre avec ta session. Pas de sudo.

- Le clavier passe par `/dev/uinput`, ouvert par les règles « steam-devices ». Sans elles, il faut `xdotool` (X11).
- Un programme Windows (.exe) est lancé avec umu-launcher (Proton), sinon Wine.
- Si la tablette ne trouve pas le PC en réseau : `sudo firewall-cmd --permanent --add-port=8787/tcp --add-port=8787/udp && sudo firewall-cmd --reload`. Inutile par câble.
- Pour tout retirer : `systemctl --user disable --now softdeck; rm ~/.local/bin/softdeck ~/.local/share/applications/softdeck.desktop ~/.config/systemd/user/softdeck.service`

L'éditeur s'ouvre dans le navigateur. On le retrouve par l'icône près de l'horloge.

## Relier la tablette

**Par câble**

1. Sur la tablette : Paramètres > À propos > 7 appuis sur « Numéro de build », puis Options pour les développeurs > Débogage USB.
2. Dans l'éditeur, bouton « Tablette » > « Installer l'outil USB ».
3. Branche, accepte sur la tablette, puis « Installer l'appli sur la tablette ».

**Par le réseau** : ouvre sur la tablette l'adresse affichée par le bouton « Tablette », et accepte le code sur le PC.

## Bon à savoir

- **Menu de la tablette** : 5 appuis rapides sur l'heure ouvrent les réglages Android, le Wi-Fi et le démarrage direct sur SoftDeck.
- **Changer de page** : balaye avec deux doigts, ou touche les points en bas.
- **Changer de PC** : exporte tes touches depuis les Réglages, puis importe-les sur l'autre PC.
- **Recharge** : sur le port USB d'un PC, une vieille tablette peut ne se recharger qu'écran éteint. SoftDeck éteint donc l'écran quand le PC ne sert plus, et le rallume à ton retour. Sous Linux, il affiche seulement l'heure sur fond noir : l'écran ne s'éteint complètement que lorsque SoftDeck ou le PC est arrêté.
- **Températures** : celle du processeur n'est lue que sous Linux. Celle de la carte graphique l'est aussi sous Windows avec une NVIDIA.
- **Câble bloqué** : sur certaines tablettes, le débogage USB cesse parfois de répondre. SoftDeck passe alors sur le réseau, puis l'appli relance le débogage USB au bout de 30 secondes environ. Il faut que la tablette ait aussi le Wi-Fi et que l'appli ait été installée par câble depuis l'éditeur. Essai réussi sur une vraie tablette reliée à un PC Windows, avec une coupure provoquée exprès. Pas encore vérifié sous Linux.

## Sécurité

L'éditeur ne répond que sur le PC lui-même. En réseau, une tablette doit être acceptée une fois par un code. Les échanges ne sont pas chiffrés : utilise SoftDeck sur un réseau de confiance, ou par câble.

Quand tu installes l'appli par câble, SoftDeck lui donne l'autorisation Android `WRITE_SECURE_SETTINGS`, qui permet de modifier des réglages protégés. L'appli s'en sert seulement pour couper et remettre le débogage USB quand le câble se bloque. Installée autrement, elle fonctionne sans cette relance automatique. Pour la retirer : `adb shell pm revoke fr.softdeck android.permission.WRITE_SECURE_SETTINGS`.

## Construire (notes de l'auteur)

Avec Go : `sh tools/build.sh noapk` crée les programmes Windows et Linux dans `dist/`, avec l'appli Android déjà fournie dans `web/softdeck.apk`.

`sh tools/build.sh` reconstruit aussi l'appli Android (paquets listés dans `tools/apk.sh`). La clé de signature `android/softdeck.jks` n'est pas dans le dépôt. Sans elle, une nouvelle clé est créée, et la tablette refuse la mise à jour tant que l'ancienne appli est installée.

`python3 tools/demo.py docs/demo` reconstruit la démo.

## Licence

Tous droits réservés. Tu peux télécharger et utiliser SoftDeck gratuitement pour ton usage personnel. Le code est visible, mais il faut l'accord de l'auteur pour le réutiliser, le modifier ou le redistribuer : voir [LICENSE](LICENSE).

## Crédits

Icônes : [Lucide](https://lucide.dev) (ISC) et [Simple Icons](https://simpleicons.org) (CC0). Police : Barlow Semi Condensed (OFL). Détail des composants : [LICENCES-TIERS.txt](LICENCES-TIERS.txt). Les logos et les marques appartiennent à leurs propriétaires. Projet personnel, sans lien avec eux.
