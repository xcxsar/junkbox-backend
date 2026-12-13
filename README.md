# Junkbox Backend

Backend para **Junkbox**: Plataforma web de reseñas musicales, calificaciones (1 a 5 estrellas), red social y sistema de recomendaciones personalizadas con búsqueda vectorial sobre un catálogo musical masivo.

Este servicio está construido en **Go** siguiendo los principios de arquitectura limpia / puertos y adaptadores (Clean Architecture), utilizando **PostgreSQL 16 + pgvector** para almacenamiento relacional y vectorial, **Goose** para control de versiones del esquema de base de datos, **SQLC** para generación de consultas SQL estrictamente tipadas en Go, y **Make** como herramienta de automatización para desarrollo y despliegue local.

---

## Dependencias Requeridas

### 1. Docker y Docker Compose

Requerido para orquestar el contenedor de base de datos PostgreSQL con soporte nativo de extensiones vectoriales (`pgvector`).

- **macOS / Windows**: Instalar [Docker Desktop](https://www.docker.com/products/docker-desktop/).
- **Linux**: Instalar Docker Engine y el plugin Docker Compose según la [documentación oficial](https://docs.docker.com/engine/install/).

Verificar instalación:

```bash
docker compose version
```

> **Imagen utilizada:** `pgvector/pgvector:pg16`. El volumen de datos asociado se denomina `postgres-junkbox-data`.

---

### 2. Goose (Migraciones de Base de Datos)

Herramienta de migraciones de base de datos en SQL puro:

```bash
go install github.com/pressly/goose/v3/cmd/goose@latest
```

Verificar que `$GOPATH/bin` esté en tu `$PATH`:

```bash
goose --version
```

---

### 3. SQLC (Compilador SQL a Go)

Generador de código Go tipo-seguro a partir de sentencias SQL nativas:

```bash
go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest
```

Verificar instalación:

```bash
sqlc version
```

---

### 4. Make

#### macOS
```bash
# Vía CLI Tools de Xcode
xcode-select --install

# O vía Homebrew
brew install make
```

#### Linux
```bash
# Ubuntu / Debian
sudo apt update && sudo apt install make

# Fedora / RHEL
sudo dnf install make

# Arch Linux
sudo pacman -S make
```

#### Windows
Ejecutar PowerShell como Administrador:
```powershell
winget install GnuWin32.Make
# O mediante Chocolatey
choco install make
```

---

## Configuración del Entorno de Base de Datos

1. Copia la plantilla de variables de entorno ubicada en `.env.template` hacia `.env`:

```bash
cp .env.template .env
```

2. Configura los parámetros en `.env`:

- `POSTGRES_DB`: Nombre de la base de datos principal (`junkbox_db`).
- `POSTGRES_USER`: Usuario administrador de PostgreSQL (`postgres`).
- `POSTGRES_PASSWORD`: Contraseña del usuario.
- `POSTGRES_PORT`: Puerto de conexión en el host (por defecto `5432`).
- `DATABASE_URL`: URL completa de conexión PostgreSQL utilizada por Goose y el servidor Go.
- `JWT_SECRET`: Secreto criptográfico HMAC-SHA256 (mínimo 32 caracteres) para firmar Access Tokens. Genera uno seguro con:
  ```bash
  openssl rand -hex 32
  ```
- `ACCESS_TOKEN_TTL` / `REFRESH_TOKEN_TTL`: vigencia de los tokens en formato de duración Go (por defecto `15m` y `168h`).
- `HTTP_ADDR`: dirección de escucha del servidor (también se puede pasar `--addr`, que tiene prioridad). Si no está definida, se usa `:` + `PORT`, y si tampoco hay `PORT`, `:8080`.
- `PORT` (opcional): puerto que asignan plataformas como Heroku (DEPLOY-01). Solo se usa si no hay `HTTP_ADDR`; debe ser un número de 1 a 65535 o el servidor no arranca. Al arrancar, el log dice la dirección y de dónde salió: `servidor HTTP escuchando en :41234 (PORT)`.
- `SPOTIFY_CLIENT_ID` / `SPOTIFY_CLIENT_SECRET` (opcionales; se definen las dos o ninguna): credenciales de la app en el [Spotify Developer Dashboard](https://developer.spotify.com/dashboard), usadas con el flujo OAuth2 Client Credentials. Sin ellas, la búsqueda solo consulta el catálogo local.
- `SPOTIFY_LINK_CLIENT_ID` / `SPOTIFY_LINK_CLIENT_SECRET` / `SPOTIFY_LINK_REDIRECT_URI` / `SPOTIFY_TOKEN_KEYS` (opcionales; las cuatro o ninguna): vinculación de la cuenta de Spotify del usuario para el Web Playback SDK (SPOT-01, endpoints 36 a 39). Es una app de Spotify aparte, con `SPOTIFY_LINK_REDIRECT_URI` registrada tal cual en su panel (en local `http://127.0.0.1:8080/api/v1/spotify/callback`; Spotify no acepta `localhost`) y, en Development Mode, cada cuenta añadida en *User Management*. `SPOTIFY_TOKEN_KEYS` son claves AES-256 `id:hex` (`echo "v1:$(openssl rand -hex 32)"`) que cifran los tokens guardados; la primera cifra y todas descifran. Sin estas variables, esas rutas responden `503`.
- `FREQBLOG_API_KEY` (opcional): clave de [FreqBlog](https://freqblog.com), de donde salen los audio features de las canciones importadas desde Spotify. Spotify cerró `/v1/audio-features` para apps nuevas en noviembre de 2024. Sin la clave, esas canciones quedan sin embedding (`pending_embedding: true`). El plan gratuito incluye 1.000 canciones resueltas al mes.
- `DEEZER_ENABLED` (opcional, por defecto `true`) / `DEEZER_API_URL` (opcional, por defecto `https://api.deezer.com`): vista previa de 30 s desde la API pública de Deezer, sin credenciales (PLAY-01, endpoint 42). Con `false`, `preview_url` sale siempre `null` y la ruta de la vista previa no se monta.
- `PREVIEW_IP_LIMIT` (opcional, por defecto `60`): peticiones por minuto y por IP que admite la ruta pública de la vista previa (`GET /api/v1/music/tracks/{id}/preview`). `0` desactiva el límite. Detrás de un proxy, requiere `TRUSTED_PROXIES`.
- `SEARCH_FALLBACK_THRESHOLD` (opcional, por defecto `0.8`): puntaje mínimo (`strict_word_similarity`, mayor que 0 y hasta 1) del mejor resultado local para no consultar Spotify.
- `SEARCH_ENRICH_BUDGET` (opcional, por defecto `2s`): cuánto espera la búsqueda a Spotify para completar las imágenes de artista y las portadas que faltan. Lo que no termina a tiempo lo completa un worker en segundo plano.
- `CORS_ALLOWED_ORIGINS` (opcional, por defecto `http://localhost:5173`): orígenes del frontend, separados por coma, que pueden llamar a la API desde el navegador. Cada uno debe ser `http(s)://host[:puerto]` exacto, sin `/` final ni comodines; cualquier otro origen se rechaza.
- `TRUSTED_PROXIES` (opcional, por defecto vacía): proxies inversos o túneles de confianza, separados por coma, como CIDR (`10.0.0.0/8`) o IP sueltas (`127.0.0.1`). Solo de ellos se acepta `X-Forwarded-For` para saber la IP del cliente, que usa el límite de intentos de login (AUTH-07). Vacía, se usa siempre la IP de la conexión. **Si el backend está detrás de un proxy, hay que configurarla:** sin ella todas las peticiones llegan con la IP del proxy y el límite de 20 fallos por IP sería el mismo para todos los usuarios. El servidor lo avisa en el log la primera vez que llega un `X-Forwarded-For` sin proxies configurados.
- `TRUSTED_PROXY_HOPS` (opcional, por defecto `0`): cuántos proxies hay delante cuando sus IP no se conocen, como el router de Heroku (DEPLOY-02). **En Heroku va en `1`.** Cada proxy añade a `X-Forwarded-For` la IP que vio, así que la del cliente es la entrada `TRUSTED_PROXY_HOPS` contando desde la derecha, venga de donde venga la conexión. Si la cabecera trae menos entradas o esa está malformada, se usa la IP de la conexión y el servidor lo avisa una vez en el log. No se puede definir junto con `TRUSTED_PROXIES`: el servidor no arranca. Úsala solo si **todo** el tráfico pasa por esos proxies; si se puede llegar directo al backend, cualquiera podría elegir su IP con la cabecera.
- `TERMS_VERSION` (opcional, por defecto `2026-11-12`, hasta 50 caracteres): versión vigente de los Términos de Servicio y la Política de Privacidad. Se guarda en `user_consents` en cada registro; hay que actualizarla al publicar documentos nuevos.
- `FEED_DEFAULT_TIMEZONE` (opcional, por defecto `America/Mazatlan`): zona IANA que se usa cuando el cliente no envía `tz`. Con ella el feed "Para ti" (`GET /api/v1/feed?tab=popular`) agrupa las reseñas por día, y `GET /api/v1/home` y `GET /api/v1/users/suggestions` calculan a qué medianoche se renuevan (PREF-02).
- `SUGGESTIONS_REFRESH_INTERVAL` (opcional, por defecto `1h`, mínimo `1m`): cada cuánto se recalculan los perfiles acústicos de todos los usuarios, que usan las sugerencias (`GET /api/v1/users/suggestions`). Las sugerencias de cada usuario se recalculan al pedirlas, según su frecuencia de recomendaciones (PREF-02).
- `USERNAME_CHANGE_COOLDOWN` (opcional, por defecto `720h` = 30 días): tiempo mínimo entre dos cambios de username (`PATCH /api/v1/users/me`). `0` desactiva el límite. El primer cambio siempre se permite.
- `FRONTEND_URL` (opcional, por defecto el primer origen de `CORS_ALLOWED_ORIGINS`): origen del frontend al que apuntan los enlaces de los correos (`/restablecer-contrasena#token=…` y `/verificar-correo#token=…`).
- `PUBLIC_BASE_URL` (opcional): origen público del backend, `http(s)://host[:puerto]` sin ruta (en local `http://localhost:8080`; en Render, la URL `https://….onrender.com` del servicio). Con él se arman las URL absolutas de las fotos de perfil subidas (USER-06, endpoint 41). Sin ella, `POST /users/me/avatar` responde `503`; las fotos ya guardadas se siguen sirviendo. Si se cambia de dominio, las URL guardadas en `users.avatar_url` siguen apuntando al anterior. También arma el `preview_url` de las canciones (PLAY-01): sin ella, sale siempre `null`.
- `PASSWORD_RESET_TTL` / `EMAIL_VERIFICATION_TTL` (opcionales, por defecto `30m` y `24h`): vigencia de los enlaces de recuperación y de verificación.
- `MAIL_DRIVER` (opcional, por defecto `log`): `log` escribe los correos en la consola sin enviarlos; `smtp` los envía con la configuración `SMTP_*`.
- `MAIL_FROM` (obligatorio con `smtp`): remitente, p. ej. `JunkBox <no-reply@tu-dominio>`.
- `SMTP_HOST`, `SMTP_PORT` (por defecto `587`), `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_TLS` (`starttls` por defecto, `tls` o `none`): servidor SMTP. La plantilla trae activos los valores de Mailpit y comentados los de Resend.
- `MAILPIT_SMTP_PORT` / `MAILPIT_UI_PORT` (opcionales, por defecto `1025` y `8025`): puertos del host donde `make db-up` publica el SMTP y la bandeja web de Mailpit (solo en `127.0.0.1`).

> `.env` contiene secretos locales y está ignorado en Git mediante `.gitignore`.

> Si reutilizas un volumen `postgres-junkbox-data` ya inicializado, `POSTGRES_PASSWORD` (y la contraseña de `DATABASE_URL`) deben coincidir con la contraseña con la que se creó. Postgres ignora estas variables una vez que el volumen tiene datos.

---

## Gestión de Base de Datos (Make)

Todas las tareas operativas se gestionan desde la raíz del proyecto a través del `Makefile`:

### Ciclo de Vida del Contenedor Docker

- **Iniciar base de datos en segundo plano:**
  ```bash
  make db-up
  ```
  *(Espera a que el healthcheck de PostgreSQL confirme disponibilidad antes de devolver el control)*. También levanta **Mailpit**, un servidor SMTP falso que atrapa los correos del backend: no salen a Internet y se ven en http://localhost:8025.

- **Detener base de datos:**
  ```bash
  make db-down
  ```

- **Ver estado y salud del contenedor:**
  ```bash
  make db-ps
  ```

- **Inspeccionar registros (logs en vivo):**
  ```bash
  make db-logs
  ```

- **Acceder a consola interactiva `psql`:**
  ```bash
  make db-shell
  ```

- **Reinicio completo de base de datos (con confirmación interactiva de seguridad):**
  ```bash
  make db-reset
  ```
  > **Nota de Seguridad:** A diferencia de entornos volátiles, `make db-reset` solicita confirmación interactiva `[y/N]` antes de destruir el contenedor y el volumen de datos (`down -v`), protegiendo el catálogo de canciones indexadas.

---

## Control de Esquema: Migraciones (Goose)

- **Aplicar todas las migraciones pendientes:**
  ```bash
  make migrate-up
  ```

- **Revertir la última migración aplicada:**
  ```bash
  make migrate-down
  ```

- **Consultar estado actual de migraciones aplicadas:**
  ```bash
  make migrate-status
  ```

- **Crear una nueva migración:**
  ```bash
  make migrate-create name=nombre_de_la_migracion
  ```

- **Sin goose instalado:** el binario trae las migraciones embebidas y solo necesita `DATABASE_URL` (del entorno o de `--config`). Es lo que corre la fase release de Heroku. Para revertir o crear migraciones se sigue usando el Makefile.
  ```bash
  go run . migrate --config .env          # aplica las pendientes (= migrate up)
  go run . migrate status --config .env   # aplicadas y pendientes
  ```

---

## Poblado de Datos de Prueba (Seeding)

- **Crear un nuevo archivo de seed:**
  ```bash
  make seed-create name=nombre_del_seed
  ```

- **Aplicar todos los seeds ordenadamente:**
  ```bash
  make seed-up
  ```

- **Vaciar tablas respetando el historial de migraciones:**
  ```bash
  make seed-down
  ```
  *(Ejecuta `db/scripts/truncate_all.sql` solicitando confirmación del usuario)*.

---

## Generación de Código SQL (SQLC)

Compila las consultas SQL ubicadas en `db/queries/` contra el esquema de `db/migrations/` para generar código Go fuertemente tipado en `internal/store/sqlc/`:

```bash
make sqlc
```

---

## Reproducibilidad del Catálogo de Canciones (`song_metadata`)

El catálogo musical de Junkbox está en la tabla `song_metadata` (1.159.764 canciones), con vectores de características de audio (`vector(10)` en `pgvector`) para la búsqueda por similitud.

Para reconstruirlo en cualquier entorno limpio, sin copiar volúmenes Docker a mano:
1. Las migraciones crean `song_metadata`, `artists` y `albums`, la extensión `pg_trgm` para búsqueda difusa y los índices B-tree y trigrama.
2. `make ingest-songs` carga el CSV con SQL puro (`db/scripts/ingest_songs.sql`), sin dependencias de Python. Calcula los vectores con MinMax (loudness y tempo), crea los artistas, enlaza `song_metadata.artist_id` y construye los índices IVFFlat y de búsqueda. En un Postgres limpio tarda ~1 min 40 s:
   ```bash
   make migrate-up
   make ingest-songs                       # usa ./data/spotify_data.csv
   make ingest-songs DATASET=ruta/al.csv   # CSV en otra ubicación
   ```
3. Si el volumen ya tenía el catálogo de antes de la Fase 3, basta con `make migrate-up && make backfill-artists`. Es idempotente; la primera vez tarda ~2 min 15 s.
4. La carpeta `data/` con los CSV está en `.gitignore` y se distribuye por separado.
5. El pipeline está detallado en [`implementacion.md`](implementacion.md#28-especificación-del-pipeline-de-ingesta-desde-csv) y el backfill en [§4.2](implementacion.md#42-esquema-relacional-del-catálogo-musical).

> Ni el `Down` de las migraciones ni `make seed-down` eliminan `song_metadata`, `artists` o `albums`. El catálogo solo se destruye con `make db-reset`, que pide confirmación interactiva.

---

## Compilación y Ejecución del Servidor

- **Validar código (linter Go):**
  ```bash
  make vet
  ```

- **Ejecutar pruebas:**
  ```bash
  make test      # sin base de datos: las pruebas de integración se omiten
  make test-db   # además, las de integración contra la base de .env
  ```
  Las pruebas de integración (`TEST_DATABASE_URL`) necesitan las migraciones aplicadas. Crean filas con IDs de prueba y las borran al terminar.

- **Compilar binarios:**
  ```bash
  make build
  ```

- **Iniciar servidor API REST:**
  ```bash
  make run-server
  ```
  *(Ejecuta `go run . server --config .env`; por defecto escucha en `http://localhost:8080`)*.

- **Recalcular ahora los perfiles acústicos de las sugerencias de usuarios** (el servidor lo hace al arrancar y cada `SUGGESTIONS_REFRESH_INTERVAL`, 1 h por defecto; las sugerencias de cada usuario se recalculan al pedirlas):
  ```bash
  make suggestions-refresh
  ```

---

## Puesta en Marcha Rápida

```bash
cp .env.template .env   # y ajustar contraseña, JWT_SECRET, credenciales de Spotify y FREQBLOG_API_KEY
make db-up
make migrate-up
make ingest-songs             # solo en una base de datos nueva (requiere data/spotify_data.csv)
make seed-up                  # 4 usuarios del equipo, contraseña Password123!
make run-server
```

### Correos en producción (Resend)

En desarrollo los correos llegan a Mailpit (http://localhost:8025). Para enviarlos de verdad con [Resend](https://resend.com):

1. Verifica tu dominio en **Resend → Domains** y añade en su DNS los registros que indique (SPF y DKIM, de tipo `TXT`, y el `MX` del subdominio de envío).
2. Crea una API key con permiso solo de envío (**Sending access**).
3. En `.env`, comenta el bloque de Mailpit y descomenta el de Resend: `SMTP_HOST="smtp.resend.com"`, `SMTP_PORT=587`, `SMTP_USERNAME="resend"`, `SMTP_PASSWORD` con la API key, `SMTP_TLS="starttls"` y `MAIL_FROM` con una dirección de tu dominio.

Los correos se guardan en la tabla `email_outbox` dentro de la misma transacción que crea el token, y un worker los envía con reintentos (backoff de 30 s, 1 min, 2 min…; se descartan tras 5 intentos). Si el proveedor no está disponible, se entregan cuando vuelve.

---

## Imagen Docker

El backend corre como **una sola instancia**. Además de `make run-server`, se puede empaquetar con el `Dockerfile`:

```bash
docker build --target server -t junkbox-backend:dev .

# Unida a la red de docker compose: dentro del contenedor, Postgres y Mailpit
# se llaman postgres-junkbox y mailpit-junkbox (no localhost). Las variables
# -e tienen prioridad sobre las del .env montado.
docker run --rm -p 8080:8080 --network junkbox-backend_default \
  -v "$PWD/.env:/config/.env:ro" \
  -e DATABASE_URL="postgres://postgres:<contraseña>@postgres-junkbox:5432/junkbox_db?sslmode=disable" \
  -e SMTP_HOST=mailpit-junkbox \
  junkbox-backend:dev --config /config/.env
```

La imagen `--target migrate` aplica las migraciones con goose (`GOOSE_DBSTRING`), por si no se tiene goose instalado. La imagen `--target release` hace lo mismo con el binario (`junkbox-backend migrate`), leyendo `DATABASE_URL`.

### Heroku

El despliegue en Heroku usa `heroku.yml` (la app debe estar en el stack `container`: `heroku stack:set container -a junkbox`). En cada `git push heroku main`:

1. Heroku construye la imagen `server` (proceso `web`) y la imagen `release`.
2. **Fase release:** `junkbox-backend migrate up` aplica las migraciones pendientes contra `DATABASE_URL`. Si falla, la versión nueva no se publica.
3. El proceso `web` escucha en el puerto que Heroku pone en `PORT` (DEPLOY-01).

Config vars:

| Variable | Valor |
|---|---|
| `DATABASE_URL` | La define el add-on Heroku Postgres (y la cambia al rotar credenciales) |
| `TRUSTED_PROXY_HOPS` | `1`: el router de Heroku añade la IP del cliente a `X-Forwarded-For` (DEPLOY-02) |
| `HTTP_ADDR`, `TRUSTED_PROXIES` | **No se definen** |
| `JWT_SECRET`, `CORS_ALLOWED_ORIGINS`, `FRONTEND_URL`, `PUBLIC_BASE_URL` (la URL `https://….herokuapp.com`), correo, Spotify, etc. | Como en la sección de configuración |

Las fotos de perfil subidas (USER-06) se guardan en la base de datos, así que sobreviven a los reinicios de los dynos.

> Hasta el 2026-11-16 había un despliegue de 4 réplicas en Kubernetes (kind). Se retiró: el proyecto vuelve a una sola instancia (ver `implementacion.md`, sección 8).

---

## API REST

Base URL: `http://localhost:8080/api/v1`

El backend utiliza tokens de acceso **JWT HS256** (15 minutos de vigencia) con claims `sub`, `username`, `jti`, `iat`, `exp`, y **Refresh Tokens** opacos (7 días de vigencia) con hash SHA-256 en base de datos, rotación por familias y denylist de revocación inmediata.

### Resumen de Endpoints

| Método | Ruta | Auth | Descripción |
|---|---|---|---|
| `GET` | `/healthz` (sin prefijo) | — | Comprobación de que el proceso responde (no consulta la base de datos) |
| `POST` | `/api/v1/auth/register` | — | Registro público de nuevos usuarios |
| `POST` | `/api/v1/auth/login` | — | Inicio de sesión con correo o nombre de usuario |
| `POST` | `/api/v1/auth/refresh` | Bearer | Rotación e intercambio seguro de refresh token |
| `GET` | `/api/v1/auth/me` | Bearer | Consulta del perfil del usuario autenticado |
| `POST` | `/api/v1/auth/logout` | Bearer | Cierre de sesión y revocación en denylist |
| `POST` | `/api/v1/auth/password/forgot` | — | Solicitud de enlace de recuperación de contraseña |
| `POST` | `/api/v1/auth/password/reset` | Token del correo | Restablecimiento de contraseña con el enlace recibido |
| `POST` | `/api/v1/auth/password/change` | Bearer + contraseña | Cambio de contraseña con sesión iniciada; cierra las demás sesiones y devuelve tokens nuevos |
| `POST` | `/api/v1/auth/email/verify` | Token del correo | Verificación del correo electrónico |
| `POST` | `/api/v1/auth/email/verify/resend` | Bearer | Reenvío del enlace de verificación |
| `GET` | `/api/v1/music/search` | Bearer | Búsqueda difusa en catálogo local con fallback a Spotify |
| `GET` | `/api/v1/music/tracks/{id}` | Bearer | Detalle de canción, métricas acústicas y estado de embedding |
| `GET`/`HEAD` | `/api/v1/music/tracks/{id}/preview` | No | Redirige (302) al MP3 de la vista previa de 30 s (Deezer) |
| `GET` | `/api/v1/music/artists/{id}` | Bearer | Detalle de artista |
| `GET` | `/api/v1/music/artists/{id}/tracks` | Bearer | Canciones del artista, completadas con Spotify si faltan |
| `GET` | `/api/v1/music/artists/{id}/albums` | Bearer | Álbumes y sencillos del artista |
| `POST` | `/api/v1/music/artists/{id}/sync` | Bearer | Encola la sincronización completa de la discografía desde Spotify |
| `GET` | `/api/v1/music/albums/{id}` | Bearer | Detalle de álbum y pistas asociadas |
| `POST` | `/api/v1/ratings` | Bearer | Asigna o reemplaza el voto del usuario (0.5 a 5.0 en pasos de 0.5) |
| `GET` | `/api/v1/ratings/my` | Bearer | Voto del usuario autenticado sobre una canción, álbum o artista |
| `DELETE` | `/api/v1/ratings/{id}` | Bearer | Elimina un voto del usuario |
| `POST` | `/api/v1/reviews` | Bearer | Publica la reseña del usuario (una por objetivo) |
| `GET` | `/api/v1/reviews` | Bearer | Reseñas de una canción, álbum o artista, paginadas |
| `GET` | `/api/v1/reviews/my` | Bearer | Reseña del usuario autenticado sobre una canción, álbum o artista |
| `GET` | `/api/v1/reviews/{id}` | Bearer | Detalle de una reseña con su autor y el voto del autor |
| `PUT` | `/api/v1/reviews/{id}` | Bearer | Edita una reseña del usuario |
| `DELETE` | `/api/v1/reviews/{id}` | Bearer | Elimina una reseña del usuario |
| `GET` | `/api/v1/home` | Bearer | Feed de Inicio: recomendaciones a partir de la última canción calificada o reseñada |
| `GET` | `/api/v1/feed` | Bearer | Feed de reseñas "Para ti" (por día y popularidad) o "Siguiendo", con cursor |
| `GET` | `/api/v1/users/me/saved-reviews` | Bearer | Reseñas guardadas por el usuario, con cursor |
| `GET` | `/api/v1/users/suggestions` | Bearer | Usuarios sugeridos por gustos parecidos ("Conecta por lo que suena") |
| `GET` | `/api/v1/users/search` | Bearer | Búsqueda de usuarios por username o nombre visible |
| `PATCH` | `/api/v1/users/me` | Bearer | Edita el nombre visible, el username o la foto del usuario autenticado |
| `POST` | `/api/v1/users/me/email` | Bearer + contraseña | Pide cambiar el correo: envía un enlace de confirmación al correo nuevo |
| `POST` | `/api/v1/users/me/email/confirm` | Token del correo | Confirma el cambio de correo y cierra todas las sesiones |
| `GET` | `/api/v1/users/me/preferences` | Bearer | Preferencias del usuario autenticado (frecuencia de recomendaciones) |
| `PATCH` | `/api/v1/users/me/preferences` | Bearer | Cambia las preferencias enviadas |
| `DELETE` | `/api/v1/users/me` | Bearer + contraseña | Elimina la cuenta y todo lo suyo de forma definitiva |
| `POST` | `/api/v1/users/me/avatar` | Bearer | Sube la foto de perfil desde el dispositivo (`multipart/form-data`) |
| `GET` | `/api/v1/avatars/{id}.jpg\|png` | No | Sirve una foto de perfil subida |
| `GET` | `/api/v1/users/{id}` | Bearer | Perfil público (UUID o username) con contadores de seguidores |
| `POST` | `/api/v1/users/{id}/follow` | Bearer | Seguir a un usuario |
| `DELETE` | `/api/v1/users/{id}/follow` | Bearer | Dejar de seguir a un usuario |
| `GET` | `/api/v1/users/{id}/followers` | Bearer | Seguidores de un usuario, con cursor |
| `GET` | `/api/v1/users/{id}/following` | Bearer | Usuarios que sigue, con cursor |
| `GET` | `/api/v1/users/{id}/reviews` | Bearer | Reseñas del usuario, de la más reciente a la más antigua, con cursor y filtro por tipo |
| `GET` | `/api/v1/users/{id}/ratings` | Bearer | Historial de calificaciones del usuario, del último voto al más antiguo, con cursor y filtro por tipo |
| `POST` | `/api/v1/reviews/{id}/like` | Bearer | Dar Me gusta a una reseña |
| `DELETE` | `/api/v1/reviews/{id}/like` | Bearer | Quitar el Me gusta |
| `POST` | `/api/v1/reviews/{id}/save` | Bearer | Guardar una reseña (privado) |
| `DELETE` | `/api/v1/reviews/{id}/save` | Bearer | Quitar una reseña de los guardados |
| `GET` | `/api/v1/reviews/{id}/comments` | Bearer | Comentarios raíz de una reseña, con cursor |
| `POST` | `/api/v1/reviews/{id}/comments` | Bearer | Comentar una reseña o responder a un comentario |
| `GET` | `/api/v1/comments/{id}/replies` | Bearer | Respuestas de un comentario, con cursor |
| `PUT` | `/api/v1/comments/{id}` | Bearer | Editar un comentario propio |
| `DELETE` | `/api/v1/comments/{id}` | Bearer | Borrar un comentario propio |
| `GET` | `/api/v1/spotify/link` | Bearer | URL para vincular la cuenta de Spotify del usuario |
| `GET` | `/api/v1/spotify/callback` | — | Vuelta de Spotify tras autorizar (la abre el navegador) |
| `GET` | `/api/v1/spotify/token` | Bearer | Access token del usuario para el Web Playback SDK |
| `DELETE` | `/api/v1/spotify/link` | Bearer | Desvincular la cuenta de Spotify |

---

### Detalle de Endpoints y Ejemplos de Uso

#### 1. Healthcheck (`GET /healthz`)
Verifica que el servidor esté activo y respondiendo. No consulta la base de datos: un `200` no garantiza que PostgreSQL esté disponible.

```bash
curl -i -X GET http://localhost:8080/healthz
```

**Respuesta (`200 OK`):**
```text
ok
```

---

#### 2. Registro de Usuario (`POST /api/v1/auth/register`)
Crea una nueva cuenta de usuario en la plataforma. Emite un par inicial de tokens y el perfil.

**Cuerpo de la petición (JSON):**
- `username` (string, obligatorio): Nombre de usuario único (handle). Se guarda en minúsculas y debe tener de 3 a 50 caracteres entre letras, números, `_` y `.` (`^[a-z0-9_.]{3,50}$`). `search` y `suggestions` están reservados porque chocan con rutas fijas de `/users/{id}`.
- `email` (string, obligatorio): Correo electrónico válido y único, de hasta 255 caracteres. Se guarda en minúsculas y el dominio debe tener un punto y un TLD válido.
- `password` (string, obligatorio): Contraseña de mínimo 8 caracteres que incluya letras, números y caracteres especiales (máximo 72 bytes).
- `terms_accepted` (boolean, obligatorio): debe ser `true`. Si falta o es `false`, responde `400`. Al registrarse se guarda la aceptación de los Términos y la Política de Privacidad con la versión `TERMS_VERSION`.
- `display_name` (string, obligatorio): Nombre visible, de 1 a 100 caracteres. Se recortan los espacios de los extremos; si falta, es `null`, está vacío o es solo espacios, responde `400`. Puede repetirse entre usuarios.
- `avatar_url` (string, opcional): Enlace `http(s)` a imagen de perfil. Si falta o está vacío, se guarda el robot por defecto: `https://api.dicebear.com/7.x/bottts/svg?seed=<username>` (USER-03). `avatar_url` nunca es `null` en las respuestas.

```bash
curl -i -X POST http://localhost:8080/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{
    "username": "melomano_pro",
    "email": "melomano@junkbox.local",
    "password": "Password123!",
    "terms_accepted": true,
    "display_name": "Crítico Musical",
    "avatar_url": "https://api.dicebear.com/7.x/bottts/svg?seed=melomano"
  }'
```

**Respuesta (`201 Created`):**
```json
{
  "access_token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
  "refresh_token": "63f7b2c5897914de42f10b7593...",
  "expires_in": 900,
  "user": {
    "id": "e43b1234-abcd-4def-9123-123456789abc",
    "username": "melomano_pro",
    "email": "melomano@junkbox.local",
    "display_name": "Crítico Musical",
    "avatar_url": "https://api.dicebear.com/7.x/bottts/svg?seed=melomano",
    "email_verified": false,
    "created_at": "2026-10-31T12:00:00Z"
  }
}
```

---

#### 3. Inicio de Sesión (`POST /api/v1/auth/login`)
Autentica con contraseña y permite identificarse mediante `username` o `email`.

**Cuerpo de la petición (JSON):**
- `identifier` (string, obligatorio): Nombre de usuario o correo electrónico.
- `password` (string, obligatorio): Contraseña.

```bash
curl -i -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{
    "identifier": "cesar_beltran",
    "password": "Password123!"
  }'
```

**Respuesta (`200 OK`):**
```json
{
  "access_token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
  "refresh_token": "a89d71b30ef28c8942ba64e29...",
  "expires_in": 900,
  "user": {
    "id": "b1000000-0000-0000-0000-000000000001",
    "username": "cesar_beltran",
    "email": "cesar@junkbox.local",
    "display_name": "César David Beltrán Loredo",
    "avatar_url": "https://api.dicebear.com/7.x/bottts/svg?seed=cesar",
    "email_verified": true,
    "created_at": "2026-10-27T00:00:00Z"
  }
}
```

**Errores:**
- `400 Bad Request`: falta `identifier` o `password`, o el JSON está mal formado.
- `401 Unauthorized`: `{ "error": "credenciales inválidas" }`, tanto si la cuenta no existe como si la contraseña es incorrecta. Cuenta como intento fallido.
- `429 Too Many Requests`: `{ "error": "demasiados intentos; inténtalo de nuevo en N minutos" }` con `Retry-After` (segundos). Límite de intentos (AUTH-07), en una ventana deslizante de 15 minutos:
  - 5 fallos de la misma cuenta desde la misma IP;
  - 50 fallos de la misma cuenta desde cualquier IP;
  - 20 fallos desde la misma IP contra cualquier cuenta (las IPv6 se agrupan por su prefijo `/64`).

  Mientras dura el bloqueo ni la contraseña correcta pasa, y los intentos rechazados no cuentan. Un identificador que no existe cuenta igual y recibe la misma respuesta, así que el `429` no revela si la cuenta existe. El correo y el username de una misma cuenta comparten contador. `N` se redondea hacia arriba (mínimo 1) y `Retry-After` marca cuándo sale de la ventana el fallo más antiguo. Un inicio de sesión correcto, recuperar la contraseña por correo (endpoint 8) o cambiarla con sesión iniciada (endpoint 33) reinician los fallos de la cuenta. Los fallos siguen contando para la IP.

---

#### 4. Rotación de Refresh Token (`POST /api/v1/auth/refresh`)
Rota el refresh token y renueva el access token. Requiere enviar el access token anterior (la llave vieja, aunque esté expirada) en la cabecera `Authorization`.

**Cuerpo de la petición (JSON):**
- `refresh_token` (string, obligatorio): Token de refresco opaco.

```bash
curl -i -X POST http://localhost:8080/api/v1/auth/refresh \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "refresh_token": "a89d71b30ef28c8942ba64e29..."
  }'
```

**Respuesta (`200 OK`):**
```json
{
  "access_token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9_nuevo...",
  "refresh_token": "f29b47a11c875d9e034ac1258_nuevo...",
  "expires_in": 900
}
```

---

#### 5. Perfil de Usuario Autenticado (`GET /api/v1/auth/me`)
Devuelve la información del usuario autenticado a partir de su JWT.

```bash
curl -i -X GET http://localhost:8080/api/v1/auth/me \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):**
```json
{
  "id": "b1000000-0000-0000-0000-000000000001",
  "username": "cesar_beltran",
  "email": "cesar@junkbox.local",
  "display_name": "César David Beltrán Loredo",
  "avatar_url": "https://api.dicebear.com/7.x/bottts/svg?seed=cesar",
  "email_verified": true,
  "created_at": "2026-10-27T00:00:00Z",
  "spotify": { "display_name": "César" }
}
```

- `spotify`: la cuenta de Spotify vinculada (SPOT-01), o `null` si no hay. `display_name` puede ser `null` si Spotify no lo da. **No dice si la cuenta es Premium:** con la app de Spotify en Development Mode, Spotify no devuelve ese dato. Para saberlo se inicia el Web Playback SDK y se escucha su evento `account_error`. El mismo campo sale en el `user` de registro y login y en `PATCH /users/me`.

---

#### 6. Cierre de Sesión (`POST /api/v1/auth/logout`)
Invalida el access token actual en la denylist y revoca el refresh token. Con `all_sessions: true`, invalida todas las sesiones del usuario mediante corte global.

**Cuerpo de la petición (JSON):**
- `refresh_token` (string, obligatorio): Token de refresco de la sesión.
- `all_sessions` (boolean, opcional, por defecto `false`): Si es `true`, cierra todas las sesiones activas del usuario.

```bash
curl -i -X POST http://localhost:8080/api/v1/auth/logout \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "refresh_token": "f29b47a11c875d9e034ac1258...",
    "all_sessions": false
  }'
```

**Respuesta (`200 OK`):**
```json
{
  "message": "sesión cerrada"
}
```

---

#### 7. Recuperación de Contraseña (`POST /api/v1/auth/password/forgot`)
Envía un enlace de recuperación al correo si pertenece a una cuenta. Responde **siempre** igual, exista o no el correo, para no revelar qué cuentas están registradas. Se emiten como máximo 3 enlaces por usuario y hora; uno nuevo invalida los anteriores.

**Cuerpo de la petición (JSON):**
- `email` (string, obligatorio): Correo de la cuenta.

```bash
curl -i -X POST http://localhost:8080/api/v1/auth/password/forgot \
  -H "Content-Type: application/json" \
  -d '{ "email": "cesar@junkbox.local" }'
```

**Respuesta (`200 OK`):**
```json
{
  "message": "Si el correo está registrado, recibirás un enlace para restablecer tu contraseña."
}
```

El correo lleva un enlace a `FRONTEND_URL/restablecer-contrasena#token=…`, válido 30 minutos y de un solo uso. El token va en el fragmento (`#`) para que no llegue a logs de servidor ni al `Referer`; el frontend lo lee y lo envía al endpoint siguiente.

---

#### 8. Restablecimiento de Contraseña (`POST /api/v1/auth/password/reset`)
Cambia la contraseña con el token del enlace. Además, marca el correo como verificado, **cierra todas las sesiones** del usuario (refresh tokens y access tokens), reinicia sus inicios de sesión fallidos (AUTH-07: es la salida para quien quedó bloqueado) y le envía un aviso de que su contraseña cambió.

**Cuerpo de la petición (JSON):**
- `token` (string, obligatorio): Token del enlace del correo.
- `password` (string, obligatorio): Nueva contraseña, con las mismas reglas que en el registro.

```bash
curl -i -X POST http://localhost:8080/api/v1/auth/password/reset \
  -H "Content-Type: application/json" \
  -d '{ "token": "FU76CQGYHVzfD3R7KObJ...", "password": "NuevaClave9$" }'
```

**Respuestas:**
- `200 OK`: `{ "message": "Contraseña actualizada. Inicia sesión de nuevo." }`
- `400 Bad Request`: la contraseña no cumple las reglas. El token no se consume.
- `401 Unauthorized`: `{ "error": "token inválido o expirado" }` (no existe, ya se usó o caducó).

---

#### 9. Verificación de Correo (`POST /api/v1/auth/email/verify`)
Al registrarse, el usuario recibe un enlace a `FRONTEND_URL/verificar-correo#token=…`, válido 24 horas. La verificación **no bloquea** el inicio de sesión: el estado se expone como `email_verified` en el perfil.

```bash
curl -i -X POST http://localhost:8080/api/v1/auth/email/verify \
  -H "Content-Type: application/json" \
  -d '{ "token": "r7Bi4G3vwt..." }'
```

**Respuestas:**
- `200 OK`: `{ "message": "Correo verificado." }`
- `401 Unauthorized`: `{ "error": "token inválido o expirado" }`

---

#### 10. Reenvío de Verificación (`POST /api/v1/auth/email/verify/resend`)
Envía un nuevo enlace de verificación al usuario autenticado. Si ya está verificado, o si superó el límite de 3 enlaces por hora, responde igual sin enviar nada.

```bash
curl -i -X POST http://localhost:8080/api/v1/auth/email/verify/resend \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):**
```json
{
  "message": "Si tu correo aún no está verificado, recibirás un nuevo enlace."
}
```

---

#### 11. Búsqueda de Música (`GET /api/v1/music/search`)
Busca por coincidencia difusa de palabras (`pg_trgm`, `strict_word_similarity` sobre "título + artista") en la base de datos local.

Consulta a Spotify si no hay resultados locales o si el mejor puntaje es menor que `SEARCH_FALLBACK_THRESHOLD` (0.8). En ese caso guarda las canciones, artistas y álbumes en PostgreSQL y encola las canciones nuevas para calcular su vector de recomendaciones en segundo plano.

La búsqueda ignora tildes en los tres tipos ("Zoe" encuentra a Zoé, "Beyonce" a Beyoncé). En `type=track` los empates de puntaje se ordenan así: primero las coincidencias exactas (el título, el artista o "título artista" es la consulta, sin distinguir mayúsculas ni tildes), después por `popularity` y al final por parecido total. Si la mejor canción local no es exacta (por ejemplo, "Hoke" solo aparece dentro de títulos como "Deewane Hoke Hum"), también se consulta Spotify: se responden primero sus canciones y después las locales que no repite, con `source: "spotify_fallback"`. Ver SEARCH-01 en [`docs/solicitudes.md`](docs/solicitudes.md).

Si Spotify falla o no está configurado, responde los resultados locales que haya. Hay dos casos sin resultados locales: si Spotify no está configurado, responde `200` con `results: []`; si está configurado y falla, responde `502` (`servicio de música no disponible`).

Cada resultado (canción, artista o álbum) trae `ratings: { count, average }` con las calificaciones de JunkBox. `average` es `null` si nadie lo ha calificado. Lo mismo aplica a los listados de la discografía (13.1 y 13.2), a las pistas del álbum (14) y a las canciones de Inicio (23). Los resúmenes de las reseñas (`target.summary`) no lo traen. El reparto por estrellas (`distribution`) solo va en los detalles (12, 13 y 14).

Cada canción trae `album_image_url` (portada) y `artist_image_url`, y cada artista su `image_url`. Si faltan en el catálogo, la búsqueda las pide a Spotify antes de responder, en paralelo y con un tope de `SEARCH_ENRICH_BUDGET` (2 s):
- los artistas que llegaron "simplificados" (sin imagen) se completan con `GET /v1/artists/{id}`;
- las canciones del CSV, que no tienen álbum, se enlazan con `GET /v1/tracks/{id}`. Eso trae la portada y reclama a su artista.

Spotify eliminó los endpoints por lotes para las apps en Development Mode, así que es una llamada por artista o canción. Solo ocurre la primera vez: el resultado queda guardado. Lo que no alcanza a resolverse dentro del presupuesto sale en `null` y lo completa un worker en segundo plano para la siguiente búsqueda.

Las consultas de título y/o artista responden en 15–250 ms. Una sola palabra muy común ("love", "the") puede tardar 1–3 s; la limitación y sus alternativas están en [`implementacion.md` §4.1](implementacion.md#41-arquitectura-del-flujo-de-búsqueda-y-fallback-cache-through).

**Parámetros de consulta (Query params):**
- `q` (string, obligatorio, hasta 200 caracteres): Texto a buscar (ej. título de canción, nombre de artista o álbum).
- `type` (string, opcional, por defecto `track`): Tipo de entidad: `track`, `artist` o `album`.
- `limit` (int, opcional, por defecto `20`, máx. `50`).

##### Ejemplo A: Coincidencia en Catálogo Local (Cache-Hit)
```bash
curl -i -X GET "http://localhost:8080/api/v1/music/search?q=Grain%20Dan%20Telfer&type=track&limit=1" \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):**
```json
{
  "source": "local_cache",
  "query": "Grain Dan Telfer",
  "type": "track",
  "count": 1,
  "results": [
    {
      "id": 10924,
      "spotify_id": "1TIHAkrLbRALyt4O4Oh28i",
      "track_name": "Grain",
      "artist_name": "Dan Telfer",
      "album_title": "Fiddling As Mammoths Burn",
      "album_image_url": "https://i.scdn.co/image/ab67616d0000b273...",
      "artist_image_url": "https://i.scdn.co/image/ab6761610000e5eb...",
      "year": 2012,
      "genre": "comedy",
      "popularity": 5,
      "duration_ms": 352307,
      "has_embedding": true,
      "pending_embedding": false,
      "ratings": { "count": 0, "average": null },
      "preview_url": null
    }
  ]
}
```

##### Ejemplo B: Canción Nueva / No Existente Localmente (Cache-Miss con Fallback a Spotify)

Localmente solo hay otras canciones de la artista (puntaje 0.67 < 0.8). Spotify ya no envía `popularity` a las apps en Development Mode, y sus tracks no traen género.
```bash
curl -i -X GET "http://localhost:8080/api/v1/music/search?q=Espresso%20Sabrina%20Carpenter&type=track" \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):**
```json
{
  "source": "spotify_fallback",
  "query": "Espresso Sabrina Carpenter",
  "type": "track",
  "count": 1,
  "results": [
    {
      "id": 1159765,
      "spotify_id": "2qSkXiYOKEzfk3vhRpIQUR",
      "track_name": "Espresso",
      "artist_name": "Sabrina Carpenter",
      "album_title": "Short n' Sweet",
      "album_image_url": "https://i.scdn.co/image/ab67616d0000b273...",
      "artist_image_url": "https://i.scdn.co/image/ab6761610000e5eb...",
      "year": 2024,
      "genre": null,
      "popularity": null,
      "duration_ms": 175459,
      "has_embedding": false,
      "pending_embedding": true,
      "ratings": { "count": 0, "average": null }
    }
  ]
}
```

---

#### 12. Detalle de Canción (`GET /api/v1/music/tracks/{id}`)
Devuelve los metadatos completos de una canción: atributos acústicos, imágenes y si ya tiene vector de recomendación (`has_embedding`).

`album_image_url` es la carátula del álbum o sencillo y `artist_image_url` la foto del artista. Si faltan, se piden a Spotify antes de responder, igual que en la búsqueda (con el mismo presupuesto, `SEARCH_ENRICH_BUDGET`). Una canción del CSV sin álbum se enlaza en ese momento con su álbum de Spotify, así que también se completan `album_id` y `album_title`. Lo que no alcance a llegar sale en `null` y lo completa el worker de respaldo.

El parámetro `{id}` puede ser el ID de Spotify o el ID entero local. `audio_features` es `null` mientras la canción no tenga ninguno. `ratings` resume las calificaciones de los usuarios: `average` es `null` mientras no haya votos (ver endpoint 15).

En los tres detalles (canción, artista y álbum), `ratings.distribution` es el reparto de votos por media estrella (RATE-01):

- Trae **siempre las 10 claves**, de `"0.5"` a `"5"`, con `0` si no hay votos en esa media estrella. Las claves van sin decimales sobrantes: `"5"`, `"4.5"`, `"1"`, `"0.5"`.
- Son conteos, no porcentajes. `count` es siempre la suma del reparto y `average` (2 decimales) se calcula con esos mismos votos.
- **Cómo agruparlas para mostrarlas** (por ejemplo, en 5 barras de estrella entera, y a cuál va cada media) **lo decide el frontend**.
- En un artista son solo los votos directos al artista, igual que `count` y `average`.
- En los listados y en `target.summary` no aparece.

En las canciones importadas desde Spotify, los atributos vienen de FreqBlog: `speechiness`, `liveness` y `time_signature` quedan en `null`, porque FreqBlog no los mide, y en el vector se usa la mediana del catálogo.

```bash
curl -i -X GET "http://localhost:8080/api/v1/music/tracks/2qSkXiYOKEzfk3vhRpIQUR" \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):**
```json
{
  "id": 1159765,
  "spotify_id": "2qSkXiYOKEzfk3vhRpIQUR",
  "track_name": "Espresso",
  "artist_name": "Sabrina Carpenter",
  "album_title": "Short n' Sweet",
  "album_image_url": "https://i.scdn.co/image/ab67616d0000b273...",
  "artist_image_url": "https://i.scdn.co/image/ab6761610000e5eb...",
  "year": 2024,
  "genre": null,
  "popularity": null,
  "duration_ms": 175459,
  "has_embedding": true,
  "pending_embedding": false,
  "artist_id": "c1000000-0000-0000-0000-000000000001",
  "album_id": "d1000000-0000-0000-0000-000000000001",
  "isrc": "USUM72401994",
  "audio_features": {
    "danceability": 0.70,
    "energy": 0.77,
    "key": 0,
    "loudness": -5.48,
    "mode": 1,
    "speechiness": null,
    "acousticness": 0.11,
    "instrumentalness": 0.0,
    "liveness": null,
    "valence": 0.69,
    "tempo": 104.0,
    "time_signature": null
  },
  "ratings": {
    "count": 2,
    "average": 4.25,
    "distribution": { "0.5": 0, "1": 0, "1.5": 0, "2": 0, "2.5": 0, "3": 0, "3.5": 0, "4": 1, "4.5": 1, "5": 0 }
  },
  "preview_url": "https://junkbox-api.onrender.com/api/v1/music/tracks/1159765/preview"
}
```

`preview_url` es la vista previa de 30 s (PLAY-01, endpoint 42). Sale en todas las canciones: búsqueda, discografía, pistas de un álbum, `/home`, `target.summary` y este detalle.

---

#### 13. Detalle de Artista (`GET /api/v1/music/artists/{id}`)
Obtiene los datos del artista (géneros, popularidad, imagen y `ratings`) por ID de Spotify o UUID local. `popularity` es `null` si Spotify no la envía. Si al artista le falta la imagen, se pide a Spotify antes de responder, igual que en la búsqueda.

Un artista del CSV sin `spotify_id` se identifica en Spotify en ese momento (CAT-01): se pide `GET /v1/tracks/{track_id}` de hasta 3 de sus canciones más populares y se toma el artista principal de la primera cuyo nombre coincida (sin distinguir mayúsculas ni tildes). Si ninguna coincide, no se reintenta en 7 días. Lo mismo pasa en `/albums`, `/tracks` y `/sync` (13.1 a 13.3).

`releases_count` y `tracks_count` (solo en este endpoint) son los lanzamientos (álbumes y sencillos) y las canciones del artista en el catálogo de Junkbox. Son los mismos conjuntos que listan 13.1 y 13.2, pero sin su tope de 50. Crecen cuando la sincronización de la discografía importa más (13.3). El artista no trae ubicación ni oyentes mensuales: la API de Spotify no los da (ART-01).

`discography` (solo en este endpoint y solo con Spotify configurado) es el estado de la sincronización completa de la discografía (13.3). Abrir el detalle la encola automáticamente si el artista tiene `spotify_id`, no se sincronizó en los últimos 7 días, no falló en la última hora y hay menos de 20 en cola.

```bash
curl -i -X GET "http://localhost:8080/api/v1/music/artists/74KM79TiuVKeVCqs8QtB0B" \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):**
```json
{
  "id": "c1000000-0000-0000-0000-000000000001",
  "spotify_id": "74KM79TiuVKeVCqs8QtB0B",
  "name": "Sabrina Carpenter",
  "genres": ["dance pop", "pop"],
  "popularity": null,
  "image_url": "https://i.scdn.co/image/ab6761610000e5eb...",
  "created_at": "2026-10-31T12:00:00Z",
  "ratings": {
    "count": 0,
    "average": null,
    "distribution": { "0.5": 0, "1": 0, "1.5": 0, "2": 0, "2.5": 0, "3": 0, "3.5": 0, "4": 0, "4.5": 0, "5": 0 }
  },
  "releases_count": 61,
  "tracks_count": 400,
  "discography": { "status": "done", "synced_at": "2026-12-10T05:29:19Z" }
}
```

| `discography.status` | Significado |
| --- | --- |
| `idle` | Nunca se sincronizó completa |
| `syncing` | En cola o en curso: volver a pedir `/albums` cuando pase a `done` |
| `done` | La última terminó bien (`synced_at`) |
| `failed` | La última falló; lo importado se conserva y se reintenta (automática tras una hora, o con `POST /sync`) |

---

#### 13.1. Canciones de un Artista (`GET /api/v1/music/artists/{id}/tracks?limit=`)
Devuelve las canciones del artista (`id`: ID de Spotify o UUID local), ordenadas por `popularity` y después por año y orden en el álbum. `limit` va de 1 a 50 (por defecto 20).

Si el catálogo tiene menos que `limit` y el artista tiene `spotify_id`, antes de responder se importan de Spotify las pistas de sus álbumes más recientes (primero álbumes y luego sencillos, hasta 5 álbumes, con tope de `SEARCH_ENRICH_BUDGET`). Se hace una vez por semana por artista. Las canciones importadas tienen `popularity: null` (Spotify no la envía en Development Mode) y quedan después de las del dataset. Como en la búsqueda, se completan `album_image_url` y `artist_image_url`.

```bash
curl -i "http://localhost:8080/api/v1/music/artists/2x6kZekpNZMll7Uq3M6ar5/tracks?limit=20" \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):** `{"count": 20, "results": [Track…]}`, con los mismos objetos que `/music/search?type=track`. `404` si el artista no existe.

#### 13.2. Álbumes de un Artista (`GET /api/v1/music/artists/{id}/albums?limit=`)
Devuelve los álbumes y sencillos del artista, del más reciente al más antiguo (los álbumes antes que los sencillos del mismo año), con `image_url`. `limit` va de 1 a 50 (por defecto 20).

La primera vez, y después una vez por semana, se piden a Spotify (`GET /v1/artists/{id}/albums`, sin recopilaciones ni apariciones, hasta 50) antes de responder. Si Spotify falla, se responden los que ya hay. La sincronización completa (13.3) trae todos, sin el tope de 50.

**Respuesta (`200 OK`):** `{"count": n, "results": [Album…]}`. Cada álbum es como en el detalle (con `ratings`), sin `tracks`. `404` si el artista no existe.

---

#### 13.3. Sincronizar la Discografía (`POST /api/v1/music/artists/{id}/sync`)
Encola la sincronización completa de la discografía desde Spotify (CAT-01) y responde enseguida; un worker la procesa en segundo plano, de una en una:

1. Foto del artista, si le falta.
2. Todos sus álbumes y sencillos (`album,single`, sin recopilaciones ni apariciones), sin tope.
3. Las pistas de cada lanzamiento que aún no las tenga todas, enlazadas a su álbum. Una canción del CSV con el mismo `track_id` queda enlazada a su álbum y a su artista.

Las canciones nuevas entran **sin embedding pendiente** (para no gastar la cuota de FreqBlog): pasan a pendientes cuando alguien abre su detalle o las califica o reseña. Para no gastar la cuota de Spotify que comparte con la búsqueda, el worker espacia sus llamadas 500 ms; Muse (57 lanzamientos) y The Weeknd (61) tardaron unos 26 s cada uno.

```bash
curl -s -X POST http://localhost:8080/api/v1/music/artists/c1000000-0000-0000-0000-000000000001/sync \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`202 Accepted`):** `{ "status": "queued" }`

| `status` | Significado |
| --- | --- |
| `queued` | En cola (nueva, o ya lo estaba) |
| `syncing` | En curso |
| `fresh` | Sincronizada hace menos de 7 días: no se hace nada |

El avance se sigue con `discography` en el detalle (13).

**Errores:**
- `401` sin token · `404` si el artista no existe.
- `409`: artista del CSV que no se pudo identificar en Spotify.
- `429` con `Retry-After`: más de 20 sincronizaciones pedidas por el usuario en 24 horas.
- `503`: Spotify no está configurado, o hay 100 sincronizaciones en cola (con `Retry-After`).

---

#### 14. Detalle de Álbum (`GET /api/v1/music/albums/{id}`)
Obtiene los datos del álbum, su carátula, su artista, sus `ratings` y sus pistas en orden de disco y pista, por ID de Spotify o UUID local. Si en el catálogo hay menos pistas que `total_tracks`, antes de responder se importan de Spotify (`GET /v1/albums/{id}`, una sola vez por álbum).

```bash
curl -i -X GET "http://localhost:8080/api/v1/music/albums/2lIZef49vdWi0LMePaA4Sp" \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):**
```json
{
  "id": "d1000000-0000-0000-0000-000000000001",
  "spotify_id": "2lIZef49vdWi0LMePaA4Sp",
  "title": "Short n' Sweet",
  "artist_id": "c1000000-0000-0000-0000-000000000001",
  "artist_name": "Sabrina Carpenter",
  "release_year": 2024,
  "album_type": "album",
  "image_url": "https://i.scdn.co/image/ab67616d0000b273...",
  "total_tracks": 12,
  "created_at": "2026-10-31T12:00:00Z",
  "ratings": {
    "count": 1,
    "average": 5.0,
    "distribution": { "0.5": 0, "1": 0, "1.5": 0, "2": 0, "2.5": 0, "3": 0, "3.5": 0, "4": 0, "4.5": 0, "5": 1 }
  },
  "tracks": [
    {
      "id": 1159765,
      "spotify_id": "2qSkXiYOKEzfk3vhRpIQUR",
      "track_name": "Espresso",
      "artist_name": "Sabrina Carpenter",
      "album_title": "Short n' Sweet",
      "album_image_url": "https://i.scdn.co/image/ab67616d0000b273...",
      "artist_image_url": "https://i.scdn.co/image/ab6761610000e5eb...",
      "year": 2024,
      "genre": null,
      "popularity": null,
      "duration_ms": 175459,
      "has_embedding": true,
      "pending_embedding": false,
      "ratings": { "count": 0, "average": null }
    }
  ]
}
```

---

#### 15. Asignar o Editar Calificación (`POST /api/v1/ratings`)
Asigna o reemplaza el voto del usuario sobre una canción, un álbum o un artista. Cada usuario tiene un solo voto por objetivo: votar de nuevo reemplaza el puntaje (`UPSERT`). `updated_at` es cuándo cambió el puntaje: repetir el mismo voto responde `200` y no lo cambia (PROF-02). Un trigger de PostgreSQL actualiza `ratings.count` y `ratings.average` del objetivo en la misma transacción.

**Cuerpo de la petición (JSON):**
- `target_type` (string, obligatorio): `"song"`, `"album"` o `"artist"`.
- `target_id` (string, obligatorio): el mismo formato que el detalle del catálogo: ID entero local o ID de Spotify (canciones), y UUID local o ID de Spotify (álbumes y artistas). El objetivo debe existir en el catálogo local; un ID de Spotify nunca importado devuelve `404`.
- `score` (number, obligatorio): de `0.5` a `5.0` en incrementos de `0.5` (medias estrellas).

```bash
curl -i -X POST http://localhost:8080/api/v1/ratings \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "target_type": "song",
    "target_id": "10924",
    "score": 4.5
  }'
```

**Respuesta (`201 Created` si el voto es nuevo, `200 OK` si reemplaza uno anterior):**
```json
{
  "id": "e5000000-0000-0000-0000-000000000001",
  "user_id": "b1000000-0000-0000-0000-000000000001",
  "target": { "type": "song", "id": "10924" },
  "score": 4.5,
  "created_at": "2026-11-04T12:00:00Z",
  "updated_at": "2026-11-04T12:00:00Z"
}
```

`target.id` es siempre el ID local, aunque la petición haya usado el de Spotify.

---

#### 16. Consultar Mi Calificación (`GET /api/v1/ratings/my`)
Obtiene el voto del usuario autenticado sobre un objetivo. Recibe `target_type` y `target_id` como query params, con el mismo formato que en el endpoint 15. Si el usuario no ha calificado ese objetivo, responde `404`.

```bash
curl -i -X GET "http://localhost:8080/api/v1/ratings/my?target_type=song&target_id=10924" \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):** el mismo objeto que devuelve el endpoint 15.

---

#### 17. Eliminar Calificación (`DELETE /api/v1/ratings/{id}`)
Elimina un voto del usuario autenticado; el trigger lo descuenta de las estadísticas. Las reseñas del usuario sobre ese objetivo se conservan y pasan a mostrar `rating_score: null`. Responde `403` si el voto es de otro usuario y `404` si no existe.

```bash
curl -i -X DELETE http://localhost:8080/api/v1/ratings/e5000000-0000-0000-0000-000000000001 \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):**
```json
{
  "message": "calificación eliminada"
}
```

---

#### 18. Publicar Reseña (`POST /api/v1/reviews`)
Publica la reseña del usuario sobre una canción, un álbum o un artista. Se puede reseñar sin calificar.

`target.summary` trae el resumen del objetivo para pintar la tarjeta sin otra petición: una canción como en la búsqueda (con `album_image_url` y `artist_image_url`), un álbum como en el detalle de álbum (sin `tracks` ni `ratings`) o un artista como en su detalle (sin `ratings`). Las imágenes que faltan se piden a Spotify antes de responder, igual que en el detalle de canción. Si el objetivo ya no existe, `summary` no aparece. El puntaje que acompaña a la reseña (`rating_score`) es el voto actual del autor sobre el mismo objetivo, o `null` si no lo ha calificado. Cada usuario puede publicar una sola reseña por objetivo: una segunda responde `409` con el `id` de la que ya existe, y para cambiarla se usa el endpoint 21 con ese `id`:

```json
{ "error": "ya publicaste una reseña para este objetivo; edítala con PUT", "review_id": "f5000000-0000-0000-0000-000000000001" }
```

**Cuerpo de la petición (JSON):**
- `target_type` (string, obligatorio): `"song"`, `"album"` o `"artist"`.
- `target_id` (string, obligatorio): el mismo formato que en el endpoint 15.
- `title` (string, opcional): máximo 200 caracteres. Si se omite o va vacío, la reseña queda sin título.
- `content` (string, obligatorio): de 5 a 5000 caracteres, sin contar los espacios de los extremos (se recortan).
- `snippet_start_ms` y `snippet_duration_ms` (enteros, opcionales; REV-03): el fragmento de la canción que eligió el autor ("Elige tus 30 segundos").
  - Solo con `target_type = "song"`.
  - Van juntos o ninguno; `null` equivale a omitirlos.
  - La duración va de `5000` a `30000`, el inicio es `>= 0` y el inicio más la duración no puede pasar de `duration_ms` de la canción.

```bash
curl -i -X POST http://localhost:8080/api/v1/reviews \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "target_type": "song",
    "target_id": "10924",
    "title": "Excelente pieza",
    "content": "Una interpretación magnífica y un ritmo impecable."
  }'
```

**Respuesta (`201 Created`):**
```json
{
  "id": "f5000000-0000-0000-0000-000000000001",
  "target": {
    "type": "song",
    "id": "10924",
    "summary": {
      "id": 10924,
      "spotify_id": "1TIHAkrLbRALyt4O4Oh28i",
      "track_name": "Grain",
      "artist_name": "Dan Telfer",
      "album_title": "Tendrils of Ruin",
      "album_image_url": "https://i.scdn.co/image/ab67616d0000b2736efeb692fd68a9ff61bbdb5b",
      "artist_image_url": "https://i.scdn.co/image/ab6761610000e5ebb98d66d9dbd2782142357178",
      "year": 2012,
      "genre": "comedy",
      "popularity": 5,
      "duration_ms": 352307,
      "has_embedding": true,
      "pending_embedding": false
    }
  },
  "title": "Excelente pieza",
  "content": "Una interpretación magnífica y un ritmo impecable.",
  "snippet_start_ms": null,
  "snippet_duration_ms": null,
  "rating_score": 4.5,
  "likes_count": 0,
  "comments_count": 0,
  "liked_by_me": false,
  "saved_by_me": false,
  "following_author": false,
  "author": {
    "id": "b1000000-0000-0000-0000-000000000001",
    "username": "cesar_beltran",
    "display_name": "César David Beltrán Loredo",
    "avatar_url": "https://api.dicebear.com/7.x/bottts/svg?seed=cesar"
  },
  "created_at": "2026-11-04T12:00:00Z",
  "updated_at": "2026-11-04T12:00:00Z"
}
```

`likes_count` y `comments_count` cuentan los Me gusta y los comentarios visibles (endpoints 26 y 27). `liked_by_me`, `saved_by_me` (26.1) y `following_author` son del usuario que hace la petición. Cuántas veces se guardó una reseña no se expone: guardar es privado. `updated_at` solo cambia al editar la reseña, no con Me gusta, comentarios ni guardados. Los endpoints 18, 19, 20, 21 y 24 devuelven este mismo objeto.

`snippet_start_ms` y `snippet_duration_ms` son el fragmento de la reseña, o `null` los dos si no tiene. También llegan en `/reviews/my`, el feed, las guardadas y las reseñas de un usuario. **Cómo se reproduce:** solo con Spotify Premium (Web Playback SDK: ir a `snippet_start_ms` y pausar al cumplirse `snippet_duration_ms`). Sin Premium, el fragmento no suena: la vista previa de 30 s (PLAY-01) es un tramo fijo que elige Deezer, no el que eligió el autor.

**Errores del fragmento (`400`):**
- `"snippet_start_ms y snippet_duration_ms deben enviarse juntos"`
- `"el fragmento solo se puede agregar a reseñas de canciones"`
- `"el fragmento debe durar entre 5 y 30 segundos"`
- `"snippet_start_ms no puede ser negativo"`
- `"el fragmento termina después del final de la canción"`
- `"no se conoce la duración de la canción; no se puede agregar un fragmento"`
- `"solicitud inválida"` si no son enteros.

---

#### 19. Listar Reseñas de un Objetivo (`GET /api/v1/reviews`)
Devuelve las reseñas de una canción, un álbum o un artista, de la más reciente a la más antigua.

**Parámetros de consulta (Query params):**
- `target_type` (string, obligatorio): `"song"`, `"album"` o `"artist"`.
- `target_id` (string, obligatorio): el mismo formato que en el endpoint 15.
- `limit` (int, opcional): de 1 a 50; por defecto `20`.
- `page` (int, opcional): empieza en 1; por defecto `1`.

```bash
curl -i -X GET "http://localhost:8080/api/v1/reviews?target_type=song&target_id=10924&limit=10&page=1" \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):** `count` es el número de reseñas de esta página y `total` el de todas las del objetivo. Todas las reseñas son del mismo objetivo: el resumen (`target.summary`) se calcula una vez y aparece en la página y en cada reseña.
```json
{
  "target": {
    "type": "song",
    "id": "10924",
    "summary": {
      "id": 10924,
      "spotify_id": "1TIHAkrLbRALyt4O4Oh28i",
      "track_name": "Grain",
      "artist_name": "Dan Telfer",
      "album_title": "Tendrils of Ruin",
      "album_image_url": "https://i.scdn.co/image/ab67616d0000b2736efeb692fd68a9ff61bbdb5b",
      "artist_image_url": "https://i.scdn.co/image/ab6761610000e5ebb98d66d9dbd2782142357178",
      "year": 2012,
      "genre": "comedy",
      "popularity": 5,
      "duration_ms": 352307,
      "has_embedding": true,
      "pending_embedding": false
    }
  },
  "page": 1,
  "limit": 10,
  "count": 1,
  "total": 1,
  "reviews": [
    {
      "id": "f5000000-0000-0000-0000-000000000001",
      "target": { "type": "song", "id": "10924", "summary": { "…": "igual que arriba" } },
      "title": "Excelente pieza",
      "content": "Una interpretación magnífica y un ritmo impecable.",
      "rating_score": 4.5,
      "likes_count": 0,
      "comments_count": 0,
      "liked_by_me": false,
      "saved_by_me": false,
      "following_author": false,
      "author": {
        "id": "b1000000-0000-0000-0000-000000000001",
        "username": "cesar_beltran",
        "display_name": "César David Beltrán Loredo",
        "avatar_url": "https://api.dicebear.com/7.x/bottts/svg?seed=cesar"
      },
      "created_at": "2026-11-04T12:00:00Z",
      "updated_at": "2026-11-04T12:00:00Z"
    }
  ]
}
```

---

#### 20. Detalle de Reseña (`GET /api/v1/reviews/{id}`)
Consulta una reseña por su UUID.

```bash
curl -i -X GET http://localhost:8080/api/v1/reviews/f5000000-0000-0000-0000-000000000001 \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):** el mismo objeto que devuelve el endpoint 18.

---

#### 20.1. Consultar Mi Reseña (`GET /api/v1/reviews/my`)
Obtiene la reseña del usuario autenticado sobre un objetivo (REV-02), como `GET /ratings/my` para los votos. Recibe `target_type` y `target_id` como query params, con el mismo formato que en el endpoint 15. Sirve, por ejemplo, para editar la reseña propia sin recorrer `GET /reviews`.

```bash
curl -s "http://localhost:8080/api/v1/reviews/my?target_type=song&target_id=10924" \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):** el mismo objeto que el endpoint 20.

**Errores:**
- `404 { "error": "no has publicado una reseña de este objetivo" }`: el objetivo existe, pero el usuario no lo ha reseñado.
- `404 { "error": "no encontrado" }`: el objetivo no existe.
- `400`: `target_type` o `target_id` inválidos.

---

#### 21. Editar Reseña (`PUT /api/v1/reviews/{id}`)
Reemplaza el título, el contenido y el fragmento de una reseña, con las mismas reglas que el endpoint 18. Si se omite `title`, la reseña queda sin título; si se omiten `snippet_start_ms` y `snippet_duration_ms`, se quita el fragmento. Para conservarlo, hay que volver a enviarlo. Solo puede editarla su autor (`403` en otro caso).

```bash
curl -i -X PUT http://localhost:8080/api/v1/reviews/f5000000-0000-0000-0000-000000000001 \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "title": "Excelente pieza (actualizada)",
    "content": "Tras escucharla varias veces más, sigue siendo una joya inolvidable."
  }'
