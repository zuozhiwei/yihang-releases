Unicode true
RequestExecutionLevel user
ManifestDPIAware true
SetCompressor /FINAL zlib
CRCCheck force
!include "MUI2.nsh"
!include "FileFunc.nsh"
!include "x64.nsh"
!include "WinVer.nsh"
!include "Win\COM.nsh"

!ifdef OFFICIAL
!define NAME "一行"
!define OLDNAME "全栈学徒营"
Var StageUpdate
!define APP "$INSTDIR\App\AllstackDesktop.exe"
!define KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\AllstackDesktop"
InstallDir "$LOCALAPPDATA\Programs\AllstackDesktop"
!else
!define NAME "一行（试用版）"
!define OLDNAME "全栈学徒营（试用版）"
!define APP "$INSTDIR\App\AllstackTrial.exe"
!define KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\AllstackTrial"
InstallDir "$LOCALAPPDATA\Programs\AllstackTrial"
!endif
!define WV "Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"
Name "${NAME}"
OutFile "${STAGE}/trial.exe"
ShowInstDetails nevershow
ShowUninstDetails nevershow
BrandingText "${NAME}   v${VERSION}   /   Windows x64"
VIProductVersion "${NUMERIC_VERSION}"
VIAddVersionKey /LANG=2052 "ProductName" "${NAME}"
VIAddVersionKey /LANG=2052 "FileDescription" "${NAME} Windows x64 离线安装程序"
VIAddVersionKey /LANG=2052 "FileVersion" "${VERSION}"
VIAddVersionKey /LANG=2052 "ProductVersion" "${VERSION}"
VIAddVersionKey /LANG=2052 "LegalCopyright" "一行"

!define MUI_ICON "${STAGE}/trial.ico"
!define MUI_UNICON "${STAGE}/trial.ico"
!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TITLE "安装「${NAME}」"
!define MUI_WELCOMEPAGE_TEXT "从第一行代码开始。$\r$\n$\r$\n无需注册即可打开学习地图。安装包已包含课程、练习题和网页验收组件，学习进度保存在这台电脑上。$\r$\n$\r$\n如果电脑缺少 WebView2，安装程序会提示你使用随包提供的 Microsoft 运行时。$\r$\n$\r$\n安装前请先退出正在运行的学习器。"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_TITLE "安装完成"
!ifdef OFFICIAL
!define MUI_FINISHPAGE_TEXT "从学习地图的第一关“找到学习目录”开始。联网时会同步已发布的课程，你也可以在“账号与设置”中开启离线练习。"
!else
!define MUI_FINISHPAGE_TEXT "打开学习地图，试试第一关“找到学习目录”。$\r$\n$\r$\n首次启动默认开启离线练习。准备同步时，在“账号与设置”中确认服务器地址，再关闭离线练习。"
!endif
!define MUI_FINISHPAGE_RUN "${APP}"
!define MUI_FINISHPAGE_RUN_TEXT "打开「${NAME}」"
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"

Function .onInit
  ${IfNot} ${IsNativeAMD64}
  ${OrIfNot} ${AtLeastWin10}
    MessageBox MB_OK|MB_ICONSTOP "请在 Windows 10 或 11 的 x64 电脑上安装此版本。"
    Abort
  ${EndIf}
FunctionEnd

; Only remove shortcuts that target this installation without arguments.
; Read the saved path (SLGP_RAWPATH) without resolving or launching the link.
!macro DeleteOwnedLink link
  ${If} ${FileExists} "${link}"
    StrCpy $9 0
    !insertmacro ComHlpr_CreateInProcInstance ${CLSID_ShellLink} ${IID_IShellLink} r5 ""
    ${If} $5 P<> 0
      ${IUnknown::QueryInterface} $5 '("${IID_IPersistFile}",.r6)'
      ${If} $6 P<> 0
        ${IPersistFile::Load} $6 '("${link}",0).r7'
        ${If} $7 = 0
          ${IShellLink::GetPath} $5 '(.r8,${NSIS_MAX_STRLEN},0,4).r7'
          ${If} $7 = 0
          ${AndIf} $8 == "${APP}"
            ${IShellLink::GetArguments} $5 '(.r8,${NSIS_MAX_STRLEN}).r7'
            ${If} $7 = 0
            ${AndIf} $8 == ""
              StrCpy $9 1
            ${EndIf}
          ${EndIf}
        ${EndIf}
        ${IUnknown::Release} $6 ""
      ${EndIf}
      ${IUnknown::Release} $5 ""
    ${EndIf}
    ${If} $9 == 1
      Delete "${link}"
    ${EndIf}
  ${EndIf}
