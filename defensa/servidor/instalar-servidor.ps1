# =====================================================================
# OPCION A - Instalar el servidor del chat en una computadora prestada a partir
# del repositorio. Si este archivo se ejecuta desde un clon (defensa\servidor),
# usa ese clon; si no, clona la rama main en C:\chat-grupo10\repo. Ejecutar en PowerShell COMO ADMINISTRADOR:
#   powershell -ExecutionPolicy Bypass -File instalar-servidor.ps1
# Necesita Internet la primera vez (descarga programas y dependencias).
# Hagalo ANTES de la defensa: tarda 15-30 minutos.
#
# Deja todo en C:\chat-grupo10 :
#   repo\            el repositorio clonado (rama main), si no se ejecuta desde un clon
#   arrancar.cmd     levanta FastAPI (8000) y el servidor del chat (8443)
#   cliente-defensa\ y cliente-defensa.zip   paquete para las computadoras cliente (USB)
#   secretos.env     claves de la instalacion (NO compartir, NO subir a GitHub)
# =====================================================================
param(
  [string]$IP = '10.10.0.98',
  [string]$Destino = 'C:\chat-grupo10',
  [string]$DbNombre = 'chat',
  [string]$Rama = 'main',
  [switch]$SinInstalarProgramas,
  [switch]$Prueba   # solo para probar sin administrador: omite firewall y pausas
)
$ErrorActionPreference = 'Continue'   # los errores se controlan con $LASTEXITCODE
$Repo = 'https://github.com/ales231/Integrative_project_.git'
function Paso($t) { Write-Host "`n>> $t" -ForegroundColor Cyan }
function Fallo($t) { Write-Host "`nERROR: $t" -ForegroundColor Red; if (-not $Prueba) { Read-Host 'Enter para cerrar' }; exit 1 }
function Recargar-Path { $env:Path = [Environment]::GetEnvironmentVariable('Path','Machine') + ';' + [Environment]::GetEnvironmentVariable('Path','User') }
function Clave-Aleatoria([int]$n = 24) { -join ((48..57 + 65..90 + 97..122) | Get-Random -Count $n | ForEach-Object { [char]$_ }) }
function Ejecutar($exe, [string[]]$argumentos) { & $exe @argumentos; if ($LASTEXITCODE -ne 0) { Fallo "fallo: $exe $($argumentos -join ' ')" } }

$admin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
if (-not $admin -and -not $Prueba) { Fallo 'Abra PowerShell como ADMINISTRADOR y vuelva a ejecutar.' }
New-Item -ItemType Directory -Force $Destino | Out-Null

# ---------- Claves (se reutilizan si ya existen) ----------
$archSecretos = Join-Path $Destino 'secretos.env'
$sec = @{}
foreach ($f in @((Join-Path $PSScriptRoot 'secretos.env'), $archSecretos)) {
  if (Test-Path $f) { Get-Content $f | Where-Object { $_ -match '^\s*([A-Z_]+)=(.*)$' } | ForEach-Object { $sec[$Matches[1]] = $Matches[2].Trim() } }
}
if (-not $sec.TI_USUARIO)    { $sec.TI_USUARIO = 'carla.ruiz' }
if (-not $sec.TI_CLAVE)      { $sec.TI_CLAVE = Clave-Aleatoria 20 }
if (-not $sec.SEMILLA_CLAVE) { $sec.SEMILLA_CLAVE = Clave-Aleatoria 16 }
if (-not $sec.CHAT_DB_CLAVE) { $sec.CHAT_DB_CLAVE = Clave-Aleatoria 24 }

