package servidor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"chatempresarial/internal/almacen"
	"chatempresarial/internal/dominio"
	"chatempresarial/internal/protocolo"
	"chatempresarial/internal/sesion"
)

// Mensajes de error frecuentes: dicen qué pasó y qué hacer.
var (
	errSalaNoExiste    = protocolo.NuevoFallo(404, "La sala no existe. Revise el número en «Listar canales y chats».")
	errNoMiembro       = protocolo.NuevoFallo(403, "No es miembro de esa sala. Pida al supervisor del área que lo agregue.")
	errUsuarioNoExiste = protocolo.NuevoFallo(404, "El usuario no existe. Revise el nombre de usuario.")
)

func respuestaOK(datos any) protocolo.Respuesta {
	if datos == nil {
		return protocolo.Respuesta{Codigo: 200}
	}
	b, err := json.Marshal(datos)
	if err != nil {
		return protocolo.Respuesta{Codigo: 500, Error: "Error interno al preparar la respuesta. Avise a TI."}
	}
	return protocolo.Respuesta{Codigo: 200, Datos: b}
}

// respuestaError traduce un error a un código y un mensaje claro.
func (s *ServidorChat) respuestaError(err error) protocolo.Respuesta {
	var f *protocolo.Fallo
	switch {
	case errors.As(err, &f):
		return protocolo.Respuesta{Codigo: f.Codigo, Error: f.Mensaje}
	case errors.Is(err, almacen.ErrNoDisponible), errors.Is(err, context.DeadlineExceeded):
		return protocolo.Respuesta{Codigo: 503, Error: "La base de datos no está disponible. Intente en unos minutos."}
	default:
		s.registro.Printf("error interno: %v", err)
		return protocolo.Respuesta{Codigo: 500, Error: "Error interno del servidor. Intente de nuevo o avise a TI."}
	}
}

func leerDatos(p protocolo.Peticion, destino any) error {
	if len(p.Datos) == 0 || json.Unmarshal(p.Datos, destino) != nil {
		return protocolo.NuevoFallo(400, "Faltan datos o no tienen el formato correcto.")
	}
	return nil
}

// validarSesion comprueba, antes de cada operación protegida, que el token sea
// el de la conexión, que no haya vencido y que FastAPI lo siga aceptando.
func (s *ServidorChat) validarSesion(ctx context.Context, c *Conexion, p protocolo.Peticion) error {
	if p.Token == "" {
		return protocolo.NuevoFallo(401, "La petición no tiene sesión. Inicie sesión de nuevo.")
	}
	if err := p.Validar(); err != nil {
		return protocolo.NuevoFallo(400, mayuscula(err.Error())+".")
	}
	_, token := c.leerSesion()
	if p.Token != token {
		return protocolo.NuevoFallo(401, "La sesión no corresponde a esta conexión. Inicie sesión de nuevo.")
	}
	if !c.SesionVigente(s.ahora()) {
		return protocolo.NuevoFallo(401, "Su sesión venció. Inicie sesión de nuevo.")
	}
	ses, err := s.auth.ValidarToken(ctx, p.Token)
	switch {
	case errors.Is(err, sesion.ErrAutenticacionNoDisponible):
		return protocolo.NuevoFallo(503, "Autenticación no disponible. Intente en unos minutos.")
	case err != nil:
		return protocolo.NuevoFallo(401, "Su sesión no es válida o fue cerrada. Inicie sesión de nuevo.")
	}
	c.actualizarSesion(ses)
	return nil
}

