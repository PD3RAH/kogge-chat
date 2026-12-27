# KOGGE Chat — mode d'emploi (bêta)

KOGGE Chat 3.6 · Richard A. Hendriksen, PD3RAH · https://koggemode.org

Autres langues : [English](MANUAL-en.md) · [Nederlands](MANUAL-nl.md) · [Deutsch](MANUAL-de.md) · [Español](MANUAL-es.md)

Le programme existe en néerlandais, anglais et allemand. Choisissez l'anglais :
**EN** dans le sélecteur de langue en haut à droite de la barre d'en-tête. Les noms de menus ci-dessous sont ceux de la version anglaise.

## 1. Présentation

KOGGE Chat est un mode numérique à bande étroite pour converser avec une autre station : vous
tapez un message, il est compressé en un petit paquet, émis, décompressé chez le correspondant et
affiché. La réponse revient par le même chemin. Pas d'horloge UTC ni de créneaux : vous émettez
quand vous avez quelque chose à dire. Le programme vérifie d'abord que le canal est libre.

| Profil | Largeur | Usage | Fonctionne jusqu'à environ |
|---|---|---|---|
| large (CHAT-W) | 480 Hz | normal, le plus rapide | −10 dB |
| moyen (CHAT-M) | 300 Hz | quand le large ne passe plus | −12 dB |
| étroit (CHAT-N) | 187,5 Hz | signaux faibles, bande chargée | −14 dB |

Les trois restent dans les 500 Hz autorisés par le plan de bandes IARU pour les modes numériques à
bande étroite. KOGGE Chat ne communique qu'avec KOGGE Chat (et le mode chat du grand programme
KOGGE). Ce n'est ni du FT8, ni du PSK31, ni du VARA.

## 2. Installation

1. Téléchargez `KOGGE-Chat-Setup-<version>.exe` sur koggemode.org ou sur la page des versions GitHub.
2. Si Windows affiche *« Windows a protégé votre ordinateur »* (SmartScreen), cliquez sur
   **Informations complémentaires**, puis **Exécuter quand même**. L'installateur n'est pas encore
   signé numériquement.