```

**Respuesta (`200 OK`):** la reseña completa, con el mismo formato que el endpoint 18 y `updated_at` actualizado.

---

#### 22. Eliminar Reseña (`DELETE /api/v1/reviews/{id}`)
Elimina una reseña del usuario autenticado. Responde `403` si la reseña es de otro usuario y `404` si no existe.

```bash
curl -i -X DELETE http://localhost:8080/api/v1/reviews/f5000000-0000-0000-0000-000000000001 \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):**
```json
{
  "message": "reseña eliminada"
}
```

---

#### 23. Feed de Inicio (`GET /api/v1/home`)
Devuelve las secciones de la pantalla de Inicio. Por ahora hay una sola, "Hecho para tus oídos" (`made_for_you`), que usa la función `recommend_songs` de `../recommendation-engine`: canciones acústicamente parecidas (similitud coseno del embedding) a la **última canción que el usuario calificó o reseñó**, del mismo género si esa canción lo tiene en el catálogo. No incluye la semilla, sus duplicados ni lo que el usuario ya calificó o reseñó. Si el usuario no tiene semilla, responde las canciones más populares (`strategy: "popular"`, `seed: null`). Las imágenes que faltan se completan con Spotify antes de responder, igual que en la búsqueda.

**Cuándo se renueva (PREF-02).** La selección se guarda por usuario y se renueva según su frecuencia de recomendaciones (endpoints 34 y 35), siempre a la medianoche de la zona `tz`:

