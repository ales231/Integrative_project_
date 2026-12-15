#!/bin/sh
# =====================================================================
# Raspberry Pi 3 – OpenWrt – Router central (Grupo 10 y Grupo 4)
# Router-on-a-stick: eth0 = trunk 802.1Q con las 8 VLAN · wlan0 = Internet (NAT)
#
# CÓMO USAR (con OpenWrt recién instalado):
#  1. Conecte una laptop con cable DIRECTO al puerto Ethernet de la Raspberry.
#     La laptop recibe IP por DHCP (192.168.1.x).  Entre:  ssh root@192.168.1.1
#  2. Copie este archivo a la Raspberry (o péguelo):  scp Raspberry-OpenWrt.sh root@192.168.1.1:/tmp/
#  3. Tenga a mano el nombre y la clave del hotspot (2,4 GHz, WPA2): el script los pregunta.
#  4. Ejecute:  sh /tmp/Raspberry-OpenWrt.sh     → al final pide la contraseña de root.
#  5. Se reinicia. Se puede seguir entrando de DOS formas:
#     a) Rescate (en casa, sin switch): laptop con cable directo a la Raspberry,
#        recibe IP por DHCP → ssh root@192.168.1.1  (va sin etiqueta = VLAN nativa 999,
#        que en los switches no tiene puertos activos).
#     b) Red del proyecto: laptop en SW-A1 Fa0/17 (VLAN 99) con IP fija 10.10.0.120/28,
#        gateway 10.10.0.113 → ssh root@10.10.0.113
#  6. Respaldo: System → Backup/Flash firmware → Generate archive (o sysupgrade -b).
# =====================================================================

# El nombre y la clave del Wi-Fi (hotspot del celular, 2,4 GHz, WPA2) se piden al
# ejecutar el script: no quedan escritos en este archivo.
WIFI_ENC='psk2'
printf 'Nombre (SSID) del Wi-Fi con Internet: '; read -r WIFI_SSID
printf 'Clave del Wi-Fi: '; read -r WIFI_KEY; clear 2>/dev/null || printf '\033[2J\033[H'
[ -n "$WIFI_SSID" ] || { echo "Falta el nombre del Wi-Fi"; exit 1; }

set -e
echo ">> Nombre del equipo"
uci set system.@system[0].hostname='R-CENTRAL'
uci set system.@system[0].zonename='America/Guayaquil'
uci set system.@system[0].timezone='<-05>5'
uci commit system

echo ">> Red: subinterfaces 802.1Q sobre eth0"
cat > /etc/config/network <<'EOF'
config interface 'loopback'
	option device 'lo'
	option proto 'static'
	option ipaddr '127.0.0.1'
	option netmask '255.0.0.0'

config device
	option name 'eth0'

config device
	option type '8021q'
	option ifname 'eth0'
	option vid '10'
	option name 'eth0.10'
config device
	option type '8021q'
	option ifname 'eth0'
	option vid '20'
	option name 'eth0.20'
config device
	option type '8021q'
	option ifname 'eth0'
	option vid '30'
	option name 'eth0.30'
config device
	option type '8021q'
	option ifname 'eth0'
	option vid '99'
	option name 'eth0.99'
config device
	option type '8021q'
	option ifname 'eth0'
	option vid '110'
	option name 'eth0.110'
config device
	option type '8021q'
	option ifname 'eth0'
	option vid '120'
	option name 'eth0.120'
config device
	option type '8021q'
	option ifname 'eth0'
	option vid '130'
	option name 'eth0.130'
config device
	option type '8021q'
	option ifname 'eth0'
	option vid '199'
	option name 'eth0.199'

# ---------------- Quito (10.10.0.0/24) ----------------
config interface 'q_usr'
	option device 'eth0.10'
	option proto 'static'
	option ipaddr '10.10.0.1'
	option netmask '255.255.255.192'
config interface 'q_inv'
	option device 'eth0.30'
	option proto 'static'
	option ipaddr '10.10.0.65'
	option netmask '255.255.255.224'
config interface 'q_srv'
	option device 'eth0.20'
	option proto 'static'
	option ipaddr '10.10.0.97'
	option netmask '255.255.255.240'
config interface 'q_adm'
	option device 'eth0.99'
	option proto 'static'
	option ipaddr '10.10.0.113'
	option netmask '255.255.255.240'