!macroend

!macro InstallLink folder
  ${IfNot} ${FileExists} "${folder}\${NAME}.lnk"
    ClearErrors
    CreateShortcut "${folder}\${NAME}.lnk" "${APP}"
    ${IfNot} ${Errors}
      !insertmacro DeleteOwnedLink "${folder}\${OLDNAME}.lnk"
    ${EndIf}
  ${EndIf}
!macroend

Section "${NAME}"
  SetShellVarContext current
  SetRegView 64
  !ifdef OFFICIAL
    ; The running app already has WebView2. In update mode unpack only into
    ; the temporary /D directory. Do not redirect shortcuts or the uninstaller.
    ${If} ${Silent}
      ${GetParameters} $0
      ClearErrors
      ${GetOptions} $0 "/ALLSTACK-STAGE" $1
      ${IfNot} ${Errors}
        StrCpy $StageUpdate "1"
        Goto extractPayload
      ${EndIf}
    ${EndIf}
  !endif
  ReadRegStr $0 HKLM "SOFTWARE\WOW6432Node\${WV}" "pv"
  ${If} $0 == ""
  ${OrIf} $0 == "0.0.0.0"
    ReadRegStr $0 HKCU "Software\${WV}" "pv"
  ${EndIf}
  ${If} $0 == ""
  ${OrIf} $0 == "0.0.0.0"
    MessageBox MB_YESNO|MB_ICONQUESTION "学习器需要 Microsoft Edge WebView2 Runtime 才能显示课程。现在安装随包提供的运行时吗？" /SD IDNO IDYES installRuntime
    Abort "尚未安装 WebView2，已停止安装学习器。"
    installRuntime:
    DetailPrint "正在准备 Microsoft Edge WebView2 Runtime…"
    InitPluginsDir
    SetCompress off
    File /oname=$PLUGINSDIR\MicrosoftEdgeWebView2RuntimeInstallerX64.exe "${WEBVIEW}"
    SetCompress auto
    ClearErrors
    ExecWait '"$PLUGINSDIR\MicrosoftEdgeWebView2RuntimeInstallerX64.exe" /silent /install' $0
    ${If} ${Errors}
    ${OrIf} $0 != 0
      MessageBox MB_OK|MB_ICONSTOP "WebView2 安装未完成。请先安装 Microsoft Edge WebView2 Runtime，再运行本安装包。"
      Abort
    ${EndIf}
  ${EndIf}
  !ifdef OFFICIAL
    extractPayload:
  !endif
  DetailPrint "正在安装学习器和离线课程…"
  ClearErrors
  !include "${STAGE}/install.nsh"
  !ifdef OFFICIAL
    ${If} $StageUpdate == "1"
      WriteUninstaller "$INSTDIR\Uninstall.exe"
      FileOpen $0 "$INSTDIR\update-version.txt" w
      FileWrite $0 "${VERSION}"
      FileClose $0
      ${If} ${Errors}
        SetErrorLevel 2
        Abort
      ${EndIf}
      Return
    ${EndIf}
  !endif
  SetOutPath "$INSTDIR\App"
  !insertmacro InstallLink "$SMPROGRAMS"
  !insertmacro InstallLink "$DESKTOP"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  WriteRegStr HKCU "${KEY}" "DisplayName" "${NAME}"
  WriteRegStr HKCU "${KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${KEY}" "DisplayIcon" "${APP}"
  WriteRegStr HKCU "${KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${KEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegDWORD HKCU "${KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${KEY}" "NoRepair" 1
SectionEnd

Section "Uninstall"
  SetShellVarContext current
  SetRegView 64
  !insertmacro DeleteOwnedLink "$SMPROGRAMS\${NAME}.lnk"
  !insertmacro DeleteOwnedLink "$DESKTOP\${NAME}.lnk"
  !insertmacro DeleteOwnedLink "$SMPROGRAMS\${OLDNAME}.lnk"
  !insertmacro DeleteOwnedLink "$DESKTOP\${OLDNAME}.lnk"
  !include "${STAGE}/remove.nsh"
  DeleteRegKey HKCU "${KEY}"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
SectionEnd