// despachar valida la sesión y ejecuta la operación pedida.
func (s *ServidorChat) despachar(c *Conexion, p protocolo.Peticion, recibido time.Time) protocolo.Respuesta {
	ctx, cancelar := context.WithTimeout(context.Background(), esperaOperacion)
	defer cancelar()
	if err := s.validarSesion(ctx, c, p); err != nil {
		// Con 401 (sesión vencida o revocada), Conexion.Leer responde y cierra.
		return s.respuestaError(err)
	}
	u := c.usuario
	var (
		datos any
		err   error
	)
	switch p.Accion {
	case protocolo.AccionEnviarMensaje:
		var d protocolo.DatosEnviar
		if err = leerDatos(p, &d); err == nil {
			datos, err = s.EnviarMensaje(ctx, u, d.SalaID, d.Texto, recibido)
		}
	case protocolo.AccionEnviarDirecto:
		var d protocolo.DatosDirecto
		if err = leerDatos(p, &d); err == nil {
			datos, err = s.EnviarDirecto(ctx, u, d.Destino, d.Texto, recibido)
		}
	case protocolo.AccionHistorial:
		var d protocolo.DatosHistorial
		if err = leerDatos(p, &d); err == nil {
			datos, err = s.Historial(ctx, u, d.SalaID, d.Limite)
		}
	case protocolo.AccionListarSalas:
		datos, err = s.ListarSalas(ctx, u)
	case protocolo.AccionConectados:
		datos = s.listaConectados()
	case protocolo.AccionCrearCanal:
		var d protocolo.DatosCrearCanal
		if err = leerDatos(p, &d); err == nil {
			datos, err = s.CrearSala(ctx, u, d.Nombre)
		}
	case protocolo.AccionAgregarMiembro:
		var d protocolo.DatosMiembro
		if err = leerDatos(p, &d); err == nil {
			err = s.AgregarMiembro(ctx, u, d.SalaID, d.Usuario)
		}
	case protocolo.AccionQuitarMiembro:
		var d protocolo.DatosMiembro
		if err = leerDatos(p, &d); err == nil {
			err = s.QuitarMiembro(ctx, u, d.SalaID, d.Usuario)
		}
	case protocolo.AccionRegistrarPerfil:
		var d protocolo.Perfil
		if err = leerDatos(p, &d); err == nil {
			datos, err = s.cuentas.RegistrarPerfil(ctx, u, d)
		}
	case protocolo.AccionBuscarPerfil:
		var d protocolo.DatosUsuario
		if err = leerDatos(p, &d); err == nil {
			datos, err = s.cuentas.BuscarPerfil(ctx, u, d.Usuario)
		}
	case protocolo.AccionDesactivarCuenta:
		var d protocolo.DatosUsuario
		if err = leerDatos(p, &d); err == nil {
			var id int
			if id, err = s.cuentas.DesactivarCuenta(ctx, u, d.Usuario); err == nil {
				s.CerrarConexion(id, "Su cuenta fue desactivada por TI.")
			}
		}
	case protocolo.AccionAsignarRol:
		var d protocolo.DatosAsignarRol
		if err = leerDatos(p, &d); err == nil {
			var id int
			if id, err = s.cuentas.AsignarRol(ctx, u, d.Usuario, d.Rol); err == nil {
				s.CerrarConexion(id, "TI cambió su rol. Inicie sesión de nuevo para usar el rol nuevo.")
			}
		}
	case protocolo.AccionEstadisticas:
		var d protocolo.DatosEstadisticas
		if err = leerDatos(p, &d); err == nil {
			datos, err = s.cuentas.ConsultarEstadisticas(ctx, u, d.Desde, d.Hasta)
		}
	case protocolo.AccionCerrarSesion:
		datos = map[string]float64{"duracion_min": s.ahora().Sub(c.conectadoEn).Minutes()}
	default:
		err = protocolo.NuevoFallo(400, fmt.Sprintf("La acción «%s» no existe.", p.Accion))
	}
	if err != nil {
		return s.respuestaError(err)
	}
	return respuestaOK(datos)
}