| Frecuencia | Se renueva |
|---|---|
| `daily` | cada medianoche |
| `every_3_days` | la medianoche de días fijos, cada 3 días (el mismo ciclo para todos, contado desde 1970-01-01) |
| `weekly` (por defecto) | cada lunes a las 00:00 |
| `never` | nunca: se mantiene la última selección |

- `next_refresh_at` dice cuándo (ISO 8601 con la zona en que se calculó la selección), o `null` con `never`. La renovación ocurre en la primera visita posterior a esa fecha. La primera selección puede durar menos que el intervalo: calculada el domingo con `weekly`, se renueva el lunes.
- Entre renovaciones, lo que el usuario califica o reseña sale de la lista y se rellena con las siguientes canciones de la misma selección (se guardan 50). Si ya calificó todas, se recalcula.
- Una selección de populares se renueva en cuanto el usuario califica o reseña su primera canción con embedding, sin esperar la fecha. Pasa también con `never`.
- Cambiar la frecuencia no reinicia la selección: la próxima fecha se calcula con la frecuencia nueva a partir de cuándo se calculó.

**Parámetros (query):**
- `limit` (int, opcional): cantidad de elementos, de 1 a 50. Default 8.
- `tz` (opcional): zona IANA del calendario de renovación, p. ej. `America/Mexico_City`. Default `FEED_DEFAULT_TIMEZONE` (`America/Mazatlan`). Solo cuenta al calcular una selección nueva. Una zona inválida responde `400`.

