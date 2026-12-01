$ErrorActionPreference = "Stop"

$Repo = "adityajha-coder/maxout"
$ApiUrl = "https://api.github.com/repos/$Repo/releases/latest"

Write-Host "Fetching latest MaxOut release metadata..."
$Headers = @{ "User-Agent" = "maxout-installer" }
try {
  $Release = Invoke-RestMethod -Uri $ApiUrl -Headers $Headers
} catch {
  Write-Error "No published release found yet at https://github.com/$Repo/releases. Push a tag (e.g. v0.1.0) or trigger the Release workflow first."
  exit 1
}

$Asset = $Release.assets | Where-Object { $_.name -match '\.exe$' -and $_.name -notmatch 'engine-' } | Select-Object -First 1
if (-not $Asset) {
  $Asset = $Release.assets | Where-Object { $_.name -match '\.msi$' } | Select-Object -First 1
}

if (-not $Asset) {
  Write-Error "Could not find a Windows installer (.exe or .msi) in release $($Release.tag_name)."
  exit 1
}

$Dest = Join-Path $env:TEMP $Asset.name
Write-Host "Downloading $($Asset.name) ($($Release.tag_name))..."
Invoke-WebRequest -Uri $Asset.browser_download_url -OutFile $Dest -Headers $Headers

Write-Host "Launching installer: $Dest"
Start-Process -FilePath $Dest -Wait
Write-Host "MaxOut installation finished."

