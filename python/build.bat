@echo off
rem RocoWallhack Python build script: outputs dist\roco-nature-viewer-python.exe
setlocal
cd /d "%~dp0"

if not exist ".venv\Scripts\python.exe" (
    echo [ERROR] .venv not found. Run: python -m venv .venv
    echo         then: .venv\Scripts\python.exe -m pip install -r requirements.txt
    exit /b 1
)

.venv\Scripts\python.exe -m pip install -q -r requirements.txt pyinstaller
if errorlevel 1 (
    echo [ERROR] pip install failed
    exit /b 1
)

.venv\Scripts\python.exe -m PyInstaller --noconfirm --clean --onefile --windowed --name roco-nature-viewer-python --icon "assets\appicon.ico" --add-data "assets;assets" --add-data "rocom_sniff\data;rocom_sniff\data" --hidden-import scapy.layers.inet --hidden-import scapy.layers.inet6 --hidden-import Crypto.Cipher.AES RocoWallhack.py
if errorlevel 1 (
    echo [ERROR] build failed
    exit /b 1
)
echo Build done: dist\roco-nature-viewer-python.exe
