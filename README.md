> **Próximas entregas:** consultar la [guía de continuidad del proyecto](CONTINUIDAD-PROYECTO.md): responsables, criterios comunes, siguientes pasos y revisión antes de presentar.

> **Rama principal (`main`): reúne el trabajo de las tres materias.** Programación (`app-go/`), Seguridad (`auth-service/`, `security-go/`, `docs/seguridad/`, `evidence/seguridad/`) y Redes (`network/`, `evidence/week9/`). Cada commit conserva a su autor.
> Las correcciones entre entregas están en [ALINEACION-PROYECTO.md](ALINEACION-PROYECTO.md) y [su nota PDF](docs/alineacion-entregas.pdf). Cada materia conserva sus archivos y evidencias.

# Chat empresarial entre sedes – Proyecto Integrador UIDE

Plataforma de chat interno para una empresa con dos sedes: la **matriz en Quito** (~100 empleados) y la **sucursal en Guayaquil** (~35 empleados). Un **servidor central en Go** recibe, guarda y reenvía los mensajes por WebSocket; los empleados se conectan desde una interfaz gráfica (o desde el cliente de consola) en Go después de iniciar sesión con un token emitido por un servicio FastAPI.

> **Grupo 10** · **Fase actual:** Interfaz gráfica y correcciones de la Fase 4 (código en [`app-go/`](app-go/)).
>
> **Defensa del proyecto:** scripts del servidor, configuración de los switches y de la Raspberry en [`defensa/`](defensa/README.md).

## Interfaz gráfica

Documento de la entrega: [Interfaz_POO_Grupo10.pdf](docs/Interfaz_POO_Grupo10.pdf). Incluye la respuesta a cada observación de la Fase 4, las capturas de cada pantalla y de cada mensaje con la interfaz y el servidor en equipos distintos, la tabla de accesibilidad (RNF-05) y la evaluación de usabilidad.

La interfaz está en el paquete [`app-go/internal/gui`](app-go/internal/gui) y arranca con [`app-go/cmd/gui`](app-go/cmd/gui). Es una aplicación de escritorio hecha con HTML, CSS y JavaScript servidos por Go desde el mismo programa (`go:embed`): el programa escucha solo en `127.0.0.1` y abre una ventana propia de Microsoft Edge o Google Chrome en modo aplicación, sin barra de direcciones. No tiene lógica del chat: cada pantalla llama a un método de `ClienteChat` (`internal/cliente`), que habla con el servidor Go por WSS y con FastAPI por HTTPS, igual que el cliente de consola.

| Pantalla | Requisito |
| --- | --- |
| Iniciar sesión (contraseña oculta, botón para mostrarla) | RF-SW-01 |
| Enviar a canal · Mensaje directo · Mensajes recibidos · Historial | RF-SW-02.1 a 02.4 |
| Canales y chats · Usuarios conectados | RF-SW-02.5 y 02.6 |
| Crear canal · Agregar miembro · Quitar miembro (supervisor) | RF-SW-02.7 a 02.9 |
| Crear cuenta · Desactivar cuenta · Asignar rol · Estadísticas (TI) | RF-SW-02.10 a 02.13 |
| Cerrar sesión (con confirmación) | RF-SW-02.14 |

Mensajes en pantalla, sin que la aplicación se cierre: operación exitosa (verde), contraseña incorrecta (en el inicio de sesión), sesión vencida o cerrada por TI (diálogo con «Iniciar sesión»; aviso 2 minutos antes), servidor o FastAPI sin respuesta (ámbar, con «Reintentar» y reconexión automática de hasta 5 intentos) y dato inválido (debajo del campo). El pie de la ventana muestra la IP de este equipo y la del servidor.

Accesibilidad (RNF-05): todo se usa con teclado (Tab, Enter, Escape y Ctrl + Enter para enviar), cada campo tiene su etiqueta, los avisos se anuncian al lector de pantalla, el contraste cumple WCAG AA y los botones se llaman igual en todas las pantallas.

