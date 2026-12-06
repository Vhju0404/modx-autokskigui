@echo off
chcp 65001 >nul
setlocal
cd /d "%~dp0"

echo === [1/5] Chay Unit Test Golang ===
go test -count=1 ./...
if errorlevel 1 exit /b 1

echo === [2/5] Build Client .NET 10 Native (game\NroClient250.exe) ===
pushd client
dotnet publish src\NroClientBase.csproj -c Release -r win-x64 --self-contained true -p:PublishAot=false -p:PublishSingleFile=true -p:PublishTrimmed=true -p:IncludeNativeLibrariesForSelfExtract=true -p:EnableCompressionInSingleFile=true -p:DebugType=none -p:DebugSymbols=false "-p:PathMap=%CD%=/src" -o dist -v minimal
if errorlevel 1 (popd & exit /b 1)
copy /Y "dist\NroClient250.exe" "..\game\NroClient250.exe" >nul
..\game\NroClient250.exe --selftest
if errorlevel 1 (popd & exit /b 1)
popd

echo === [3/5] Build Rust Tokio IOCP Multi-Session (game\nro-swarm.exe) ===
set "PATH=%USERPROFILE%\.cargo\bin;C:\Tools\mingw64\bin;%PATH%"
set "RUSTFLAGS=--remap-path-prefix=%USERPROFILE%=/u --remap-path-prefix=%CD%\swarm-rs=/src"
pushd swarm-rs
cargo test
if errorlevel 1 (popd & exit /b 1)
cargo build --release
if errorlevel 1 (popd & exit /b 1)
copy /Y "target\release\nro-swarm.exe" "..\game\nro-swarm.exe" >nul
popd

echo === [4/5] Nhung Icon MOD X - H TEAM va Manifest (go-winres) ===
set WINRES_BIN=%USERPROFILE%\go\bin\go-winres.exe
if not exist "%WINRES_BIN%" set WINRES_BIN=go-winres
where "%WINRES_BIN%" >nul 2>nul
if not errorlevel 1 "%WINRES_BIN%" make --in winres\winres.json --arch amd64

echo === [5/5] Build ModX_HTeam_AutoKSKiGui.exe ===
go build -trimpath -ldflags "-w -s -H windowsgui" -o ModX_HTeam_AutoKSKiGui.exe .
if errorlevel 1 exit /b 1

echo === HOAN TAT! Mo ModX_HTeam_AutoKSKiGui.exe de su dung ===