# ---------- 1. Programas ----------
Paso '1/9 Programas necesarios (Git, Go, Python, PostgreSQL)'
Recargar-Path
$pg = Get-ChildItem 'C:\Program Files\PostgreSQL\*\bin\psql.exe' -ErrorAction SilentlyContinue | Sort-Object FullName -Descending | Select-Object -First 1
$faltan = @()
if (-not (Get-Command git -ErrorAction SilentlyContinue)) { $faltan += 'Git.Git' }
if (-not (Get-Command go -ErrorAction SilentlyContinue))  { $faltan += 'GoLang.Go' }
$py = $null
foreach ($c in 'python','py') { $cmd = Get-Command $c -ErrorAction SilentlyContinue; if ($cmd -and $cmd.Source -notmatch 'WindowsApps\\python.exe$') { $py = $cmd.Source; break } }
if (-not $py) { $s = Get-Command python -ErrorAction SilentlyContinue; if ($s) { & $s.Source --version 2>$null; if ($LASTEXITCODE -eq 0) { $py = $s.Source } } }
if (-not $py) { $faltan += 'Python.Python.3.12' }
if (-not $pg) { $faltan += 'PostgreSQL.PostgreSQL.16' }
if ($faltan.Count -gt 0) {
  if ($SinInstalarProgramas) { Fallo "faltan programas: $($faltan -join ', ')" }
  if (-not (Get-Command winget -ErrorAction SilentlyContinue)) { Fallo 'No hay winget. Instale a mano: Git, Go, Python 3.12 y PostgreSQL 16.' }
  foreach ($id in $faltan) {
    Write-Host "   instalando $id ..."
    if ($id -like 'PostgreSQL*') {
      if (-not $sec.POSTGRES_CLAVE) { $sec.POSTGRES_CLAVE = Clave-Aleatoria 24 }
      winget install --id $id -e --silent --accept-package-agreements --accept-source-agreements --override "--mode unattended --unattendedmodeui none --superpassword $($sec.POSTGRES_CLAVE) --serverport 5432"
    } else {
      winget install --id $id -e --silent --accept-package-agreements --accept-source-agreements
    }
  }
  Recargar-Path
  $pg = Get-ChildItem 'C:\Program Files\PostgreSQL\*\bin\psql.exe' -ErrorAction SilentlyContinue | Sort-Object FullName -Descending | Select-Object -First 1
  if (-not $py) { $py = (Get-Command python -ErrorAction SilentlyContinue).Source }
}
foreach ($c in 'git','go') { if (-not (Get-Command $c -ErrorAction SilentlyContinue)) { Fallo "no se encontro $c (cierre y abra PowerShell, y repita)" } }
if (-not $py) { Fallo 'no se encontro Python (cierre y abra PowerShell, y repita)' }
if (-not $pg) { Fallo 'no se encontro PostgreSQL' }
Write-Host "   git, go, python ($py) y psql ($($pg.FullName)) listos."

# Guardar claves desde ya (por si algo falla despues)
($sec.GetEnumerator() | Sort-Object Name | ForEach-Object { "$($_.Name)=$($_.Value)" }) | Set-Content -Encoding ascii $archSecretos

# ---------- 2. Repositorio ----------
Paso "2/9 Repositorio (rama $Rama)"
$clonLocal = Split-Path (Split-Path $PSScriptRoot -Parent) -Parent
if ((Test-Path (Join-Path $clonLocal 'app-go')) -and (Test-Path (Join-Path $clonLocal 'auth-service'))) {
  $repoDir = $clonLocal
  Write-Host "   se usa el repositorio donde esta este archivo: $repoDir"
} else {
  $repoDir = Join-Path $Destino 'repo'
  if (-not (Test-Path (Join-Path $repoDir '.git'))) { Ejecutar git @('clone','-q','--branch',$Rama,$Repo,$repoDir) }
}
if (-not (Test-Path (Join-Path $repoDir 'auth-service\app'))) { Fallo 'el repositorio no tiene auth-service: use la rama main' }

# ---------- 3. FastAPI ----------
Paso '3/9 FastAPI (entorno de Python y dependencias)'
$auth = Join-Path $repoDir 'auth-service'
Push-Location $auth
if (-not (Test-Path '.venv\Scripts\python.exe')) { Ejecutar $py @('-m','venv','.venv') }
$vpy = Join-Path $auth '.venv\Scripts\python.exe'
Ejecutar $vpy @('-m','pip','install','--quiet','--disable-pip-version-check','-r','requirements.lock.txt')
$env:DATABASE_URL = 'sqlite:///./laboratorio.sqlite3'
$env:LABORATORY_MODE = '1'
$env:JWT_PRIVATE_KEY_FILE = '.secrets/jwt-private.pem'
$env:SERVICE_KEY_FILE = '.secrets/service.key'
if (-not (Test-Path '.secrets\jwt-private.pem')) { Ejecutar $vpy @('-m','app.cli','init-lab') }
Paso '4/9 Cuenta inicial de TI'
$env:TI_U = $sec.TI_USUARIO; $env:TI_C = $sec.TI_CLAVE
& $vpy -c "import builtins,getpass,os,sys; builtins.input=lambda p='': os.environ['TI_U']; getpass.getpass=lambda p='': os.environ['TI_C']; sys.argv=['cli','bootstrap']; from app.cli import main; main()"
if ($LASTEXITCODE -ne 0) { Write-Host '   (la cuenta de TI ya existia: se mantiene)' }
Remove-Item Env:TI_C
Ejecutar $vpy @('-c',"from cryptography.hazmat.primitives import serialization as s; k=s.load_pem_private_key(open('.secrets/jwt-private.pem','rb').read(),None); open('.secrets/jwt-public.pem','wb').write(k.public_key().public_bytes(s.Encoding.PEM,s.PublicFormat.SubjectPublicKeyInfo))")
Pop-Location

