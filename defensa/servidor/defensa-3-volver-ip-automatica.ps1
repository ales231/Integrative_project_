# Despues de la defensa: devuelve la IP automatica a "Ethernet" y deja el firewall solo para la red local.
# Ejecutar como ADMINISTRADOR.
netsh interface ipv4 set address name="Ethernet" dhcp
netsh interface ipv4 set dnsservers name="Ethernet" dhcp
Remove-NetFirewallRule -DisplayName 'Chat Grupo10*' -ErrorAction SilentlyContinue
Write-Host 'Listo: IP automatica y reglas del chat quitadas.' -ForegroundColor Green
Read-Host 'Enter para cerrar'
