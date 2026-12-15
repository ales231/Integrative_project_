# Defensa del proyecto – Grupo 10

Material para montar la red y el chat el día de la defensa: 4 computadoras, 4 switches Cisco Catalyst 2950 y una Raspberry Pi 3 con OpenWrt. **Ningún archivo de esta carpeta contiene claves reales**; las claves se guardan aparte y se escriben a mano.

## Red (`red/`)

| Archivo | Para qué |
| --- | --- |
| `SW-A1.txt`, `SW-A2.txt` | Switches de Quito (VLAN 10, 20, 30 y 99) |
| `SW-B1.txt`, `SW-B2.txt` | Switches de Guayaquil (VLAN 110, 120, 130 y 199) |
| `Raspberry-OpenWrt.sh` | Router central: trunk 802.1Q con las 8 VLAN, DHCP, NAT a Internet por Wi-Fi y firewall por zonas |
| `GUIA-Raspberry-paso-a-paso.txt` | Grabar la microSD, aplicar el script, comprobar y respaldar |
| `LEEME-red.txt` | Topología, dónde va cada computadora, orden de la hora previa y pruebas |
| `evidencia-SW-A1-running-config.txt` | Configuración real de SW-A1 en la prueba del 14/12/2026 (claves ocultas) |

Los archivos de los switches están en bloques numerados: los marcados «UNO POR UNO» se escriben de a un comando y los «BLOQUE» se pegan enteros, esperando el prompt entre bloques (la consola a 9600 baudios pierde caracteres si se pega todo junto).

Topología: la Raspberry se conecta a SW-A1 Fa0/1 (trunk con las 8 VLAN); SW-A1 y SW-A2, y SW-B1 y SW-B2, se unen por EtherChannel LACP (Fa0/23-24, cable cruzado); SW-A1 Fa0/19 ↔ SW-B1 Fa0/19 lleva las VLAN de Guayaquil (cable cruzado). Sin OSPF por indicación del docente: hay un solo router.

## Servidor del chat (`servidor/`)

| Archivo | Cuándo | Qué hace |
| --- | --- | --- |
| `instalar-servidor.ps1` | **Antes** de la defensa, una vez, con Internet (15-30 min) | Instala lo que falte (Git, Go, Python, PostgreSQL), prepara FastAPI, la base de datos, los certificados para `10.10.0.98`, compila, crea las cuentas y canales de prueba, abre el firewall y genera el paquete de los clientes. Deja `C:\chat-grupo10\arrancar.cmd` |
| `defensa-1-preparar-red.ps1` | El día de la defensa | IP fija `10.10.0.98/28` (VLAN 20) y firewall solo para los usuarios de Quito y Guayaquil |
| `defensa-3-volver-ip-automatica.ps1` | Después de la defensa | IP automática y quita las reglas del firewall |

### Pasos

En la computadora que será el servidor (PowerShell como administrador):

```powershell
git clone https://github.com/ales231/Integrative_project_.git
cd Integrative_project_\defensa\servidor
powershell -ExecutionPolicy Bypass -File instalar-servidor.ps1
```

El día de la defensa:

1. Servidor en SW-A1 Fa0/9 → `defensa-1-preparar-red.ps1` (administrador) → `C:\chat-grupo10\arrancar.cmd`.
2. En las otras computadoras (puertos Fa0/2-8 de cualquier switch): descomprimir `cliente-defensa.zip` y abrir `abrir-chat.cmd`. No requiere instalar nada.

Las claves de las cuentas quedan en `C:\chat-grupo10\secretos.env` (no se comparte ni se sube). Si junto al instalador hay un `secretos.env` con `TI_CLAVE` y `SEMILLA_CLAVE`, se usan esas claves.
