# WiFi Lycées BFC

**Connexion automatique au WiFi des lycées de Bourgogne-Franche-Comté.**

Fini la page de connexion qui bugue : ce petit programme se connecte **tout seul, en arrière-plan**,
au portail WiFi du lycée (portail UCOPIA `controller.access.network`).
Tu entres ton identifiant et ton mot de passe **une seule fois**, et c'est réglé.

> Projet personnel et **non officiel**, sans lien avec la Région Bourgogne-Franche-Comté,
> les lycées ou UCOPIA.

## Télécharger

👉 **[Dernière version](../../releases/latest)** : prends le fichier qui correspond à ton ordinateur.

| Ordinateur | Fichier |
|---|---|
| Windows 10 / 11 | `WiFiLyceesBFC.exe` |
| Mac | `WiFiLyceesBFC-mac` |
| Linux | `WiFiLyceesBFC-linux` |

C'est un seul fichier : il n'y a rien d'autre à installer.

## Installation

1. Double-clique sur le fichier téléchargé : une petite fenêtre s'ouvre
   (sous Linux, elle s'ouvre dans le navigateur).
2. Entre ton identifiant et ton mot de passe du WiFi du lycée, puis coche les conditions d'utilisation.
3. Clique sur **Installer**. C'est fini : tu peux fermer la fenêtre et supprimer le fichier téléchargé.

Relance le fichier quand tu veux pour :
- **Se connecter maintenant** : faire un essai immédiat et voir le détail de chaque étape ;
- **Diagnostic** : tester chaque étape et copier un rapport en cas de souci ;
- **Modifier mes identifiants** ou **Désinstaller**.

**Windows** : si « Windows a protégé votre ordinateur » s'affiche, clique sur *Informations complémentaires*
puis sur *Exécuter quand même*. Cet avertissement apparaît pour tout programme récent et non signé.

**Mac** : la première fois, fais clic droit sur le fichier puis *Ouvrir*. Si macOS refuse, va dans
*Réglages Système*, puis *Confidentialité et sécurité*, puis *Ouvrir quand même*.

**Linux** : `chmod +x WiFiLyceesBFC-linux && ./WiFiLyceesBFC-linux`

## Comment ça marche

1. Le PC rejoint le WiFi du lycée normalement. Coche « Se connecter automatiquement » dans les réglages WiFi.
2. Toutes les 20 secondes, le programme vérifie si Internet fonctionne.
3. Si le portail du lycée bloque l'accès, il envoie ton identifiant et ton mot de passe au portail,
   comme le ferait la page de connexion, en cochant les conditions d'utilisation pour toi.
4. Hors du lycée, il ne fait rien.

Détails techniques :
- **Le numéro du portail** de chaque lycée (`/104/portal/`, etc.) est détecté tout seul.
- **L'adresse du portail** est demandée d'abord au réseau du lycée, puis au DNS du PC.
  Ça marche même si le PC utilise 1.1.1.1, 8.8.8.8 ou le DNS chiffré.
- **Si le mot de passe est refusé**, il espace ses essais (jusqu'à 10 min) pour ne pas bloquer ton compte.
- **Il démarre tout seul** à l'ouverture de ta session, sans fenêtre.

## Sécurité et vie privée

- Ton mot de passe **reste sur ton ordinateur**. Il n'est envoyé qu'au portail du lycée, en HTTPS avec un certificat vérifié.
  - **Windows** : il est chiffré avec ton compte Windows (DPAPI).
  - **Mac et Linux** : il est rangé dans un fichier lisible uniquement par ton compte, mais pas chiffré.
- Le programme ne contacte que le portail du lycée et les adresses de test de connexion de Google, Microsoft et Apple.
- Il ne demande **jamais les droits administrateur**. La désinstallation retire tout.
- Le code est entièrement public ici, et chaque `.exe` des Releases est fabriqué par GitHub Actions directement depuis ce code.
- Chacun utilise **son propre compte** : le programme remplit le formulaire à ta place, il ne contourne rien.
  Respecte la charte informatique de ton lycée.

Fichiers créés (journal `journal.log` compris) :
- Windows : `%LOCALAPPDATA%\WiFiLyceesBFC`
- Mac : `~/Library/Application Support/WiFiLyceesBFC`
- Linux : `~/.local/share/WiFiLyceesBFC`

## Compiler soi-même

Il faut [Go](https://go.dev/dl/) 1.24 ou plus récent.

```sh
go build -ldflags "-H=windowsgui" -o WiFiLyceesBFC.exe .   # sous Windows
go build -o WiFiLyceesBFC .                                  # sous Mac / Linux
```

L'icône et les informations du `.exe` sont dans `rsrc_windows_amd64.syso`. Pour les regénérer : `cd winres/gen && go run .`

Chaque Release publiée sur GitHub fabrique automatiquement les 3 programmes (voir `.github/workflows/release.yml`).

## Politique de signature du code (Code signing policy)

Free code signing provided by [SignPath.io](https://about.signpath.io/), certificate by [SignPath Foundation](https://signpath.org/).

- **Auteur et approbateur des versions :** [Vanottib](https://github.com/Vanottib). Chaque version publiée est approuvée manuellement.
- **Fabrication :** les programmes sont compilés uniquement par GitHub Actions, à partir du code public de ce dépôt.

### Vie privée (Privacy policy)

Ce programme n'envoie aucune information à d'autres systèmes en réseau, sauf ce qui est nécessaire à son fonctionnement :
- ton identifiant et ton mot de passe sont envoyés **uniquement** au portail WiFi du lycée (`controller.access.network`), pour te connecter ;
- il vérifie si Internet fonctionne grâce aux adresses de test publiques de Google, Microsoft et Apple, sans y envoyer aucune donnée personnelle.

Aucune statistique, aucune télémétrie, aucune donnée n'est collectée par l'auteur.

## Licence

MIT : voir [LICENSE](LICENSE).