```bash
curl -s "http://localhost:8080/api/v1/home?limit=8&tz=America/Mazatlan" \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):**
```json
{
  "sections": [
    {
      "id": "made_for_you",
      "title": "Hecho para tus oídos",
      "strategy": "similar_to_last",
      "seed": {
        "id": 1083842,
        "spotify_id": "5M9kio8FEFiNKyTDGqksy2",
        "track_name": "The Bomb Dot Com V2.0",
        "artist_name": "Sleeping With Sirens",
        "genre": "emo"
      },
      "next_refresh_at": "2026-12-14T00:00:00-07:00",
      "items": [
        {
          "type": "track",
          "id": 807823,
          "spotify_id": "44jzGaVQytNHTFAqI2ANPg",
          "track_name": "Just Tonight - Demo Version",
          "artist_name": "Jimmy Eat World",
          "album_title": "Futures (Deluxe Edition)",
          "album_image_url": "https://i.scdn.co/image/ab67616d0000b273f7d76f56dcec489d92bcfffc",
          "artist_image_url": "https://i.scdn.co/image/ab6761610000e5ebe223ff60b74bbc40b04ce46c",
          "year": 2004,
          "genre": "emo",
          "popularity": 23,
          "duration_ms": 218040,
          "has_embedding": true,
          "pending_embedding": false,
          "ratings": { "count": 0, "average": null }
        }
      ]
    }
  ]
}
```

Cada elemento lleva `type` (por ahora siempre `track`) y los mismos campos que una canción de la búsqueda. Decisiones y casos en [`docs/solicitudes.md` (HOME-01)](docs/solicitudes.md) y detalle técnico en [`implementacion.md` §9](implementacion.md#9-home-01-recomendaciones-del-feed-de-inicio).

---

#### 24. Feed de Reseñas (`GET /api/v1/feed`)
Las pestañas "Para ti" y "Siguiendo" de Inicio. Cada reseña es el mismo objeto del endpoint 18 (con `target.summary`, Me gusta, comentarios y si sigues al autor).

- `tab=popular` ("Para ti"): reseñas de **otros** usuarios, agrupadas por día en la zona `tz`, del día más reciente al más antiguo. Dentro de cada día se ordenan por popularidad: `likes_count + 1,5 × guardados + 2 × comments_count` (desempate: la más nueva). Los guardados son privados: cuentan aquí, pero su número no se expone. Al terminarse las de un día siguen las del anterior.
- `tab=following` ("Siguiendo"): reseñas de los usuarios que sigues, de la más nueva a la más antigua.

**Parámetros (query):**
- `tab` (obligatorio): `popular` o `following`.
- `tz` (opcional, solo `popular`): zona IANA que define "el día", p. ej. `America/Mexico_City`. Default `FEED_DEFAULT_TIMEZONE` (`America/Mazatlan`).
- `limit` (opcional): de 1 a 50, default 20.
- `cursor` (opcional): el `next_cursor` de la página anterior. Es opaco y solo vale para la misma `tab` (y la misma `tz`).

```bash
curl -s "http://localhost:8080/api/v1/feed?tab=popular&tz=America/Mazatlan&limit=20" \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):**
```json
{
  "tab": "popular",
  "timezone": "America/Mazatlan",
  "limit": 20,
  "next_cursor": "eyJzIjoiZmVlZDpwb3B1bGFyIiwieiI6…",
  "reviews": [ { "id": "…", "target": { "type": "song", "id": "3", "summary": { "…": "…" } }, "likes_count": 2, "comments_count": 1, "liked_by_me": true, "following_author": false, "…": "…" } ]
}
```

