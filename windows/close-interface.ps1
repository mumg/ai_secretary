# Runs before the old installation is removed. Never terminate an unrelated
# process that happens to have the same executable name.
param([Parameter(Mandatory = $true)][string]$Application)
$ErrorActionPreference = 'Stop'

try {
    $Expected = [IO.Path]::GetFullPath($Application)
    $Filter = "Name = 'AI Secretary.exe'"
    function InstalledProcesses {
        $Candidates = @(Get-CimInstance Win32_Process -Filter $Filter)
        foreach ($Candidate in $Candidates) {
            if (-not $Candidate.ExecutablePath) {
                throw 'Cannot identify the running AI Secretary process.'
            }
            if ([string]::Equals([IO.Path]::GetFullPath($Candidate.ExecutablePath), $Expected, [StringComparison]::OrdinalIgnoreCase)) {
                $Candidate
            }
        }
    }

    $Running = @(InstalledProcesses)
    if ($Running.Count -eq 0) { exit 0 }
    foreach ($Entry in $Running) {
        try {
            $Process = [Diagnostics.Process]::GetProcessById($Entry.ProcessId)
            if ($Process.MainWindowHandle -ne [IntPtr]::Zero) {
                [void]$Process.CloseMainWindow()
            }
        } catch [ArgumentException] {
            # It exited between enumeration and the close request.
        }
    }
    $Deadline = [DateTime]::UtcNow.AddSeconds(20)
    while ([DateTime]::UtcNow -lt $Deadline) {
        if (@(InstalledProcesses).Count -eq 0) { exit 0 }
        Start-Sleep -Milliseconds 250
    }
    throw 'AI Secretary is still running after the close request.'
} catch {
    Write-Output $_.Exception.Message
    exit 1
}
