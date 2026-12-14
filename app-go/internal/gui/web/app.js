// Chat empresarial · interfaz gráfica.
// Esta capa solo pide datos y muestra resultados. Cada operación llama a
// /api/..., que usa ClienteChat (servidor Go por WSS y FastAPI por HTTPS).
'use strict';

const MAX_CARACTERES = 2000;
const MAX_BYTES = 4096;
const AVISO_VENCE_MS = 2 * 60 * 1000;

// Menú por rol: una pantalla por operación de RF-SW-02.
const OP = {
  op01: 'Enviar a canal', op02: 'Mensaje directo', op03: 'Mensajes recibidos', op04: 'Historial',
  op05: 'Canales y chats', op06: 'Usuarios conectados', op07: 'Crear canal', op08: 'Agregar miembro',
  op09: 'Quitar miembro', op10: 'Crear cuenta', op11: 'Desactivar cuenta', op12: 'Asignar rol', op13: 'Estadísticas',
};
const CHAT = [['Mensajes', ['op01', 'op02', 'op03', 'op04']], ['Consultas', ['op05', 'op06']]];
const MENU = {
  empleado: CHAT,
  supervisor: [...CHAT, ['Supervisión', ['op07', 'op08', 'op09']]],
  ti: [['Cuentas', ['op10', 'op11', 'op12']], ['Informes', ['op13', 'op06']]],
};
const ROL = { empleado: 'Empleado', supervisor: 'Supervisor', ti: 'Administrador de TI' };

const $ = (id) => document.getElementById(id);
const estado = { sesion: null, eventos: null, salas: [], recibidos: 0, avisoVence: false, temporizador: null, op04Sala: 0 };

// ---------- Comunicación con el programa local ----------
async function api(metodo, ruta, cuerpo) {
  let r;
  try {
    r = await fetch(ruta, {
      method: metodo, credentials: 'same-origin',
      headers: cuerpo ? { 'Content-Type': 'application/json' } : {},
      body: cuerpo ? JSON.stringify(cuerpo) : undefined,
    });
  } catch {
    return { ok: false, tipo: 'local', mensaje: 'La ventana perdió contacto con el programa de la interfaz. Ciérrela y vuelva a abrir el programa gui.' };
  }
  try { return await r.json(); } catch { return { ok: false, tipo: 'error', mensaje: 'Respuesta no válida del programa de la interfaz.' }; }
}

// ---------- Avisos ----------
function anunciar(texto) { const a = $('anuncio'); a.textContent = ''; setTimeout(() => { a.textContent = texto; }, 50); }

function aviso(contenedor, clase, titulo, texto, reintentar) {
  contenedor.replaceChildren();
  contenedor.className = 'aviso ' + clase;
  contenedor.setAttribute('role', clase === 'exito' ? 'status' : 'alert');
  const p = document.createElement('p');
  if (titulo) { const s = document.createElement('strong'); s.textContent = titulo; p.append(s); }
  p.append(document.createTextNode(texto));
  contenedor.append(p);
  if (reintentar) {
    const b = document.createElement('button');
    b.type = 'button'; b.className = 'boton secundario'; b.textContent = 'Reintentar';
    b.addEventListener('click', reintentar);
    contenedor.append(b);
  }
  contenedor.hidden = false;
}
function limpiarAviso(c) { c.hidden = true; c.replaceChildren(); }
const banda = () => $('banda');

function errorCampo(id, texto) {
  const campo = $(id), err = $(id + '-error');
  campo.setAttribute('aria-invalid', 'true');
  if (err) { err.textContent = texto; err.hidden = false; }
}
function limpiarCampos(form) {
  form.querySelectorAll('[aria-invalid]').forEach((c) => c.removeAttribute('aria-invalid'));
  form.querySelectorAll('.error-campo').forEach((e) => { e.hidden = true; e.textContent = ''; });
}

