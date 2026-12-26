; Yomitomo Electron -> MyGo Seamless Windows NSIS Migration Include
; Preserves %APPDATA%\@yomitomo\desktop (SQLite DB, ebooks, PDFs, models, logs)
; and Windows Credential Manager entries while replacing the legacy Electron installation.

!macro customInit
  ; Ensure any running Electron or MyGo Yomitomo process exits cleanly before file swap.
  nsExec::ExecToLog 'taskkill /F /IM "Yomitomo.exe" /T'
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
!macroend
