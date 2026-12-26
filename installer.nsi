Unicode true
!include "MUI2.nsh"
!define APPNAME "KOGGE Chat"
!define VERSION "3.6.0"
!define PUBLISHER "Richard A. Hendriksen, PD3RAH"
!define UNINSTKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\KOGGEChat"

Name "${APPNAME} ${VERSION}"
OutFile "build\KOGGE-Chat-Setup-${VERSION}.exe"
InstallDir "$PROGRAMFILES64\KOGGE Chat"
InstallDirRegKey HKLM "Software\KOGGEChat" "InstallDir"
RequestExecutionLevel admin
SetCompressor /SOLID lzma
BrandingText "KOGGE Chat ${VERSION} · PD3RAH"
VIProductVersion "3.6.0.0"
VIAddVersionKey /LANG=1033 "ProductName" "KOGGE Chat"
VIAddVersionKey /LANG=1033 "CompanyName" "PD3RAH"
VIAddVersionKey /LANG=1033 "FileDescription" "KOGGE Chat setup"
VIAddVersionKey /LANG=1033 "FileVersion" "${VERSION}"
VIAddVersionKey /LANG=1033 "LegalCopyright" "(c) Richard A. Hendriksen, PD3RAH - MIT"

!define MUI_ICON "res\kogge.ico"
!define MUI_UNICON "res\kogge.ico"
!define MUI_WELCOMEFINISHPAGE_BITMAP "res\side.bmp"
!define MUI_UNWELCOMEFINISHPAGE_BITMAP "res\side.bmp"
!define MUI_HEADERIMAGE
!define MUI_HEADERIMAGE_RIGHT
!define MUI_HEADERIMAGE_BITMAP "res\header.bmp"
!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TITLE "$(TxtWelkomTitel)"
!define MUI_WELCOMEPAGE_TEXT "$(TxtWelkom)"
!define MUI_FINISHPAGE_RUN "$INSTDIR\KOGGEChat.exe"
!define MUI_FINISHPAGE_RUN_TEXT "$(TxtStart)"
!define MUI_FINISHPAGE_SHOWREADME ""
!define MUI_FINISHPAGE_SHOWREADME_FUNCTION ToonHandleiding
!define MUI_FINISHPAGE_SHOWREADME_TEXT "$(TxtToonHandleiding)"
!define MUI_FINISHPAGE_SHOWREADME_NOTCHECKED
!define MUI_LANGDLL_ALLLANGUAGES
!define MUI_LANGDLL_ALWAYSSHOW
!define MUI_LANGDLL_REGISTRY_ROOT "HKLM"
!define MUI_LANGDLL_REGISTRY_KEY "Software\KOGGEChat"
!define MUI_LANGDLL_REGISTRY_VALUENAME "Installer Language"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE $(LicTekst)
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "Dutch"
!insertmacro MUI_LANGUAGE "German"
!insertmacro MUI_LANGUAGE "French"
!insertmacro MUI_LANGUAGE "Spanish"

LicenseLangString LicTekst ${LANG_ENGLISH} "res\LICENSE-EN.txt"
LicenseLangString LicTekst ${LANG_DUTCH}   "res\LICENSE.txt"
LicenseLangString LicTekst ${LANG_GERMAN}  "res\LICENSE-EN.txt"
LicenseLangString LicTekst ${LANG_FRENCH}  "res\LICENSE-EN.txt"
LicenseLangString LicTekst ${LANG_SPANISH} "res\LICENSE-EN.txt"

LangString TxtWelkomTitel ${LANG_ENGLISH} "Welcome to KOGGE Chat ${VERSION} (beta)"
LangString TxtWelkomTitel ${LANG_DUTCH}   "Welkom bij KOGGE Chat ${VERSION} (bèta)"
LangString TxtWelkomTitel ${LANG_GERMAN}  "Willkommen bei KOGGE Chat ${VERSION} (Beta)"
LangString TxtWelkomTitel ${LANG_FRENCH}  "Bienvenue dans KOGGE Chat ${VERSION} (bêta)"
LangString TxtWelkomTitel ${LANG_SPANISH} "Bienvenido a KOGGE Chat ${VERSION} (beta)"

