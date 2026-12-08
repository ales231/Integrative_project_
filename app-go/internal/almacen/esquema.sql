-- Esquema del chat empresarial. Se aplica al iniciar el servidor; es idempotente.
-- No hay columnas de contraseñas: las credenciales solo existen en FastAPI.
CREATE TABLE IF NOT EXISTS sedes (
    id      INTEGER PRIMARY KEY,
    nombre  TEXT NOT NULL UNIQUE,
    ciudad  TEXT NOT NULL
);
INSERT INTO sedes (id, nombre, ciudad) VALUES (1, 'Quito', 'Quito'), (2, 'Guayaquil', 'Guayaquil')
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS usuarios (
    id       INTEGER PRIMARY KEY,           -- ID estable de FastAPI
    usuario  TEXT NOT NULL UNIQUE,          -- nombre de usuario corporativo
    nombre   TEXT NOT NULL,
    rol      TEXT NOT NULL CHECK (rol IN ('empleado', 'supervisor', 'ti')),
    area     TEXT NOT NULL DEFAULT '',
    activo   BOOLEAN NOT NULL DEFAULT TRUE,
    sede_id  INTEGER REFERENCES sedes(id)
);

CREATE TABLE IF NOT EXISTS salas (
    id      SERIAL PRIMARY KEY,
    nombre  TEXT NOT NULL UNIQUE,
    tipo    TEXT NOT NULL CHECK (tipo IN ('canal', 'directo')),
    area    TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS miembros (
    sala_id     INTEGER NOT NULL REFERENCES salas(id) ON DELETE CASCADE,
    usuario_id  INTEGER NOT NULL REFERENCES usuarios(id),
    PRIMARY KEY (sala_id, usuario_id)
);

CREATE TABLE IF NOT EXISTS mensajes (
    id           BIGSERIAL PRIMARY KEY,
    sala_id      INTEGER NOT NULL REFERENCES salas(id),
    autor_id     INTEGER NOT NULL REFERENCES usuarios(id),
    texto        TEXT NOT NULL CHECK (char_length(texto) BETWEEN 1 AND 2000 AND octet_length(texto) <= 4096),
    sede_origen  TEXT NOT NULL,
    enviado_en   TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS mensajes_sala_fecha ON mensajes (sala_id, enviado_en);

-- Métricas para Estadística: sin identificadores de personas.
CREATE TABLE IF NOT EXISTS metricas (
    id         BIGSERIAL PRIMARY KEY,
    evento     TEXT NOT NULL,
    valor      DOUBLE PRECISION NOT NULL,
    sede       TEXT NOT NULL DEFAULT '',
    creado_en  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS metricas_evento_fecha ON metricas (evento, creado_en);