func (s *ServidorChat) buscarSalaMiembro(ctx context.Context, u *dominio.Usuario, salaID int) (*dominio.Sala, error) {
	if salaID <= 0 {
		return nil, errSalaNoExiste
	}
	sala, err := s.repo.BuscarSala(ctx, salaID)
	if errors.Is(err, almacen.ErrNoEncontrado) {
		return nil, errSalaNoExiste
	}
	if err != nil {
		return nil, err
	}
	if !sala.EsMiembro(u.ID()) {
		return nil, errNoMiembro
	}
	return sala, nil
}

// publicar valida, guarda y difunde un mensaje en la sala.
func (s *ServidorChat) publicar(ctx context.Context, u *dominio.Usuario, sala *dominio.Sala, texto string, recibido time.Time) (protocolo.Mensaje, error) {
	m := protocolo.Mensaje{SalaID: sala.ID(), SalaNombre: sala.Nombre(), SalaTipo: sala.Tipo(), AutorID: u.ID(),
		Autor: u.Usuario(), AutorNombre: u.Nombre(), Texto: texto, SedeOrigen: u.Sede().Nombre(), EnviadoEn: s.ahora().UTC()}
	if err := m.Validar(); err != nil {
		return m, protocolo.NuevoFallo(400, mayuscula(err.Error())+".")
	}
	if !s.limite.permitir(u.ID(), s.ahora()) {
		return m, protocolo.NuevoFallo(429, "Envió más de 30 mensajes en un minuto. Espere un momento e intente de nuevo.")
	}
	if err := s.repo.GuardarMensaje(ctx, &m); err != nil {
		return m, err
	}
	s.Difundir(m, sala)
	s.registrarMetrica("latencia_ms", float64(time.Since(recibido).Microseconds())/1000, m.SedeOrigen)
	s.registrarMetrica("longitud_mensaje", float64(m.Longitud()), m.SedeOrigen)
	return m, nil
}

func mayuscula(t string) string {
	if t == "" {
		return t
	}
	r := []rune(t)
	if r[0] >= 'a' && r[0] <= 'z' {
		r[0] -= 32
	}
	return string(r)
}

// EnviarMensaje publica un mensaje en un canal del que el usuario es miembro.
func (s *ServidorChat) EnviarMensaje(ctx context.Context, u *dominio.Usuario, salaID int, texto string, recibido time.Time) (protocolo.Mensaje, error) {
	if err := protocolo.ValidarTexto(texto); err != nil {
		return protocolo.Mensaje{}, protocolo.NuevoFallo(400, mayuscula(err.Error())+".")
	}
	sala, err := s.buscarSalaMiembro(ctx, u, salaID)
	if err != nil {
		return protocolo.Mensaje{}, err
	}
	return s.publicar(ctx, u, sala, texto, recibido)
}

// EnviarDirecto abre (o reutiliza) el chat directo y publica el mensaje.
func (s *ServidorChat) EnviarDirecto(ctx context.Context, u *dominio.Usuario, destino, texto string, recibido time.Time) (protocolo.Mensaje, error) {
	if err := protocolo.ValidarTexto(texto); err != nil {
		return protocolo.Mensaje{}, protocolo.NuevoFallo(400, mayuscula(err.Error())+".")
	}
	sala, err := s.AbrirDirecto(ctx, u, destino)
	if err != nil {
		return protocolo.Mensaje{}, err
	}
	return s.publicar(ctx, u, sala, texto, recibido)
}