LangString TxtWelkom ${LANG_ENGLISH} "KOGGE Chat is a new narrowband digital mode for HF, VHF and UHF in which you exchange free text with another station, like a messaging app on your phone.$\r$\n$\r$\nIt is 480, 300 or 187.5 Hz wide and stays inside the IARU band plan for narrowband digital modes.$\r$\n$\r$\nTested with the Icom IC-7300 and IC-9700; CAT for many other radios and via Hamlib. This is a beta version.$\r$\n$\r$\nPrivacy: no telemetry. Once a day the program checks koggemode.org for a new version (can be switched off); reporting to the station map is on, and can be switched off at first start. See koggemode.org/privacy.html.$\r$\n$\r$\nClick Next to continue."
LangString TxtWelkom ${LANG_DUTCH}   "KOGGE Chat is een nieuwe smalbandige digimode voor HF, VHF en UHF waarmee je vrije tekst uitwisselt met een ander station, zoals een berichtendienst op je telefoon.$\r$\n$\r$\nHet signaal is 480, 300 of 187,5 Hz breed en blijft binnen het IARU-bandplan voor smalbandige digimodes.$\r$\n$\r$\nBeproefd met de Icom IC-7300 en IC-9700; CAT voor veel andere sets en via Hamlib. Dit is een bètaversie.$\r$\n$\r$\nPrivacy: geen telemetrie. Eens per dag kijkt het programma op koggemode.org of er een nieuwe versie is (uit te zetten); melden op de stationskaart staat aan en is bij de eerste start uit te zetten. Zie koggemode.org/privacy.html.$\r$\n$\r$\nKlik op Volgende om verder te gaan."
LangString TxtWelkom ${LANG_GERMAN}  "KOGGE Chat ist eine neue schmalbandige Digitalbetriebsart für KW, UKW und UHF, mit der du freien Text mit einer anderen Station austauschst, wie mit einem Messenger auf dem Handy.$\r$\n$\r$\nDas Signal ist 480, 300 oder 187,5 Hz breit und bleibt im IARU-Bandplan für schmalbandige Digitalbetriebsarten.$\r$\n$\r$\nGetestet mit Icom IC-7300 und IC-9700; CAT für viele andere Geräte und über Hamlib. Dies ist eine Beta-Version.$\r$\n$\r$\nDatenschutz: keine Telemetrie. Einmal am Tag prüft das Programm auf koggemode.org, ob es eine neue Version gibt (abschaltbar); Melden an die Stationskarte ist an und lässt sich beim ersten Start abschalten. Siehe koggemode.org/privacy.html.$\r$\n$\r$\nKlicke auf Weiter."
LangString TxtWelkom ${LANG_FRENCH}  "KOGGE Chat est un nouveau mode numérique à bande étroite pour HF, VHF et UHF, pour échanger du texte libre avec une autre station, comme une messagerie sur votre téléphone.$\r$\n$\r$\nLe signal fait 480, 300 ou 187,5 Hz de large et reste dans le plan de bandes IARU pour les modes numériques à bande étroite.$\r$\n$\r$\nTesté avec les Icom IC-7300 et IC-9700 ; CAT pour de nombreuses autres radios et via Hamlib. Ceci est une version bêta.$\r$\n$\r$\nConfidentialité : aucune télémétrie. Une fois par jour, le programme vérifie sur koggemode.org s'il existe une nouvelle version (désactivable) ; le signalement sur la carte des stations est activé et peut être désactivé au premier démarrage. Voir koggemode.org/privacy.html.$\r$\n$\r$\nCliquez sur Suivant pour continuer."
LangString TxtWelkom ${LANG_SPANISH} "KOGGE Chat es un nuevo modo digital de banda estrecha para HF, VHF y UHF con el que intercambia texto libre con otra estación, como una aplicación de mensajería en su teléfono.$\r$\n$\r$\nLa señal ocupa 480, 300 o 187,5 Hz y respeta el plan de bandas de la IARU para modos digitales de banda estrecha.$\r$\n$\r$\nProbado con los Icom IC-7300 e IC-9700; CAT para muchas otras radios y mediante Hamlib. Esta es una versión beta.$\r$\n$\r$\nPrivacidad: sin telemetría. Una vez al día el programa comprueba en koggemode.org si hay una versión nueva (se puede desactivar); el aviso en el mapa de estaciones está activado y se puede desactivar en el primer inicio. Vea koggemode.org/privacy.html.$\r$\n$\r$\nPulse Siguiente para continuar."

LangString TxtStart ${LANG_ENGLISH} "Start KOGGE Chat now"
LangString TxtStart ${LANG_DUTCH}   "KOGGE Chat nu starten"
LangString TxtStart ${LANG_GERMAN}  "KOGGE Chat jetzt starten"
LangString TxtStart ${LANG_FRENCH}  "Lancer KOGGE Chat maintenant"
LangString TxtStart ${LANG_SPANISH} "Iniciar KOGGE Chat ahora"

LangString TxtToonHandleiding ${LANG_ENGLISH} "Show the manual"
LangString TxtToonHandleiding ${LANG_DUTCH}   "Handleiding tonen"
LangString TxtToonHandleiding ${LANG_GERMAN}  "Anleitung anzeigen"
LangString TxtToonHandleiding ${LANG_FRENCH}  "Afficher le mode d'emploi"
LangString TxtToonHandleiding ${LANG_SPANISH} "Mostrar el manual"

LangString TxtHandleidingTaal ${LANG_ENGLISH} "en"
LangString TxtHandleidingTaal ${LANG_DUTCH}   "nl"
LangString TxtHandleidingTaal ${LANG_GERMAN}  "de"
LangString TxtHandleidingTaal ${LANG_FRENCH}  "fr"
LangString TxtHandleidingTaal ${LANG_SPANISH} "es"

