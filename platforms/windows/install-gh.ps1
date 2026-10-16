$ErrorActionPreference = 'Stop'

# Self-hosted Windows runners do not include GitHub CLI. Pin the official
# release archive so publication cannot execute an unverified download.
$version = '2.102.0'
$expectedSha256 = 'ae64e556ecc240b200f7eba60d550e4bb60d78e860e69dd88c449405b86067f4'
$archive = Join-Path $env:RUNNER_TEMP "gh-$version-windows-amd64.zip"
$destination = Join-Path $env:RUNNER_TEMP "gh-$version-windows-amd64"
$url = "https://github.com/cli/cli/releases/download/v$version/gh_${version}_windows_amd64.zip"

Invoke-WebRequest -Uri $url -OutFile $archive -MaximumRedirection 5
$actualSha256 = (Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash.ToLowerInvariant()
if ($actualSha256 -ne $expectedSha256) { throw "GitHub CLI archive checksum mismatch: $actualSha256" }
Expand-Archive -LiteralPath $archive -DestinationPath $destination -Force
$executables = @(Get-ChildItem -LiteralPath $destination -Filter gh.exe -Recurse -File)
if ($executables.Count -ne 1) { throw 'Expected exactly one GitHub CLI executable' }
$directory = $executables[0].DirectoryName
Add-Content -LiteralPath $env:GITHUB_PATH -Value $directory
& $executables[0].FullName --version
if ($LASTEXITCODE -ne 0) { throw 'GitHub CLI failed to start' }
