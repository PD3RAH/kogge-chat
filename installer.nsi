Unicode true
!include "MUI2.nsh"
!define APPNAME "KOGGE Chat"
!define VERSION "3.4.3"
!define PUBLISHER "Richard A. Hendriksen, PD3RAH"
!define UNINSTKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\KOGGEChat"

Name "${APPNAME} ${VERSION}"
OutFile "build\KOGGE-Chat-Setup-${VERSION}.exe"
InstallDir "$PROGRAMFILES64\KOGGE Chat"
InstallDirRegKey HKLM "Software\KOGGEChat" "InstallDir"
RequestExecutionLevel admin
SetCompressor /SOLID lzma
BrandingText "KOGGE Chat ${VERSION} · PD3RAH"
VIProductVersion "3.4.3.0"
VIAddVersionKey /LANG=1043 "ProductName" "KOGGE Chat"
VIAddVersionKey /LANG=1043 "CompanyName" "PD3RAH"
VIAddVersionKey /LANG=1043 "FileDescription" "KOGGE Chat installatieprogramma"
VIAddVersionKey /LANG=1043 "FileVersion" "${VERSION}"
VIAddVersionKey /LANG=1043 "LegalCopyright" "(c) Richard A. Hendriksen, PD3RAH - MIT"

!define MUI_ICON "res\kogge.ico"
!define MUI_UNICON "res\kogge.ico"
!define MUI_WELCOMEFINISHPAGE_BITMAP "res\side.bmp"
!define MUI_UNWELCOMEFINISHPAGE_BITMAP "res\side.bmp"
!define MUI_HEADERIMAGE
!define MUI_HEADERIMAGE_RIGHT
!define MUI_HEADERIMAGE_BITMAP "res\header.bmp"
!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TITLE "Welkom bij KOGGE Chat ${VERSION}"
!define MUI_WELCOMEPAGE_TEXT "KOGGE Chat is een smalbandige digimode voor HF waarmee je tekst en foto's uitwisselt, zoals een berichtendienst op je telefoon. Het bericht gaat als klein pakketje de lucht in en wordt bij het tegenstation weer uitgepakt.$\r$\n$\r$\nHet venster is 480 Hz (breed) of 187,5 Hz (smal) breed en blijft daarmee binnen het IARU-bandplan voor smalbandige digimodes.$\r$\n$\r$\nDeze uitvoering werkt met de Icom IC-7300 en IC-9700.$\r$\n$\r$\nKlik op Volgende om verder te gaan."
!define MUI_FINISHPAGE_RUN "$INSTDIR\KOGGEChat.exe"
!define MUI_FINISHPAGE_RUN_TEXT "KOGGE Chat nu starten"
!define MUI_FINISHPAGE_SHOWREADME "$INSTDIR\LEESMIJ.txt"
!define MUI_FINISHPAGE_SHOWREADME_TEXT "LEESMIJ tonen"
!define MUI_FINISHPAGE_SHOWREADME_NOTCHECKED

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "res\LICENSE.txt"
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "Dutch"

Section "KOGGE Chat" SecMain
  SectionIn RO
  SetShellVarContext all
  nsExec::Exec 'taskkill /F /IM KOGGEChat.exe'
  Sleep 500
  SetOutPath "$INSTDIR"
  File "build\KOGGEChat.exe"
  File "res\kogge.ico"
  File "res\LEESMIJ.txt"
  File "res\LICENSE.txt"
  File "res\SPEC.md"
  WriteUninstaller "$INSTDIR\Verwijderen.exe"
  CreateDirectory "$SMPROGRAMS\KOGGE Chat"
  CreateShortcut "$SMPROGRAMS\KOGGE Chat\KOGGE Chat.lnk" "$INSTDIR\KOGGEChat.exe" "" "$INSTDIR\kogge.ico"
  CreateShortcut "$SMPROGRAMS\KOGGE Chat\LEESMIJ.lnk" "$INSTDIR\LEESMIJ.txt"
  CreateShortcut "$SMPROGRAMS\KOGGE Chat\KOGGE Chat verwijderen.lnk" "$INSTDIR\Verwijderen.exe"
  CreateShortcut "$DESKTOP\KOGGE Chat.lnk" "$INSTDIR\KOGGEChat.exe" "" "$INSTDIR\kogge.ico"
  WriteRegStr HKLM "Software\KOGGEChat" "InstallDir" "$INSTDIR"
  WriteRegStr HKLM "${UNINSTKEY}" "DisplayName" "KOGGE Chat ${VERSION}"
  WriteRegStr HKLM "${UNINSTKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKLM "${UNINSTKEY}" "Publisher" "${PUBLISHER}"
  WriteRegStr HKLM "${UNINSTKEY}" "DisplayIcon" "$INSTDIR\kogge.ico"
  WriteRegStr HKLM "${UNINSTKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKLM "${UNINSTKEY}" "UninstallString" '"$INSTDIR\Verwijderen.exe"'
  WriteRegStr HKLM "${UNINSTKEY}" "URLInfoAbout" "https://www.pd3rah.nl"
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
  Delete "$INSTDIR\Verwijderen.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\KOGGE Chat\*.lnk"
  RMDir "$SMPROGRAMS\KOGGE Chat"
  Delete "$DESKTOP\KOGGE Chat.lnk"
  DeleteRegKey HKLM "${UNINSTKEY}"
  DeleteRegKey HKLM "Software\KOGGEChat"
  ; logboek (Documenten\KOGGE Chat) en instellingen blijven bewaard
SectionEnd
