# Brings the network of the machine back after a trial that did not end well, and tells what was wrong with it.
# Without the network GitHub would never get the log.
function Look($when) {
  "== $when, $(Get-Date -Format T)"
  Get-NetAdapter -IncludeHidden | Where-Object Status -ne 'Not Present' | Format-Table Name, InterfaceDescription, Status, ifIndex -AutoSize | Out-String -Width 200
  Get-NetRoute -AddressFamily IPv4 | Where-Object DestinationPrefix -in '0.0.0.0/0', '0.0.0.0/1', '128.0.0.0/1' | Format-Table | Out-String -Width 200
  sc.exe queryex VPNHub
  # not 1.1.1.1: the lock may take it for the server of another VPN, because the relay of the trial calls it
  "internet: $((Test-NetConnection github.com -Port 443 -WarningAction SilentlyContinue).TcpTestSucceeded)"
}
Look 'as it was'
taskkill /F /IM trial.exe 2>$null
# the other VPN of beside_test.go may have taken everything, and its server has ended with the trial
sc.exe stop 'WireGuardTunnel$corp0'
sc.exe delete 'WireGuardTunnel$corp0'
sc.exe stop VPNHub
Start-Sleep 25
Look 'without the VPN'
sc.exe failure VPNHub reset= 0 actions= none/0
taskkill /F /IM vpnhub-service.exe 2>$null
& "$env:ProgramFiles\VPN Hub\vpnhub-service.exe" open
Get-NetAdapter | Where-Object Status -eq 'Disabled' | Enable-NetAdapter -Confirm:$false
Start-Sleep 5
ipconfig /renew | Out-Null
Look 'at the end'