// Muestra el resultado de una operación según su tipo.
function mostrarResultado(res, reintentar) {
  const b = banda();
  if (res.ok) { if (res.mensaje) aviso(b, 'exito', 'Listo. ', res.mensaje); else limpiarAviso(b); return true; }
  switch (res.tipo) {
    case 'sesion': abrirSesionTerminada(res.mensaje); break;
    case 'servicio': aviso(b, 'alerta', 'Sin respuesta. ', res.mensaje, reintentar); break;
    case 'local': aviso(b, 'error', 'Interfaz desconectada. ', res.mensaje); break;
    case 'permiso': aviso(b, 'error', 'No permitido. ', res.mensaje); break;
    default: aviso(b, 'error', 'No se pudo completar. ', res.mensaje);
  }
  b.scrollIntoView({ block: 'nearest' });
  return false;
}

// Ejecuta un envío de formulario con el botón ocupado.
async function enviar(form, accion) {
  const boton = form.querySelector('button[type="submit"]');
  if (boton.getAttribute('aria-busy') === 'true') return;
  boton.setAttribute('aria-busy', 'true');
  try { await accion(); } finally { boton.removeAttribute('aria-busy'); }
}

// ---------- Inicio de sesión ----------
async function iniciarSesion(ev) {
  ev?.preventDefault();
  const form = $('f-ingreso'), caja = $('aviso-ingreso');
  limpiarCampos(form); limpiarAviso(caja);
  const usuario = $('i-usuario').value.trim(), clave = $('i-clave').value;
  if (!usuario) errorCampo('i-usuario', 'Escriba su usuario, por ejemplo ana.perez.');
  if (!clave) errorCampo('i-clave', 'Escriba su contraseña.');
  if (!usuario || !clave) { form.querySelector('[aria-invalid="true"]').focus(); return; }
  await enviar(form, async () => {
    const res = await api('POST', '/api/sesion', { usuario, clave });
    if (res.ok) { $('i-clave').value = ''; entrar(res.datos); return; }
    if (res.tipo === 'credenciales') {
      aviso(caja, 'error', 'Usuario o contraseña incorrectos. ', 'Revise los datos e intente de nuevo.');
      errorCampo('i-clave', 'Vuelva a escribir la contraseña.');
      $('i-clave').value = ''; $('i-clave').focus();
    } else if (res.tipo === 'servicio') {
      aviso(caja, 'alerta', 'Sin respuesta. ', res.mensaje, iniciarSesion);
    } else {
      aviso(caja, 'error', 'No se pudo iniciar sesión. ', res.mensaje);
    }
  });
}

function entrar(datos) {
  estado.sesion = datos;
  estado.avisoVence = false;
  const p = datos.perfil;
  if (estado.usuarioPrevio && estado.usuarioPrevio !== p.usuario) {
    // Otra persona en el mismo equipo: no se muestran datos de la sesión anterior.
    ['op01-lista', 'op03-lista', 'op04-lista', 'op05-lista', 'op06-lista'].forEach((id) => $(id).replaceChildren());
    document.querySelectorAll('#vista-app form').forEach((f) => f.reset());
    $('op03-vacio').hidden = false; $('op04-total').hidden = true; estado.op04Sala = 0; estado.recibidos = 0;
  }
  estado.usuarioPrevio = p.usuario;
  $('u-nombre').textContent = p.nombre || p.usuario;
  $('u-detalle').textContent = [ROL[p.rol] || p.rol, p.area, p.sede].filter(Boolean).join(' · ');
  armarMenu(p.rol);
  $('vista-ingreso').hidden = true;
  $('vista-app').hidden = false;
  vigilarVencimiento();
  const inicial = MENU[p.rol]?.[0]?.[1]?.[0] || 'op05';
  const actual = location.hash.slice(1);
  if (permitida(actual)) mostrar(actual); else location.hash = inicial;
}

function salirALogin(mensajeExito) {
  estado.sesion = null;
  clearInterval(estado.temporizador);
  document.title = 'Iniciar sesión · Chat empresarial';
  $('vista-app').hidden = true;
  $('vista-ingreso').hidden = false;
  limpiarAviso(banda());
  const caja = $('aviso-ingreso');
  if (mensajeExito) aviso(caja, 'exito', '', mensajeExito); else limpiarAviso(caja);
  $('t-ingreso').focus();
}

