param([switch]$WithEmbeddingGemma)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$Root = Split-Path (Split-Path $PSScriptRoot -Parent) -Parent
Set-Location $Root
python platforms/windows/build.py --check-version
if ($LASTEXITCODE -ne 0) { throw 'Release versions are inconsistent' }
npm ci --prefix platforms/macos --no-audit --no-fund
if ($LASTEXITCODE -ne 0) { throw 'Electron dependencies failed' }
$BuildArguments = @('platforms/windows/build.py')
if ($WithEmbeddingGemma) { $BuildArguments += '--with-embedding-model' }
python @BuildArguments
if ($LASTEXITCODE -ne 0) { throw 'Windows payload build failed' }
$Version = (Get-Content "$Root/version" -Raw).Trim()
if ($Version -notmatch '^\d+\.\d+\.\d+$') { throw 'Invalid version file' }
$Compiler = "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe"
if (-not (Test-Path $Compiler)) { throw 'Install Inno Setup 6 before building the EXE' }
$Suffix = if ($WithEmbeddingGemma) { '-with-embeddinggemma-2' } else { '' }
$CompilerArguments = @("/DAppVersion=$Version", "/DPayloadDir=$Root\dist\windows\payload")
if ($WithEmbeddingGemma) { $CompilerArguments += "/DInstallerSuffix=$Suffix" }
$CompilerArguments += "$Root\platforms\windows\installer.iss"
& $Compiler @CompilerArguments
if ($LASTEXITCODE -ne 0) { throw 'Installer compilation failed' }
$Installer = "$Root\dist\windows\AI-Secretary-Setup-$Version-windows-x64$Suffix.exe"
$Hash = (Get-FileHash -Algorithm SHA256 $Installer).Hash.ToLowerInvariant()
[IO.File]::WriteAllText("$Root\dist\windows\SHA256SUMS", "$Hash  $([IO.Path]::GetFileName($Installer))`n")
Write-Host "Installer ready: $Installer"