# ---------- 5. Base de datos ----------
Paso "5/9 Base de datos PostgreSQL '$DbNombre'"
if (-not $sec.POSTGRES_CLAVE) {
  $s = Read-Host 'Contrasena del usuario postgres de ESTA computadora' -AsSecureString
  $sec.POSTGRES_CLAVE = [Runtime.InteropServices.Marshal]::PtrToStringAuto([Runtime.InteropServices.Marshal]::SecureStringToBSTR($s))
}
$env:PGPASSWORD = $sec.POSTGRES_CLAVE
$existeU = & $pg.FullName -h 127.0.0.1 -U postgres -tAc "SELECT 1 FROM pg_roles WHERE rolname='$DbNombre'"
if ($LASTEXITCODE -ne 0) { Fallo 'no se pudo entrar a PostgreSQL como postgres (contrasena incorrecta o servicio detenido)' }
if ($existeU -ne '1') { Ejecutar $pg.FullName @('-h','127.0.0.1','-U','postgres','-c',"CREATE USER $DbNombre WITH PASSWORD '$($sec.CHAT_DB_CLAVE)'") }
else { Ejecutar $pg.FullName @('-h','127.0.0.1','-U','postgres','-c',"ALTER USER $DbNombre WITH PASSWORD '$($sec.CHAT_DB_CLAVE)'") }
$existeD = & $pg.FullName -h 127.0.0.1 -U postgres -tAc "SELECT 1 FROM pg_database WHERE datname='$DbNombre'"
if ($existeD -ne '1') { Ejecutar $pg.FullName @('-h','127.0.0.1','-U','postgres','-c',"CREATE DATABASE $DbNombre OWNER $DbNombre") }
Remove-Item Env:PGPASSWORD
($sec.GetEnumerator() | Sort-Object Name | ForEach-Object { "$($_.Name)=$($_.Value)" }) | Set-Content -Encoding ascii $archSecretos