function abrirSesionTerminada(mensaje) {
  if (!estado.sesion) return;
  $('d-sesion-p').textContent = (mensaje || 'Su sesión venció. Inicie sesión de nuevo para continuar.') + ' Lo que estaba escribiendo se conserva.';
  const d = $('d-sesion');
  if (!d.open) d.showModal();
}

function vigilarVencimiento() {
  clearInterval(estado.temporizador);
  const revisar = () => {
    if (!estado.sesion) return;
    const falta = new Date(estado.sesion.vence_en) - Date.now();
    const hora = new Date(estado.sesion.vence_en).toLocaleTimeString('es-EC', { hour: '2-digit', minute: '2-digit' });
    $('vence').textContent = 'La sesión vence a las ' + hora;
    if (falta <= 0) abrirSesionTerminada();
    else if (falta <= AVISO_VENCE_MS && !estado.avisoVence) {
      estado.avisoVence = true;
      aviso(banda(), 'alerta', 'Su sesión vence en 2 minutos. ', 'Termine lo que está escribiendo; después deberá iniciar sesión de nuevo.');
    }
  };
  revisar();
  estado.temporizador = setInterval(revisar, 15000);
}

// ---------- Navegación ----------
function permitida(op) { return !!estado.sesion && (MENU[estado.sesion.perfil.rol] || []).some((g) => g[1].includes(op)); }

function armarMenu(rol) {
  const menu = $('menu');
  menu.replaceChildren();
  for (const [titulo, ops] of MENU[rol] || []) {
    const g = document.createElement('div'); g.className = 'grupo';
    const h = document.createElement('h2'); h.textContent = titulo; g.append(h);
    for (const op of ops) {
      const a = document.createElement('a');
      a.className = 'enlace-menu'; a.href = '#' + op; a.dataset.op = op;
      const s = document.createElement('span'); s.textContent = OP[op]; a.append(s);
      if (op === 'op03') { const i = document.createElement('span'); i.id = 'insignia'; i.className = 'insignia'; i.hidden = true; a.append(i); }
      g.append(a);
    }
    menu.append(g);
  }
}

function mostrar(op) {
  if (!permitida(op)) return;
  document.querySelectorAll('[data-pantalla]').forEach((s) => { s.hidden = s.dataset.pantalla !== op; });
  document.querySelectorAll('.enlace-menu').forEach((a) => {
    if (a.dataset.op === op) a.setAttribute('aria-current', 'page'); else a.removeAttribute('aria-current');
  });
  const pantalla = document.querySelector(`[data-pantalla="${op}"]`);
  limpiarAviso(banda());
  document.title = OP[op] + ' · Chat empresarial';
  pantalla.querySelector('h1').focus();
  CARGAR[op]?.();
}

window.addEventListener('hashchange', () => { if (estado.sesion) mostrar(location.hash.slice(1)); });

// ---------- Mensajes ----------
function iniciales(nombre) { return (nombre || '?').split(/[\s.]+/).filter(Boolean).slice(0, 2).map((x) => x[0].toUpperCase()).join(''); }
function hora(fecha) {
  const d = new Date(fecha), hoy = new Date();
  const h = d.toLocaleTimeString('es-EC', { hour: '2-digit', minute: '2-digit' });
  return d.toDateString() === hoy.toDateString() ? h : d.toLocaleDateString('es-EC') + ' ' + h;
}
function nombreSala(m) {
  if (m.sala_tipo === 'directo') return 'Directo';
  if (m.sala_nombre) return '# ' + m.sala_nombre;
  const s = estado.salas.find((x) => x.id === m.sala_id);
  return s ? etiquetaSala(s) : '';
}
function tarjetaMensaje(m, { nuevo = false, sala = false } = {}) {
  const art = document.createElement('article'); art.className = 'mensaje' + (nuevo ? ' nuevo' : '');
  const av = document.createElement('div'); av.className = 'avatar'; av.setAttribute('aria-hidden', 'true'); av.textContent = iniciales(m.autor_nombre || m.autor);
  const cuerpo = document.createElement('div'); cuerpo.className = 'mensaje-cuerpo';
  const cab = document.createElement('div'); cab.className = 'mensaje-cabecera';
  const add = (clase, texto) => { const s = document.createElement('span'); s.className = clase; s.textContent = texto; cab.append(s); };
  if (sala) add('mensaje-sala', nombreSala(m));
  add('mensaje-autor', m.autor_nombre || m.autor || 'Usuario');
  add('mensaje-meta', [m.sede_origen, hora(m.enviado_en)].filter(Boolean).join(' · '));
  if (nuevo) add('mensaje-marca', 'Nuevo');
  const p = document.createElement('p'); p.className = 'mensaje-texto'; p.textContent = m.texto;
  cuerpo.append(cab, p); art.append(av, cuerpo);
  return art;
}

