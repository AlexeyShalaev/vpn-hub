# One JSON object per line: file name, name for people, icon.
$ErrorActionPreference = 'SilentlyContinue'
[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false
Add-Type -AssemblyName System.Drawing
$shell = New-Object -ComObject WScript.Shell
$found = @{}
function Show($path, $name) {
  if (-not $path -or $path -notlike '*.exe' -or -not (Test-Path -LiteralPath $path)) { return }
  $file = [IO.Path]::GetFileName($path)
  if ($found[$file] -or $path -like "$env:windir\*" -or $file -match '^(unins|uninstall|setup|vpnhub)') { return }
  $found[$file] = $true
  $icon = ''
  $picture = [Drawing.Icon]::ExtractAssociatedIcon($path)
  if ($picture) {
    $bytes = New-Object IO.MemoryStream
    $picture.ToBitmap().Save($bytes, [Drawing.Imaging.ImageFormat]::Png)
    $icon = [Convert]::ToBase64String($bytes.ToArray())
  }
  [Console]::WriteLine((@{ file = $file; name = $name; icon = $icon } | ConvertTo-Json -Compress))
}
foreach ($menu in 'CommonPrograms', 'Programs') {
  Get-ChildItem -LiteralPath ([Environment]::GetFolderPath($menu)) -Filter *.lnk -Recurse |
    ForEach-Object { Show $shell.CreateShortcut($_.FullName).TargetPath $_.BaseName }
}
Get-Process | Where-Object { $_.MainWindowHandle -ne 0 } | ForEach-Object {
  $name = $_.Description
  if (-not $name) { $name = $_.ProcessName }
  Show $_.Path $name
}
