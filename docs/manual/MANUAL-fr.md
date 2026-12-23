# KOGGE Chat — mode d'emploi (bêta)

KOGGE Chat 3.5 · Richard A. Hendriksen, PD3RAH · https://koggemode.org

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

1. **Station** — indicatif et locator. Rien n'est émis sans ces deux informations.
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
7. **LOG QSO** inscrit le contact dans le carnet ; **Disconnect** termine la liaison.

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
| 30 m | 10140–10150 kHz |
| 20 m | 14070–14089 kHz |
| 2 m | 144,150–144,400 MHz |
| 70 cm | 432,000–432,100 MHz (pas 432,400–432,500 : balises uniquement) |
| 23 cm | vers 1296,600 MHz |

Pas dans les segments de 200 Hz, réservés à la CW. Les fréquences par défaut sont un point de
départ ; modifiez-les sous *Settings → Bands*. Vérifiez toujours votre plan de bandes national et
votre licence, et convenez d'une fréquence avec votre correspondant.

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

KOGGE Chat est un logiciel libre sous licence MIT.