// La conexión de eventos dura lo mismo que la ventana (no la sesión): el
// programa gui la usa para saber que la ventana sigue abierta.
function abrirEventos() {
  const es = new EventSource('/api/eventos');
  es.addEventListener('mensaje', (e) => recibir(JSON.parse(e.data)));
  es.addEventListener('sesion', (e) => abrirSesionTerminada(JSON.parse(e.data).mensaje));
  es.addEventListener('conexion', (e) => conexion(JSON.parse(e.data)));
  estado.eventos = es;
}

// RF-SW-02.3: un mensaje nuevo se muestra en Mensajes recibidos y, si está
// abierta la sala, también en Enviar a canal o Historial.
function recibir(m) {
  if (!estado.sesion) return;
  $('op03-vacio').hidden = true;
  $('op03-lista').prepend(tarjetaMensaje(m, { nuevo: true, sala: true }));
  if (Number($('op01-canal').value) === m.sala_id) $('op01-lista').append(tarjetaMensaje(m, { nuevo: true }));
  if (estado.op04Sala === m.sala_id) $('op04-lista').append(tarjetaMensaje(m, { nuevo: true }));
  const viendo = !document.querySelector('[data-pantalla="op03"]').hidden;
  if (!viendo) {
    estado.recibidos++;
    const i = $('insignia');
    if (i) { i.textContent = estado.recibidos; i.hidden = false; i.setAttribute('aria-label', estado.recibidos + ' sin leer'); }
  }
  anunciar('Nuevo mensaje de ' + (m.autor_nombre || m.autor) + (nombreSala(m) ? ' en ' + nombreSala(m) : ''));
}

function conexion(d) {
  if (!estado.sesion) return;
  const b = banda();
  if (d.estado === 'perdida') aviso(b, 'alerta', 'Se perdió la conexión con el servidor. ', 'Intentando reconectar…');
  else if (d.estado === 'reconectando') aviso(b, 'alerta', 'Se perdió la conexión con el servidor. ', `Intento ${d.intento} de ${d.total}…`);
  else if (d.estado === 'restablecida') aviso(b, 'exito', 'Listo. ', 'Conexión restablecida.');
  else if (d.tipo === 'sesion') abrirSesionTerminada(d.mensaje);
  else aviso(b, 'alerta', 'Sin respuesta. ', d.mensaje, reconectar);
}
async function reconectar() {
  aviso(banda(), 'alerta', 'Reconectando… ', 'Espere un momento.');
  mostrarResultado(await api('POST', '/api/reconectar'), reconectar);
}

// ---------- Salas (para las listas desplegables) ----------
function etiquetaSala(s) { return s.tipo === 'directo' ? 'Directo con ' + s.nombre : '# ' + s.nombre; }
async function cargarSalas(reintentar) {
  const res = await api('GET', '/api/salas');
  if (!res.ok) { mostrarResultado(res, reintentar); return false; }
  estado.salas = res.datos || [];
  document.querySelectorAll('select[data-salas]').forEach((sel) => {
    const previo = sel.value;
    const lista = estado.salas.filter((s) => sel.dataset.salas === 'todas' || s.tipo === sel.dataset.salas);
    sel.replaceChildren();
    if (!lista.length) { const o = document.createElement('option'); o.value = ''; o.textContent = 'No tiene canales todavía'; sel.append(o); }
    for (const s of lista) { const o = document.createElement('option'); o.value = s.id; o.textContent = etiquetaSala(s); sel.append(o); }
    if (lista.some((s) => String(s.id) === previo)) sel.value = previo;
  });
  return true;
}

