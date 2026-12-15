# DEFENSA - Opcion B (laptop de Luis como servidor). Ejecutar como ADMINISTRADOR.
# Clic derecho > Ejecutar con PowerShell (o: powershell -ExecutionPolicy Bypass -File defensa-1-preparar-red.ps1)
# 1) IP fija 10.10.0.98/28 en "Ethernet" (VLAN 20 Servidores, SW-A1 Fa0/9)
# 2) Firewall: chat 8443, FastAPI 8000 y ping SOLO desde Usuarios Quito y Guayaquil
$ErrorActionPreference = 'Stop'
$nic = 'Ethernet'
netsh interface ipv4 set address name="$nic" static 10.10.0.98 255.255.255.240 10.10.0.97
netsh interface ipv4 set dnsservers name="$nic" static 10.10.0.97 primary
$redes = '10.10.0.0/26','10.10.1.0/26','LocalSubnet'
Remove-NetFirewallRule -DisplayName 'Chat Grupo10*' -ErrorAction SilentlyContinue
New-NetFirewallRule -DisplayName 'Chat Grupo10 - servidor WSS 8443' -Direction Inbound -Protocol TCP -LocalPort 8443 -RemoteAddress $redes -Profile Any -Action Allow | Out-Null
New-NetFirewallRule -DisplayName 'Chat Grupo10 - FastAPI 8000' -Direction Inbound -Protocol TCP -LocalPort 8000 -RemoteAddress $redes -Profile Any -Action Allow | Out-Null
New-NetFirewallRule -DisplayName 'Chat Grupo10 - ping' -Direction Inbound -Protocol ICMPv4 -IcmpType 8 -RemoteAddress $redes -Profile Any -Action Allow | Out-Null
Write-Host ''
Write-Host 'Listo. IP de la laptop:' -ForegroundColor Green
Get-NetIPAddress -InterfaceAlias $nic -AddressFamily IPv4 | Format-Table IPAddress, PrefixLength -AutoSize
Get-NetFirewallRule -DisplayName 'Chat Grupo10*' | Format-Table DisplayName, Enabled -AutoSize
Read-Host 'Enter para cerrar'