3. Choisissez la langue, puis *Suivant → J'accepte → Installer → Fermer*.
4. Lancez KOGGE Chat depuis le bureau ou le menu Démarrer. Il s'ouvre dans sa propre fenêtre
   (une fenêtre d'application Edge ou Chrome).

## 3. Premier démarrage

Un court assistant demande :

1. **Station** — indicatif et locator. Rien n'est émis sans ces deux informations. La case *Show me on the
   station map* est cochée : votre indicatif, locator, fréquence et les stations entendues sont alors envoyés à
   koggemode.org, aucun message. Décochez-la si vous ne le souhaitez pas, ou plus tard sous
   *Settings → Reporting*.
2. **Radio** — choisissez votre modèle, ou *No CAT* et accordez à la main. Modèle absent ? Utilisez
   Hamlib (rigctld), voir section 9.
3. **Audio** — la carte son de la radio, entrée et sortie (souvent *USB Audio CODEC*).

Sans radio, cliquez sur **Demo** en haut : rien n'est émis, et une station simulée lance appel et
répond. Le bouton devient orange et en bas s'affiche *DEMO MODE*. Cliquez de nouveau sur **Demo**
pour revenir à votre radio. KOGGE Chat démarre toujours en mode normal, avec votre radio.

À chaque démarrage, le programme demande **« IC-7300 — is that right? »** (avec le nom de votre
radio) et affiche les réglages. Cliquez **Yes, that's the one** ou **Choose another radio**. Ainsi,
vous n'émettez jamais avec les réglages de la veille ou d'une autre radio.

## 4. Réglage de la radio

Icom IC-7300 / IC-9700, menu *SET > Connectors > CI-V* :

| Réglage | Valeur |
|---|---|
| CI-V USB Port | Unlink from [REMOTE] |
| CI-V USB Baud Rate | 19200 (ou la même valeur que dans KOGGE Chat) |
| CI-V Transceive | OFF |
| CI-V USB Echo Back | OFF |

Également : *DATA MOD = USB*, travaillez en **USB-D**, filtre d'au moins 2,4 kHz, processeur de
parole et égaliseur coupés. Sous Windows, la radio apparaît comme deux périphériques USB : pour le
CAT, choisissez le port COM *Silicon Labs CP210x USB to UART Bridge*. Sur l'IC-9700, DATA MOD et le
niveau USB se règlent par bande.

**Puissance et niveau audio.** Réglez la puissance avec RF PWR sur la radio. Appuyez ensuite sur
**Set up** à côté de *Auto-ALC* : le programme émet une porteuse et trouve lui-même le bon niveau
audio. Plus d'audio ne donne pas plus de puissance ; cela élargit le signal et le rend moins lisible.

## 5. L'écran

| Zone | Contenu |
|---|---|
| En-tête | indicatif, fréquence, profil actif ; horloge, voyant RX/TX, **Demo**, **Log**, **Settings**, **Manual**, plein écran, jour/nuit. Dessous : la radio, l'état CAT et la liaison |
| Barre des bandes | bandes 160 m à 23 cm, mode, saisie en kHz, pas d'accord ; large/moyen/étroit |
| Cascade | le spectre audio avec la courbe au-dessus. Bande orange = où vous lancez appel ; fanion jaune avec indicatif et report = une station entendue. Pendant l'émission, la cascade trace une ligne sombre avec une marque rouge là où vous émettez. **Clear** (à côté de Contrast) vide la cascade |
| The path | report par message reçu, en barres |
| Connection | correspondant, distance et direction, fréquence audio, niveau de vitesse, reports, blocs bons/mauvais ; **Tune** (porteuse, 15 s par défaut, réglable sous *Settings → Radio → Tune duration* ; appuyer à nouveau arrête aussitôt) et **Stop TX** |
| Transmitter | PO, SWR, ALC, Id et Vd lus dans la radio (vide sans CAT ; rien n'est inventé) |
| Conversation | tout ce qui est reçu et envoyé, avec heure et indicatif |
| Heard | stations entendues avec report, locator, distance et fréquence. Cliquez pour vous connecter |
| On the air now | stations KOGGE vues par la carte des stations sur koggemode.org dans la dernière demi-heure, avec bande et fréquence. Cliquez sur l'une d'elles et le programme règle bande, mode et fréquence (désactivable sous *Settings → Reporting*) |
| Audio | niveau de réception, niveau de sortie, Auto-ALC |
| Queued | vos skeds et les messages en attente dans la boîte aux lettres ; **Sked…** et **Mailbox…** |

La couleur indique la force du signal : bleu faible, orange et jaune forts.

## 6. Établir une liaison

1. Choisissez une bande dans la barre des bandes.
2. Cliquez sur un endroit calme de la cascade : c'est là que vous lancez appel.
3. Appuyez sur **CQ** (F1), ou attendez qu'une station apparaisse sous **Heard**.
4. Cliquez sur une station sous *Heard*, ou tapez l'indicatif et appuyez sur **Connect** (F2).
5. Tapez votre message et appuyez sur **Entrée**. Maj+Entrée crée une nouvelle ligne.
6. Derrière votre ligne apparaît *sending…* puis **delivered ✓** quand le correspondant a tout reçu.
7. **LOG QSO** inscrit le contact dans le carnet ; **Disconnect** termine la liaison. Après 10 minutes de silence, KOGGE Chat demande de lui-même, par une courte émission, si l'autre station est toujours là ; elle répond aussi d'elle-même. Après trois demandes sans réponse, la liaison se ferme et le contact est inscrit au journal.

**Pas besoin d'accorder.** Le programme fouille en permanence toute la bande passante
(250–2500 Hz) et décode toute émission KOGGE Chat, où qu'elle soit. En se connectant, il émet sur la
fréquence audio du correspondant : tout le QSO reste au même endroit.

Ce qui n'arrive pas est répété automatiquement bloc par bloc, et la vitesse s'adapte au signal
(niveaux 0 à 4).

## 7. Touches

| Touche | Action |
|---|---|
| F1 · Alt+1 | lancer appel (CQ) |
| F2 · Alt+2 | se connecter à la station saisie |
| F3–F8 · Alt+3–Alt+8 | vos phrases (à modifier sous *Settings → Keys*) |
| F9 · Alt+9 | envoyer |
| F10 · Alt+0 | arrêter l'émission |
| Échap | arrêter l'émission immédiatement |
| Entrée / Maj+Entrée | envoyer / nouvelle ligne |

Une fenêtre de navigateur se réserve certaines touches (F1 ouvre l'aide, F6 déplace le focus). Si
une touche F ne fonctionne pas, utilisez Alt avec le chiffre.

## 8. Boîte aux lettres, balise et émission d'essai

**Boîte aux lettres.** Laissez un message pour une station absente : appuyez sur **Mailbox…**,
indiquez l'indicatif et le message, puis *Put in the mailbox*. Laissez le programme tourner. Dès
qu'il entend cet indicatif, il se connecte, envoie le message et se déconnecte, même en votre
absence. Il doit entendre la station lui-même : restez sur la bande où vous l'attendez. Un message
est gardé une semaine et tenté au plus vingt fois.

**Balise.** Toutes les quelques minutes, un court appel sur une liste de bandes, pour signaler
votre présence.

**Test…** Une émission sans correspondant, pour contrôler votre propre signal avec un récepteur
en ligne (WebSDR, KiwiSDR) ou avec KOGGE Monitor.

### Skeds
Un sked est un rendez-vous avec une station. Cliquez sur **Sked…** sous *Queued* et indiquez date et
heure (UTC), indicatif, bande et, si vous voulez, la fréquence en kHz. Cinq minutes avant, le programme
émet un bip et affiche un rappel ; à l'heure convenue, il règle la bande (et la fréquence) et remplit
l'indicatif. Les skeds passés disparaissent d'eux-mêmes après une demi-heure.

### Compte rendu après un contact
À la fin d'un contact, KOGGE Chat affiche un court compte rendu : durée, report moyen et
minimum/maximum reçu ici, votre report moyen là-bas, niveaux de vitesse utilisés, blocs bons et
mauvais, et combien de blocs ont dû être répétés. **Copy** le place dans le presse-papiers : pratique
pour un rapport de test de votre radio.

## 9. Autres radios (Hamlib)

Sous *Settings → Radio*, **Source** :

- **Direct** — CI-V (Icom), Yaesu, Kenwood/Elecraft/FlexRadio, Xiegu : choisissez modèle, port COM
  et vitesse. Seuls l'IC-7300 et l'IC-9700 ont été testés sur une vraie radio.
- **Hamlib (rigctld)** — pour presque toutes les radios. Lancez rigctld, par exemple :
  ```
  rigctld -l                                  (liste des modèles et leur numéro)
  rigctld -m 1035 -r COM4 -s 38400 -T 127.0.0.1 -t 4532
  ```
  Saisissez 127.0.0.1 et le port 4532 dans KOGGE Chat et appuyez sur *Test CAT connection*. Si
  votre logiciel de log fait déjà tourner rigctld (Log4OM, N1MM, WSJT-X), vous pouvez le partager.

Le PTT passe par le CAT, ou choisissez RTS, DTR ou VOX avec un port PTT séparé.

## 10. Où sur la bande

Les segments numériques à bande étroite où 500 Hz sont autorisés, entre autres :

| Bande | Segment |
|---|---|
| 80 m | 3580–3590 kHz |
| 30 m | 10130–10150 kHz |
| 20 m | 14070–14089 kHz |
| 2 m | 144,150–144,400 MHz |
| 70 cm | 432,000–432,100 MHz (pas 432,400–432,500 : balises uniquement) |
| 23 cm | vers 1296,600 MHz |

Pas dans les segments de 200 Hz, réservés à la CW. Les fréquences par défaut sont un point de
départ ; modifiez-les sous *Settings → Bands*. Vérifiez toujours votre plan de bandes national et
votre licence, et convenez d'une fréquence avec votre correspondant.

**Identification.** KOGGE Chat transmet votre indicatif complet à chaque CQ, à l'établissement d'une liaison, au moins toutes les 4,5 minutes pendant une liaison et après la déconnexion (une courte salve d'identification ; la station correspondante vous voit dans *Heard*). Vérifiez les règles de votre propre licence.

## 11. En cas de problème

| Problème | Que faire |
|---|---|
| Aucune station | KOGGE Chat est nouveau ; il n'y a peut-être personne. Consultez la carte sur koggemode.org. Essayez d'abord le mode démo. |
| « COM4 : ouverture impossible » | La radio est-elle allumée et reliée en USB ? Un autre programme tient-il le port ? *Settings → Radio → Free the port*. |
| Cascade à rayures verticales, réception « -- » | Aucun audio n'arrive : vérifiez l'entrée audio sous *Settings → Audio*. Si l'USB de la radio est coupé, sa carte son disparaît aussi. |
| Message *No audio coming in* sur la cascade | Le programme ne reçoit plus d'audio, ou seulement du silence, depuis un moment. La radio est-elle allumée et le câble USB branché ? La bonne entrée est-elle choisie sous *Settings → Audio* ? Le message disparaît dès que le son revient. |
| La radio n'émet pas | Vérifiez port CAT, vitesse et méthode PTT. |
| Reports faibles | ALC trop haute. Réglez la puissance avec RF PWR, pas avec le niveau audio. |
| Les blocs n'arrivent pas | Le programme ralentit de lui-même ; si cela persiste, choisissez un profil plus étroit. |

## 12. Fichiers

| Quoi | Où |
|---|---|
| Réglages, boîte aux lettres, `kogge.log` | `%APPDATA%\KOGGEChat` |
| Carnet (ADIF, MODE=MFSK, SUBMODE=KOGGECHAT) | `Documents\KOGGE Chat\koggechat_log.adi` |

Le programme n'a pas besoin de droits d'administrateur et n'écrit nulle part ailleurs. Nouveau PC ?
Emportez les deux dossiers.

## 13. Retours

Ceci est une bêta. Signalez problèmes et idées avec la bulle en haut (ou *Settings → Feedback*) : indiquez radio, ordinateur, système et message d'erreur éventuel, et joignez une capture d'écran si utile (Win+Maj+S, puis Ctrl+V dans le formulaire). Ou, par e-mail à
feedback@koggemode.org, ou par une *issue* sur GitHub. Indiquez la version (en bas à droite), votre
radio et votre version de Windows.

## 14. Commande à distance (à partir de 3.6)

La commande à distance permet d'utiliser KOGGE Chat depuis un autre PC, un téléphone ou une tablette. La radio, la carte son et KOGGE Chat lui-même restent sur le PC de la station ; l'autre appareil ne reçoit que l'écran. Aucun son ne passe par le réseau : une connexion mobile ordinaire suffit.

À distance, vous pouvez converser, appeler CQ, vous connecter, changer de bande et utiliser **Tune**. Les réglages, le port COM et les mises à jour ne se font que sur le PC de la station. Laissez KOGGE Chat ouvert : si vous fermez la fenêtre, la commande à distance s'arrête aussi.

**Sécurité**

- Si la liaison avec l'appareil est perdue pendant une émission, l'émission s'arrête en 15 secondes environ et une liaison en cours est fermée proprement.
- Le bouton rouge **Stop TX** reste toujours visible à distance.
- L'appareil distant envoie un signe de vie toutes les quelques secondes. Si le téléphone se met en veille ou part dans la poche, l'émission s'arrête aussi. Gardez l'écran allumé pendant une liaison.
- Les messages de la boîte aux lettres et les skeds ne se préparent que depuis la station : ils peuvent émettre d'eux-mêmes bien plus tard.
- Depuis l'extérieur de votre réseau, la connexion n'est possible qu'avec la connexion en deux étapes activée.
- Vérifiez aussi les règles de votre licence pour l'exploitation de votre station à distance.

L'interface existe en anglais, néerlandais et allemand ; les noms ci-dessous sont ceux de l'interface anglaise.

### A. Sur votre propre réseau

1. Sur le PC, ouvrez *Settings → Remote*. Cochez **Remote operation on**, choisissez un mot de passe d'au moins 8 caractères et cliquez sur **Apply**.
2. La première fois, Windows demande si KOGGE Chat peut utiliser le réseau. Choisissez **Réseaux privés**.
3. Scannez le code QR avec votre téléphone ou votre tablette, connecté au même Wi-Fi. S'il y a plusieurs adresses, celle du haut est en général la bonne. Les adresses marquées « virtual » (WSL, VirtualBox) ne fonctionnent généralement pas.
4. La première fois, le navigateur signale qu'il ne connaît pas le certificat. C'est normal : c'est le certificat propre à votre PC. Comparez l'empreinte si vous le souhaitez et continuez.
5. Connectez-vous avec votre mot de passe. Sous *Logged-in devices*, vous voyez chaque appareil et pouvez le déconnecter.

### B. En déplacement avec un VPN (le plus simple)

Installez le programme gratuit **Tailscale** sur le PC de la station et sur votre téléphone, tablette ou portable, et connectez-vous sur les deux avec le même compte. *Remote* affiche alors une adresse de plus (100.x.x.x), marquée « VPN (away from home) ». Scannez cette adresse : elle fonctionne partout, aussi en 4G. Rien à changer dans votre box.

### C. Par Internet avec votre box

Vous accédez ainsi à KOGGE Chat depuis n'importe quel navigateur, par exemple au travail, sans programme supplémentaire. Votre PC est alors ouvert sur Internet : suivez toutes les étapes.

1. **Activer la connexion en deux étapes (obligatoire).** Sous *Two-step login*, cliquez sur **Set up two-step login**. Scannez le code avec une application d'authentification (par exemple Google Authenticator ou Microsoft Authenticator), saisissez le code à 6 chiffres et cliquez sur **Confirm**. Désormais, la connexion demande ce code en plus du mot de passe.
2. **Un nom fixe (DDNS).** Votre adresse Internet peut changer. Créez un nom gratuit sur duckdns.org, par exemple `monindicatif.duckdns.org`. Dans votre box, sous *DDNS*, choisissez **DuckDNS** et saisissez le nom et le jeton DuckDNS.
3. **Une adresse fixe pour le PC.** Donnez au PC une adresse fixe dans la box (*réservation d'adresse IP* ou *réservation DHCP*). L'adresse MAC se trouve sur le PC avec `ipconfig /all` : l'*adresse physique* de la connexion qui porte votre adresse IPv4.
4. **Redirection de port.** Dans la box, redirigez le port extérieur **443** (TCP) vers l'adresse du PC, port **47450** (ou le port indiqué sous *Remote*). Prenez 443 : les réseaux d'entreprise ou d'hôtel ne laissent souvent passer que 80 et 443. Si votre box utilise elle-même le port 443, par exemple pour l'administration à distance, désactivez-la.
5. **Dans KOGGE Chat.** Sous *Over the internet*, saisissez votre **Domain name** (par exemple `monindicatif.duckdns.org`), cochez **Request a certificate from Let's Encrypt** et cliquez sur **Apply**. KOGGE Chat demande alors lui-même un certificat et le renouvelle lui-même. Au bout d'une minute, « valid until » s'affiche avec une date.
6. **Tester.** Coupez le Wi-Fi du téléphone et ouvrez `https://monindicatif.duckdns.org/` en 4G. Connectez-vous avec le mot de passe et le code de l'application.

Quand quelqu'un se connecte depuis l'extérieur, un message apparaît à l'écran de la station et c'est noté dans `kogge.log`. Après 20 tentatives échouées depuis l'extérieur en 10 minutes, la connexion depuis l'extérieur est fermée un quart d'heure ; depuis votre propre réseau, vous pouvez toujours vous connecter.

Le certificat ne vient pas ? Vérifiez la redirection de port et le nom DDNS. Comparez aussi l'adresse Internet (IP WAN) de la box avec celle qu'affiche un site « quelle est mon IP » : si elles diffèrent, votre fournisseur utilise des adresses partagées (CGNAT) et la redirection ne marchera pas. Utilisez alors B.

### D. Cloudflare Tunnel (si vous avez votre propre domaine chez Cloudflare)

Saisissez le nom du tunnel comme **Domain name** sous *Over the internet* (sans cocher Let's Encrypt) ; KOGGE Chat n'accepte que les noms qu'il connaît. Installez `cloudflared` sur le PC et créez dans Cloudflare Zero Trust un tunnel avec un *public hostname* vers `https://localhost:47450`, avec *No TLS Verify* activé. Placez devant une règle *Access* avec seulement votre propre adresse e-mail. La box reste alors fermée ; KOGGE Chat reconnaît la véritable adresse du visiteur derrière le tunnel.

### En cas de problème

- **Le téléphone ne trouve pas l'adresse :** est-il sur le même réseau ? Avez-vous choisi *Réseaux privés* à la question de Windows ?
- **« Trop de tentatives » :** attendez le temps indiqué.
- **Le code est refusé :** réglez l'heure du téléphone sur automatique. Un code ne sert qu'une fois ; sinon, prenez le suivant.
- **Téléphone perdu :** sur le PC, cliquez sur **Set up again** sous *Two-step login* et déconnectez tout sous *Logged-in devices*.

KOGGE Chat est un logiciel libre sous licence MIT.