// ---------- Validación de texto de mensaje (mismos límites que el servidor) ----------
function validarTexto(idTexto) {
  const t = $(idTexto).value;
  const n = [...t].length;
  if (!t.trim()) { errorCampo(idTexto, 'El mensaje está vacío. Escriba un texto.'); return null; }
  if (n > MAX_CARACTERES) { errorCampo(idTexto, `El mensaje tiene ${n} caracteres. El máximo es ${MAX_CARACTERES}. Acórtelo.`); return null; }
  if (new TextEncoder().encode(t).length > MAX_BYTES) { errorCampo(idTexto, `El mensaje ocupa más de ${MAX_BYTES} bytes. Acórtelo.`); return null; }
  return t;
}
function requerido(id, texto) { const v = $(id).value.trim(); if (!v) errorCampo(id, texto); return v; }
function primerError(form) { const c = form.querySelector('[aria-invalid="true"]'); if (c) { c.focus(); return true; } return false; }

// ---------- Pantallas ----------
const CARGAR = {
  op01: async () => { if (await cargarSalas(CARGAR.op01)) ultimos(); },
  op02: () => {},
  op03: async () => {
    estado.recibidos = 0;
    const i = $('insignia'); if (i) i.hidden = true;
    if ($('op03-lista').children.length) return;
    const res = await api('GET', '/api/recibidos');
    if (!mostrarResultado(res, CARGAR.op03)) return;
    const lista = res.datos || [];
    $('op03-vacio').hidden = lista.length > 0;
    $('op03-lista').replaceChildren(...lista.slice().reverse().map((m) => tarjetaMensaje(m, { nuevo: true, sala: true })));
  },
  op04: () => cargarSalas(CARGAR.op04),
  op05: async () => {
    if (!(await cargarSalas(CARGAR.op05))) return;
    const ul = $('op05-lista'); ul.replaceChildren();
    $('op05-vacio').hidden = estado.salas.length > 0;
    for (const s of estado.salas) {
      const li = document.createElement('li');
      const d = document.createElement('span'); d.className = 'lista-dato';
      const n = document.createElement('span'); n.textContent = etiquetaSala(s);
      const sub = document.createElement('span'); sub.className = 'lista-sub';
      sub.textContent = s.tipo === 'directo' ? 'Chat directo' : 'Canal' + (s.area ? ' · ' + s.area : '');
      d.append(n, sub);
      const b = document.createElement('button'); b.type = 'button'; b.className = 'enlace'; b.textContent = 'Ver historial';
      b.setAttribute('aria-label', 'Ver historial de ' + etiquetaSala(s));
      b.addEventListener('click', () => { location.hash = 'op04'; setTimeout(() => { $('op04-sala').value = s.id; consultarHistorial(); }, 0); });
      li.append(d, b); ul.append(li);
    }
  },
  op06: async () => {
    const res = await api('GET', '/api/conectados');
    if (!mostrarResultado(res, CARGAR.op06)) return;
    const lista = res.datos || [];
    $('op06-titulo').textContent = lista.length === 1 ? '1 conectado' : lista.length + ' conectados';
    const yo = estado.sesion.perfil.usuario;
    $('op06-lista').replaceChildren(...lista.map((c) => {
      const li = document.createElement('li');
      const n = document.createElement('span');
      const p = document.createElement('span'); p.className = 'punto'; p.setAttribute('aria-hidden', 'true');
      n.append(p, document.createTextNode((c.nombre || c.usuario) + (c.usuario === yo ? ' (usted)' : '')));
      const s = document.createElement('span'); s.className = 'lista-sub'; s.textContent = c.sede;
      li.append(n, s); return li;
    }));
  },
  op08: () => cargarSalas(CARGAR.op08),
  op09: () => cargarSalas(CARGAR.op09),
  op13: () => {
    if (!$('op13-hasta').value) {
      const hoy = new Date(), ini = new Date(hoy.getFullYear(), hoy.getMonth(), 1);
      const iso = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
      $('op13-desde').value = iso(ini); $('op13-hasta').value = iso(hoy);
    }
  },
};

