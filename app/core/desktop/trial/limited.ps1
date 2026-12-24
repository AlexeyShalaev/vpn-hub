# Talks to the service as a new ordinary user of this computer.
param([string]$Program)
$ErrorActionPreference = 'Stop'
$password = [guid]::NewGuid().ToString() + 'aA1!'
$secret = ConvertTo-SecureString $password -AsPlainText -Force
New-LocalUser vpnhub-trial -Password $secret | Out-Null
Add-LocalGroupMember -SID S-1-5-32-545 -Member vpnhub-trial
try {
  $dir = "$env:PUBLIC\vpnhub-trial"
  New-Item -ItemType Directory -Force $dir | Out-Null
  '{"id": 1, "method": "device"}' | Set-Content -Encoding ascii "$dir\in.txt"
  Set-Content -Encoding ascii "$dir\try.cmd" @"
"$Program\vpnhub-service.exe" bridge < "$dir\in.txt"
"$Program\cli\vpnhub.exe" --json
dir "%ProgramData%\VPN Hub\store" >nul 2>&1 && echo STORE OPEN || echo STORE CLOSED
"@
  $who = New-Object Management.Automation.PSCredential "$env:COMPUTERNAME\vpnhub-trial", $secret
  Start-Process cmd.exe -ArgumentList '/c', "$dir\try.cmd" -Credential $who -WorkingDirectory $dir -Wait `
    -RedirectStandardOutput "$dir\out.txt" -RedirectStandardError "$dir\err.txt"
  Get-Content "$dir\out.txt", "$dir\err.txt"
} finally {
  Remove-LocalUser vpnhub-trial
}