// AbrirDirecto devuelve la sala directa entre u y el destinatario; la crea si
// no existe. El destinatario debe existir y estar activo.
func (s *ServidorChat) AbrirDirecto(ctx context.Context, u *dominio.Usuario, destino string) (*dominio.Sala, error) {
	nombre, err := dominio.NormalizarUsuario(destino)
	if err != nil {
		return nil, protocolo.NuevoFallo(400, err.Error())
	}
	otro, err := s.repo.BuscarUsuario(ctx, nombre)
	if errors.Is(err, almacen.ErrNoEncontrado) {
		return nil, errUsuarioNoExiste
	} else if err != nil {
		return nil, err
	}
	if otro.ID() == u.ID() {
		return nil, protocolo.NuevoFallo(400, "No puede enviarse un mensaje directo a sí mismo. Elija a otra persona.")
	}
	if !otro.Activo() {
		return nil, protocolo.NuevoFallo(400, "La cuenta de ese usuario está desactivada. Elija a otra persona.")
	}
	a, b := u.ID(), otro.ID()
	if a > b {
		a, b = b, a
	}
	clave := fmt.Sprintf("directo:%d-%d", a, b)
	sala, err := s.repo.BuscarSalaPorNombre(ctx, clave)
	if err == nil {
		return sala, nil
	}
	if !errors.Is(err, almacen.ErrNoEncontrado) {
		return nil, err
	}
	sala = dominio.NuevaSala(0, clave, dominio.TipoDirecto, "")
	sala.AgregarMiembro(u)
	sala.AgregarMiembro(otro)
	if err := s.repo.GuardarSala(ctx, sala); errors.Is(err, almacen.ErrDuplicado) {
		return s.repo.BuscarSalaPorNombre(ctx, clave)
	} else if err != nil {
		return nil, err
	}
	return sala, nil
}

// Historial devuelve los últimos mensajes (1 a 100) de una sala de la que el
// usuario es miembro, del más antiguo al más reciente.
func (s *ServidorChat) Historial(ctx context.Context, u *dominio.Usuario, salaID, limite int) ([]protocolo.Mensaje, error) {
	if limite <= 0 || limite > 100 {
		limite = 100
	}
	if _, err := s.buscarSalaMiembro(ctx, u, salaID); err != nil {
		return nil, err
	}
	lista, err := s.repo.HistorialSala(ctx, salaID, limite)
	if lista == nil {
		lista = []protocolo.Mensaje{}
	}
	return lista, err
}

// ListarSalas devuelve los canales y chats directos del usuario.
func (s *ServidorChat) ListarSalas(ctx context.Context, u *dominio.Usuario) ([]protocolo.SalaResumen, error) {
	salas, err := s.repo.SalasDeUsuario(ctx, u.ID())
	if err != nil {
		return nil, err
	}
	lista := make([]protocolo.SalaResumen, 0, len(salas))
	for _, sala := range salas {
		r := protocolo.SalaResumen{ID: sala.ID(), Nombre: sala.Nombre(), Tipo: sala.Tipo(), Area: sala.Area()}
		if sala.Tipo() == dominio.TipoDirecto {
			for _, id := range sala.Miembros() {
				if id != u.ID() {
					if otro, err := s.repo.BuscarUsuarioPorID(ctx, id); err == nil {
						r.Nombre = otro.Nombre()
					}
				}
			}
		}
		lista = append(lista, r)
	}
	return lista, nil
}

func (s *ServidorChat) listaConectados() []protocolo.Conectado {
	usuarios := s.UsuariosConectados()
	lista := make([]protocolo.Conectado, 0, len(usuarios))
	for _, u := range usuarios {
		lista = append(lista, protocolo.Conectado{Usuario: u.Usuario(), Nombre: u.Nombre(), Sede: u.Sede().Nombre()})
	}
	sort.Slice(lista, func(i, j int) bool { return lista[i].Nombre < lista[j].Nombre })
	return lista
}