**Instalar y ejecutar.** Requiere lo mismo que el cliente de consola (Go 1.24 y la configuración del paso 4 de [Instalación y ejecución](#instalación-y-ejecución)) y Microsoft Edge o Google Chrome; Edge viene con Windows 10 y 11.

```bash
cd app-go
go build -o bin/ ./cmd/gui     # en Windows crea bin/gui.exe
./bin/gui                      # o: go run ./cmd/gui
```

Se abre la ventana del chat. Al cerrarla, el programa cierra la sesión (avisa al servidor y revoca el token en FastAPI) y termina. Con `-sin-ventana` solo muestra la dirección local para abrirla a mano en Edge o Chrome. Si no encuentra Edge ni Chrome, abre el navegador predeterminado.

Seguridad de la interfaz local: solo escucha en `127.0.0.1` con un puerto al azar; la ventana entra con una llave aleatoria que cambia en cada ejecución y queda en una cookie `HttpOnly` y `SameSite=Strict`; se rechazan las peticiones con otro `Host` u otro `Origin`; la política de contenido (CSP) no permite scripts externos ni en línea; la contraseña pasa de la ventana a FastAPI a través de `ClienteChat` y no se guarda.

## Fase 4

Documento de la entrega: [Fase4_POO_Grupo10.pdf](docs/Fase4_POO_Grupo10.pdf). Es el mismo PDF que se sube a Canvas.

Incluye la respuesta a todas las observaciones de las Fases 1 a 3, los cambios hechos al programar frente al diseño de la Fase 3, los diagramas de clases y de componentes actualizados, la ejecución en dos equipos, la tabla de resultados de las pruebas CP-01 a CP-34, la medición de RNF-01 a RNF-07 y la bitácora de un punto crítico.

| Diagrama de la Fase 4 | Imagen | Editable (draw.io) |
| --- | --- | --- |
| Clases (generado del código de `app-go/internal`) | [fase4-clases.png](docs/diagramas/fase4-clases.png) | [fase4-clases.drawio](docs/diagramas/fase4-clases.drawio) |
| Componentes (con las dependencias de la Tabla 3 que faltaban) | [fase4-componentes.png](docs/diagramas/fase4-componentes.png) | [fase4-componentes.drawio](docs/diagramas/fase4-componentes.drawio) |

## Fase 3

Documento de la entrega: [Fase3_POO_Grupo10.pdf](docs/Fase3_POO_Grupo10.pdf)

Incluye arquitectura cliente-servidor, diagrama de componentes, diagrama de clases actualizado, paquetes de Go, secuencia de la autenticación, matriz de trazabilidad, plan de pruebas, prototipo de la interfaz de consola con criterios de accesibilidad, cambios respecto a la Fase 2 y declaración de uso de IA.

Archivos editables de los diagramas (draw.io). Se restauraron desde la rama `main` porque el commit de la Fase 4 los había borrado:

| Diagrama | Archivo |
| --- | --- |
| Arquitectura cliente-servidor | [fase3-arquitectura.drawio](docs/diagramas/fase3-arquitectura.drawio) |
| Componentes | [fase3-componentes.drawio](docs/diagramas/fase3-componentes.drawio) |
| Clases | [fase3-clases.drawio](docs/diagramas/fase3-clases.drawio) |
| Secuencia de la autenticación | [fase3-secuencia-autenticacion.drawio](docs/diagramas/fase3-secuencia-autenticacion.drawio) |

El diagrama de clases también está como imagen en [PNG](docs/diagramas/diagrama-clases-uml.png) y [PDF](docs/diagramas/diagrama-clases-uml.pdf). Los `.drawio` se abren en [app.diagrams.net](https://app.diagrams.net) con *Archivo › Abrir desde › Dispositivo*.

## Fase 2

Documento de la entrega: [Fase2_POO_Grupo10.pdf](docs/Fase2_POO_Grupo10.pdf)

## Equipo y roles

| Integrante | Rol | Responsabilidades principales |
| --- | --- | --- |
| Luis Angel Novillo Cruz | Líder del proyecto y del servidor Go | Coordinación, diagramas UML, servidor de chat |
| Arthur Brayan Beltran Hernández | Cliente y seguridad | Cliente de chat, inicio de sesión con token, contrato de comunicación |
| Alex Fernando Alban Torres | Repositorio, datos y pruebas | Repositorio y tablero, base de datos, métricas para Estadística, pruebas |

## Problema que resuelve

Hoy las sedes se comunican por llamadas, correo personal y grupos de WhatsApp: la información queda dispersa, las respuestas entre sedes tardan y la empresa no controla sus datos. El chat empresarial centraliza la comunicación en canales por área y mensajes directos, con historial guardado y acceso solo para usuarios autenticados.

## Arquitectura (resumen)

```
[Cliente Go] ── WSS, tcp/8443, JSON ──► [Servidor Go] ── SQL ──► [PostgreSQL]
     │                                       │
     └── HTTPS: POST /login ──► [FastAPI] ◄──┘ HTTPS: POST /sessions/validate
```

El servidor Go, PostgreSQL y FastAPI se ubican en la matriz de Quito. La aplicación Go no guarda contraseñas: el cliente envía la clave solo a FastAPI y presenta el token (JWT RS256, 15 minutos) al servidor de chat, que lo valida con FastAPI al conectar, en cada operación y cada 30 s. El servidor valida con el adaptador `security-go` de Seguridad. Laboratorio frente a despliegue: en las pruebas el chat usó WSS en 8443 (configurable con `CHAT_ESCUCHAR`), FastAPI HTTPS en 8000 y PostgreSQL en el mismo equipo sin TLS (`sslmode=disable`). Chat WSS en 443, FastAPI publicado en 443 y PostgreSQL con TLS en 5432 son objetivos del diseño que aún no se han configurado ni probado.

## Código (`app-go/`)

### Requisitos

| Programa | Versión probada | Para qué |
| --- | --- | --- |
| Go | 1.24 (toolchain 1.24.7) | Servidor, cliente, pruebas y herramientas |
| PostgreSQL | 16 | Datos del chat (usuarios, salas, mensajes, métricas) |
| Python | 3.11 o superior | Servicio FastAPI de autenticación (carpeta `auth-service`, de Seguridad) |
| Red | Dos equipos en la misma red | El servidor escucha en `0.0.0.0`; el cliente usa la IP del servidor, no `localhost` |

### Instalación y ejecución

Los comandos se ejecutan dentro de `app-go/`. El servidor usa el adaptador `security-go` de Seguridad (Arthur) para validar sesiones; `go.mod` lo toma de la carpeta hermana `../security-go` (`replace uide/security => ../security-go`). En la rama `main`, `security-go/` y `auth-service/` ya están junto a `app-go/`. Para instalar todo con un solo script en Windows, vea [`defensa/README.md`](defensa/README.md). En el ejemplo, el **equipo servidor** tiene la IP `192.168.10.20` (Quito) y el **equipo cliente** es otro computador (Guayaquil). Cambie la IP por la real.

1. **Base de datos** (equipo servidor). Crear un usuario sin privilegios de superusuario y su base:
   ```sql
   CREATE USER chat WITH PASSWORD 'una-clave-local';
   CREATE DATABASE chat OWNER chat;
   ```
   El servidor crea las tablas al iniciar (`internal/almacen/esquema.sql`).
2. **Certificados TLS** (equipo servidor). Generan una CA local y el certificado para la IP del servidor:
   ```bash
   go run ./cmd/certificado -hosts 192.168.10.20,localhost -dir certs
   ```
   Copie **solo** `certs/ca.pem` al equipo cliente. Las claves privadas (`*-key.pem`) no salen del servidor ni se suben.
3. **FastAPI** (equipo servidor, carpeta `auth-service`). Siga `auth-service/README.md` (`init-lab` y `bootstrap` para crear la cuenta inicial de TI), obtenga la clave pública con `openssl rsa -in .secrets/jwt-private.pem -pubout -out .secrets/jwt-public.pem` y arránquelo con el certificado del paso 2 para que el cliente pueda verificarlo por IP:
   ```bash
   python -m uvicorn app.main:create_app --factory --host 0.0.0.0 --port 8000 --workers 1 \
     --ssl-certfile ../app-go/certs/servidor.pem --ssl-keyfile ../app-go/certs/servidor-key.pem
   ```
4. **Configuración**. En cada equipo: `cp .env.example .env` y edite los valores (ver la tabla de variables).
5. **Servidor de chat** (equipo servidor):
   ```bash
   go run ./cmd/servidor        # o: go build -o bin/ ./cmd/... && ./bin/servidor
   ```
   Debe mostrar `servidor de chat escuchando en wss://0.0.0.0:8443/chat`. Si el firewall está activo, abra 8443 y 8000 solo hacia la red de las sedes.
6. **Datos de prueba** (una vez, desde cualquier equipo): `go run ./cmd/semilla` crea las cuentas ficticias en FastAPI, sus perfiles en el chat y dos canales.
7. **Cliente** (equipo cliente): `go run ./cmd/cliente`. Escriba el usuario (por ejemplo `ana.perez`) y la clave; la clave no se muestra al escribir.

### Variables de entorno

Se leen del entorno o del archivo `.env` (el entorno tiene prioridad; `CHAT_CONFIG=ruta` usa otro archivo). El ejemplo completo está en [`app-go/.env.example`](app-go/.env.example). No se suben claves ni tokens reales.

| Variable | Usa | Ejemplo | Descripción |
| --- | --- | --- | --- |
| `CHAT_ESCUCHAR` | servidor | `0.0.0.0:8443` | Dirección y puerto WSS |
| `CHAT_TLS_CERT`, `CHAT_TLS_KEY` | servidor | `certs/servidor.pem` | Certificado y clave TLS del servidor |
| `CHAT_DB_URL` | servidor | `postgres://chat:…@192.168.10.20:5432/chat` | Conexión a PostgreSQL |
| `FASTAPI_URL` | servidor, cliente | `https://192.168.10.20:8000` | Servicio de autenticación |
| `FASTAPI_CA_FILE` | servidor | `certs/ca.pem` | CA del certificado de FastAPI |
| `FASTAPI_SERVICE_KEY_FILE` | servidor | `../auth-service/.secrets/service.key` | Archivo con la clave de servicio para `/sessions/validate` |
| `FASTAPI_PUBLIC_KEY_FILE` | servidor | `../auth-service/.secrets/jwt-public.pem` | Clave pública RS256 de FastAPI (no se descarga). En el equipo de FastAPI: `openssl rsa -in .secrets/jwt-private.pem -pubout -out .secrets/jwt-public.pem` |
| `CHAT_SERVIDOR_URL` | cliente | `wss://192.168.10.20:8443/chat` | Dirección del servidor de chat |
| `CHAT_CA_FILE` | cliente | `certs/ca.pem` | CA para verificar servidor y FastAPI |
| `SEMILLA_TI_USUARIO`, `SEMILLA_TI_CLAVE`, `SEMILLA_CLAVE` | `cmd/semilla` | `carla.ruiz` | Cuenta de TI y clave inicial de las cuentas ficticias |
| `CARGA_TI_USUARIO`, `CARGA_TI_CLAVE`, `CARGA_CLAVE` | `pruebas/carga` | — | Cuentas de las pruebas de carga |
| `CHAT_DB_URL_PRUEBA` | `go test` (opcional) | `postgres://chat:…/chat_prueba` | Base vacía para probar `RepositorioPostgres` |

### Usuarios de prueba (ficticios)

Los crea `cmd/semilla`. Las claves no están en el repositorio: la de TI se define en `bootstrap` y la de las demás cuentas en `SEMILLA_CLAVE`.

| Usuario | Nombre | Rol | Área | Sede |
| --- | --- | --- | --- | --- |
| `carla.ruiz` | Carla Ruiz | ti (administrador de TI) | TI | Quito |
| `ana.perez` | Ana Pérez | supervisor | Ventas | Guayaquil |
| `jorge.mora` | Jorge Mora | empleado | Ventas | Quito |
| `diego.leon` | Diego León | empleado | Ventas | Guayaquil |
| `sofia.vera` | Sofía Vera | supervisor | Soporte | Quito |
| `pedro.gomez` | Pedro Gómez | empleado | Soporte | Guayaquil |

Canales: `Ventas` (Ana, Jorge, Diego) y `Soporte-GYE` (Sofía, Pedro).

### Operaciones (RF-SW-02)

| Rol | Operaciones del menú |
| --- | --- |
| empleado | 1 enviar a canal · 2 mensaje directo · 3 historial · 4 listar canales y chats · 5 conectados · 9 cerrar sesión |
| supervisor | lo anterior + 6 crear canal · 7 agregar miembro · 8 quitar miembro (solo en canales de su área) |
| ti | 1 crear cuenta · 2 desactivar cuenta · 3 asignar rol · 4 estadísticas por sede y hora · 5 conectados · 9 cerrar sesión |

En todas las pantallas `0` vuelve al menú y `?` muestra la ayuda y el aviso de privacidad. Los usuarios se identifican siempre por su nombre de usuario (`ana.perez`); el servidor lo traduce al ID de FastAPI.

### Estructura de carpetas

```
app-go/
├── .env.example          # configuración de ejemplo (sin claves reales)
├── cmd/
│   ├── servidor/         # main del servidor de chat (WSS)
│   ├── gui/              # main de la interfaz gráfica (abre la ventana)
│   ├── cliente/          # main del cliente de consola
│   ├── certificado/      # genera la CA y el certificado TLS del laboratorio
│   └── semilla/          # crea los usuarios y canales ficticios
├── internal/
│   ├── gui/              # Aplicacion: pantallas (web/ con go:embed), avisos y ventana
│   ├── cliente/          # Consola, ClienteChat
│   ├── protocolo/        # Mensaje, Peticion, Respuesta, ResumenUso, Perfil
│   ├── servidor/         # ServidorChat, Conexion (+ pruebas CP-02 a CP-34)
│   ├── sesion/           # Autenticador, ClienteAuth (JWT RS256 + /sessions/validate), Sesion
│   ├── cuentas/          # GestorCuentas
│   ├── almacen/          # Repositorio, RepositorioPostgres, RepositorioMemoria, esquema.sql
│   ├── dominio/          # Usuario, Sala, Sede
│   └── config/           # lectura de .env y variables de entorno
└── pruebas/carga/        # pruebas de rendimiento CP-27, CP-28 y CP-33
```

### Pruebas

```bash
cd app-go
go vet ./... && gofmt -l .                       # 0 avisos, 0 archivos sin formato
go test ./...                                    # pruebas unitarias y de integración
go test -coverpkg=./internal/... -cover ./internal/...
CHAT_DB_URL_PRUEBA='postgres://chat:…@127.0.0.1:5432/chat_prueba?sslmode=disable' go test ./internal/almacen/
go run ./pruebas/carga -prueba cp27 -salida cp27.json   # con el servidor y FastAPI levantados
go run ./pruebas/carga -prueba cp33 -prefijo cargab -duracion 10m
go run ./pruebas/carga -prueba cp28 -duracion 2h
```

Las pruebas de `internal/servidor` levantan el servidor real sobre TLS con un FastAPI simulado y llevan el código del caso de prueba en el nombre (`TestCP07MensajeACanal`, …). Las de `internal/gui` comprueban la seguridad de la interfaz local (llave, `Host`, `Origin`), la traducción de cada error a su mensaje y el cierre del programa al cerrar la ventana. Los resultados de la Fase 4 están en [`docs/pruebas/`](docs/pruebas/) y en su PDF.

## Datos para Estadística

Mensajes por hora y por sede, tiempo de respuesta entre sedes, latencia de entrega, longitud de los mensajes, usuarios conectados y duración de las sesiones. El servidor los guarda en la tabla `metricas` sin identificar a las personas; el administrador de TI los consulta en la pantalla «Estadísticas» de la interfaz (o en la opción 4 del menú de consola). Las horas se cuentan en hora de Ecuador (UTC−5).

## Documentación (carpeta `docs/`)

### Programación Orientada a Objetos

| Entregable | Archivo |
| --- | --- |
| Fase 1: contexto y selección del sistema, cronograma, integridad, licencia y uso de IA | [01-contexto-y-seleccion.pdf](docs/01-contexto-y-seleccion.pdf) |
| Fase 1: matriz de actores, roles y responsabilidades | [matriz-actores-roles.pdf](docs/matriz-actores-roles.pdf) |
| Fase 1: contrato de comunicación del equipo | [contrato-comunicacion.pdf](docs/contrato-comunicacion.pdf) |
| Fase 2: definición de la aplicación | [Fase2_POO_Grupo10.pdf](docs/Fase2_POO_Grupo10.pdf) |
| Fase 3: diseño de la solución | [Fase3_POO_Grupo10.pdf](docs/Fase3_POO_Grupo10.pdf) |
| Fase 3: diagramas editables | [docs/diagramas/](docs/diagramas/) |
| Fase 3: diagrama de clases | [PNG](docs/diagramas/diagrama-clases-uml.png) y [PDF](docs/diagramas/diagrama-clases-uml.pdf) |
| Fase 4: programación, pruebas y bitácora | [Fase4_POO_Grupo10.pdf](docs/Fase4_POO_Grupo10.pdf) |
| Fase 4: diagramas de clases y componentes | [fase4-clases.png](docs/diagramas/fase4-clases.png), [fase4-componentes.png](docs/diagramas/fase4-componentes.png) y sus `.drawio` |
| Fase 4: resultados medidos de las pruebas | [docs/pruebas/](docs/pruebas/) |
| Interfaz gráfica y correcciones de la Fase 4 | [Interfaz_POO_Grupo10.pdf](docs/Interfaz_POO_Grupo10.pdf) |
| Fases 1 a 4: tablero de tareas | [tablero-tareas.md](docs/tablero-tareas.md) |

### Otras materias

Estos archivos no forman parte de las entregas de POO. Vienen de las ramas de cada responsable (`alex-alban` y `beltranfuego`).

| Materia | Contenido | Ubicación |
| --- | --- | --- |
| Redes | Planificación de la red (Fase 1) | [Phase1_Network_Planning_Report_Enterprise_Chat.pdf](docs/Phase1_Network_Planning_Report_Enterprise_Chat.pdf) |
| Redes | Prototipo de la semana 9 | [Week9_Prototype_Report.pdf](docs/Week9_Prototype_Report.pdf), [network/week9/](network/week9/) y [evidence/week9/](evidence/week9/) |
| Redes | Configuración para la defensa (switches y Raspberry) | [defensa/red/](defensa/red/) |
| Seguridad | Fases 1 a 3 de Seguridad | [docs/seguridad/](docs/seguridad/README.md) |
| Seguridad | Servicio de autenticación FastAPI | [auth-service/](auth-service/README.md) |
| Seguridad | Evidencias | [evidence/seguridad/](evidence/seguridad/README.md) |

## Tablero de tareas

Tablero en GitHub Projects: [Tablero Grupo 10 - Chat empresarial](https://github.com/users/Luis3nov/projects/1). La lista de tareas por fase está en [`docs/tablero-tareas.md`](docs/tablero-tareas.md).

## Tecnologías

- **Go 1.24**: servidor y cliente de chat (WebSocket sobre TLS, goroutines y canales)
- **FastAPI**: servicio de autenticación y emisión de tokens JWT RS256
- **PostgreSQL 16**: usuarios, canales, mensajes y métricas
- **HTML, CSS y JavaScript** (sin bibliotecas): pantallas de la interfaz gráfica, servidas por Go con `go:embed`
- **Microsoft Edge o Google Chrome** en modo aplicación (`--app`): ventana de la interfaz gráfica
- **draw.io**: diagramas UML editables
- **Git y GitHub**: control de versiones

## Licencia

Licencia **MIT**. Ver [`LICENSE`](LICENSE).

## Créditos

**Bibliotecas de terceros** (declaradas en `app-go/go.mod`):

| Biblioteca | Licencia | Uso |
| --- | --- | --- |
| [github.com/gorilla/websocket](https://github.com/gorilla/websocket) v1.5.3 | BSD-2-Clause | Conexiones WebSocket del servidor y del cliente |
| [github.com/jackc/pgx/v5](https://github.com/jackc/pgx) v5.7.6 | MIT | Controlador de PostgreSQL usado con `database/sql` |
| [golang.org/x/term](https://pkg.go.dev/golang.org/x/term) v0.36.0 | BSD-3-Clause | Leer la clave sin mostrarla en la consola |

El resto usa solo la biblioteca estándar de Go (`crypto/tls`, `crypto/rsa`, `net/http`, `database/sql`, `testing`, `net/http/httptest`).

La interfaz gráfica **no agrega bibliotecas**: usa la biblioteca estándar de Go (`net/http`, `embed`, `os/exec`, `crypto/rand`, `crypto/subtle`) y HTML, CSS y JavaScript propios, sin frameworks, CDN ni fuentes descargadas (usa Segoe UI o la fuente del sistema). La ventana la dibuja Microsoft Edge o Google Chrome, que ya están instalados en el equipo y no se distribuyen con el proyecto.

**Código ajeno**: no se copió código de otros proyectos. El servicio de autenticación FastAPI es de Arthur Beltrán (rama `beltranfuego`, Fundamentos de Seguridad); el chat lo usa a través de su API sin modificarlo.

**Uso de inteligencia artificial**: el equipo usó **Claude (Anthropic)** como asistente. En la Fase 4 se usó para: proponer y revisar la implementación en Go a partir del diseño de la Fase 3, escribir las pruebas automáticas por caso de prueba, la herramienta de carga, los generadores de los diagramas a partir del código y el borrador de este README y del PDF. Todo lo generado lo revisó, ejecutó y corrigió el equipo; los resultados de las pruebas son mediciones reales, no estimaciones. En las fases anteriores se usó en la documentación: sección 6 del documento de contexto de la Fase 1, apartado 10 de la Fase 2 y apartado 11 de la Fase 3. El detalle de la Fase 4 está en su PDF. En la interfaz gráfica se usó para proponer el diseño de las pantallas (Claude Design), programar `internal/gui` y `cmd/gui` con sus pruebas, corregir los fallos encontrados al probarla contra el servidor y FastAPI reales y redactar esta sección; el equipo revisa y prueba el resultado antes de entregarlo.

## Autores y aportes

| Integrante | Qué subió con su cuenta y dónde |
| --- | --- |
| Luis Angel Novillo Cruz | Líder. Todo el código de `app-go` (servidor, cliente de consola, interfaz gráfica, persistencia y pruebas) y los documentos de POO, en la rama `luis-novillo` |
| Arthur Brayan Beltran Hernández | Servicio de autenticación FastAPI (`auth-service`) y adaptador `security-go`, en la rama `beltranfuego` |
| Alex Fernando Alban Torres | Prototipo de red de la semana 9 (configuraciones, datos y evidencias), en la rama `alex-alban` |

El código de `app-go` entró con la cuenta de Luis; el historial de cada rama muestra los commits de cada integrante.