`next_cursor` es `null` en la última página. Con `tab=following` la respuesta no incluye `timezone`. Errores `400`: `tab` distinto de `popular`/`following`, `tz` inválida, `limit` fuera de rango, cursor mal formado o de otra pestaña o zona.

---

#### 25. Perfiles y Seguidores (`/api/v1/users/{id}`)
`{id}` es el UUID o el username.

- `GET /users/{id}`: perfil público. Incluye las estadísticas de calificaciones (PROF-03):
  - `ratings_count`, `average_score` y `five_star_count` son los totales de canciones, álbumes y artistas;
  - `ratings_by_type` trae lo mismo para `song`, `album` y `artist` (siempre las tres claves);
  - `average_score` va redondeado a 2 decimales y es `null` sin votos; `five_star_count` cuenta solo los 5,0.
- `POST /users/{id}/follow` / `DELETE /users/{id}/follow`: seguir o dejar de seguir. Son idempotentes y devuelven el perfil actualizado. Seguirse a uno mismo es `400`.
- `GET /users/{id}/followers` / `GET /users/{id}/following`: listas paginadas con `cursor` y `limit` (1–50, default 20), del seguimiento más reciente al más antiguo.

```bash
curl -s -X POST http://localhost:8080/api/v1/users/carlos_andrade/follow \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):**
```json
{
  "id": "b2000000-0000-0000-0000-000000000002",
  "username": "carlos_andrade",
  "display_name": "Carlos Eduardo Andrade Gámez",
  "avatar_url": "https://api.dicebear.com/7.x/bottts/svg?seed=carlos",
  "created_at": "2026-10-28T03:39:24Z",
  "followers_count": 1,
  "following_count": 0,
  "reviews_count": 3,
  "ratings_count": 4,
  "average_score": 4.13,
  "five_star_count": 2,
  "ratings_by_type": {
    "song":   { "ratings_count": 3, "average_score": 3.83, "five_star_count": 1 },
    "album":  { "ratings_count": 1, "average_score": 5,    "five_star_count": 1 },
    "artist": { "ratings_count": 0, "average_score": null, "five_star_count": 0 }
  },
  "followed_by_me": true,
  "is_me": false
}
```

Listas (`GET /users/{id}/followers`):
```json
{
  "user_id": "b2000000-0000-0000-0000-000000000002",
  "limit": 20,
  "next_cursor": null,
  "users": [
    {
      "id": "b1000000-0000-0000-0000-000000000001",
      "username": "cesar_beltran",
      "display_name": "César David Beltrán Loredo",
      "avatar_url": "https://api.dicebear.com/7.x/bottts/svg?seed=cesar",
      "followed_at": "2026-11-17T04:55:23Z",
      "followed_by_me": false
    }
  ]
}
```

`followed_by_me` es si tú sigues a cada usuario de la lista.

#### 25.1. Reseñas de un Usuario (`GET /api/v1/users/{id}/reviews?target_type=&limit=&cursor=`)
Reseñas que publicó el usuario (UUID o username), de la publicada más recientemente a la más antigua (PROF-01). Editar una reseña no cambia su posición. Cada reseña es el mismo `Review` del feed (endpoint 24): `target.summary`, `rating_score` del autor y los campos sociales de quien pide (`liked_by_me`, `saved_by_me`, `following_author`).

**Parámetros:**
- `target_type` (opcional): `song`, `album` o `artist`. Sin él, todas.
- `limit` (1–50, default 20) y `cursor` (el `next_cursor` de la página anterior). El cursor va ligado al usuario y al filtro: usarlo con otro responde `400`.

```bash
curl -s "http://localhost:8080/api/v1/users/cesar_beltran/reviews?limit=20" \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):**
```json
{
  "user_id": "b1000000-0000-0000-0000-000000000001",
  "target_type": null,
  "limit": 20,
  "total": 2,
  "next_cursor": null,
  "reviews": [ { "id": "…", "target": { "type": "song", "id": "…", "summary": { "…": "…" } }, "…": "…" } ]
}
```