LangString TxtHandleiding ${LANG_ENGLISH} "Manual"
LangString TxtHandleiding ${LANG_DUTCH}   "Handleiding"
LangString TxtHandleiding ${LANG_GERMAN}  "Anleitung"
LangString TxtHandleiding ${LANG_FRENCH}  "Mode d'emploi"
LangString TxtHandleiding ${LANG_SPANISH} "Manual"

LangString TxtVerwijder ${LANG_ENGLISH} "Uninstall KOGGE Chat"
LangString TxtVerwijder ${LANG_DUTCH}   "KOGGE Chat verwijderen"
LangString TxtVerwijder ${LANG_GERMAN}  "KOGGE Chat deinstallieren"
LangString TxtVerwijder ${LANG_FRENCH}  "Désinstaller KOGGE Chat"
LangString TxtVerwijder ${LANG_SPANISH} "Desinstalar KOGGE Chat"

Function .onInit
  !insertmacro MUI_LANGDLL_DISPLAY
FunctionEnd

Function ToonHandleiding
  Exec '"$INSTDIR\KOGGEChat.exe" -handleiding $(TxtHandleidingTaal)'
FunctionEnd

Function un.onInit
  !insertmacro MUI_UNGETLANGUAGE
FunctionEnd

Section "KOGGE Chat" SecMain
  SectionIn RO
  SetShellVarContext all
  nsExec::Exec 'taskkill /F /IM KOGGEChat.exe'
  Sleep 500
  SetOutPath "$INSTDIR"
  File "build\KOGGEChat.exe"
  File "res\kogge.ico"
  File "res\LICENSE.txt"
  File "res\SPEC.md"
  File "res\SPEC-EN.md"
  File "res\LICENSE-EN.txt"
  SetOutPath "$INSTDIR\manual"
  File "res\manual\MANUAL-*.md"
  SetOutPath "$INSTDIR"
  WriteUninstaller "$INSTDIR\Verwijderen.exe"
  CreateDirectory "$SMPROGRAMS\KOGGE Chat"
  Delete "$SMPROGRAMS\KOGGE Chat\*.lnk"
  CreateShortcut "$SMPROGRAMS\KOGGE Chat\KOGGE Chat.lnk" "$INSTDIR\KOGGEChat.exe" "" "$INSTDIR\kogge.ico"
  CreateShortcut "$SMPROGRAMS\KOGGE Chat\$(TxtHandleiding).lnk" "$INSTDIR\KOGGEChat.exe" "-handleiding $(TxtHandleidingTaal)" "$INSTDIR\kogge.ico"
  CreateShortcut "$SMPROGRAMS\KOGGE Chat\$(TxtVerwijder).lnk" "$INSTDIR\Verwijderen.exe"
  CreateShortcut "$DESKTOP\KOGGE Chat.lnk" "$INSTDIR\KOGGEChat.exe" "" "$INSTDIR\kogge.ico"
  WriteRegStr HKLM "Software\KOGGEChat" "InstallDir" "$INSTDIR"
  WriteRegStr HKLM "${UNINSTKEY}" "DisplayName" "KOGGE Chat ${VERSION}"
  WriteRegStr HKLM "${UNINSTKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKLM "${UNINSTKEY}" "Publisher" "${PUBLISHER}"
  WriteRegStr HKLM "${UNINSTKEY}" "DisplayIcon" "$INSTDIR\kogge.ico"
  WriteRegStr HKLM "${UNINSTKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKLM "${UNINSTKEY}" "UninstallString" '"$INSTDIR\Verwijderen.exe"'
  WriteRegStr HKLM "${UNINSTKEY}" "URLInfoAbout" "https://koggemode.org"
  WriteRegDWORD HKLM "${UNINSTKEY}" "NoModify" 1
  WriteRegDWORD HKLM "${UNINSTKEY}" "NoRepair" 1
  WriteRegDWORD HKLM "${UNINSTKEY}" "EstimatedSize" 8000
SectionEnd

Section "Uninstall"
  SetShellVarContext all
  nsExec::Exec 'taskkill /F /IM KOGGEChat.exe'
  Sleep 500
  Delete "$INSTDIR\KOGGEChat.exe"
  Delete "$INSTDIR\kogge.ico"
  Delete "$INSTDIR\LEESMIJ.txt"
  Delete "$INSTDIR\LICENSE.txt"
  Delete "$INSTDIR\SPEC.md"
  Delete "$INSTDIR\SPEC-EN.md"
  Delete "$INSTDIR\LICENSE-EN.txt"
  Delete "$INSTDIR\manual\MANUAL-*.md"
  RMDir "$INSTDIR\manual"
  Delete "$INSTDIR\Verwijderen.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\KOGGE Chat\*.lnk"
  RMDir "$SMPROGRAMS\KOGGE Chat"
  Delete "$DESKTOP\KOGGE Chat.lnk"
  DeleteRegKey HKLM "${UNINSTKEY}"
  DeleteRegKey HKLM "Software\KOGGEChat"
  ; logboek (Documenten\KOGGE Chat) en instellingen blijven bewaard
SectionEnd