async function ultimos() {
  const id = Number($('op01-canal').value);
  const titulo = $('op01-t-ultimos'), lista = $('op01-lista');
  if (!id) { titulo.textContent = 'Últimos mensajes'; lista.replaceChildren(); return; }
  titulo.textContent = 'Últimos mensajes en ' + $('op01-canal').selectedOptions[0].textContent;
  const res = await api('GET', '/api/historial?sala=' + id);
  if (!res.ok) { mostrarResultado(res, ultimos); return; }
  lista.replaceChildren(...(res.datos || []).slice(-5).map((m) => tarjetaMensaje(m)));
}

async function consultarHistorial() {
  const form = $('f-op04'); limpiarCampos(form);
  const id = Number($('op04-sala').value);
  if (!id) { errorCampo('op04-sala', 'Elija el canal o chat que quiere consultar.'); primerError(form); return; }
  const res = await api('GET', '/api/historial?sala=' + id);
  if (!mostrarResultado(res, consultarHistorial)) return;
  estado.op04Sala = id;
  const lista = res.datos || [];
  $('op04-lista').replaceChildren(...lista.map((m) => tarjetaMensaje(m)));
  $('op04-total').textContent = 'Mensajes mostrados: ' + lista.length + (lista.length ? '.' : '. Esta sala todavía no tiene mensajes.');
  $('op04-total').hidden = false;
  anunciar('Historial cargado: ' + lista.length + ' mensajes.');
}

// Formularios: cada uno valida lo mínimo y llama a su operación.
const FORMULARIOS = {
  'f-op01': async (form) => {
    const sala = Number($('op01-canal').value);
    if (!sala) errorCampo('op01-canal', 'Elija el canal al que quiere escribir.');
    const texto = validarTexto('op01-texto');
    if (primerError(form)) return;
    const res = await api('POST', '/api/mensajes/canal', { sala_id: sala, texto });
    if (mostrarResultado(res, () => form.requestSubmit())) {
      $('op01-texto').value = ''; contar($('op01-texto'));
      $('op01-lista').append(tarjetaMensaje(res.datos));
    }
  },
  'f-op02': async (form) => {
    const destino = requerido('op02-destino', 'Escriba el usuario de la persona, por ejemplo jorge.mora.');
    const texto = validarTexto('op02-texto');
    if (primerError(form)) return;
    const res = await api('POST', '/api/mensajes/directo', { destino, texto });
    if (mostrarResultado(res, () => form.requestSubmit())) { $('op02-texto').value = ''; contar($('op02-texto')); }
  },
  'f-op04': () => consultarHistorial(),
  'f-op07': async (form) => {
    const nombre = requerido('op07-nombre', 'Escriba el nombre del canal.');
    if (nombre && ([...nombre].length < 3 || [...nombre].length > 40)) errorCampo('op07-nombre', 'El nombre debe tener de 3 a 40 caracteres.');
    if (primerError(form)) return;
    const res = await api('POST', '/api/canales', { nombre });
    if (mostrarResultado(res, () => form.requestSubmit())) { $('op07-nombre').value = ''; cargarSalas(); }
  },
  'f-op08': (form) => miembro(form, 'op08', '/api/miembros'),
  'f-op09': (form) => miembro(form, 'op09', '/api/miembros/quitar'),
  'f-op10': async (form) => {
    const usuario = requerido('op10-usuario', 'Escriba el usuario, por ejemplo pedro.gomez.');
    const nombre = requerido('op10-nombre', 'Escriba el nombre completo.');
    const area = requerido('op10-area', 'Escriba el área, por ejemplo Ventas.');
    const clave = $('op10-clave').value, n = [...clave].length;
    if (n < 12 || n > 128) errorCampo('op10-clave', `La contraseña inicial debe tener de 12 a 128 caracteres (tiene ${n}).`);
    if (primerError(form)) return;
    const res = await api('POST', '/api/cuentas', { usuario, nombre, clave, rol: $('op10-rol').value, area, sede_id: Number($('op10-sede').value) });
    $('op10-clave').value = '';
    if (mostrarResultado(res, null)) form.reset();
  },
  'f-op11': async (form) => {
    const usuario = requerido('op11-usuario', 'Escriba el usuario de la cuenta.');
    if (primerError(form)) return;
    const ok = await confirmar('¿Desactivar la cuenta de ' + usuario + '?',
      'La persona no podrá iniciar sesión y su sesión abierta se cerrará en menos de 60 segundos. Su historial se conserva.', 'Desactivar cuenta', true);
    if (!ok) return;
    const res = await api('POST', '/api/cuentas/desactivar', { usuario });
    if (mostrarResultado(res, () => form.requestSubmit())) form.reset();
  },
  'f-op12': async (form) => {
    const usuario = requerido('op12-usuario', 'Escriba el usuario de la cuenta.');
    if (primerError(form)) return;
    const res = await api('POST', '/api/cuentas/rol', { usuario, rol: $('op12-rol').value });
    if (mostrarResultado(res, () => form.requestSubmit())) form.reset();
  },
  'f-op13': async (form) => {
    const desde = $('op13-desde').value, hasta = $('op13-hasta').value;
    if (!desde) errorCampo('op13-desde', 'Elija la fecha inicial.');
    if (!hasta) errorCampo('op13-hasta', 'Elija la fecha final.');
    if (desde && hasta && hasta < desde) errorCampo('op13-hasta', 'La fecha Hasta no puede ser anterior a Desde.');
    if (primerError(form)) return;
    const res = await api('GET', `/api/estadisticas?desde=${desde}&hasta=${hasta}`);
    if (mostrarResultado(res, () => form.requestSubmit())) mostrarEstadisticas(res.datos);
  },
};