`total` cuenta las reseñas del usuario con el filtro aplicado. Sin filtro, coincide con `reviews_count` de `GET /users/{id}`.

**Errores:**
- `400`: `limit`, `cursor` o `target_type` inválidos, o un `{id}` que no es un UUID ni un username válido.
- `401`: sin token.
- `404`: el usuario no existe.

#### 25.2. Historial de Calificaciones (`GET /api/v1/users/{id}/ratings?target_type=&limit=&cursor=`)
Calificaciones del usuario (UUID o username), del último cambio de puntaje al más antiguo (PROF-02). Cambiar el puntaje de un objetivo lo sube al principio; repetir el mismo puntaje no lo mueve. Las de cualquier usuario son visibles para cualquiera con sesión.

Los parámetros, la paginación (`cursor` ligado al usuario y al filtro), `total` y los errores son los mismos que en el endpoint 25.1. Sin filtro, `total` coincide con `ratings_count` de `GET /users/{id}`, y con `target_type` coincide con `ratings_by_type.<tipo>.ratings_count`.

```bash
curl -s "http://localhost:8080/api/v1/users/cesar_beltran/ratings?target_type=album" \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):**
```json
{
  "user_id": "b1000000-0000-0000-0000-000000000001",
  "target_type": "album",
  "limit": 20,
  "total": 1,
  "next_cursor": null,
  "ratings": [
    {
      "id": "6f1c…",
      "score": 3.5,
      "created_at": "2026-12-01T19:00:00Z",
      "updated_at": "2026-12-10T02:14:00Z",
      "review_id": "a41e…",
      "target": { "type": "album", "id": "004b98c7-…", "summary": { "…": "…" } }
    }
  ]
}
```

- `review_id`: la reseña del mismo usuario sobre ese objetivo (para enlazar a `GET /reviews/{id}`), o `null` si no la escribió.
- `target.summary`: el mismo resumen que en las reseñas.

Si el usuario cambia un puntaje mientras alguien recorre su historial, esa calificación pasa a la primera página y no aparece en las siguientes hasta recargar.

---

#### 26. Me Gusta (`POST|DELETE /api/v1/reviews/{id}/like`)
Da o quita el Me gusta del usuario a una reseña. Es idempotente. `404` si la reseña no existe.

```bash
curl -s -X POST http://localhost:8080/api/v1/reviews/f5000000-0000-0000-0000-000000000001/like \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):**
```json
{ "review_id": "f5000000-0000-0000-0000-000000000001", "liked": true, "likes_count": 3 }
```

---

#### 26.1. Guardar Reseña (`POST|DELETE /api/v1/reviews/{id}/save`)
Guarda la reseña para el usuario, o la quita de sus guardados (REV-01). Es idempotente. Es **privado**: el autor no se entera, nadie más ve los guardados de otro y no hay contador público. Los guardados sí suben un poco la reseña en "Para ti" (24). Se pueden guardar las reseñas propias. `404` si la reseña no existe.

```bash
curl -s -X POST http://localhost:8080/api/v1/reviews/f5000000-0000-0000-0000-000000000001/save \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):**
```json
{ "review_id": "f5000000-0000-0000-0000-000000000001", "saved": true }
```

---

#### 26.2. Reseñas Guardadas (`GET /api/v1/users/me/saved-reviews?limit=&cursor=`)
Las reseñas que guardó el usuario, de la guardada más recientemente a la más antigua. Cada una es el objeto del endpoint 18 (con `target.summary`, Me gusta, comentarios y `following_author`), con `saved_by_me: true` y además `saved_at`. `limit` va de 1 a 50 (default 20). `cursor` es el `next_cursor` de la página anterior (`null` en la última); se usa cursor y no número de página porque se pueden guardar y quitar reseñas mientras se recorre. Si se borra una reseña, desaparece de los guardados.

```bash
curl -s "http://localhost:8080/api/v1/users/me/saved-reviews?limit=20" \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):**
```json
{
  "limit": 20,
  "next_cursor": null,
  "reviews": [ { "id": "…", "target": { "type": "song", "id": "1", "summary": { "…": "…" } }, "saved_by_me": true, "saved_at": "2026-12-10T19:25:41Z", "…": "…" } ]
}
```

Errores `400`: `limit` fuera de rango, cursor mal formado o de otro listado.

---

#### 27. Comentarios de Reseñas
Hilos de un nivel: un comentario raíz y sus respuestas. Responder a una respuesta la cuelga del mismo raíz.

- `POST /reviews/{id}/comments` → `201`. Cuerpo: `content` (1–1000 caracteres, se recortan los espacios) y `parent_id` opcional (UUID del comentario al que respondes).
- `GET /reviews/{id}/comments`: comentarios raíz, del más antiguo al más nuevo, con `replies_count`.
- `GET /comments/{id}/replies`: respuestas de un raíz, del más antiguo al más nuevo. Si `{id}` es una respuesta, responde `400`.
- `PUT /comments/{id}` (cuerpo `content`) devuelve el comentario editado y `DELETE /comments/{id}` devuelve `{ "message": "comentario eliminado" }`. Solo el autor puede hacerlo (`403` si no). Borrar un raíz que tiene respuestas lo deja como **comentario eliminado** (`deleted: true`, `content: null`) para conservar la conversación; si no tiene respuestas, se borra.
- Si se elimina la cuenta del autor (endpoint 40), sus raíces con respuestas de otras personas quedan igual, como comentario eliminado, pero además con `author: null`. Es el único caso en que `author` es `null`: un raíz eliminado por un autor con cuenta activa sigue mostrando su autor.

Al comentar, responde `400` si `parent_id` no es un UUID, si es de otra reseña o si es un raíz eliminado, y `404` si la reseña o el comentario padre no existen.

Los listados paginan con `cursor` y `limit` (1–50, default 20).

```bash
curl -s -X POST http://localhost:8080/api/v1/reviews/f5000000-0000-0000-0000-000000000001/comments \
  -H "Authorization: Bearer $ACCESS_TOKEN" -H "Content-Type: application/json" \
  -d '{"content": "Totalmente de acuerdo", "parent_id": "9d7c2c30-4c7c-4a8c-a1de-48ad2c3c78df"}'
```

