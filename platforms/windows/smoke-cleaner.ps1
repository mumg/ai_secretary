# This script owns only its synthetic fixture; it never cleans an existing installation.
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$Repo = Split-Path (Split-Path $PSScriptRoot -Parent) -Parent
$Key = 'HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall\{D7C76C6A-1829-4BE8-B54E-026615D011EE}_is1'
$Data = Join-Path $env:ProgramData 'AI Secretary'
$Names = @('AISecretaryDatabase','AISecretaryWorker','FictionalCleanerUnrelated')
if ((Test-Path -LiteralPath $Key) -or (Test-Path -LiteralPath $Data) -or @(Get-Service 'AISecretary*' -ErrorAction SilentlyContinue).Count -or (Get-Service 'FictionalCleanerUnrelated' -ErrorAction SilentlyContinue)) {throw 'Cleaner smoke test requires a clean, disposable runner'}
$Fixture = Join-Path $env:RUNNER_TEMP ('AISecretary-Cleaner-Smoke-' + [Guid]::NewGuid())
$Root = Join-Path $Fixture 'Проверка Cleaner'
$Sibling = $Root + '-other'
$Events = Join-Path $Fixture 'service-events.txt'
$Desktop = [Environment]::GetFolderPath('CommonDesktopDirectory')
$Shortcut = Join-Path $Desktop 'AI Секретарь Cleaner Smoke.lnk'
$OtherShortcut = Join-Path $Desktop 'Fictional Cleaner unrelated.lnk'
$RuleNames = @('AISecretary-Cleaner-Smoke-80','AISecretary-Cleaner-Smoke-443','AISecretary-Cleaner-Smoke-unrelated')
$Cleaner = @(Get-ChildItem -LiteralPath "$Repo/dist/windows/cleaner" -Filter '*.exe')
if ($Cleaner.Count -ne 1) {throw 'Exactly one cleaner EXE is required'}
$Cleaner = $Cleaner[0].FullName
function Put([string]$Path,[string]$Content){[IO.Directory]::CreateDirectory((Split-Path $Path -Parent))|Out-Null;[IO.File]::WriteAllText($Path,$Content)}
function Fingerprints([string]$Path){return @(Get-ChildItem -LiteralPath $Path -File -Recurse | Sort-Object FullName | ForEach-Object { $_.FullName+':'+(Get-FileHash -LiteralPath $_.FullName -Algorithm SHA256).Hash }) -join "`n"}
try {
 Put "$Root/backend/improver.exe" 'synthetic non-executable payload'
 Put "$Root/desktop/AI Secretary.exe" 'synthetic non-executable payload'
 Put "$Root/unins000.exe" 'corrupted uninstaller; must never be launched'
 Put "$Root/unins000.dat" 'corrupted uninstall log'
 Put "$Root/secretary-config.json" '{"synthetic":true}'
 Put "$Root/operator-note.txt" 'synthetic operator note'
 Put "$Data/.cleaner-smoke-owned" $Fixture
 foreach($File in @('postgres/PG_VERSION','postgres/base/synthetic','connection.json','secrets/master-key','certificates/client.p12','models/synthetic.gguf')){Put (Join-Path $Data $File) ('synthetic protected data: '+$File)}
 $Before = Fingerprints $Data
 New-Item -Path $Key -Force | Out-Null
 Set-ItemProperty -LiteralPath $Key -Name InstallLocation -Value $Root
 Set-ItemProperty -LiteralPath $Key -Name UninstallString -Value ('"'+$Root+'\unins000.exe"')
 New-Item -ItemType Directory -Path "$Root/services","$Sibling/services" -Force | Out-Null
 Push-Location "$Repo/platforms/windows"
 try{go build -o "$Fixture/testservice.exe" ./internal/cleaner/testservice;if($LASTEXITCODE -ne 0){throw 'Service fixture build failed'}}finally{Pop-Location}
 foreach($Name in $Names){
  $Exe = if($Name -eq 'FictionalCleanerUnrelated'){Join-Path $Sibling 'services/unrelated.exe'}else{Join-Path $Root "services/$Name.exe"}
  Copy-Item -LiteralPath "$Fixture/testservice.exe" -Destination $Exe
  New-Service -Name $Name -BinaryPathName ('"'+$Exe+'" --name '+$Name+' --log "'+$Events+'"') -StartupType Manual | Out-Null
  Start-Service -Name $Name
  $Controller=Get-Service $Name;try{$Controller.WaitForStatus('Running',[TimeSpan]::FromSeconds(15))}finally{$Controller.Dispose()}
 }
 . "$PSScriptRoot/shortcut-utils.ps1"
 [AISecretary.ShortcutReader]::Create($Shortcut,(Join-Path $Root 'desktop\AI Secretary.exe'))
 [AISecretary.ShortcutReader]::Create($OtherShortcut,(Join-Path $env:WINDIR 'System32\notepad.exe'))
 foreach($Port in @('80','443')){New-NetFirewallRule -Name "AISecretary-Cleaner-Smoke-$Port" -DisplayName "AISecretary-HTTPS-$Port" -Direction Inbound -Action Allow -Protocol TCP -LocalPort $Port | Out-Null}
 New-NetFirewallRule -Name $RuleNames[2] -DisplayName 'Fictional unrelated rule' -Direction Inbound -Action Block -Protocol TCP -LocalPort 65530 | Out-Null
 $Preview = & $Cleaner --dry-run --language en
 if($LASTEXITCODE -ne 0){throw 'Cleaner preview failed'}
 $Plan=($Preview -join "`n")|ConvertFrom-Json
 if($Plan.program_directory -ne $Root -or $Plan.services.Count -ne 2){throw 'Auto-detection did not find the fixture'}
 if((Fingerprints $Data) -ne $Before -or -not (Test-Path "$Root/backend/improver.exe") -or (Get-Service AISecretaryWorker).Status -ne 'Running'){throw 'Preview changed installation or data'}
 [GC]::Collect();[GC]::WaitForPendingFinalizers()
 & $Cleaner --yes --language en
 if($LASTEXITCODE -ne 0){throw 'Cleaner removal failed'}
 if(Test-Path "$Root/unins000.exe"){throw 'Corrupt uninstaller remains'}
 if(Test-Path "$Root/backend/improver.exe"){throw 'Program payload remains'}
 if(Test-Path -LiteralPath $Key){throw 'Installation registry remains'}
 if(@(Get-Service 'AISecretary*' -ErrorAction SilentlyContinue).Count){throw 'Product services remain'}
 if((Get-Service FictionalCleanerUnrelated).Status -ne 'Running'){throw 'Unrelated service was stopped'}
 if((Fingerprints $Data) -ne $Before){throw 'Persistent data changed'}
 if(-not(Test-Path "$Root/secretary-config.json") -or -not(Test-Path "$Root/operator-note.txt")){throw 'Retained configuration was removed'}
 if((Test-Path -LiteralPath $Shortcut) -or -not(Test-Path -LiteralPath $OtherShortcut)){throw 'Shortcut ownership check failed'}
 if(Get-NetFirewallRule -Name $RuleNames[0],$RuleNames[1] -ErrorAction SilentlyContinue){throw 'Owned firewall rules remain'}
 if(-not(Get-NetFirewallRule -Name $RuleNames[2] -ErrorAction SilentlyContinue)){throw 'Unrelated firewall rule removed'}
 $Order=[IO.File]::ReadAllText($Events)
 if($Order.IndexOf('AISecretaryWorker:stopped') -lt 0 -or $Order.IndexOf('AISecretaryDatabase:stopped') -lt $Order.IndexOf('AISecretaryWorker:stopped')){throw 'Database was stopped before the worker'}
 & $Cleaner --yes --language en
 if($LASTEXITCODE -ne 0 -or (Fingerprints $Data) -ne $Before){throw 'Repeated cleanup changed preserved data'}
 Write-Host 'Cleaner smoke passed: corrupt uninstaller, running services, registry, shortcuts, firewall, preserved data, idempotency.'
} finally {
 foreach($Name in $Names){if(Get-Service $Name -ErrorAction SilentlyContinue){Stop-Service $Name -ErrorAction Stop;sc.exe delete $Name | Out-Null}}
 foreach($Rule in $RuleNames){Get-NetFirewallRule -Name $Rule -ErrorAction SilentlyContinue | Remove-NetFirewallRule -ErrorAction Stop}
 foreach($Path in @($Shortcut,$OtherShortcut)){if(Test-Path -LiteralPath $Path){Remove-Item -LiteralPath $Path -Force}}
 if(Test-Path -LiteralPath $Key){Remove-Item -LiteralPath $Key -Recurse -Force}
 if((Test-Path "$Data/.cleaner-smoke-owned") -and [IO.File]::ReadAllText("$Data/.cleaner-smoke-owned") -eq $Fixture){Remove-Item -LiteralPath $Data -Recurse -Force}
 if(Test-Path -LiteralPath $Fixture){Remove-Item -LiteralPath $Fixture -Recurse -Force}
}