async function miembro(form, op, ruta) {
  const sala = Number($(op + '-canal').value);
  if (!sala) errorCampo(op + '-canal', 'Elija el canal.');
  const usuario = requerido(op + '-usuario', 'Escriba el usuario de la persona.');
  if (primerError(form)) return;
  const res = await api('POST', ruta, { sala_id: sala, usuario });
  if (mostrarResultado(res, () => form.requestSubmit())) $(op + '-usuario').value = '';
}

function mostrarEstadisticas(d) {
  const tiles = [];
  for (const [sede, n] of Object.entries(d.mensajes_por_sede || {})) tiles.push(['Mensajes de ' + sede, n]);
  const horas = Object.entries(d.mensajes_por_hora || {}).map(([h, n]) => [Number(h), n]).sort((a, b) => a[0] - b[0]);
  const pico = horas.reduce((m, x) => (x[1] > (m ? m[1] : 0) ? x : m), null);
  const franja = (h) => `${String(h).padStart(2, '0')}:00 a ${String((h + 1) % 24).padStart(2, '0')}:00`;
  tiles.push(['Hora con más mensajes', pico ? franja(pico[0]) : 'Sin mensajes']);
  tiles.push(['Latencia promedio', Math.round(d.latencia_promedio_ms || 0) + ' ms']);
  tiles.push(['Máximo de conectados', d.max_conectados || 0]);
  tiles.push(['Duración media de sesión', (d.duracion_sesion_min || 0).toLocaleString('es-EC', { maximumFractionDigits: 1 }) + ' min']);
  $('op13-tiles').replaceChildren(...tiles.map(([e, v]) => {
    const t = document.createElement('div'); t.className = 'tile';
    const a = document.createElement('span'); a.className = 'tile-etiqueta'; a.textContent = e;
    const b = document.createElement('span'); b.className = 'tile-valor'; b.textContent = v;
    t.append(a, b); return t;
  }));
  $('op13-tiles').hidden = false;
  const tbody = $('op13-horas').querySelector('tbody');
  tbody.replaceChildren(...horas.map(([h, n]) => {
    const tr = document.createElement('tr');
    const a = document.createElement('td'); a.textContent = franja(h);
    const b = document.createElement('td'); b.textContent = n;
    tr.append(a, b); return tr;
  }));
  $('op13-horas').hidden = horas.length === 0;
  anunciar('Estadísticas cargadas.');
}