**Respuesta (`201 Created`):**
```json
{
  "id": "4b0d0a5e-2f1c-4d7e-9a51-1c2f0e7b8a10",
  "review_id": "f5000000-0000-0000-0000-000000000001",
  "parent_id": "9d7c2c30-4c7c-4a8c-a1de-48ad2c3c78df",
  "author": {
    "id": "b1000000-0000-0000-0000-000000000001",
    "username": "cesar_beltran",
    "display_name": "César David Beltrán Loredo",
    "avatar_url": "https://api.dicebear.com/7.x/bottts/svg?seed=cesar"
  },
  "content": "Totalmente de acuerdo",
  "deleted": false,
  "replies_count": 0,
  "created_at": "2026-11-17T04:55:23Z",
  "updated_at": "2026-11-17T04:55:23Z"
}
```

Listados:
```json
{ "review_id": "…", "parent_id": null, "limit": 20, "next_cursor": null, "comments": [ { "…": "…" } ] }
```

---

#### 28. Sugerencias de Usuarios (`GET /api/v1/users/suggestions`)
Usuarios con gustos parecidos para el panel "Conecta por lo que suena", con el motivo de cada sugerencia. No incluye al propio usuario ni a los que ya sigue.

El orden es:

1. **Artistas en común** (`common_artists`): usuarios que calificaron con 3.5 o más a los mismos artistas que tú (al artista, a un álbum suyo o a una canción suya). Más artistas en común = más arriba.
2. **Gustos parecidos** (`similar_taste`): usuarios cuyo perfil acústico (promedio de los embeddings de lo que calificaron con 3.5 o más) se parece al tuyo, sin artistas en común.
3. **Populares** (`popular`): se completa hasta `limit` con los usuarios con más seguidores.

Las dos primeras se guardan por usuario y se renuevan según su frecuencia de recomendaciones (PREF-02), con el mismo calendario que "Hecho para tus oídos" (endpoint 23). Se calculan en la primera visita posterior a `next_refresh_at` (`null` con `never`). `computed_at` dice cuándo se calcularon; es `null` solo si nunca se pudieron calcular. Si el último cálculo no dejó ninguna sugerencia personalizada, se recalcula en cuanto calificas algo con 3.5 o más, sin esperar la fecha (también con `never`). Los perfiles acústicos de los demás usuarios se actualizan cada `SUGGESTIONS_REFRESH_INTERVAL` (1 h; `make suggestions-refresh` lo fuerza). Seguir a alguien lo saca de la lista al instante, y los populares se calculan en cada petición.

**Parámetros (query):**
- `limit` (opcional): de 1 a 50, default 10.
- `tz` (opcional): zona IANA del calendario de renovación, como en el endpoint 23. Una zona inválida responde `400`.

```bash
curl -s "http://localhost:8080/api/v1/users/suggestions?limit=5&tz=America/Mazatlan" \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):**
```json
{
  "limit": 5,
  "computed_at": "2026-11-17T05:26:49Z",
  "next_refresh_at": "2026-11-23T00:00:00-07:00",
  "users": [
    {
      "id": "b2000000-0000-0000-0000-000000000002",
      "username": "carlos_andrade",
      "display_name": "Carlos Eduardo Andrade Gámez",
      "avatar_url": "https://api.dicebear.com/7.x/bottts/svg?seed=carlos",
      "reason": {
        "type": "common_artists",
        "text": "También escucha Coldplay",
        "common_count": 1,
        "artists": [ { "id": "c028925a-aa66-4c16-8c9f-61ec2accfc31", "name": "Coldplay", "image_url": null } ],
        "similarity": 0.872
      }
    },
    {
      "id": "b3000000-0000-0000-0000-000000000003",
      "username": "omar_delangel",
      "display_name": "Omar Del Angel Villa",
      "avatar_url": "https://api.dicebear.com/7.x/bottts/svg?seed=omar",
      "reason": { "type": "similar_taste", "text": "Gustos parecidos a los tuyos", "common_count": 0, "artists": [], "similarity": 0.393 }
    },
    {
      "id": "b4000000-0000-0000-0000-000000000004",
      "username": "raymundo_sanchez",
      "display_name": "José Raymundo Sánchez Alcalde",
      "avatar_url": "https://api.dicebear.com/7.x/bottts/svg?seed=raymundo",
      "reason": { "type": "popular", "text": "Popular en JunkBox", "common_count": 0, "artists": [], "similarity": null }
    }
  ]
}
```

`reason.text` está listo para mostrar: "También escucha Hoke", "También escucha Hoke y Feid" o "También escucha Hoke, Feid y 3 más". `artists` trae hasta 3 artistas en común (los más populares), por si el panel quiere armar otro texto o mostrar sus fotos. `similarity` va de 0 a 1 y es `null` si alguno de los dos no tiene perfil acústico. Las fotos de los artistas (`image_url`) salen de la base de datos tal cual; esta ruta no las pide a Spotify, así que pueden ser `null`.

---

#### 29. Búsqueda de Usuarios (`GET /api/v1/users/search?q=&limit=`)
Busca usuarios por `username` o nombre visible (`display_name`), sin distinguir mayúsculas ni tildes. Encuentra:
- el username completo o su comienzo ("ce" → `cesar_beltran`);
- el comienzo de cualquier palabra del nombre ("beltran" → "César David Beltrán Loredo");
- coincidencias aproximadas con erratas ("Raymundo Sanches" → `raymundo_sanchez`). Con palabras cortas la tolerancia es menor.

Orden: username exacto, comienzo del username, comienzo de una palabra del nombre, parecido y, a igualdad, quien tiene más seguidores. Quien busca no aparece en los resultados. Se incluyen todos los usuarios, hayan verificado su correo o no.

**Parámetros:** `q` (obligatorio, hasta 100 caracteres) y `limit` (1 a 50, por defecto 20). `q` vacía o fuera de rango → `400`.

```bash
curl -i "http://localhost:8080/api/v1/users/search?q=beltran" \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):**
```json
{
  "query": "beltran",
  "count": 1,
  "results": [
    {
      "id": "b1000000-0000-0000-0000-000000000001",
      "username": "cesar_beltran",
      "display_name": "César David Beltrán Loredo",
      "avatar_url": "https://api.dicebear.com/7.x/bottts/svg?seed=cesar",
      "followed_by_me": false
    }
  ]
}
```

`followed_by_me` permite mostrar "Seguir" o "Siguiendo" en la fila sin pedir el perfil. Sin coincidencias, `results` es `[]`.

---

#### 30. Editar el Perfil (`PATCH /api/v1/users/me`)
Cambia el nombre visible, el username o la foto del usuario autenticado. Solo se aplican los campos enviados: un campo ausente no cambia. El correo no se edita aquí (endpoint 31); enviarlo responde `400` (campo desconocido). Para leer el perfil propio se sigue usando `GET /auth/me`.

**Cuerpo de la petición (JSON, todos opcionales):**
- `display_name` (string): de 1 a 100 caracteres, con las mismas reglas que el registro. No se puede borrar: `null`, `""` o solo espacios responden `400`.
- `username` (string): mismas reglas que el registro (incluidos los reservados). `null` responde `400`. Un username ocupado responde `409`. Solo se puede cambiar una vez cada `USERNAME_CHANGE_COOLDOWN` (30 días por defecto); antes responde `429` con la fecha en el mensaje y la cabecera `Retry-After` (segundos). Enviar el username actual no cuenta como cambio. El primer cambio siempre se permite.
- `avatar_url` (string o `null`): URL `http(s)`, como en el registro. `null` o `""` quitan la foto y **vuelven al robot por defecto** (USER-03), con el username resultante: si en la misma petición cambia el username, se usa el nuevo. Cambiar solo el username no toca el avatar guardado. Si había una foto subida (endpoint 41) y `avatar_url` deja de apuntar a ella, la foto se borra y su URL responde `404`.

```bash
curl -i -X PATCH http://localhost:8080/api/v1/users/me \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{ "display_name": "César B.", "username": "cesar_b", "avatar_url": null }'
```

**Respuesta (`200 OK`):** el mismo `UserProfile` que `GET /auth/me`.
```json
{
  "id": "b1000000-0000-0000-0000-000000000001",
  "username": "cesar_b",
  "email": "cesar@junkbox.local",
  "display_name": "César B.",
  "avatar_url": "https://api.dicebear.com/7.x/bottts/svg?seed=cesar_b",
  "email_verified": true,
  "created_at": "2026-10-27T00:00:00Z"
}
```

**Errores:** `400` validación · `401` sin token · `409 { "error": "el username ya está registrado" }` · `429 { "error": "solo puedes cambiar tu username una vez cada 30 días; podrás volver a cambiarlo a partir de 2026-12-31T18:00:00Z" }`.

El access token vigente conserva el username anterior en su claim `username` hasta el siguiente `POST /auth/refresh`; el backend no lo usa para nada más.

---

#### 31. Pedir Cambio de Correo (`POST /api/v1/users/me/email`)
Envía al correo nuevo un enlace a `FRONTEND_URL/confirmar-correo#token=…`, válido 24 horas (`EMAIL_VERIFICATION_TTL`) y de un solo uso. **El correo no cambia hasta confirmarlo** (endpoint 32). Un enlace nuevo invalida el anterior; se permiten 3 por hora.

**Cuerpo de la petición (JSON):**
- `email` (string, obligatorio): correo nuevo, con las reglas del registro.
- `password` (string, obligatorio): contraseña actual.

```bash
curl -i -X POST http://localhost:8080/api/v1/users/me/email \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{ "email": "nuevo@junkbox.local", "password": "Password123!" }'
```

**Respuestas:**
- `200 OK`: `{ "message": "Te enviamos un enlace a nuevo@junkbox.local para confirmar el cambio." }`
- `400 Bad Request`: falta un campo, el correo es inválido o es igual al actual.
- `401 Unauthorized`: `{ "error": "credenciales inválidas" }` (contraseña incorrecta) o sin token. La contraseña se comprueba antes que el correo, así que sin ella no se puede averiguar si un correo existe.
- `409 Conflict`: `{ "error": "el email ya está registrado" }`.
- `429 Too Many Requests`: más de 3 enlaces en una hora, con `Retry-After`.

---

#### 32. Confirmar Cambio de Correo (`POST /api/v1/users/me/email/confirm`)
No requiere Bearer: el enlace puede abrirse en otro dispositivo y se autentica con su token. Aplica el correo nuevo y, en la misma transacción:
- lo marca como verificado;
- invalida los enlaces de recuperación de contraseña y de verificación pendientes (iban al correo anterior);
- **cierra todas las sesiones** (refresh tokens y access tokens);
- envía al correo anterior un aviso del cambio, con el correo nuevo enmascarado (`n****@junkbox.local`).

```bash
curl -i -X POST http://localhost:8080/api/v1/users/me/email/confirm \
  -H "Content-Type: application/json" \
  -d '{ "token": "r7Bi4G3vwt..." }'
```

**Respuestas:**
- `200 OK`: `{ "message": "Correo actualizado. Inicia sesión de nuevo." }`
- `400 Bad Request`: falta `token`.
- `401 Unauthorized`: `{ "error": "token inválido o expirado" }` (no existe, ya se usó, caducó o es de otro propósito).
- `409 Conflict`: `{ "error": "el email ya está registrado" }` si otra cuenta registró ese correo después de pedir el cambio. El correo no cambia.

---

#### 33. Cambiar la Contraseña con Sesión Iniciada (`POST /api/v1/auth/password/change`)
Cambia la contraseña del usuario autenticado sabiendo la actual. Sin sesión se usa la recuperación por correo (endpoints 7 y 8). En una sola transacción:
- guarda la contraseña nueva;
- **cierra todas las sesiones** (refresh tokens y access tokens), incluida la de la petición;
- invalida los enlaces de recuperación pendientes;
- envía al correo del usuario el aviso "Tu contraseña de JunkBox se cambió".

Después **devuelve un par de tokens nuevo**, para que el usuario siga dentro en este dispositivo. El cliente debe reemplazar los suyos: los anteriores ya no sirven.

**Cuerpo de la petición (JSON):**
- `current_password` (string, obligatorio): contraseña actual.
- `new_password` (string, obligatorio): contraseña nueva, con las reglas del registro y distinta de la actual.

```bash
curl -i -X POST http://localhost:8080/api/v1/auth/password/change \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{ "current_password": "Password123!", "new_password": "NuevaClave9$" }'
```

**Respuesta (`200 OK`):**
```json
{
  "message": "Contraseña actualizada. Cerramos tus otras sesiones.",
  "access_token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
  "refresh_token": "Xq9tB2fM...",
  "expires_in": 900
}
```

La respuesta tarda entre 0,5 y 1,5 s. Hay tres comparaciones o cálculos con bcrypt, y el servidor espera al segundo siguiente al cierre de sesiones, porque un access token emitido en ese mismo segundo nacería revocado por el corte global.

**Errores:**
- `400 Bad Request`: falta un campo, la nueva no cumple las reglas o es igual a la actual. No cuenta como intento fallido.
- `401 Unauthorized`:
  - `{ "error": "la contraseña actual es incorrecta" }`: cuenta como intento fallido. **No significa que la sesión expiró**: el interceptor del cliente no debe refrescar el token ni cerrar la sesión ante este mensaje.
  - `{ "error": "no autorizado" }`: sin token o con un token inválido, como en cualquier ruta protegida.
- `429 Too Many Requests`: 5 contraseñas actuales incorrectas en la última hora. Mientras dure, ni la correcta pasa. Incluye `Retry-After` (segundos hasta que el intento más antiguo salga de la hora). Cambiar la contraseña con éxito reinicia el contador, y también los inicios de sesión fallidos de la cuenta (AUTH-07).

---

#### 34. Consultar Preferencias (`GET /api/v1/users/me/preferences`)
Devuelve las preferencias del usuario autenticado. Si nunca las guardó, devuelve los valores por defecto.

La frecuencia decide cada cuánto se renuevan "Hecho para tus oídos" (endpoint 23) y las sugerencias de usuarios (endpoint 28) (PREF-02). Cambiarla no reinicia la selección actual: la próxima fecha se calcula con la nueva frecuencia desde el último cálculo.

