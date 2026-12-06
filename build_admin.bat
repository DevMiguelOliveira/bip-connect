@echo off
"C:\Program Files (x86)\NSIS\makensis.exe" /V3 "D:\Projetos\Bip-connect\installer\windows\bip-controller-installer.nsis" > "D:\Projetos\Bip-connect\build_admin.log" 2>&1
echo EXIT_ADMIN=%errorlevel% >> "D:\Projetos\Bip-connect\build_admin.log"