# ---------- 6. Compilar y certificados ----------
Paso '6/9 Compilar el chat (Go) y crear certificados'
$app = Join-Path $repoDir 'app-go'
Push-Location $app
Ejecutar go @('build','-o','bin\','./cmd/...')
if (-not (Test-Path 'certs\ca.pem')) { Ejecutar '.\bin\certificado.exe' @('-hosts',"$IP,localhost,127.0.0.1",'-dir','certs') }
@(
  'CHAT_ESCUCHAR=0.0.0.0:8443'
  'CHAT_TLS_CERT=certs/servidor.pem'
  'CHAT_TLS_KEY=certs/servidor-key.pem'
  "CHAT_DB_URL=postgres://${DbNombre}:$($sec.CHAT_DB_CLAVE)@127.0.0.1:5432/${DbNombre}?sslmode=disable"
  'FASTAPI_URL=https://127.0.0.1:8000'
  'FASTAPI_CA_FILE=certs/ca.pem'
  'FASTAPI_SERVICE_KEY_FILE=../auth-service/.secrets/service.key'
  'FASTAPI_PUBLIC_KEY_FILE=../auth-service/.secrets/jwt-public.pem'
  'CHAT_SERVIDOR_URL=wss://127.0.0.1:8443/chat'
  'CHAT_CA_FILE=certs/ca.pem'
  "SEMILLA_TI_USUARIO=$($sec.TI_USUARIO)"
  "SEMILLA_TI_CLAVE=$($sec.TI_CLAVE)"
  "SEMILLA_CLAVE=$($sec.SEMILLA_CLAVE)"
) | Set-Content -Encoding ascii '.env'
Pop-Location

# ---------- 7. Script de arranque ----------
Paso '7/9 Script de arranque'
$arr = @"
@echo off
rem Levanta FastAPI (8000) y el servidor del chat (8443). No cierre las ventanas.
start "FastAPI 8000 - NO CERRAR" /d "$auth" cmd /k "set DATABASE_URL=sqlite:///./laboratorio.sqlite3&& set LABORATORY_MODE=1&& set JWT_PRIVATE_KEY_FILE=.secrets/jwt-private.pem&& set SERVICE_KEY_FILE=.secrets/service.key&& .venv\Scripts\python.exe -m uvicorn app.main:create_app --factory --host 0.0.0.0 --port 8000 --workers 1 --no-proxy-headers --ssl-keyfile ..\app-go\certs\servidor-key.pem --ssl-certfile ..\app-go\certs\servidor.pem"
echo Esperando a FastAPI...
timeout /t 8 /nobreak >nul
start "Servidor chat 8443 - NO CERRAR" /d "$app" cmd /k "bin\servidor.exe"
timeout /t 3 /nobreak >nul
echo Listo. Interfaz en esta computadora: $app\bin\gui.exe
if not "%1"=="sinpausa" pause
"@
Set-Content -Encoding ascii (Join-Path $Destino 'arrancar.cmd') $arr

# ---------- 8. Datos de prueba ----------
Paso '8/9 Levantar servicios y crear cuentas y canales de prueba'
$ocupado = Get-NetTCPConnection -State Listen -LocalPort 8000,8443 -ErrorAction SilentlyContinue
if ($ocupado) { Fallo 'los puertos 8000 u 8443 ya estan en uso: cierre el otro servidor y repita.' }
Start-Process -FilePath (Join-Path $Destino 'arrancar.cmd')
$ok = $false
for ($i = 0; $i -lt 60 -and -not $ok; $i++) { Start-Sleep 1; $ok = (Get-NetTCPConnection -State Listen -LocalPort 8443 -ErrorAction SilentlyContinue) -and (Get-NetTCPConnection -State Listen -LocalPort 8000 -ErrorAction SilentlyContinue) }
if (-not $ok) { Fallo 'los servicios no arrancaron: revise las dos ventanas abiertas.' }
Push-Location $app
& '.\bin\semilla.exe'
if ($LASTEXITCODE -ne 0) { Write-Host '   (la semilla informo errores: si las cuentas ya existian es normal)' -ForegroundColor Yellow }
Pop-Location

# ---------- 9. Firewall y paquete del cliente ----------
Paso '9/9 Firewall y paquete del cliente'
if (-not $Prueba) {
$redes = '10.10.0.0/26','10.10.1.0/26','LocalSubnet'
Remove-NetFirewallRule -DisplayName 'Chat Grupo10*' -ErrorAction SilentlyContinue
New-NetFirewallRule -DisplayName 'Chat Grupo10 - servidor WSS 8443' -Direction Inbound -Protocol TCP -LocalPort 8443 -RemoteAddress $redes -Profile Any -Action Allow | Out-Null
New-NetFirewallRule -DisplayName 'Chat Grupo10 - FastAPI 8000' -Direction Inbound -Protocol TCP -LocalPort 8000 -RemoteAddress $redes -Profile Any -Action Allow | Out-Null
New-NetFirewallRule -DisplayName 'Chat Grupo10 - ping' -Direction Inbound -Protocol ICMPv4 -IcmpType 8 -RemoteAddress $redes -Profile Any -Action Allow | Out-Null
}
$cli = Join-Path $Destino 'cliente-defensa'
New-Item -ItemType Directory -Force $cli | Out-Null
Copy-Item (Join-Path $app 'bin\gui.exe'), (Join-Path $app 'bin\cliente.exe'), (Join-Path $app 'certs\ca.pem') $cli -Force
"CHAT_SERVIDOR_URL=wss://${IP}:8443/chat`r`nFASTAPI_URL=https://${IP}:8000`r`nCHAT_CA_FILE=ca.pem" | Set-Content -Encoding ascii (Join-Path $cli '.env')
"@echo off`r`ncd /d `"%~dp0`"`r`nstart `"`" gui.exe" | Set-Content -Encoding ascii (Join-Path $cli 'abrir-chat.cmd')
Compress-Archive -Force -Path "$cli\*" -DestinationPath (Join-Path $Destino 'cliente-defensa.zip')

Write-Host "`n=================== INSTALACION TERMINADA ===================" -ForegroundColor Green
Write-Host " Servidor:   $Destino\arrancar.cmd   (los servicios ya quedaron abiertos)"
Write-Host " Clientes:   copie $Destino\cliente-defensa.zip a la USB"
Write-Host " Claves:     $archSecretos   (NO compartir)"
Write-Host " Usuarios:   carla.ruiz (TI) y ana.perez, jorge.mora, diego.leon, sofia.vera, pedro.gomez"
Write-Host " En la defensa, ponga la IP fija ${IP}: ..\defensa-1-preparar-red.ps1"
if (-not $Prueba) { Read-Host 'Enter para cerrar' }