```bash
curl -s http://localhost:8080/api/v1/users/me/preferences \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):**
```json
{ "recommendation_frequency": "weekly" }
```

- `recommendation_frequency`: `"weekly"` (por defecto), `"every_3_days"`, `"daily"` o `"never"`.

---

#### 35. Cambiar Preferencias (`PATCH /api/v1/users/me/preferences`)
Solo cambia los campos enviados y devuelve todas las preferencias, con la misma forma que el endpoint 34. Un cuerpo `{}` las devuelve sin cambios.

```bash
curl -s -X PATCH http://localhost:8080/api/v1/users/me/preferences \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{ "recommendation_frequency": "every_3_days" }'
```

**Respuesta (`200 OK`):** `{ "recommendation_frequency": "every_3_days" }`

**Errores:**
- `400 Bad Request`: un valor fuera de la lista, `null`, algo que no es texto o un campo desconocido. Para volver al valor por defecto se envía `"weekly"`.
- `401 Unauthorized`: sin token.

---

#### 36. Vincular Spotify (`GET /api/v1/spotify/link`)
Inicia la vinculación de la cuenta de Spotify del usuario (SPOT-01, Authorization Code con PKCE). Devuelve la URL de consentimiento de Spotify; el frontend navega a ella (no con `fetch`). Cada URL vale 10 minutos y una sola vez; como mucho hay 5 pendientes por usuario (pedir una más descarta la más antigua). Si ya hay una cuenta vinculada, completar el flujo la reemplaza.

```bash
curl -s http://localhost:8080/api/v1/spotify/link \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`):**
```json
{ "authorize_url": "https://accounts.spotify.com/authorize?client_id=…&response_type=code&redirect_uri=…&scope=streaming+user-read-email+user-read-private+user-modify-playback-state+user-read-playback-state&state=…&code_challenge_method=S256&code_challenge=…&show_dialog=true" }
```

**Errores:** `401` sin token · `503` si la vinculación no está configurada en el servidor.

---

#### 37. Callback de Spotify (`GET /api/v1/spotify/callback`)
Pública: la abre el navegador cuando Spotify redirige tras el consentimiento, sin `Authorization`. El usuario se identifica por el `state`. Siempre responde `302` a `{FRONTEND_URL}/configuracion` con el resultado:

| Resultado | Redirección |
| --- | --- |
| Vinculada | `?spotify=linked` |
| El usuario canceló en Spotify | `?spotify=error&reason=denied` |
| `state` desconocido, usado o vencido (más de 10 min) | `?spotify=error&reason=expired` |
| La cuenta de Spotify ya está vinculada a otro usuario | `?spotify=error&reason=already_linked` |
| La cuenta no está en *User Management* de la app (Development Mode) | `?spotify=error&reason=not_allowed` |
| Spotify no concedió todos los permisos que se piden (SPOT-02) | `?spotify=error&reason=failed` |
| Cualquier otro fallo (o vinculación sin configurar) | `?spotify=error&reason=failed` |

Las cuentas Free **sí** se vinculan: el backend no puede distinguirlas (Spotify no informa el producto en Development Mode). El reproductor las detecta con el evento `account_error` del SDK.

---

#### 38. Token de Spotify (`GET /api/v1/spotify/token`)
Devuelve un access token del usuario para el Web Playback SDK (`getOAuthToken`). El servidor lo renueva si le quedan menos de 5 minutos, así que `expires_in` suele ser de entre 5 y 60 minutos. Límite: 30 peticiones por minuto por usuario.

```bash
curl -s http://localhost:8080/api/v1/spotify/token \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

**Respuesta (`200 OK`, `Cache-Control: no-store`):**
```json
{ "access_token": "BQD…", "expires_in": 3412 }
```

**Errores:**
- `401` sin token.
- `404`: no hay cuenta vinculada. También si el usuario quitó el acceso desde su cuenta de Spotify, o si la vinculación se hizo antes de que el backend pidiera un permiso que ahora exige (p. ej. `user-read-email`, SPOT-02): en los dos casos la vinculación se borra y hay que vincular de nuevo.
- `429` con `Retry-After`: más de 30 peticiones por minuto.
- `503` con `Retry-After`: Spotify no responde (si el token actual aún dura más de 30 s se entrega ese en lugar del error), o la vinculación no está configurada.

---

#### 39. Desvincular Spotify (`DELETE /api/v1/spotify/link`)
Borra la vinculación y los tokens guardados. Responde `204 No Content` también si no había cuenta vinculada. Spotify no tiene un endpoint para revocar tokens: para retirar el permiso del todo, el usuario lo quita en [spotify.com/account/apps](https://www.spotify.com/account/apps/).

**Errores:** `401` sin token · `503` si la vinculación no está configurada.

---

#### 40. Eliminar la Cuenta (`DELETE /api/v1/users/me`)
Elimina la cuenta del usuario autenticado de forma **inmediata y definitiva** (USER-05), tras confirmar su contraseña. En una sola transacción:
- borra al usuario y todo lo suyo: reseñas (con los comentarios, Me gusta y guardados que otras personas les pusieron), calificaciones, comentarios, Me gusta, guardados, seguimientos en los dos sentidos, preferencias, consentimientos y sugerencias;
- en las reseñas de otras personas, sus comentarios se tratan como en `DELETE /comments/{id}`: un raíz suyo con respuestas de otras personas queda como comentario eliminado, con `author: null` (endpoint 27), y el resto se borra;
- recalcula los promedios de canciones, álbumes y artistas y los contadores de las reseñas afectadas;
- **cierra todas sus sesiones** (refresh tokens y access tokens, en todos los dispositivos) y borra su vínculo con Spotify;
- quita de la cola los correos pendientes a su dirección y encola el aviso "Tu cuenta de JunkBox fue eliminada". Si tenía Spotify vinculado, el aviso explica cómo quitar el acceso en [spotify.com/account/apps](https://www.spotify.com/account/apps/), porque Spotify no permite revocarlo.

El correo y el username quedan libres para un registro nuevo.

**Cuerpo de la petición (JSON):**
- `password` (string, obligatorio): contraseña actual.

```bash
curl -i -X DELETE http://localhost:8080/api/v1/users/me \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{ "password": "Password123!" }'
```

**Respuesta:** `204 No Content`, sin cuerpo. El cliente debe descartar sus tokens: cualquier petición con ellos responde `401`.

**Errores:**
- `400 Bad Request`: falta `password` o el cuerpo no es válido.
- `401 Unauthorized`: sin token, con un token inválido o de una cuenta ya eliminada.
- `403 Forbidden`: `{ "error": "contraseña incorrecta" }`. Es `403` y no `401` para que el cliente no lo confunda con una sesión caducada. Cuenta como intento fallido.
- `429 Too Many Requests`: 5 contraseñas incorrectas en la última hora. El contador es el mismo que el del cambio de contraseña (endpoint 33). Mientras dure, ni la correcta pasa. Incluye `Retry-After`.

#### 41. Subir la Foto de Perfil (`POST /api/v1/users/me/avatar`)
Sube una foto desde el dispositivo y la pone como foto de perfil (USER-06). El servidor la procesa y la guarda:
- **Validación:** el tipo se comprueba por el contenido (JPEG, PNG o WebP), no por la extensión ni por el `Content-Type` de la parte.
- **Orientación:** aplica la orientación EXIF de las fotos de celular.
- **Recorte y tamaño:** recorta un cuadrado (el pedido o, si no, el central) y lo reduce a 512×512. Una imagen más chica no se agranda.
- **Formato:** la guarda en JPEG (calidad 85), o en PNG si tiene transparencia. Los metadatos, incluida la ubicación GPS, no se conservan.

Cada subida reemplaza a la anterior, que se borra, y recibe una URL nueva: `{PUBLIC_BASE_URL}/api/v1/avatars/{id}.jpg` (o `.png`).

**Cuerpo de la petición (`multipart/form-data`):**
- `file` (obligatorio): la imagen, de hasta 5 MB.
- `x`, `y`, `size` (opcionales, enteros): recorte cuadrado en píxeles de la imagen **tal como la muestra el navegador** (con la orientación aplicada), p. ej. el `croppedAreaPixels` de un editor con relación 1:1.
  - Solo cuentan si llegan los tres.
  - Si el recorte se sale de la imagen, se ajusta a sus bordes sin avisar.
  - Con `size` de 0 o menos, se usa el cuadrado central.

```bash
curl -s -X POST http://localhost:8080/api/v1/users/me/avatar \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -F "file=@foto.jpg" -F x=120 -F y=40 -F size=900
```

**Respuesta (`200 OK`):** el mismo `UserProfile` que `GET /auth/me`, con el `avatar_url` nuevo.
```json
{
  "id": "b1000000-0000-0000-0000-000000000001",
  "username": "cesar_beltran",
  "avatar_url": "https://junkbox-api.onrender.com/api/v1/avatars/c46edfa5-9ec1-4951-8490-0c3141712bd4.jpg",
  "…": "…"
}
```

**Errores:**
- `400`:
  - `"formato de imagen no admitido; usa JPEG, PNG o WebP"` (incluye HEIC, GIF, SVG, WebP animado y archivos dañados).
  - `"la imagen es demasiado grande"` (más de 40 megapíxeles o de 10 000 px por lado).
  - `"falta la imagen en el campo file (multipart/form-data)"`.
  - `"x, y y size deben ser números enteros"`.
- `401` sin token.
- `413 "la imagen no puede superar 5 MB"`.
- `429`: 5 subidas seguidas, que se recuperan a razón de 10 por hora. Incluye `Retry-After`.
- `503`: falta `PUBLIC_BASE_URL`.

**Servir la foto (`GET /api/v1/avatars/{id}.jpg|png`):** es pública (sin token) y responde con `Cache-Control: public, max-age=31536000, immutable`, porque cada subida tiene una URL distinta. Responde `404` si la foto se reemplazó, se quitó o la extensión no coincide.

#### 42. Vista Previa de 30 s (`GET /api/v1/music/tracks/{id}/preview`)
Redirige al MP3 de 30 s de la canción en Deezer (PLAY-01). Es para quien no vinculó Spotify o no tiene Premium: el reproductor lo pone en un `<audio>` del navegador.

- **`preview_url`:** todas las canciones (búsqueda, discografía, pistas de un álbum, `/home`, `target.summary` y el detalle) traen `preview_url: string | null`, que es esta ruta: `{PUBLIC_BASE_URL}/api/v1/music/tracks/{id}/preview`. Es `null` si la canción no tiene ISRC o ya se sabe que Deezer no la tiene. Los listados no consultan Deezer: una canción con ISRC que nunca se ha reproducido sale con enlace.
- **Enlace estable:** el MP3 de Deezer lleva una firma que caduca en unos 15 minutos; esta ruta no caduca. El backend guarda el enlace firmado y lo renueva al caducar.
- **Sin token:** `<audio src>` no envía `Authorization`. Tiene un límite por IP (`PREVIEW_IP_LIMIT`, 60 por minuto por defecto).
- **Canciones del CSV:** la mayoría aún no tiene ISRC. Lo reciben al enlazarse con Spotify, cosa que la búsqueda, el detalle y `/home` ya hacen; desde ahí la canción sale con `preview_url`.
- Acepta el id local o el ID de Spotify, y también `HEAD`.

```bash
curl -I http://localhost:8080/api/v1/music/tracks/612504/preview
```

**Respuesta (`302 Found`):**
```
Location: https://cdnt-preview.dzcdn.net/api/1/1/c/a/1/0/ca19f338….mp3?hdnea=exp=…
Cache-Control: no-store
```

**Errores** (JSON estándar):
- `400 "id debe ser un entero positivo o un ID de Spotify"`.
- `404 "esta canción no tiene vista previa"`: sin ISRC o Deezer no la tiene. Después de un `404` así, esa canción sale con `preview_url: null`.
- `404 "no encontrado"`: la canción no existe.
- `429`: superó el límite por IP. Incluye `Retry-After`.
- `503 "la vista previa no está disponible; vuelve a intentarlo en unos segundos"`: Deezer no respondió. Incluye `Retry-After`. No se guarda nada; el siguiente intento vuelve a consultar.

`<audio>` solo dispara `error`, sin el código. Para distinguir "no disponible" de "inténtalo después", el frontend puede hacer antes `fetch(preview_url, { method: "HEAD", redirect: "manual" })`: una respuesta `opaqueredirect` significa que hay vista previa; `404` y `503` llegan con su código.

---

### Formato Estándar de Errores

Todas las respuestas con error devuelven formato JSON uniforme:

```json
{
  "error": "descripción legible del error"
}
```

- `400 Bad Request`: parámetros faltantes, JSON malformado (incluidos campos desconocidos) o campos con formato inválido (p. ej. `type` distinto de `track`/`artist`/`album`, `target_type` distinto de `song`/`album`/`artist`, `limit` fuera de 1–50, un `{id}` o `target_id` que no es ni un ID local ni un ID de Spotify, `score` fuera de 0.5–5.0 o que no es múltiplo de 0.5, `content` de reseña fuera de 5–5000 caracteres, o `display_name` vacío o `null`).
- `401 Unauthorized`: Token ausente, firma expirada, token en denylist, refresh token ya utilizado, contraseña incorrecta al pedir un cambio de correo, contraseña actual incorrecta al cambiarla (`"la contraseña actual es incorrecta"`, que no indica sesión expirada), o token de correo (recuperación, verificación o cambio de correo) inválido, usado o expirado.
- `403 Forbidden`: intento de editar o borrar una calificación, reseña o comentario de otro usuario, o contraseña incorrecta al eliminar la cuenta (`"contraseña incorrecta"`, endpoint 40).
- `404 Not Found`: canción, artista, álbum, calificación o reseña no encontrada (incluye un `target_id` de Spotify que no está en el catálogo local y `GET /ratings/my` sin voto).
- `409 Conflict`: `username` o `email` ya registrado (en el registro, al editar el perfil o al cambiar el correo), o segunda reseña del mismo usuario sobre el mismo objetivo (con `review_id`, endpoint 18).
- `429 Too Many Requests`: demasiados inicios de sesión fallidos (endpoint 3), cambio de username antes de `USERNAME_CHANGE_COOLDOWN`, más de 3 cambios de correo por hora, 5 contraseñas actuales incorrectas en una hora al cambiarla o al eliminar la cuenta, o demasiadas fotos de perfil subidas (endpoint 41). Incluye la cabecera `Retry-After` (segundos).
- `413 Payload Too Large`: foto de perfil de más de 5 MB (endpoint 41).
- `500 Internal Server Error`: fallo de conexión con la base de datos u otro error interno.
- `502 Bad Gateway`: no hay resultados locales y Spotify falló (`servicio de música no disponible`).

Para una guía de verificación completa paso a paso con scripts automatizados de prueba, consulta [`implementacion.md`](implementacion.md#7-guía-de-verificación-y-pruebas-con-curl).