# ---------------- Guayaquil (10.10.1.0/24) ----------------
config interface 'g_usr'
	option device 'eth0.110'
	option proto 'static'
	option ipaddr '10.10.1.1'
	option netmask '255.255.255.192'
config interface 'g_inv'
	option device 'eth0.130'
	option proto 'static'
	option ipaddr '10.10.1.65'
	option netmask '255.255.255.224'
config interface 'g_srv'
	option device 'eth0.120'
	option proto 'static'
	option ipaddr '10.10.1.97'
	option netmask '255.255.255.248'
config interface 'g_adm'
	option device 'eth0.199'
	option proto 'static'
	option ipaddr '10.10.1.105'
	option netmask '255.255.255.248'

# ---------------- Rescate: eth0 sin etiqueta (VLAN nativa 999) ----------------
config interface 'rescate'
	option device 'eth0'
	option proto 'static'
	option ipaddr '192.168.1.1'
	option netmask '255.255.255.0'

# ---------------- Internet por Wi-Fi ----------------
config interface 'wwan'
	option proto 'dhcp'
EOF

echo ">> DHCP (solo usuarios e invitados) y DNS"
cat > /etc/config/dhcp <<'EOF'
config dnsmasq
	option domainneeded '1'
	option boguspriv '1'
	option localise_queries '1'
	option rebind_protection '1'
	option local '/lan/'
	option domain 'lan'
	option expandhosts '1'
	option authoritative '1'
	option readethers '1'
	option leasefile '/tmp/dhcp.leases'
	option localservice '1'

# "start" se cuenta desde la dirección de red; "limit" es cuántas IP reparte.
config dhcp 'q_usr'
	option interface 'q_usr'
	option start '11'
	option limit '52'
	option leasetime '12h'
config dhcp 'q_inv'
	option interface 'q_inv'
	option start '11'
	option limit '20'
	option leasetime '2h'
config dhcp 'g_usr'
	option interface 'g_usr'
	option start '11'
	option limit '52'
	option leasetime '12h'
config dhcp 'g_inv'
	option interface 'g_inv'
	option start '11'
	option limit '20'
	option leasetime '2h'
config dhcp 'q_srv'
	option interface 'q_srv'
	option ignore '1'
config dhcp 'q_adm'
	option interface 'q_adm'
	option ignore '1'
config dhcp 'g_srv'
	option interface 'g_srv'
	option ignore '1'
config dhcp 'g_adm'
	option interface 'g_adm'
	option ignore '1'
config dhcp 'rescate'
	option interface 'rescate'
	option start '100'
	option limit '20'
	option leasetime '1h'
config dhcp 'wwan'
	option interface 'wwan'
	option ignore '1'

config odhcpd 'odhcpd'
	option maindhcp '0'
	option leasefile '/tmp/hosts/odhcpd'
	option leasetrigger '/usr/sbin/odhcpd-update'
	option loglevel '4'
EOF

echo ">> Firewall"
cat > /etc/config/firewall <<'EOF'
config defaults
	option syn_flood '1'
	option input 'REJECT'
	option output 'ACCEPT'
	option forward 'REJECT'

# ---------------- Zonas ----------------
config zone
	option name 'wan'
	list network 'wwan'
	option input 'REJECT'
	option output 'ACCEPT'
	option forward 'REJECT'
	option masq '1'
	option mtu_fix '1'
config zone
	option name 'usuarios'
	list network 'q_usr'
	list network 'g_usr'
	option input 'REJECT'
	option output 'ACCEPT'
	option forward 'REJECT'
config zone
	option name 'invitados'
	list network 'q_inv'
	list network 'g_inv'
	option input 'REJECT'
	option output 'ACCEPT'
	option forward 'REJECT'
config zone
	option name 'servidores'
	list network 'q_srv'
	list network 'g_srv'
	option input 'REJECT'
	option output 'ACCEPT'
	option forward 'REJECT'
config zone
	option name 'rescate'
	list network 'rescate'
	option input 'ACCEPT'
	option output 'ACCEPT'
	option forward 'REJECT'
config zone
	option name 'admin'
	list network 'q_adm'
	list network 'g_adm'
	option input 'ACCEPT'
	option output 'ACCEPT'
	option forward 'ACCEPT'