// ---------- Diálogos ----------
function confirmar(titulo, texto, boton, peligro) {
  const d = $('d-confirmar');
  $('d-confirmar-t').textContent = titulo;
  $('d-confirmar-p').textContent = texto;
  const b = $('b-confirmar');
  b.textContent = boton; b.className = 'boton' + (peligro ? ' peligro' : '');
  return new Promise((resolver) => {
    const fin = (v) => { d.close(); b.removeEventListener('click', si); $('b-cancelar').removeEventListener('click', no); d.removeEventListener('cancel', no); resolver(v); };
    const si = () => fin(true), no = (e) => { e?.preventDefault?.(); fin(false); };
    b.addEventListener('click', si); $('b-cancelar').addEventListener('click', no); d.addEventListener('cancel', no);
    d.showModal(); $('b-cancelar').focus();
  });
}

// RF-SW-02.14
async function cerrarSesion() {
  const ok = await confirmar('¿Cerrar sesión?', 'Para volver a usar el chat deberá iniciar sesión de nuevo.', 'Cerrar sesión', false);
  if (!ok) return;
  const res = await api('DELETE', '/api/sesion');
  if (res.ok) salirALogin(res.tipo === 'servicio' ? res.mensaje : (res.mensaje || 'Sesión cerrada.'));
  else mostrarResultado(res, cerrarSesion);
}

// ---------- Contador de caracteres y atajos ----------
function contar(area) {
  const n = [...area.value].length;
  const c = $(area.dataset.contador);
  c.textContent = `${n} de ${MAX_CARACTERES} caracteres · Ctrl + Enter para enviar`;
  c.classList.toggle('excedido', n > MAX_CARACTERES);
}

// ---------- Arranque ----------
document.addEventListener('DOMContentLoaded', async () => {
  $('f-ingreso').addEventListener('submit', iniciarSesion);
  $('b-ver-clave').addEventListener('click', (e) => {
    const b = e.currentTarget, c = $('i-clave'), ver = c.type === 'password';
    c.type = ver ? 'text' : 'password';
    b.setAttribute('aria-pressed', String(ver));
    b.setAttribute('aria-label', ver ? 'Ocultar contraseña' : 'Mostrar contraseña');
  });
  for (const [id, f] of Object.entries(FORMULARIOS)) {
    const form = $(id);
    form.addEventListener('submit', (e) => { e.preventDefault(); limpiarCampos(form); enviar(form, () => f(form)); });
  }
  document.querySelectorAll('textarea[data-contador]').forEach((t) => {
    t.addEventListener('input', () => contar(t));
    t.addEventListener('keydown', (e) => { if (e.key === 'Enter' && e.ctrlKey) { e.preventDefault(); t.form.requestSubmit(); } });
  });
  $('op01-canal').addEventListener('change', ultimos);
  $('b-op06').addEventListener('click', () => CARGAR.op06());
  $('b-salir').addEventListener('click', cerrarSesion);
  $('b-sesion').addEventListener('click', () => { $('d-sesion').close(); salirALogin(); $('i-usuario').value = estado.ultimoUsuario || ''; $('i-clave').focus(); });
  $('d-sesion').addEventListener('cancel', (e) => e.preventDefault());

  abrirEventos();
  const info = await api('GET', '/api/info');
  if (info.ok) document.querySelectorAll('[data-red]').forEach((el) => { el.textContent = info.datos[el.dataset.red] || '—'; });

  const res = await api('GET', '/api/sesion');
  if (res.ok) entrar(res.datos); else $('i-usuario').focus();
});

// Recuerda el usuario para volver a iniciar sesión tras un vencimiento.
document.addEventListener('submit', (e) => { if (e.target.id === 'f-ingreso') estado.ultimoUsuario = $('i-usuario').value.trim(); }, true);