// CrearSala crea un canal en el área del supervisor; él queda como miembro.
func (s *ServidorChat) CrearSala(ctx context.Context, u *dominio.Usuario, nombre string) (protocolo.SalaResumen, error) {
	if !u.EsSupervisor() {
		return protocolo.SalaResumen{}, protocolo.NuevoFallo(403, "No tiene permiso para crear canales. Pida al supervisor de su área.")
	}
	nombre, err := dominio.ValidarNombreCanal(nombre)
	if err != nil {
		return protocolo.SalaResumen{}, protocolo.NuevoFallo(400, err.Error())
	}
	sala := dominio.NuevaSala(0, nombre, dominio.TipoCanal, u.Area())
	if err := sala.AgregarMiembro(u); err != nil {
		return protocolo.SalaResumen{}, protocolo.NuevoFallo(400, err.Error())
	}
	if err := s.repo.GuardarSala(ctx, sala); errors.Is(err, almacen.ErrDuplicado) {
		return protocolo.SalaResumen{}, protocolo.NuevoFallo(409, "Ya existe un canal con ese nombre. Elija otro nombre.")
	} else if err != nil {
		return protocolo.SalaResumen{}, err
	}
	return protocolo.SalaResumen{ID: sala.ID(), Nombre: sala.Nombre(), Tipo: sala.Tipo(), Area: sala.Area()}, nil
}

// salaDeSupervisor comprueba que u sea supervisor del área del canal y busca
// al usuario indicado.
func (s *ServidorChat) salaDeSupervisor(ctx context.Context, u *dominio.Usuario, salaID int, usuario string) (*dominio.Sala, *dominio.Usuario, error) {
	if !u.EsSupervisor() {
		return nil, nil, protocolo.NuevoFallo(403, "No tiene permiso para administrar miembros. Pida al supervisor de su área.")
	}
	if salaID <= 0 {
		return nil, nil, errSalaNoExiste
	}
	sala, err := s.repo.BuscarSala(ctx, salaID)
	if errors.Is(err, almacen.ErrNoEncontrado) {
		return nil, nil, errSalaNoExiste
	} else if err != nil {
		return nil, nil, err
	}
	if sala.Tipo() != dominio.TipoCanal || sala.Area() != u.Area() {
		return nil, nil, protocolo.NuevoFallo(403, "Solo puede administrar los canales de su área.")
	}
	nombre, err := dominio.NormalizarUsuario(usuario)
	if err != nil {
		return nil, nil, protocolo.NuevoFallo(400, err.Error())
	}
	otro, err := s.repo.BuscarUsuario(ctx, nombre)
	if errors.Is(err, almacen.ErrNoEncontrado) {
		return nil, nil, errUsuarioNoExiste
	} else if err != nil {
		return nil, nil, err
	}
	return sala, otro, nil
}

// AgregarMiembro añade a un usuario activo del área al canal del supervisor.
func (s *ServidorChat) AgregarMiembro(ctx context.Context, u *dominio.Usuario, salaID int, usuario string) error {
	sala, otro, err := s.salaDeSupervisor(ctx, u, salaID, usuario)
	if err != nil {
		return err
	}
	if otro.Area() != sala.Area() {
		return protocolo.NuevoFallo(403, "Ese usuario es de otra área. Solo puede agregar personas de su área.")
	}
	switch err := sala.AgregarMiembro(otro); {
	case errors.Is(err, dominio.ErrYaEsMiembro):
		return protocolo.NuevoFallo(400, "Ese usuario ya es miembro del canal.")
	case errors.Is(err, dominio.ErrCuentaInactiva):
		return protocolo.NuevoFallo(400, "La cuenta de ese usuario está desactivada.")
	case err != nil:
		return err
	}
	return s.repo.GuardarSala(ctx, sala)
}

// QuitarMiembro retira a un usuario del canal del supervisor. Desde ese
// momento no recibe mensajes ni puede leer el historial.
func (s *ServidorChat) QuitarMiembro(ctx context.Context, u *dominio.Usuario, salaID int, usuario string) error {
	sala, otro, err := s.salaDeSupervisor(ctx, u, salaID, usuario)
	if err != nil {
		return err
	}
	if err := sala.QuitarMiembro(otro.ID()); err != nil {
		return protocolo.NuevoFallo(400, "Ese usuario no es miembro del canal.")
	}
	return s.repo.GuardarSala(ctx, sala)
}
