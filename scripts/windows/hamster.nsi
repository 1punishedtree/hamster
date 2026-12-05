Unicode true

!include "MUI2.nsh"

!ifndef APP_VERSION
  !define APP_VERSION "1.0.0"
!endif
!ifndef EXE
  !error "EXE must point at Hamster.exe"
!endif
!ifndef OUTFILE
  !error "OUTFILE must be set"
!endif

Name "Hamster"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\Hamster"
RequestExecutionLevel user
SetCompressor /SOLID lzma

!define MUI_ABORTWARNING

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "SimpChinese"
!insertmacro MUI_LANGUAGE "English"

Section "Hamster"
  SetOutPath $INSTDIR
  File "${EXE}"
  WriteUninstaller "$INSTDIR\Uninstall.exe"

  CreateDirectory "$SMPROGRAMS\Hamster"
  CreateShortcut "$SMPROGRAMS\Hamster\Hamster.lnk" "$INSTDIR\Hamster.exe"
  CreateShortcut "$SMPROGRAMS\Hamster\Uninstall.lnk" "$INSTDIR\Uninstall.exe"

  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Hamster" "DisplayName" "Hamster"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Hamster" "DisplayVersion" "${APP_VERSION}"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Hamster" "Publisher" "Hamster"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Hamster" "UninstallString" "$\"$INSTDIR\Uninstall.exe$\""
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Hamster" "NoModify" 1
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Hamster" "NoRepair" 1
SectionEnd

Section "Uninstall"
  Delete "$INSTDIR\Hamster.exe"
  Delete "$INSTDIR\Uninstall.exe"
  Delete "$SMPROGRAMS\Hamster\Hamster.lnk"
  Delete "$SMPROGRAMS\Hamster\Uninstall.lnk"
  RMDir "$SMPROGRAMS\Hamster"
  RMDir "$INSTDIR"
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Hamster"
SectionEnd
