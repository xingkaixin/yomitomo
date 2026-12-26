; Yomitomo Electron -> MyGo Seamless Windows NSIS Migration Include
; Preserves %APPDATA%\@yomitomo\desktop (SQLite DB, ebooks, PDFs, models, logs)
; and Windows Credential Manager entries while replacing the legacy Electron installation.

!macro customInit
  ; electron-updater passes --updated on both quit and restart. MyGo closes the
  ; app in the selected install directory before copying the new files.
  ${GetParameters} $0
  ClearErrors
  ${GetOptions} $0 "--updated" $1
  IfErrors +2
  SetSilent silent
!macroend

!macro customInstall
  ; Remove the legacy electron-builder NSIS uninstall registration so Windows Settings > Apps
  ; does not show duplicate Yomitomo entries.
  ; GUID = UUIDv5("app.yomitomo.desktop", "50e065bc-3134-11e6-9bab-38c9862bdaf3")
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\3b03f8cf-76be-5678-bcef-2b67d2eb70b1"

  ; Remove leftover Electron runtime files in $INSTDIR from previous installation.
  Delete "$INSTDIR\Uninstall Yomitomo.exe"
  Delete "$INSTDIR\v8_context_snapshot.bin"
  Delete "$INSTDIR\snapshot_blob.bin"
  Delete "$INSTDIR\icudtl.dat"
  Delete "$INSTDIR\ffmpeg.dll"
  Delete "$INSTDIR\d3dcompiler_47.dll"
  Delete "$INSTDIR\vk_swiftshader.dll"
  Delete "$INSTDIR\vk_swiftshader_icd.json"
  Delete "$INSTDIR\vulkan-1.dll"
  Delete "$INSTDIR\libEGL.dll"
  Delete "$INSTDIR\libGLESv2.dll"
  Delete "$INSTDIR\chrome_100_percent.pak"
  Delete "$INSTDIR\chrome_200_percent.pak"
  Delete "$INSTDIR\resources.pak"
  Delete "$INSTDIR\LICENSE.electron.txt"
  Delete "$INSTDIR\LICENSES.chromium.html"
  RMDir /r "$INSTDIR\locales"
  RMDir /r "$INSTDIR\resources"

  ; Only a user-requested restart passes --force-run. A normal quit stays closed.
  ${GetParameters} $0
  ClearErrors
  ${GetOptions} $0 "--force-run" $1
  IfErrors +2
  Exec '"$INSTDIR\Yomitomo.exe"'
!macroend