# ---------------- Salidas permitidas ----------------
config forwarding
	option src 'usuarios'
	option dest 'wan'
config forwarding
	option src 'invitados'
	option dest 'wan'
config forwarding
	option src 'servidores'
	option dest 'wan'
config forwarding
	option src 'admin'
	option dest 'wan'
config forwarding
	option src 'admin'
	option dest 'usuarios'
config forwarding
	option src 'admin'
	option dest 'servidores'
config forwarding
	option src 'admin'
	option dest 'invitados'

# ---------------- Servicios de la propia Raspberry ----------------
config rule
	option name 'DHCP-usuarios'
	option src 'usuarios'
	option proto 'udp'
	option dest_port '67-68'
	option target 'ACCEPT'
config rule
	option name 'DHCP-invitados'
	option src 'invitados'
	option proto 'udp'
	option dest_port '67-68'
	option target 'ACCEPT'
config rule
	option name 'DNS-usuarios'
	option src 'usuarios'
	option proto 'tcp udp'
	option dest_port '53'
	option target 'ACCEPT'
config rule
	option name 'DNS-invitados'
	option src 'invitados'
	option proto 'tcp udp'
	option dest_port '53'
	option target 'ACCEPT'
config rule
	option name 'DNS-servidores'
	option src 'servidores'
	option proto 'tcp udp'
	option dest_port '53'
	option target 'ACCEPT'
config rule
	option name 'Ping-al-gateway-usuarios'
	option src 'usuarios'
	option proto 'icmp'
	option icmp_type 'echo-request'
	option target 'ACCEPT'
config rule
	option name 'Ping-al-gateway-invitados'
	option src 'invitados'
	option proto 'icmp'
	option icmp_type 'echo-request'
	option target 'ACCEPT'
config rule
	option name 'Ping-al-gateway-servidores'
	option src 'servidores'
	option proto 'icmp'
	option icmp_type 'echo-request'
	option target 'ACCEPT'
config rule
	option name 'WAN-DHCP-renovar'
	option src 'wan'
	option proto 'udp'
	option dest_port '68'
	option family 'ipv4'
	option target 'ACCEPT'

# ---------------- Acceso a las aplicaciones ----------------
config rule
	option name 'Grupo10-chat-WSS-y-autenticacion'
	option src 'usuarios'
	option dest 'servidores'
	option dest_ip '10.10.0.98'
	option proto 'tcp'
	option dest_port '8443 8000'
	option target 'ACCEPT'
config rule
	option name 'Grupo4-ConectaPyme'
	option src 'usuarios'
	option dest 'servidores'
	option dest_ip '10.10.0.99'
	option proto 'tcp'
	option dest_port '8080'
	option target 'ACCEPT'
config rule
	option name 'Ping-usuarios-a-servidores'
	option src 'usuarios'
	option dest 'servidores'
	option proto 'icmp'
	option icmp_type 'echo-request'
	list dest_ip '10.10.0.98'
	list dest_ip '10.10.0.99'
	option target 'ACCEPT'
config rule
	option name 'Ping-entre-usuarios-de-sedes'
	option src 'usuarios'
	option dest 'usuarios'
	option proto 'icmp'
	option icmp_type 'echo-request'
	option target 'ACCEPT'
EOF

echo ">> Wi-Fi como cliente (Internet)"
[ -s /etc/config/wireless ] || wifi config > /etc/config/wireless
uci set wireless.radio0.disabled='0'
uci set wireless.radio0.band='2g'
uci set wireless.radio0.channel='auto'
uci set wireless.radio0.country='EC'
uci -q delete wireless.default_radio0 || true
uci set wireless.wwan='wifi-iface'
uci set wireless.wwan.device='radio0'
uci set wireless.wwan.mode='sta'
uci set wireless.wwan.network='wwan'
uci set wireless.wwan.ssid="$WIFI_SSID"
uci set wireless.wwan.encryption="$WIFI_ENC"
[ "$WIFI_ENC" = "none" ] || uci set wireless.wwan.key="$WIFI_KEY"
uci commit wireless

echo ">> Contraseña de root (escríbala dos veces; no se guarda en ningún archivo)"
passwd root

echo ">> Listo. Reiniciando en 5 s. Después: ssh root@192.168.1.1 (cable directo) o root@10.10.0.113 (VLAN 99)"
sleep 5
reboot
