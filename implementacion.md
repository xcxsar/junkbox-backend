# Guía de Implementación del Backend de Junkbox

Este documento establece la especificación técnica, diseño de arquitectura y guía paso a paso para la implementación de las **Fases 1 a 5** del backend de **Junkbox** en **Go**.

---

## Tabla de Contenidos

- [1. Resumen y Contexto del Proyecto](#1-resumen-y-contexto-del-proyecto)
- [2. Fase 1: Infraestructura de Datos, Goose, SQLC y Make](#2-fase-1-infraestructura-de-datos-goose-sqlc-y-make)
  - [2.1 Análisis Técnico: Reproducibilidad del Volumen Docker vs. Ingesta CSV](#21-análisis-técnico-reproducibilidad-del-volumen-docker-vs-ingesta-csv)
  - [2.2 Transición Segura del Contenedor Docker y Preservación de Datos](#22-transición-segura-del-contenedor-docker-y-preservación-de-datos)
  - [2.3 Archivo `db/docker-compose.yml`](#23-archivo-dbdocker-composeyml)
  - [2.4 Configuración de Entorno: `.env.template` y `.env`](#24-configuración-de-entorno-envtemplate-y-env)
  - [2.5 Automatización con `Makefile` (con Salvaguarda en `db-reset`)](#25-automatización-con-makefile-con-salvaguarda-en-db-reset)
  - [2.6 Migración Inicial de Goose: `init_song_metadata`](#26-migración-inicial-de-goose-init_song_metadata)
  - [2.7 Configuración del Compilador SQLC: `sqlc.yaml`](#27-configuración-del-compilador-sqlc-sqlcyaml)
  - [2.8 Especificación del Pipeline de Ingesta desde CSV](#28-especificación-del-pipeline-de-ingesta-desde-csv)
- [3. Fase 2: Usuarios, Autenticación (Sin Roles) y Seeding](#3-fase-2-usuarios-autenticación-sin-roles-y-seeding)
  - [3.1 Migración de Esquema de Usuarios: `create_users_table`](#31-migración-de-esquema-de-usuarios-create_users_table)
  - [3.2 Migración de Sesiones y Revocaciones: `create_tokens_and_revocations`](#32-migración-de-sesiones-y-revocaciones-create_tokens_and_revocations)
  - [3.3 Consultas SQL para SQLC (`db/queries/`)](#33-consultas-sql-para-sqlc-dbqueries)
  - [3.4 Poblado de Datos de Prueba (Seeding) y Truncate](#34-poblado-de-datos-de-prueba-seeding-y-truncate)
  - [3.5 Arquitectura de Código en Go (Clean Architecture / Puertos y Adaptadores)](#35-arquitectura-de-código-en-go-clean-architecture--puertos-y-adaptadores)
    - [3.5.1 Dominio y Casos de Uso (`internal/core/services/auth_service.go`)](#351-dominio-y-casos-de-uso-internalcoreservicesauth_servicego)
    - [3.5.2 Adaptadores Secundarios de Seguridad (`internal/adapters/secondary/security/`)](#352-adaptadores-secundarios-de-seguridad-internaladapterssecondarysecurity)
    - [3.5.3 Adaptadores Primarios HTTP Chi (`internal/adapters/primary/http/`)](#353-adaptadores-primarios-http-chi-internaladaptersprimaryhttp)
    - [3.5.4 Pruebas Unitarias (`make test`)](#354-pruebas-unitarias-make-test)
- [4. Fase 3: Integración de la API de Spotify, Catálogo y Worker de Embeddings](#4-fase-3-integración-de-la-api-de-spotify-catálogo-y-worker-de-embeddings)
  - [4.1 Arquitectura del Flujo de Búsqueda y Fallback (Cache-Through)](#41-arquitectura-del-flujo-de-búsqueda-y-fallback-cache-through)
  - [4.2 Esquema Relacional del Catálogo Musical](#42-esquema-relacional-del-catálogo-musical)
  - [4.3 Consultas SQL para SQLC (`db/queries/catalog.sql`)](#43-consultas-sql-para-sqlc-dbqueriescatalogsql)
  - [4.4 Cliente de Spotify e Importación Transaccional](#44-cliente-de-spotify-e-importación-transaccional)
  - [4.5 Worker de Embeddings con FreqBlog](#45-worker-de-embeddings-con-freqblog)
  - [4.6 Núcleo: `MusicService`](#46-núcleo-musicservice)
  - [4.7 Adaptadores HTTP Chi: Endpoints de Música Protegidos con JWT](#47-adaptadores-http-chi-endpoints-de-música-protegidos-con-jwt)
  - [4.8 Imágenes en la Búsqueda: Enriquecimiento con Spotify](#48-imágenes-en-la-búsqueda-enriquecimiento-con-spotify)
- [5. AUTH-02: Recuperación de Contraseña y Verificación de Correo](#5-auth-02-recuperación-de-contraseña-y-verificación-de-correo)
  - [5.1 Contrato HTTP](#51-contrato-http)
  - [5.2 Esquema: `create_user_email_tokens_and_outbox`](#52-esquema-create_user_email_tokens_and_outbox)
  - [5.3 Flujos](#53-flujos)
  - [5.4 Envío de Correos: Outbox, SMTP, Mailpit y Resend](#54-envío-de-correos-outbox-smtp-mailpit-y-resend)
  - [5.5 Decisiones](#55-decisiones)
- [6. Fase 4: Módulo de Calificaciones y Reseñas (WBS 1.3.3 y 1.3.4)](#6-fase-4-módulo-de-calificaciones-y-reseñas-wbs-133-y-134)
  - [6.1 Arquitectura del Módulo y Modelo Relacional](#61-arquitectura-del-módulo-y-modelo-relacional)
  - [6.2 Migración de Base de Datos: `create_ratings_and_reviews`](#62-migración-de-base-de-datos-create_ratings_and_reviews)
  - [6.3 Consultas SQL para SQLC (`db/queries/ratings.sql` y `db/queries/reviews.sql`)](#63-consultas-sql-para-sqlc-dbqueriesratingssql-y-dbqueriesreviewssql)
  - [6.4 Lógica de Negocio y Casos de Uso (`RatingService` y `ReviewService`)](#64-lógica-de-negocio-y-casos-de-uso-ratingservice-y-reviewservice)
  - [6.5 Adaptadores HTTP Chi: Endpoints de Calificaciones y Reseñas](#65-adaptadores-http-chi-endpoints-de-calificaciones-y-reseñas)
- [7. Guía de Verificación y Pruebas con cURL](#7-guía-de-verificación-y-pruebas-con-curl)
- [8. Fase 5: Multi-réplica en Kubernetes (revertida)](#8-fase-5-multi-réplica-en-kubernetes-revertida)
- [9. HOME-01: Recomendaciones del Feed de Inicio](#9-home-01-recomendaciones-del-feed-de-inicio)
  - [9.1 Origen: el Motor de `../recommendation-engine`](#91-origen-el-motor-de-recommendation-engine)
  - [9.2 Flujo de `GET /api/v1/home`](#92-flujo-de-get-apiv1home)
  - [9.3 Consultas SQL (`db/queries/recommendations.sql`)](#93-consultas-sql-dbqueriesrecommendationssql)
  - [9.4 IVFFlat con Filtro de Género: `iterative_scan`](#94-ivfflat-con-filtro-de-género-iterative_scan)
  - [9.5 Código](#95-código)
  - [9.6 Decisiones](#96-decisiones)
  - [9.7 Verificación](#97-verificación)
- [10. Fase 6: Módulo Social y Feeds de Reseñas (HOME-04)](#10-fase-6-módulo-social-y-feeds-de-reseñas-home-04)
  - [10.1 Esquema: `create_social`](#101-esquema-create_social)
  - [10.2 Feeds: Día Local, Popularidad y Cursor](#102-feeds-día-local-popularidad-y-cursor)
  - [10.3 Seguidores y Me Gusta](#103-seguidores-y-me-gusta)
  - [10.4 Comentarios en Hilos](#104-comentarios-en-hilos)
  - [10.5 Código](#105-código)
  - [10.6 Decisiones](#106-decisiones)
  - [10.7 Verificación](#107-verificación)
- [11. HOME-05: Sugerencias de Usuarios](#11-home-05-sugerencias-de-usuarios)
  - [11.1 Señales y Orden](#111-señales-y-orden)
  - [11.2 Cálculo por Lotes](#112-cálculo-por-lotes)
  - [11.3 Lectura](#113-lectura)
  - [11.4 Código](#114-código)
  - [11.5 Decisiones](#115-decisiones)
  - [11.6 Verificación](#116-verificación)
- [12. SEARCH-03: Calificación en los Listados](#12-search-03-calificación-en-los-listados)
  - [12.1 Origen de los Datos](#121-origen-de-los-datos)
  - [12.2 Dónde Aparece](#122-dónde-aparece)
  - [12.3 Verificación](#123-verificación)
- [13. SEARCH-04: Búsqueda de Usuarios](#13-search-04-búsqueda-de-usuarios)
  - [13.1 Esquema: `users_search`](#131-esquema-users_search)
  - [13.2 Consulta `SearchUsers` (`db/queries/social.sql`)](#132-consulta-searchusers-dbqueriessocialsql)
  - [13.3 Código](#133-código)
  - [13.4 Verificación](#134-verificación)
- [14. USER-01: Editar el Perfil](#14-user-01-editar-el-perfil)
  - [14.1 Esquema: `user_profile_edit`](#141-esquema-user_profile_edit)
  - [14.2 Edición del Perfil (`PATCH /users/me`)](#142-edición-del-perfil-patch-usersme)
  - [14.3 Cambio de Correo](#143-cambio-de-correo)
  - [14.4 Nombre Visible Obligatorio](#144-nombre-visible-obligatorio)
  - [14.5 Código](#145-código)
  - [14.6 Decisiones](#146-decisiones)
  - [14.7 Verificación](#147-verificación)
- [15. USER-02: Cambiar la Contraseña con Sesión Iniciada](#15-user-02-cambiar-la-contraseña-con-sesión-iniciada)
  - [15.1 Esquema: `password_attempts`](#151-esquema-password_attempts)
  - [15.2 Flujo](#152-flujo)
  - [15.3 El Token Reemitido y el Corte Global](#153-el-token-reemitido-y-el-corte-global)
  - [15.4 Código](#154-código)
  - [15.5 Decisiones](#155-decisiones)
  - [15.6 Verificación](#156-verificación)
- [16. USER-03: Avatar por Defecto](#16-user-03-avatar-por-defecto)
- [17. PREF-01: Preferencias del Usuario](#17-pref-01-preferencias-del-usuario)

---

## 1. Resumen y Contexto del Proyecto

**Junkbox** es una plataforma orientada a la crítica musical, calificaciones en escala de 1 a 5 estrellas, perfiles sociales entre usuarios y entrega de recomendaciones personalizadas basadas en similitud vectorial con `pgvector` y la API de Spotify.

El backend sigue el patrón arquitectónico hexagonal probado en `t-box-backend`, adaptado a los requerimientos funcionales del WBS de Junkbox:

- Eliminación total del modelo de control de acceso basado en roles empresariales (**RBAC**) de flotas (`roles`, `permissions`, `fleets`).
- Modelo de usuario social con nombre visible, handle (@username) único y avatar.
- Flujo de autenticación completo con registro público (`/register`), inicio de sesión (`/login`), rotación segura de tokens (`/refresh`), revocación en denylist (`/logout`) y consulta de perfil (`/me`).
- Inclusión del catálogo base musical en la tabla `song_metadata` sobre la base de datos `junkbox_db`.

---

## 2. Fase 1: Infraestructura de Datos, Goose, SQLC y Make

### 2.1 Análisis Técnico: Reproducibilidad del Volumen Docker vs. Ingesta CSV

El usuario planteó una decisión arquitectónica clave: **No marcar el volumen como `external: true` en Docker Compose**, prefiriendo complementar la infraestructura con un script de migración e ingesta desde el archivo CSV de Spotify (con normalización y vectorización).

#### Justificación y Análisis de la Decisión:

1. **Portabilidad entre Entornos (Clonado Limpio):** Si un volumen se marca como `external: true`, cualquier colaborador del equipo o pipeline de CI/CD que clone el repositorio y ejecute `docker compose up` experimentará un error inmediato (`volume postgres-junkbox-data not found`), exigiendo crear volúmenes manualmente. Al declararlo como volumen gestionado estándar con nombre fijo (`name: postgres-junkbox-data`), Docker Compose lo reutiliza si ya existe en la máquina, o lo crea de manera transparente si el entorno es nuevo.
2. **Determinismo e Idempotencia:** Un volumen binario de base de datos es una "caja negra" sujeta a incompatibilidades de versiones de PostgreSQL y no puede versionarse en Git. Disponer de un pipeline de ingesta estructurado que procese el CSV crudo garantiza que el catálogo de 1.16M de canciones pueda reconstruirse en cualquier momento y en cualquier servidor de producción.
3. **Manejo en la Máquina Actual:** Para la máquina donde ya existe el volumen `postgres-junkbox-data` con datos cargados, declarar el volumen en Docker Compose con su nombre nativo garantiza que **no se pierda ni un solo registro**, mientras que el script de ingesta queda como herramienta estándar de inicialización para nuevos desarrolladores.

---

### 2.2 Transición Segura del Contenedor Docker y Preservación de Datos

El contenedor manual existente `postgres-junkbox` debe removerse y ceder su lugar al servicio orquestado por Docker Compose sin destruir el volumen `postgres-junkbox-data`.

#### Paso 1: Renombrar la Base de Datos Existente (de `spotify_rec` a `junkbox_db`)

Si el contenedor manual `postgres-junkbox` está encendido:

```bash
# Conectar a la base de datos de mantenimiento (postgres) y renombrar
docker exec -i postgres-junkbox psql -U postgres -d postgres -c "ALTER DATABASE spotify_rec RENAME TO junkbox_db;"
```

Renombrar la tabla `songs` a `song_metadata` **junto con su clave primaria, secuencia e índices**. Renombrar solo la tabla dejaría los índices como `idx_songs_*`, y la migración inicial (que usa `CREATE INDEX IF NOT EXISTS idx_song_metadata_*`) crearía índices duplicados sobre 1.16M filas:

```bash
docker exec -i postgres-junkbox psql -U postgres -d junkbox_db -v ON_ERROR_STOP=1 -1 -c "
ALTER TABLE songs RENAME TO song_metadata;
ALTER INDEX songs_pkey RENAME TO song_metadata_pkey;
ALTER SEQUENCE songs_id_seq RENAME TO song_metadata_id_seq;
ALTER INDEX idx_songs_track_id RENAME TO idx_song_metadata_track_id;
ALTER INDEX idx_songs_artist_name RENAME TO idx_song_metadata_artist_name;
ALTER INDEX idx_songs_genre RENAME TO idx_song_metadata_genre;
ALTER INDEX idx_songs_embedding_ivfflat RENAME TO idx_song_metadata_embedding_ivfflat;"
```

> **Credenciales del volumen existente:** el contenedor original se creó con `POSTGRES_USER=postgres` y `POSTGRES_PASSWORD=postgres`. Como el volumen ya está inicializado, Postgres ignora esas variables en arranques posteriores, así que el `.env` de esta máquina debe usar `postgres` como contraseña (ver §2.4).

#### Paso 2: Detener y Eliminar ÚNICAMENTE el Contenedor (Sin tocar el volumen)

```bash
# Detiene el contenedor
docker stop postgres-junkbox

# Elimina el contenedor manual (NUNCA usar el flag -v)
docker rm postgres-junkbox
```

> **Verificación de Seguridad:** Ejecuta `docker volume ls | grep postgres-junkbox-data`. El volumen debe permanecer intacto.

> **Aviso esperado de Compose:** al ejecutar `make db-up` sobre este volumen, Docker Compose muestra `volume "postgres-junkbox-data" already exists but was not created by Docker Compose`. Es inofensivo: Compose reutiliza el volumen tal cual. No se marca como `external: true` por las razones de §2.1.

---

### 2.3 Archivo `db/docker-compose.yml`

Ubicación: `db/docker-compose.yml`

```yaml
name: junkbox-backend

services:
  postgres:
    image: pgvector/pgvector:pg16
    container_name: postgres-junkbox
    restart: unless-stopped
    env_file:
      - ../.env
    ports:
      - "${POSTGRES_PORT:-5432}:5432"
    volumes:
      - postgres-junkbox-data:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U $$POSTGRES_USER -d $$POSTGRES_DB"]
      interval: 5s
      timeout: 5s
      retries: 5
      start_period: 20s

  # Servidor SMTP falso para desarrollo: atrapa los correos (no salen a
  # Internet) y los muestra en http://localhost:8025.
  mailpit:
    image: axllent/mailpit:v1.32.0
    container_name: mailpit-junkbox
    restart: unless-stopped
    ports:
      - "127.0.0.1:${MAILPIT_SMTP_PORT:-1025}:1025"
      - "127.0.0.1:${MAILPIT_UI_PORT:-8025}:8025"

volumes:
  postgres-junkbox-data:
    name: postgres-junkbox-data
```

---

### 2.4 Configuración de Entorno: `.env.template` y `.env`

Ubicación: `.env.template`

```bash
# Configuración del Motor PostgreSQL
# Nota: si el volumen postgres-junkbox-data ya está inicializado, POSTGRES_USER y
# POSTGRES_PASSWORD deben coincidir con los originales (Postgres los ignora tras el primer arranque).
POSTGRES_DB="junkbox_db"
POSTGRES_USER="postgres"
POSTGRES_PASSWORD="junkbox_secure_dev_password"
POSTGRES_PORT=5432

# Cadena de conexión para Goose y la aplicación Go
DATABASE_URL="postgres://postgres:junkbox_secure_dev_password@localhost:5432/junkbox_db?sslmode=disable"

# Secreto HMAC-SHA256 para firmar Access Tokens JWT (mínimo 32 caracteres)
# Generar con: openssl rand -hex 32
JWT_SECRET="generate_a_secure_32_byte_hex_secret_here"

# Duración de tokens
ACCESS_TOKEN_TTL="15m"
REFRESH_TOKEN_TTL="168h" # 7 días

# Dirección de escucha del servidor HTTP
HTTP_ADDR=":8080"

# Spotify Web API (flujo Client Credentials). Opcional: sin credenciales la
# búsqueda solo consulta el catálogo local.
SPOTIFY_CLIENT_ID=""
SPOTIFY_CLIENT_SECRET=""

# FreqBlog (audio features que reemplazan al /v1/audio-features de Spotify).
# Opcional: sin clave, las canciones importadas quedan con pending_embedding.
FREQBLOG_API_KEY=""

# Puntaje mínimo (strict_word_similarity, 0 a 1) del mejor resultado local para
# no consultar Spotify. Con 0.8, a una consulta de tres palabras no le puede
# faltar ninguna en el resultado local.
SEARCH_FALLBACK_THRESHOLD=0.8

# Tiempo máximo que la búsqueda espera a Spotify para completar imágenes de
# artistas y portadas que faltan; lo que no alcanza lo completa un worker.
SEARCH_ENRICH_BUDGET="2s"

# Orígenes del frontend permitidos por CORS (separados por coma, sin "/" final).
CORS_ALLOWED_ORIGINS="http://localhost:5173"

# Versión vigente de los Términos de Servicio y la Política de Privacidad. Se
# guarda en user_consents en cada registro; actualizarla al publicar nuevos.
TERMS_VERSION="2026-11-12"

# Zona IANA con la que el feed "Para ti" (GET /api/v1/feed?tab=popular) agrupa
# las reseñas por día cuando el cliente no envía ?tz=.
FEED_DEFAULT_TIMEZONE="America/Mazatlan"

# Cada cuánto se recalculan las sugerencias de usuarios (GET /api/v1/users/suggestions).
# También se puede forzar con `make suggestions-refresh`.
SUGGESTIONS_REFRESH_INTERVAL="1h"

# Tiempo mínimo entre dos cambios de username (PATCH /api/v1/users/me).
# 720h = 30 días; "0" desactiva el límite. El primer cambio siempre se permite.
USERNAME_CHANGE_COOLDOWN="720h"

# Correos de cuenta (recuperación de contraseña y verificación de email).
# Origen del frontend al que apuntan los enlaces (default: primer origen de CORS).
FRONTEND_URL="http://localhost:5173"
PASSWORD_RESET_TTL="30m"
EMAIL_VERIFICATION_TTL="24h"

# MAIL_DRIVER: "log" escribe los correos en la consola; "smtp" los envía.
# Desarrollo con Mailpit (make db-up; bandeja en http://localhost:8025):
MAIL_DRIVER="smtp"
MAIL_FROM="JunkBox <no-reply@junkbox.local>"
SMTP_HOST="localhost"
SMTP_PORT=1025
SMTP_USERNAME=""
SMTP_PASSWORD=""
SMTP_TLS="none"

# Producción con Resend (dominio verificado en resend.com/domains):
# MAIL_FROM="JunkBox <no-reply@tu-dominio>"
# SMTP_HOST="smtp.resend.com"
# SMTP_PORT=587
# SMTP_USERNAME="resend"
# SMTP_PASSWORD="re_tu_api_key"
# SMTP_TLS="starttls"
```

`.env` se obtiene copiando la plantilla. En un entorno limpio basta con cambiar la contraseña y `JWT_SECRET` (las variables de Spotify y FreqBlog son opcionales; ver §4.7); en la máquina con el volumen preexistente `POSTGRES_PASSWORD` y `DATABASE_URL` deben usar la contraseña original (`postgres`).

`.env` y `dataset.csv` (~175 MB, por encima del límite de 100 MB de GitHub) están listados en `.gitignore`; el CSV se distribuye por separado.

---

### 2.5 Automatización con `Makefile` (con Salvaguarda en `db-reset`)

Ubicación: `Makefile`

Se introduce una confirmación obligatoria en `db-reset` para evitar la pérdida no deseada del catálogo musical indexado, y el target `ingest-songs` para cargar el catálogo desde el CSV (§2.8). El listado refleja el estado actual: `backfill-artists` y `DATASET ?= data/spotify_data.csv` se agregaron en la Fase 3 (§4.2).

```makefile
.PHONY: db-up db-down db-ps db-logs db-reset db-shell migrate-up migrate-down migrate-status migrate-create seed-create seed-up seed-down ingest-songs backfill-artists sqlc build vet test run-server

DB_COMPOSE := docker compose -f db/docker-compose.yml --env-file .env
GOOSE_CMD := set -a; . ./.env; set +a; goose -dir db/migrations postgres "$$DATABASE_URL"

SEED_DIR := db/seed
TRUNCATE_SQL := db/scripts/truncate_all.sql
INGEST_SQL := db/scripts/ingest_songs.sql
BACKFILL_SQL := db/scripts/backfill_artists.sql
DATASET ?= data/spotify_data.csv
PSQL_CMD := set -a; . ./.env; set +a; $(DB_COMPOSE) exec -T postgres psql -v ON_ERROR_STOP=1 --single-transaction -U "$$POSTGRES_USER" -d "$$POSTGRES_DB"

db-up:
	@$(DB_COMPOSE) up -d --wait

db-down:
	@$(DB_COMPOSE) down

db-ps:
	@$(DB_COMPOSE) ps

db-logs:
	@$(DB_COMPOSE) logs -f --tail=50

# db-reset exige confirmación interactiva para evitar borrar por accidente el dataset de canciones
db-reset:
	@printf "⚠️  PELIGRO: Esto destruirá el contenedor Y EL VOLUMEN con todo el dataset de canciones. ¿Estás absolutamente seguro? [y/N] "; \
	read ans; \
	case "$$ans" in [yY]|[yY][eE][sS]) ;; *) echo "Operación cancelada."; exit 1 ;; esac; \
	$(DB_COMPOSE) down -v
	@$(DB_COMPOSE) up -d --wait

db-shell:
	@set -a; . ./.env; set +a; $(DB_COMPOSE) exec postgres psql -U "$$POSTGRES_USER" -d "$$POSTGRES_DB"

migrate-up:
	@$(GOOSE_CMD) up

migrate-down:
	@$(GOOSE_CMD) down

migrate-status:
	@$(GOOSE_CMD) status

migrate-create:
	@if [ -z "$(name)" ]; then echo "Uso: make migrate-create name=nombre_de_migracion"; exit 1; fi
	@goose -dir db/migrations postgres "placeholder" create $(name) sql

seed-create:
	@if [ -z "$(name)" ]; then echo "Uso: make seed-create name=nombre"; exit 1; fi
	@f="$(SEED_DIR)/$$(date +%Y%m%d%H%M%S)_$(name).sql"; \
	{ \
		echo "-- Seed: $(name)"; \
		echo "-- Aplicado por 'make seed-up' en orden alfabético (LC_ALL=C)."; \
		echo "-- Recomendado: usar ON CONFLICT para idempotencia."; \
		echo ""; \
	} > "$$f"; \
	echo "Creado $$f"

seed-up:
	@files=$$(ls -1 $(SEED_DIR)/*.sql 2>/dev/null | LC_ALL=C sort); \
	if [ -z "$$files" ]; then echo "No hay archivos de seed en $(SEED_DIR)."; exit 0; fi; \
	for f in $$files; do \
		echo "==> $$f"; \
		$(PSQL_CMD) < "$$f" || exit 1; \
	done
	@echo "Seeds aplicados correctamente."

seed-down:
	@printf "Esto vaciará las tablas de datos (conservando el historial de migraciones). ¿Continuar? [y/N] "; \
	read ans; \
	case "$$ans" in [yY]|[yY][eE][sS]) ;; *) echo "Cancelado."; exit 1 ;; esac; \
	$(PSQL_CMD) < $(TRUNCATE_SQL)

# Carga el catálogo desde $(DATASET): el script se copia al contenedor y el CSV entra por stdin (pstdin)
ingest-songs:
	@if [ ! -f "$(DATASET)" ]; then echo "No se encontró $(DATASET). Uso: make ingest-songs DATASET=ruta/al.csv"; exit 1; fi
	@$(DB_COMPOSE) cp $(INGEST_SQL) postgres:/tmp/ingest_songs.sql
	@$(PSQL_CMD) -f /tmp/ingest_songs.sql < "$(DATASET)"

# Crea los artistas y enlaza song_metadata.artist_id en un volumen cargado antes
# de la Fase 3 (ingest-songs ya lo hace en la carga). Idempotente.
backfill-artists:
	@$(PSQL_CMD) < $(BACKFILL_SQL)

sqlc:
	@sqlc generate

build:
	@go build ./...

vet:
	@go vet ./...

test:
	@go test ./...

run-server:
	@go run . server --config .env
```

---

### 2.6 Migración Inicial de Goose: `init_song_metadata`

Ubicación: `db/migrations/20261027000001_init_song_metadata.sql`

Esta migración asegura que la extensión `vector` esté presente y define la estructura canónica de `song_metadata` con cláusulas defensivas `IF NOT EXISTS` para convivir armoniosamente tanto en entornos limpios como en el volumen preexistente:

```sql
-- +goose Up
CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE IF NOT EXISTS song_metadata (
    id SERIAL PRIMARY KEY,
    raw_index INT,
    artist_name TEXT,
    track_name TEXT,
    track_id VARCHAR(64),
    popularity INT,
    year INT,
    genre VARCHAR(64),
    danceability DOUBLE PRECISION,
    energy DOUBLE PRECISION,
    key INT,
    loudness DOUBLE PRECISION,
    mode INT,
    speechiness DOUBLE PRECISION,
    acousticness DOUBLE PRECISION,
    instrumentalness DOUBLE PRECISION,
    liveness DOUBLE PRECISION,
    valence DOUBLE PRECISION,
    tempo DOUBLE PRECISION,
    duration_ms INT,
    time_signature INT,
    -- [danceability, energy, loudness_norm, speechiness, acousticness, instrumentalness, liveness, valence, tempo_norm, mode]
    embedding vector(10)
);

CREATE INDEX IF NOT EXISTS idx_song_metadata_artist_name ON song_metadata(artist_name);
CREATE INDEX IF NOT EXISTS idx_song_metadata_track_id ON song_metadata(track_id);
CREATE INDEX IF NOT EXISTS idx_song_metadata_genre ON song_metadata(genre);

-- El índice vectorial IVFFlat (idx_song_metadata_embedding_ivfflat) no se crea aquí:
-- IVFFlat calcula sus centroides con los datos existentes, así que se construye en
-- db/scripts/ingest_songs.sql después de la carga masiva.

-- +goose Down
-- Intencionalmente no se elimina song_metadata: un `make migrate-down` de más no debe
-- destruir el catálogo de 1.16M canciones. Para borrarlo usar `make db-reset` (con confirmación).
SELECT 1;
```

Decisiones de diseño:

- **Índice IVFFlat fuera de la migración:** IVFFlat agrupa los vectores en `lists` centroides calculados a partir de las filas presentes al crear el índice. Crearlo sobre una tabla vacía (entorno limpio) produce centroides sin sentido y un recall muy bajo. Por eso el índice se construye al final de la ingesta (§2.8). En el volumen existente el índice ya está presente con el nombre `idx_song_metadata_embedding_ivfflat` (§2.2).
- **`Down` sin `DROP TABLE`:** la reversión de esta migración no borra el catálogo; la única vía destructiva es `make db-reset`, que pide confirmación.
- Sobre el volumen existente, todas las sentencias `IF NOT EXISTS` son no-op: la migración solo registra la versión en `goose_db_version`.

---

### 2.7 Configuración del Compilador SQLC: `sqlc.yaml`

Ubicación: `sqlc.yaml`

Mapea tipos de datos específicos de PostgreSQL a tipos nativos de Go (UUIDs a `github.com/google/uuid` y omisión de punteros innecesarios):

```yaml
version: "2"
sql:
  - engine: "postgresql"
    schema: "db/migrations"
    queries: "db/queries"
    gen:
      go:
        package: "sqlc"
        out: "internal/store/sqlc"
        sql_package: "database/sql"
        emit_prepared_queries: false
        emit_interface: true
        emit_exact_table_names: false
        emit_json_tags: true
        json_tags_case_style: "snake"
        overrides:
          # UUIDs no nulos
          - db_type: "uuid"
            go_type: "github.com/google/uuid.UUID"
            nullable: false
          # UUIDs nulos (ej. refresh_tokens.replaced_by)
          - db_type: "uuid"
            go_type:
              import: "github.com/google/uuid"
              type: "UUID"
              pointer: true
            nullable: true
```

`sqlc generate` falla si `db/queries/` no contiene consultas, así que la Fase 1 incluye `db/queries/song_metadata.sql` con dos consultas iniciales (`GetSongByTrackID`, `CountSongs`). Omiten la columna `embedding`, porque sqlc no conoce el tipo `vector` y lo mapea a `interface{}`:

```sql
-- name: GetSongByTrackID :one
SELECT id, raw_index, artist_name, track_name, track_id, popularity, year, genre,
       danceability, energy, key, loudness, mode, speechiness, acousticness,
       instrumentalness, liveness, valence, tempo, duration_ms, time_signature
FROM song_metadata
WHERE track_id = $1
LIMIT 1;

-- name: CountSongs :one
SELECT COUNT(*) FROM song_metadata;
```

---

### 2.8 Especificación del Pipeline de Ingesta desde CSV

Ubicación: `db/scripts/ingest_songs.sql` · Ejecución: `make ingest-songs` (o `make ingest-songs DATASET=ruta/al.csv`; por defecto `data/spotify_data.csv`)

El pipeline es SQL puro ejecutado por `psql` dentro del contenedor, sin dependencias de Python ni de Go. Reproduce exactamente el procedimiento con el que se cargó el volumen original:

1. **Requisito:** haber ejecutado `make migrate-up`, que crea la tabla vacía.
2. **Guardia de idempotencia:** si `song_metadata` ya tiene filas, el script aborta (`RAISE EXCEPTION`) y no duplica el catálogo.
3. **Carga masiva:** `make ingest-songs` copia el script al contenedor (`docker compose cp`) y envía el CSV por la entrada estándar. `\copy ... FROM pstdin` lo carga mediante `COPY`. La primera columna del CSV (sin nombre) corresponde a `raw_index`.
4. **Artistas (desde la Fase 3):** antes de vectorizar, se crea un artista por cada `artist_name` distinto. El mismo `UPDATE` del paso 5 enlaza `artist_id`, así la tabla se reescribe una sola vez (§4.2).
5. **Vectorización:** un `UPDATE` arma el vector de 10 dimensiones `[danceability, energy, loudness_norm, speechiness, acousticness, instrumentalness, liveness, valence, tempo_norm, mode]`, con MinMax sobre los límites globales del catálogo:
   - `loudness_norm = (loudness + 58.1) / (6.172 + 58.1)` (rango observado: −58.1 a 6.172 dB).
   - `tempo_norm = tempo / 250` (rango 0 a 250 BPM).
   - El resto de las variables ya está en $[0, 1]$; `mode` (0/1) se convierte a float.
6. **Índices:** con los datos cargados se construye `idx_song_metadata_embedding_ivfflat` (`ivfflat`, `vector_cosine_ops`, `lists = 1000`, `maintenance_work_mem = 1GB`). Desde la Fase 3 también se reconstruye el GIN de búsqueda (`idx_song_metadata_search_unaccent_trgm` desde SEARCH-01), que se quita al empezar la carga porque mantenerlo fila por fila es mucho más lento.
7. Todo corre en una sola transacción (`--single-transaction`, `ON_ERROR_STOP=1`): si algo falla, la tabla queda vacía.

> **Verificación:** en un Postgres temporal, el script de la Fase 1 cargó 1.159.764 filas en unos 50 s, y el checksum de `(raw_index, track_id, embedding)` coincidió exactamente con el del volumen original. Con los artistas y el GIN de la Fase 3, la carga completa tarda **1 min 37 s**.

```sql
-- Ingesta del catálogo musical desde dataset.csv (recibido por la entrada estándar de psql).
-- Uso: make ingest-songs   (requiere haber ejecutado make migrate-up)

-- Aborta si el catálogo ya está cargado, para no duplicar filas
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM song_metadata) THEN
    RAISE EXCEPTION 'song_metadata ya contiene datos; ingesta cancelada';
  END IF;
END
$$;

-- El índice GIN de búsqueda (migración 20261117000012) se reconstruye al final:
-- mantenerlo fila por fila durante la carga y el UPDATE es mucho más lento.
DROP INDEX IF EXISTS idx_song_metadata_search_unaccent_trgm;

\echo 'Cargando CSV en song_metadata...'
\copy song_metadata (raw_index, artist_name, track_name, track_id, popularity, year, genre, danceability, energy, key, loudness, mode, speechiness, acousticness, instrumentalness, liveness, valence, tempo, duration_ms, time_signature) FROM pstdin WITH (FORMAT csv, HEADER true)

-- Un artista por cada artist_name distinto (igual que db/scripts/backfill_artists.sql),
-- para enlazar artist_id en el mismo UPDATE que calcula los embeddings y no
-- reescribir la tabla dos veces.
\echo 'Creando artistas...'
INSERT INTO artists (name, genres)
SELECT s.artist_name,
       coalesce(array_agg(DISTINCT s.genre) FILTER (WHERE s.genre IS NOT NULL), '{}')
FROM song_metadata s
WHERE s.artist_name IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM artists a WHERE a.name = s.artist_name)
GROUP BY s.artist_name;

-- Embedding de 10 dimensiones con MinMax sobre los límites globales del catálogo:
-- loudness en [-58.1, 6.172] dB y tempo en [0, 250] BPM; el resto ya está en [0, 1]
\echo 'Calculando embeddings y enlazando artistas...'
UPDATE song_metadata s
SET artist_id = (
        SELECT a.id FROM artists a
        WHERE a.name = s.artist_name
        ORDER BY (a.spotify_id IS NOT NULL), a.created_at
        LIMIT 1
    ),
    embedding = ARRAY[
    danceability,
    energy,
    (loudness - (-58.1)) / (6.172 - (-58.1)),
    speechiness,
    acousticness,
    instrumentalness,
    liveness,
    valence,
    (tempo - 0.0) / 250.0,
    mode::float
]::vector
WHERE embedding IS NULL;

ANALYZE artists;
ANALYZE song_metadata;

\echo 'Construyendo índice IVFFlat...'
SET maintenance_work_mem = '1GB';
CREATE INDEX IF NOT EXISTS idx_song_metadata_embedding_ivfflat ON song_metadata
    USING ivfflat (embedding vector_cosine_ops) WITH (lists = 1000);

\echo 'Construyendo índice de búsqueda por trigramas...'
CREATE INDEX IF NOT EXISTS idx_song_metadata_search_unaccent_trgm ON song_metadata
    USING gin (f_unaccent(coalesce(track_name, '') || ' ' || coalesce(artist_name, '')) gin_trgm_ops);

\echo 'Ingesta completada.'
```

---

## 3. Fase 2: Usuarios, Autenticación (Sin Roles) y Seeding

### 3.1 Migración de Esquema de Usuarios: `create_users_table`

Ubicación: `db/migrations/20261027000002_create_users_table.sql`

Define el usuario adaptado a la red social de música: con handle `@username` único, nombre visible (`display_name`) y foto de perfil (`avatar_url`), sin jerarquía de roles.

No se crean `idx_users_email` ni `idx_users_username`: las restricciones `UNIQUE` ya generan esos índices B-tree, y duplicarlos solo encarecería las escrituras. Username y email se guardan normalizados en minúsculas (lo hace `AuthService`, §3.5.1), así que la unicidad es efectivamente insensible a mayúsculas.

```sql
-- +goose Up
-- Las restricciones UNIQUE de username y email ya crean sus índices B-tree.
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username VARCHAR(50) UNIQUE NOT NULL,
    email VARCHAR(255) UNIQUE NOT NULL,
    hashed_password TEXT NOT NULL,
    display_name VARCHAR(100),
    avatar_url TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION set_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER trigger_users_updated_at
BEFORE UPDATE ON users
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TRIGGER IF EXISTS trigger_users_updated_at ON users;
DROP FUNCTION IF EXISTS set_updated_at();
DROP TABLE IF EXISTS users;
```

---

### 3.2 Migración de Sesiones y Revocaciones: `create_tokens_and_revocations`

Ubicación: `db/migrations/20261027000003_create_tokens_and_revocations.sql`

Establece las tres estructuras de seguridad criptográfica de `t-box`:

1. `refresh_tokens`: Tokens opacos almacenados como hash SHA-256 con detección de reutilización y familias de tokens (`family_id`).
2. `revoked_access_tokens`: Denylist por `jti` para invalidación inmediata de JWT al hacer logout.
3. `user_access_revocations`: Marca temporal de corte global (`revoked_before`) para cerrar todas las sesiones del usuario a la vez.

```sql
-- +goose Up
CREATE TABLE refresh_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash CHAR(64) UNIQUE NOT NULL,
    family_id UUID NOT NULL,
    replaced_by UUID REFERENCES refresh_tokens(id) ON DELETE SET NULL,
    revoked BOOLEAN NOT NULL DEFAULT FALSE,
    revoked_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT refresh_tokens_revoked_state
        CHECK (
            (revoked AND revoked_at IS NOT NULL)
            OR (NOT revoked AND revoked_at IS NULL)
        )
);

CREATE INDEX idx_refresh_tokens_user_id ON refresh_tokens(user_id);
CREATE INDEX idx_refresh_tokens_family_id ON refresh_tokens(family_id);
CREATE INDEX idx_refresh_tokens_expires_at ON refresh_tokens(expires_at);

CREATE TABLE revoked_access_tokens (
    jti UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_revoked_access_tokens_expires_at ON revoked_access_tokens(expires_at);

CREATE TABLE user_access_revocations (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    revoked_before TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +goose Down
DROP TABLE IF EXISTS user_access_revocations;
DROP TABLE IF EXISTS revoked_access_tokens;
DROP TABLE IF EXISTS refresh_tokens;
```

---

### 3.3 Consultas SQL para SQLC (`db/queries/`)

#### 1. Usuarios: `db/queries/users.sql`

```sql
-- name: CreateUser :one
INSERT INTO users (
    username, email, hashed_password, display_name, avatar_url
) VALUES (
    $1, $2, $3, $4, $5
)
RETURNING id, username, email, display_name, avatar_url, created_at, updated_at;

-- name: GetUserByEmail :one
SELECT id, username, email, hashed_password, display_name, avatar_url, created_at, updated_at
FROM users
WHERE email = $1;

-- name: GetUserByUsername :one
SELECT id, username, email, hashed_password, display_name, avatar_url, created_at, updated_at
FROM users
WHERE username = $1;

-- name: GetUserByID :one
SELECT id, username, email, hashed_password, display_name, avatar_url, created_at, updated_at
FROM users
WHERE id = $1;

-- name: ExistsUserByEmailOrUsername :one
SELECT EXISTS (
    SELECT 1 FROM users
    WHERE email = $1 OR username = $2
);
```

#### 2. Refresh Tokens: `db/queries/refresh_tokens.sql`

```sql
-- name: InsertRefreshToken :one
INSERT INTO refresh_tokens (
    user_id, token_hash, family_id, expires_at
) VALUES (
    $1, $2, $3, $4
)
RETURNING id, user_id, token_hash, family_id, replaced_by, revoked, revoked_at, expires_at, created_at;

-- name: GetRefreshTokenByHash :one
SELECT id, user_id, token_hash, family_id, replaced_by, revoked, revoked_at, expires_at, created_at
FROM refresh_tokens
WHERE token_hash = $1;

-- name: RevokeRefreshToken :execrows
UPDATE refresh_tokens
SET revoked = TRUE, revoked_at = NOW()
WHERE token_hash = $1 AND revoked = FALSE;

-- name: SetRefreshTokenReplacedBy :exec
UPDATE refresh_tokens
SET replaced_by = $2
WHERE id = $1;

-- name: RevokeRefreshTokenFamily :exec
UPDATE refresh_tokens
SET revoked = TRUE, revoked_at = NOW()
WHERE family_id = $1 AND revoked = FALSE;

-- name: RevokeAllRefreshTokensByUser :exec
UPDATE refresh_tokens
SET revoked = TRUE, revoked_at = NOW()
WHERE user_id = $1 AND revoked = FALSE;
```

#### 3. Denylist de Access Tokens: `db/queries/revoked_tokens.sql`

```sql
-- name: RevokeAccessToken :exec
INSERT INTO revoked_access_tokens (jti, user_id, expires_at)
VALUES ($1, $2, $3)
ON CONFLICT (jti) DO NOTHING;

-- name: IsAccessTokenRevoked :one
SELECT EXISTS (
    SELECT 1 FROM revoked_access_tokens WHERE jti = $1
);

-- name: RevokeAllUserAccessTokens :exec
INSERT INTO user_access_revocations (user_id, revoked_before)
VALUES ($1, NOW())
ON CONFLICT (user_id) DO UPDATE SET revoked_before = EXCLUDED.revoked_before;

-- name: GetUserAccessRevocation :one
SELECT revoked_before
FROM user_access_revocations
WHERE user_id = $1;

-- name: PurgeExpiredRevokedTokens :execrows
DELETE FROM revoked_access_tokens
WHERE expires_at < NOW();
```

---

### 3.4 Poblado de Datos de Prueba (Seeding) y Truncate

#### Archivo de Seed: `db/seed/20261027000001_users.sql`

Genera los 4 usuarios correspondientes a los integrantes del equipo descritos en el reporte oficial del proyecto, con contraseñas hasheadas en **bcrypt** (coste 12) usando la clave común de desarrollo `Password123!`:

```sql
-- Seed de Usuarios del Equipo Junkbox
-- Hash bcrypt (coste 12) para 'Password123!': $2b$12$PEizbOXrjE8LHclD/RRJiuKQvZRqdY.iLxrYki9Z5lAJOWmlgAUfe

INSERT INTO users (id, username, email, hashed_password, display_name, avatar_url) VALUES
('b1000000-0000-0000-0000-000000000001', 'cesar_beltran', 'cesar@junkbox.local', '$2b$12$PEizbOXrjE8LHclD/RRJiuKQvZRqdY.iLxrYki9Z5lAJOWmlgAUfe', 'César David Beltrán Loredo', 'https://api.dicebear.com/7.x/bottts/svg?seed=cesar'),
('b2000000-0000-0000-0000-000000000002', 'carlos_andrade', 'carlos@junkbox.local', '$2b$12$PEizbOXrjE8LHclD/RRJiuKQvZRqdY.iLxrYki9Z5lAJOWmlgAUfe', 'Carlos Eduardo Andrade Gámez', 'https://api.dicebear.com/7.x/bottts/svg?seed=carlos'),
('b3000000-0000-0000-0000-000000000003', 'omar_delangel', 'omar@junkbox.local', '$2b$12$PEizbOXrjE8LHclD/RRJiuKQvZRqdY.iLxrYki9Z5lAJOWmlgAUfe', 'Omar Del Angel Villa', 'https://api.dicebear.com/7.x/bottts/svg?seed=omar'),
('b4000000-0000-0000-0000-000000000004', 'raymundo_sanchez', 'raymundo@junkbox.local', '$2b$12$PEizbOXrjE8LHclD/RRJiuKQvZRqdY.iLxrYki9Z5lAJOWmlgAUfe', 'José Raymundo Sánchez Alcalde', 'https://api.dicebear.com/7.x/bottts/svg?seed=raymundo')
ON CONFLICT (id) DO UPDATE SET
    username = EXCLUDED.username,
    email = EXCLUDED.email,
    hashed_password = EXCLUDED.hashed_password,
    display_name = EXCLUDED.display_name,
    avatar_url = EXCLUDED.avatar_url;
```

> El test `TestSeedHashCorrespondeAPassword123` (`internal/adapters/secondary/security/jwt_test.go`) verifica que este hash corresponde a `Password123!`. Gracias a `ON CONFLICT (id) DO UPDATE`, `make seed-up` es idempotente.

#### Script de Truncate Seguro: `db/scripts/truncate_all.sql`

Creado en la Fase 1 y usado por `make seed-down`. Vacía las tablas de negocio pero **omite** `goose_db_version` y el catálogo (`song_metadata` y, desde la Fase 3, `artists` y `albums`), para no perder las 1.16M canciones al vaciar los datos de prueba:

```sql
DO $$
DECLARE r record;
BEGIN
  FOR r IN
    SELECT tablename FROM pg_tables
    WHERE schemaname = 'public'
      -- artists y albums se excluyen: TRUNCATE ... CASCADE sobre ellas vaciaría
      -- también song_metadata a través de sus claves foráneas.
      AND tablename NOT IN ('goose_db_version', 'song_metadata', 'artists', 'albums')
    ORDER BY tablename
  LOOP
    EXECUTE format('TRUNCATE TABLE %I RESTART IDENTITY CASCADE', r.tablename);
  END LOOP;
END
$$;
```

---

### 3.5 Arquitectura de Código en Go (Clean Architecture / Puertos y Adaptadores)

El código parte del de `t-box-backend` (sin RBAC, flotas, MQTT ni SSE). Dependencias: `go-chi/chi/v5`, `golang-jwt/jwt/v5`, `google/uuid`, `jackc/pgx/v5` (driver de `database/sql`), `joho/godotenv`, `spf13/cobra`, `golang.org/x/crypto/bcrypt` y `go-chi/cors`.

Estructura de directorios:

```text
junkbox-backend/
├── .env.template                # plantilla de variables de entorno (copiar a .env)
├── Dockerfile                   # imágenes `server` y `migrate` (una sola instancia, §8)
├── main.go                      # invoca cmd.Execute(); importa time/tzdata (HOME-04)
├── cmd/
│   ├── root.go                  # CLI Cobra, flag --config
│   ├── server.go                # subcomando `server`: arma dependencias, workers, purgas periódicas, shutdown elegante
│   └── suggestions.go           # HOME-05: subcomando `suggestions refresh`
├── config/
│   ├── config.go                # DATABASE_URL, JWT_SECRET (≥32), ACCESS/REFRESH_TOKEN_TTL, HTTP_ADDR; F3: SPOTIFY_*, FREQBLOG_API_KEY, SEARCH_FALLBACK_THRESHOLD, SEARCH_ENRICH_BUDGET; CORS_ALLOWED_ORIGINS; AUTH-02: FRONTEND_URL, *_TTL, MAIL_*, SMTP_*; AUTH-03: TERMS_VERSION; HOME-04: FEED_DEFAULT_TIMEZONE; HOME-05: SUGGESTIONS_REFRESH_INTERVAL; USER-01: USERNAME_CHANGE_COOLDOWN
│   └── config_test.go
├── db/
│   ├── docker-compose.yml       # Postgres (pgvector) y Mailpit
│   ├── migrations/
│   ├── queries/                 # song_metadata, users, refresh_tokens, revoked_tokens; catalog (F3); user_email_tokens, email_outbox (AUTH-02); user_consents (AUTH-03); ratings, reviews (F4); recommendations (HOME-01); feed, social, comments (HOME-04); suggestions (HOME-05); password_attempts (USER-02); user_preferences (PREF-01); login_attempts (AUTH-07); recommendations y suggestions amplían HOME-01/05 (PREF-02)
│   ├── scripts/                 # ingest_songs.sql, truncate_all.sql, backfill_artists.sql (F3)
│   └── seed/
├── internal/
│   ├── adapters/
│   │   ├── primary/
│   │   │   └── http/
│   │   │       ├── dto/
│   │   │       │   ├── auth_dto.go               # incluye los cuerpos de AUTH-02
│   │   │       │   ├── profile_dto.go            # USER-01: PATCH /users/me y cambio de correo; PREF-01: preferencias
│   │   │       │   └── review_dto.go             # F4 y comentarios (HOME-04)
│   │   │       ├── middleware/
│   │   │       │   ├── auth_middleware.go        # AuthMiddleware + RevocationChecker
│   │   │       │   ├── auth_middleware_test.go
│   │   │       │   ├── client_ip.go              # AUTH-07: IP del cliente con TRUSTED_PROXIES (sustituye a chi RealIP)
│   │   │       │   └── client_ip_test.go
│   │   │       ├── handlers_account.go           # AUTH-02: recuperación de contraseña y verificación de correo
│   │   │       ├── handlers_account_test.go
│   │   │       ├── handlers_auth.go              # incluye ChangePassword (USER-02)
│   │   │       ├── handlers_auth_test.go
│   │   │       ├── handlers_comments.go          # HOME-04: comentarios (métodos de SocialHandler)
│   │   │       ├── handlers_home.go              # HOME-01: /home
│   │   │       ├── handlers_home_test.go
│   │   │       ├── handlers_preferences.go       # PREF-01: GET/PATCH /users/me/preferences (+ _test)
│   │   │       ├── handlers_profile.go           # USER-01: PATCH /users/me y cambio de correo (+ _test)
│   │   │       ├── handlers_music.go             # F3: /music/search, tracks, artists, albums; SEARCH-02: discografía
│   │   │       ├── handlers_ratings.go           # F4: /ratings
│   │   │       ├── handlers_reviews.go           # F4: /reviews
│   │   │       ├── handlers_social.go            # HOME-04: feed, perfiles, seguidores, Me gusta; HOME-05 y SEARCH-04: /users/suggestions y /users/search
│   │   │       ├── router.go                     # rutas + CORS (go-chi/cors) restringido a CORS_ALLOWED_ORIGINS
│   │   │       └── router_test.go
│   │   └── secondary/
│   │       ├── freqblog/                         # F3: audio features (reemplazo de Spotify)
│   │       │   ├── client.go
│   │       │   └── client_test.go
│   │       ├── logmailer/                        # AUTH-02: MAIL_DRIVER=log (escribe los correos en la consola)
│   │       │   └── mailer.go
│   │       ├── postgres/
│   │       │   ├── account_tx.go                 # AUTH-02: transacciones de tokens de correo + outbox; USER-02: ChangePassword
│   │       │   ├── catalog_importer.go           # F3: importación transaccional desde Spotify
│   │       │   ├── catalog_importer_test.go      # integración (TEST_DATABASE_URL)
│   │       │   ├── comment_remover.go            # HOME-04: borrado lógico o físico de comentarios
│   │       │   ├── db.go                         # pool database/sql + pgx, con ping
│   │       │   ├── outbox.go                     # AUTH-02: ClaimDueEmails y marcado en la misma transacción
│   │       │   ├── recommendation_store.go       # HOME-01: transacción con iterative_scan
│   │       │   ├── registration_tx.go            # AUTH-03: usuario + user_consents en una transacción
│   │       │   ├── suggestion_store.go           # HOME-05: recálculo por lotes
│   │       │   ├── tx.go                         # runInTx e isUniqueViolation
│   │       │   ├── password_change_test.go       # USER-02: integración (TEST_DATABASE_URL)
│   │       │   ├── user_preferences_test.go      # PREF-01: integración (TEST_DATABASE_URL)
│   │       │   ├── user_profile_test.go          # USER-01: integración (TEST_DATABASE_URL)
│   │       │   └── users_search_test.go          # SEARCH-04: integración (TEST_DATABASE_URL)
│   │       ├── security/
│   │       │   ├── hasher.go
│   │       │   ├── jwt.go
│   │       │   └── jwt_test.go
│   │       ├── smtp/                             # AUTH-02: MAIL_DRIVER=smtp (Mailpit, Resend)
│   │       │   ├── mailer.go
│   │       │   └── mailer_test.go
│   │       └── spotify/                          # F3: Client Credentials + /v1/search; SEARCH-02: álbumes del artista y pistas
│   │           ├── client.go
│   │           └── client_test.go
│   ├── core/
│   │   ├── domain/
│   │   │   ├── email.go             # AUTH-02 (+ PurposeEmailChange, USER-01)
│   │   │   ├── preferences.go       # PREF-01: UserPreferences, frecuencias y defaults
│   │   │   ├── music.go             # F3: Track, Artist, Album, SearchResult, Imported*, EmbeddingJob, EnrichmentJob
│   │   │   ├── recommendation.go    # HOME-01: HomeFeed, HomeSection, RecommendationSeed, HomeItem
│   │   │   ├── review.go            # F4: Target, Rating, Review, ReviewPage, RatingStats, ErrForbidden, ErrReviewAlreadyExists
│   │   │   ├── social.go            # HOME-04, HOME-05 y SEARCH-04: FeedPage, PublicProfile, FollowPage, Comment, SuggestionPage, UserSearchResult
│   │   │   └── user.go              # UserProfile, TokenPair, AccessClaims, consentimientos, errores de dominio (+ ErrUsernameTaken, ErrEmailTaken, RateLimitError, USER-01; ErrWrongPassword, USER-02)
│   │   ├── ports/
│   │   │   ├── auth_ports.go            # UserStore, TokenStore, RevocationStore, PasswordHasher, TokenManager; ProfileStore (USER-01); PasswordAttemptStore, PasswordChangeTx (USER-02); PreferencesStore (PREF-01); LoginAttemptStore (AUTH-07)
│   │   │   ├── mail_ports.go            # AUTH-02: Mailer y stores de tokens de correo y outbox
│   │   │   ├── music_ports.go           # F3: CatalogStore, CatalogImporter, MusicProvider, AudioFeaturesProvider, EmbeddingStore, EmbeddingQueue
│   │   │   ├── recommendation_ports.go  # HOME-01: RecommendationStore
│   │   │   ├── review_ports.go          # F4: TargetResolver, RatingStore, ReviewStore
│   │   │   └── social_ports.go          # HOME-04/05: FeedStore, SocialStore, CommentStore, CommentRemover, SuggestionStore, SuggestionRefresher
│   │   └── services/
│   │       ├── account_email_service.go       # AUTH-02 y cambio de correo de USER-01 (+ _test)
│   │       ├── artist_discography.go          # SEARCH-02 (+ _test)
│   │       ├── audio_features_worker.go       # F3 (+ _test)
│   │       ├── auth_service.go                # (+ _test)
│   │       ├── password_change.go             # USER-02: AuthService.ChangePassword (+ _test)
│   │       ├── catalog_enricher.go            # §4.8: imágenes y álbumes desde Spotify
│   │       ├── catalog_enrichment_worker.go   # §4.8: respaldo en segundo plano (+ _test)
│   │       ├── comment_service.go             # HOME-04 (+ _test)
│   │       ├── cursor.go                      # HOME-04: cursores opacos keyset
│   │       ├── email_outbox_worker.go         # AUTH-02 (+ _test)
│   │       ├── emails.go                      # AUTH-02: render de plantillas
│   │       ├── feed_service.go                # HOME-04 (+ _test)
│   │       ├── music_service.go               # F3 (+ ResolveTarget y SummarizeTarget, F4/HOME-02) (+ _test)
│   │       ├── rating_service.go              # F4
│   │       ├── recommendation_service.go      # HOME-01 (+ _test)
│   │       ├── review_service.go              # F4 (+ _test)
│   │       ├── preferences_service.go         # PREF-01 (+ _test)
│   │       ├── profile_service.go             # USER-01: edición del perfil (+ _test)
│   │       ├── social_service.go              # HOME-04 y SEARCH-04 (+ _test)
│   │       ├── suggestion_service.go          # HOME-05: servicio y worker (+ _test)
│   │       ├── track_enrichment.go            # enriquecimiento compartido (búsqueda, Inicio)
│   │       └── templates/                     # AUTH-02: correos HTML y texto
│   └── store/
│       └── sqlc/                # generado por `make sqlc`
├── Makefile
├── README.md
├── implementacion.md
├── docs/solicitudes.md          # registro de solicitudes del frontend
├── sqlc.yaml
└── go.mod
```

Las dependencias apuntan hacia el núcleo. `domain` no importa nada del proyecto y `services` solo depende de `domain`, `ports` y de los tipos de fila de `sqlc`. Los claims del JWT viajan como `domain.AccessClaims`, así que el núcleo no conoce `golang-jwt` (en t-box el servicio importaba el adaptador `security`). `*sqlc.Queries` implementa los tres stores.

---

#### 3.5.1 Dominio y Casos de Uso (`internal/core/services/auth_service.go`)

Puertos (`internal/core/ports/auth_ports.go`):

- `UserStore`: `CreateUser`, `GetUserByEmail`, `GetUserByUsername`, `GetUserByID`, `ExistsUserByEmailOrUsername`. Las tres `GetUserBy*` seleccionan todas las columnas, así que sqlc devuelve el mismo tipo `sqlc.User` y no hacen falta conversores.
- `TokenStore`: operaciones de `refresh_tokens`.
- `RevocationStore`: operaciones de `revoked_access_tokens` y `user_access_revocations`.
- `PasswordHasher`: `Hash` / `Compare` (bcrypt).
- `TokenManager`: `GenerateAccess(userID, username)`, `ParseAccess(token) (*domain.AccessClaims, error)`, `TTL()`.

Errores de dominio (`internal/core/domain/user.go`): `ErrInvalidCredentials`, `ErrUserAlreadyExists`, `ErrInvalidRefresh`, `ErrRefreshReuse`, `ErrInvalidEmailToken` (AUTH-02, §5) y el tipo `*ValidationError`, cuyo mensaje se devuelve al cliente.

**Métodos de `AuthService`:**

1. `Register(ctx, RegisterInput) (*TokenPair, *UserProfile, error)`:
   - Normaliza: `trim` en todos los campos; username y email a minúsculas.
   - Valida y devuelve `ValidationError` sin tocar la BD si algo no cumple:
     - username con `^[a-z0-9_.]{3,50}$` y distinto de los reservados `search` y `suggestions` (USER-01: chocan con rutas fijas de `/users/{id}`);
     - email parseable por `net/mail`, sin nombre visible y de ≤255 caracteres;
     - password de al menos 8 caracteres y como máximo 72 bytes (bcrypt ignora lo que pase de 72), con al menos una letra, un número y un carácter especial (puntuación o símbolo Unicode);
     - `display_name` obligatorio desde USER-01: no vacío tras el `trim` y de ≤100 caracteres;
     - `avatar_url`, si viene, debe ser una URL `http(s)` con host.
   - Comprueba la unicidad con `ExistsUserByEmailOrUsername`. Si dos registros simultáneos pasan esa comprobación, el `INSERT` falla con SQLSTATE `23505`, que también se traduce a `ErrUserAlreadyExists`. Se detecta con `errors.As` contra `interface{ SQLState() string }`, que implementa `*pgconn.PgError`, sin acoplar el núcleo a pgx.
   - Genera el hash bcrypt (coste 12), inserta el usuario (`avatar_url` vacío → `NULL`) y emite el `TokenPair` inicial con un `family_id` nuevo.
2. `Login(ctx, identifier, password) (*TokenPair, *UserProfile, error)`:
   - Normaliza el `identifier` a minúsculas y busca por email si contiene `@`, o por username si no.
   - Si el usuario no existe, compara igualmente la contraseña contra un hash bcrypt fijo, para que la respuesta tarde lo mismo y no revele qué cuentas existen. Usuario inexistente y contraseña incorrecta devuelven el mismo `ErrInvalidCredentials`.
   - Emite el par de tokens con una familia nueva.
3. `Refresh(ctx, rawRefreshToken, claims) (*TokenPair, error)`:
   - `claims` son los del access token anterior, que el handler exige en `Authorization: Bearer` y valida con `ParseAccessAllowExpired` (firma correcta, aunque `exp` haya vencido). Sin él responde 401: sin la llave vieja no se entrega una nueva. La ruta está fuera del grupo con `AuthMiddleware` justamente para admitir el token expirado.
   - Calcula el SHA-256 del token y lo busca en `refresh_tokens`. Si no existe o expiró, devuelve `ErrInvalidRefresh`.
   - **Detección de reuso:** si el token ya estaba revocado, revoca toda la familia (`RevokeRefreshTokenFamily`) y devuelve `ErrRefreshReuse`.
   - **Carrera de rotación doble:** si `RevokeRefreshToken` afecta 0 filas (otra petición lo rotó entre la lectura y la revocación), se trata como reuso.
   - Si es válido: lo revoca, emite un refresh token nuevo con el mismo `family_id`, lo enlaza en `replaced_by` y emite un access token nuevo con el username actual.
4. `Logout(ctx, claims, rawRefreshToken, allSessions) error`:
   - Revoca el refresh token enviado (idempotente).
   - Agrega el `jti` del access token actual a `revoked_access_tokens`, con su `exp` para poder purgarlo.
   - Si `allSessions == true`, registra un corte global en `user_access_revocations` y revoca todos los refresh tokens del usuario.
   - Enviar un refresh token ya revocado después del logout dispara la detección de reuso y revoca su familia; es intencional.
5. `Me(ctx, claims) (*UserProfile, error)`: resuelve el perfil a partir de `claims.UserID`. Si el usuario ya no existe, devuelve `ErrInvalidCredentials` (401).

`UserProfile` (JSON): `id`, `username`, `email`, `display_name` (string; `null` hasta USER-01), `avatar_url` (string; `null` hasta USER-03), `email_verified` (AUTH-02) y `created_at`.

---

#### 3.5.2 Adaptadores Secundarios de Seguridad (`internal/adapters/secondary/security/`)

1. **`hasher.go`**:
   Implementa `PasswordHasher` con `bcrypt.GenerateFromPassword(pwd, 12)` (`DefaultBcryptCost`) y `bcrypt.CompareHashAndPassword(hash, pwd)`.
2. **`jwt.go`**:
   Genera tokens JWT HS256 con estos claims:
   - `sub`: `user_id` (UUID).
   - `username`: handle único.
   - `jti`: UUID aleatorio, distinto en cada token.
   - `iat`: marca de tiempo de emisión.
   - `exp`: expiración (`ACCESS_TOKEN_TTL`, por defecto 15 minutos).
   - `iss`: `junkbox-backend`.

   Al validar exige `alg=HS256` (rechaza `none` y otros métodos), el emisor correcto, `exp` e `iat` presentes, `sub` como UUID y un `jti` no vacío. El resultado se convierte a `domain.AccessClaims`.

---

#### 3.5.3 Adaptadores Primarios HTTP Chi (`internal/adapters/primary/http/`)

1. **DTOs (`dto/auth_dto.go`):**
   - `RegisterRequest`: `username`, `email`, `password`, `display_name` (obligatorio desde USER-01; el handler responde 400 si falta), `avatar_url` (opcional), `terms_accepted` (obligatorio; `false` o ausente → 400). Al registrarse se guarda en `user_consents` una fila por documento (`terms`, `privacy`) con la versión `TERMS_VERSION`, en la misma transacción que el usuario (`postgres.RegistrationTx`).
   - `LoginRequest`: `identifier` (email o username), `password`.
   - `RefreshRequest`: `refresh_token`.
   - `LogoutRequest`: `refresh_token`, `all_sessions` (booleano opcional).
   - `AuthResponse`: `access_token`, `refresh_token`, `expires_in`, `user`. Lo devuelven register y login; refresh devuelve solo el par de tokens.
2. **Handlers (`handlers_auth.go`):**
   - El cuerpo se limita a 1 MiB y se rechazan los campos desconocidos (400 `solicitud inválida`).
   - Códigos de éxito: `register` → 201; `login`, `refresh`, `logout` y `me` → 200.
   - Mapeo de errores de dominio:

     | Error | HTTP | Mensaje |
     |---|---|---|
     | campos requeridos vacíos / `*ValidationError` | 400 | detalle de la validación |
     | `ErrInvalidCredentials` | 401 | `credenciales inválidas` |
     | `ErrInvalidRefresh` | 401 | `refresh token inválido` |
     | `ErrRefreshReuse` | 401 | `refresh token reutilizado; sesión revocada` |
     | `ErrUserAlreadyExists` | 409 | `el email o el username ya están registrados` |
     | otros | 500 | `error interno` (el detalle solo va al log) |
3. **Middleware (`middleware/auth_middleware.go`):**
   - Extrae el token `Bearer` de la cabecera `Authorization`.
   - Valida firma y expiración con `TokenManager.ParseAccess`.
   - **Verificación contra la denylist (`RevocationChecker`):**
     - Rechaza si el `jti` está en `revoked_access_tokens`.
     - Rechaza si el usuario ya no existe (cuenta eliminada, USER-05; ver §26.4). `GetUserAccessState` lo comprueba en la misma consulta que el corte global.
     - Rechaza si `iat` no es posterior al corte global `user_access_revocations.revoked_before`, truncado a segundos.
     - Como `iat` tiene precisión de segundos, un token emitido en el mismo segundo del corte también se revoca. Así un logout global no deja vivos tokens emitidos justo antes, a costa de que un login en ese mismo segundo deba repetirse.
     - Es fail-closed: si la BD falla, responde 401.
   - Inyecta los `*domain.AccessClaims` en el `context.Context` de la petición (`ClaimsFromContext`).
4. **Router (`router.go`):**

   Antes de las rutas se monta `cors.Handler` (`go-chi/cors`) con los orígenes de `CORS_ALLOWED_ORIGINS` (por defecto `http://localhost:5173`), métodos `GET`/`POST`/`PUT`/`PATCH`/`DELETE`/`OPTIONS` (`PUT` y `DELETE` desde la Fase 4, `PATCH` desde USER-01), `Max-Age` de 300 s, cabeceras `Authorization` y `Content-Type`, y sin credenciales (la auth no usa cookies). `config.Load` rechaza una lista vacía, comodines y orígenes con ruta. Además, `go-chi/cors` trata una lista vacía como "todos los orígenes", así que el router la convierte en "ninguno".

   ```go
   r.Get("/healthz", ...) // 200 "ok"

   r.Route("/api/v1", func(r chi.Router) {
       // Endpoints Públicos
       r.Post("/auth/register", opts.Auth.Register)
       r.Post("/auth/login", opts.Auth.Login)
       r.Post("/auth/refresh", opts.Auth.Refresh) // el handler exige el Bearer anterior (puede estar expirado)

       // Endpoints Protegidos
       r.Group(func(r chi.Router) {
           r.Use(chimw.AuthMiddleware(opts.JWT, opts.Revocation))
           r.Get("/auth/me", opts.Auth.Me)
           r.Post("/auth/logout", opts.Auth.Logout)
       })
   })
   ```

5. **Servidor (`cmd/server.go`):**
   - Carga la configuración con `--config .env`; las variables del entorno tienen prioridad.
   - Abre el pool (10 conexiones abiertas, 5 inactivas, vida máxima de 1 h) y conecta los adaptadores.
   - Lanza una goroutine que cada hora purga de `revoked_access_tokens` los tokens ya expirados. Desde AUTH-02 también purga los tokens de correo vencidos y los correos ya resueltos del outbox, y desde USER-02, los intentos fallidos de contraseña de más de una hora.
   - Ante `SIGINT`/`SIGTERM` hace un shutdown elegante con 10 s de gracia.

---

#### 3.5.4 Pruebas Unitarias (`make test`)

- `services/auth_service_test.go`: usa fakes en memoria de los stores, del hasher y del JWT. Cubre:
  - register: OK, opcionales vacíos, duplicado, carrera `23505` y validaciones;
  - login: por username y por email, usuario inexistente y contraseña incorrecta;
  - refresh: rotación con `replaced_by` y misma familia, reuso, carrera, token inexistente y expirado, revocación del access anterior, access ausente o de otro usuario;
  - logout: idempotente, denylist y `all_sessions`;
  - me: OK y usuario borrado.
- `security/jwt_test.go`: ida y vuelta de claims, `jti` único, token expirado, secreto distinto, tokens basura o `alg=none`, el hasher y la verificación del hash del seed.
- `middleware/auth_middleware_test.go`: middleware (sin token, malformado, inválido, válido, revocado, fail-closed) y `RevocationChecker` (denylist, `jti` malformado, corte global antes, después y en el mismo segundo, error de BD).

---

## 4. Fase 3: Integración de la API de Spotify, Catálogo y Worker de Embeddings

Esta fase implementa el entregable **1.3.2 del WBS de Junkbox**: búsqueda de música (canciones, artistas y álbumes) con resultados reales, consumo transparente de la API de Spotify mediante un patrón *cache-through*, persistencia relacional del catálogo y cálculo asíncrono de embeddings para el motor de recomendaciones.

#### Decisiones que cambian la especificación original

| Tema | Especificación original | Implementación | Motivo |
|---|---|---|---|
| Audio features de canciones nuevas | `GET api.spotify.com/v1/audio-features` | **FreqBlog** (`GET api.freqblog.com/v1/audio-features`) | Spotify cerró ese endpoint para apps nuevas el 27-nov-2024 (responde 403). FreqBlog ofrece una ruta con la misma forma de respuesta. |
| Identificador para los audio features | Spotify ID | **ISRC** (de `external_ids.isrc`); Spotify ID si no hay ISRC | Con un Spotify ID, FreqBlog devuelve `null` cuando el título es ambiguo. Un ISRC que todavía no tiene lo encola y lo resuelve en unos 15–30 s. |
| Ingesta histórica | Script Python `make ingest-data` | `make ingest-songs` (SQL) crea también los artistas; para volúmenes cargados antes de la Fase 3 se agrega **`make backfill-artists`** (SQL) | El catálogo ya se carga en SQL puro (§2.8), así que no hace falta agregar dependencias de Python. |
| Cuándo consultar Spotify | Solo con 0 resultados locales | Con 0 resultados, **si** el mejor puntaje es menor que `SEARCH_FALLBACK_THRESHOLD` (0.8) **o**, en canciones, si la mejor no es una coincidencia exacta (SEARCH-01) | Con 1.16M canciones casi cualquier consulta encuentra algo parecido, así que con la regla original Spotify casi nunca se consultaría. Un artista que no está en el dataset ("Hoke") puntúa 1.0 contra títulos que contienen su nombre. |
| Similitud | `similarity()` / `%` sobre `track_name` | `strict_word_similarity()` / `<<%` sobre `título + ' ' + artista` | Medido sobre el catálogo real: con `word_similarity`, "Grain" puntúa 1.0 contra "Les voyages en **train** / **Gra**nd Corps Malade", y "Espresso Sabrina Carpenter" puntúa 0.68 contra otras canciones de la artista. |
| Artistas | `UNIQUE(name)` | `name` sin unicidad, `spotify_id UNIQUE`, y regla de "reclamo" (§4.4) | `UNIQUE(name)` fusiona a los homónimos. |
| `limit` en Spotify | Hasta 50 por petición | Páginas de 10 con `offset` | Desde febrero de 2026, las apps en Development Mode tienen como máximo `limit=10` en `/v1/search`. |

---

### 4.1 Arquitectura del Flujo de Búsqueda y Fallback (Cache-Through)

1. **Consulta local con trigramas (`pg_trgm`).** El backend busca en `song_metadata`, `artists` o `albums` con `strict_word_similarity`, apoyado en índices GIN de expresión.
2. **Cache-hit.** Si hay resultados y el mejor puntaje es ≥ `SEARCH_FALLBACK_THRESHOLD`, se responden con `source: "local_cache"` sin consumir cuota de Spotify. En canciones, además, la mejor debe ser una **coincidencia exacta**: su título, su artista o "título artista" es la consulta (sin distinguir mayúsculas ni tildes). Canciones, artistas y álbumes comparan la consulta y el texto sin tildes (`f_unaccent`, migraciones `20261117000012` y `20261117000013`). Los empates de puntaje ponen primero las exactas, después ordenan por `popularity` y al final por `similarity()`.
3. **Coincidencia parcial (solo canciones).** Si el puntaje alcanza el umbral pero la mejor canción no es exacta ("Hoke" dentro de "Deewane Hoke Hum"), se consulta Spotify igual que en el cache-miss y se responden primero sus canciones y después las locales que no repite, hasta `limit` (`source: "spotify_fallback"`). Si Spotify falla o no trae nada, se responden las locales.
4. **Cache-miss.** Si no hay resultados o el puntaje es bajo:
   - Se llama a `GET /v1/search` de Spotify con credenciales de aplicación (*Client Credentials*).
   - En **una transacción** se guardan los artistas, los álbumes y las canciones.
   - Las canciones nuevas quedan con `pending_embedding = TRUE` y `embedding = NULL`; las que ya existían en el CSV conservan su embedding.
   - Se responde de inmediato con `source: "spotify_fallback"`.
5. **Degradación.** Si Spotify falla o no está configurado, se responden los resultados locales aunque tengan puntaje bajo. Solo si tampoco hay resultados locales se responde `502` (Spotify falló) o una lista vacía (Spotify no configurado).
6. **Embeddings asíncronos.** Las canciones pendientes se encolan en el worker (§4.5). El worker pide sus audio features a FreqBlog por lotes, imputa los nulos con la mediana del catálogo y guarda el `vector(10)`.

#### Latencia medida (catálogo de 1.16M canciones, caché caliente)

| Consulta | Tiempo |
|---|---|
| `Yellow Coldplay`, `Espresso Sabrina Carpenter` (título y/o artista) | 15–100 ms |
| `Grain` (una palabra poco común) | ~240 ms |
| `love`, `the`, `a` (una palabra muy común: 30k–340k candidatos) | 0,6–3 s |

**Limitación conocida (coincidencias parciales):** una consulta que nunca coincide exactamente con un título o artista del catálogo ("Weeknd", "Tiny Desk") consulta Spotify en cada búsqueda. El cache-through no la convierte en `local_cache`. Un artista que no estaba en el dataset sí se resuelve: tras la primera búsqueda sus canciones quedan guardadas con su nombre y la siguiente ya es exacta.

**Limitación conocida (palabras comunes):** con una sola palabra muy común hay que calcular el puntaje de todos los candidatos para ordenarlos. Se probó un índice GiST (`gist_trgm_ops`, KNN con `<<<->`): baja esos casos a ~1 ms, pero sube las consultas de varias palabras a ~400–800 ms, y el planificador no combina bien ambos índices. No se adoptó. Si hace falta, las alternativas son una ruta KNN solo para consultas de una palabra o búsqueda de texto completo (`tsvector`).

> *Justificación de la consistencia eventual:* según el criterio SMART §4.1 del documento del proyecto, las recomendaciones se generan en procesos por lotes periódicos. Que el vector llegue unos segundos después no afecta al usuario y mantiene baja la latencia de la búsqueda.

```mermaid
sequenceDiagram
    autonumber
    actor Cliente as Cliente Web (React)
    participant API as Backend Go (Chi)
    participant DB as PostgreSQL (junkbox_db)
    participant Spotify as Spotify Web API
    participant Worker as Worker de embeddings (Go)
    participant FreqBlog as FreqBlog API

    Cliente->>API: GET /api/v1/music/search?q=...&type=track (Bearer JWT)
    API->>DB: strict_word_similarity sobre song_metadata
    alt Mejor puntaje ≥ umbral y coincidencia exacta (cache-hit)
        DB-->>API: Resultados locales
        API-->>Cliente: 200 OK (source: local_cache)
    else Sin resultados, puntaje bajo o coincidencia parcial
        API->>Spotify: GET /v1/search (páginas de 10, Client Credentials)
        Spotify-->>API: Tracks con artista, álbum e ISRC
        API->>DB: Transacción: artists → albums → song_metadata (pending_embedding=TRUE)
        API->>Worker: Enqueue(track_id, isrc)
        API-->>Cliente: 200 OK (source: spotify_fallback)
        Note over Worker, FreqBlog: En segundo plano (lotes de 50 o cada 2 s)
        Worker->>FreqBlog: GET /v1/audio-features?ids=ISRC1,ISRC2,...
        FreqBlog-->>Worker: audio_features (null si aún no la tiene)
        Worker->>DB: UPDATE embedding + pending_embedding=FALSE
        Worker->>DB: o embedding_attempts+1 y reintento con backoff
    end
```

---

### 4.2 Esquema Relacional del Catálogo Musical

Ubicación: `db/migrations/20261027000004_create_catalog_tables.sql`

- Habilita `pg_trgm` y crea `artists` y `albums`.
- Enlaza `song_metadata` con ambas tablas y agrega el estado del embedding: `pending_embedding`, `embedding_attempts` y `next_embedding_attempt_at`, además de `isrc`.
- `track_id` pasa a ser único: el índice único reemplaza al B-tree de la Fase 1 y permite el `ON CONFLICT (track_id)` de los upserts.
- El índice GIN de búsqueda usa la **misma expresión** que la consulta (`coalesce(track_name,'') || ' ' || coalesce(artist_name,'')`). Si no coincide, el planificador no puede usarlo.
- `Down` revierte columnas, índices y tablas, pero **nunca** borra `song_metadata`.
- Sobre el volumen existente (1.16M filas), la migración tardó **10,5 s**, casi todo en construir el GIN y el índice único.

```sql
-- +goose Up

-- Coincidencia difusa (trigramas) para la búsqueda del catálogo.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- Artistas. spotify_id es NULL para los artistas creados desde el CSV
-- histórico (db/scripts/backfill_artists.sql). El nombre no es único: puede
-- haber homónimos con distinto spotify_id.
CREATE TABLE IF NOT EXISTS artists (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    spotify_id VARCHAR(64) UNIQUE,
    name TEXT NOT NULL,
    genres TEXT[] NOT NULL DEFAULT '{}',
    popularity INT,
    image_url TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_artists_name ON artists(name);
CREATE INDEX IF NOT EXISTS idx_artists_name_trgm ON artists USING gin (name gin_trgm_ops);

CREATE TRIGGER trigger_artists_updated_at
BEFORE UPDATE ON artists
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

-- Álbumes (solo llegan desde Spotify; el CSV no trae álbumes).
CREATE TABLE IF NOT EXISTS albums (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    spotify_id VARCHAR(64) UNIQUE,
    title TEXT NOT NULL,
    artist_id UUID REFERENCES artists(id) ON DELETE SET NULL,
    artist_name TEXT NOT NULL,
    release_year INT,
    album_type VARCHAR(32) NOT NULL DEFAULT 'album',
    image_url TEXT,
    total_tracks INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Misma expresión que SearchAlbumsTrigram: "Short n' Sweet Sabrina Carpenter".
CREATE INDEX IF NOT EXISTS idx_albums_search_trgm ON albums USING gin ((title || ' ' || artist_name) gin_trgm_ops);
CREATE INDEX IF NOT EXISTS idx_albums_artist_id ON albums(artist_id);

CREATE TRIGGER trigger_albums_updated_at
BEFORE UPDATE ON albums
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

-- Enlace de song_metadata con artistas/álbumes y estado del embedding.
-- pending_embedding marca las canciones importadas desde Spotify cuyo vector
-- aún no calcula el worker; embedding_attempts / next_embedding_attempt_at
-- controlan los reintentos contra FreqBlog.
ALTER TABLE song_metadata
    ADD COLUMN IF NOT EXISTS artist_id UUID REFERENCES artists(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS album_id UUID REFERENCES albums(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS isrc VARCHAR(12),
    ADD COLUMN IF NOT EXISTS pending_embedding BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS embedding_attempts INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS next_embedding_attempt_at TIMESTAMPTZ;

-- track_id pasa a ser único (necesario para ON CONFLICT en los upserts);
-- el índice único reemplaza al B-tree normal de la Fase 1.
CREATE UNIQUE INDEX IF NOT EXISTS idx_song_metadata_spotify_track_id ON song_metadata(track_id);
DROP INDEX IF EXISTS idx_song_metadata_track_id;

CREATE INDEX IF NOT EXISTS idx_song_metadata_artist_id ON song_metadata(artist_id);
CREATE INDEX IF NOT EXISTS idx_song_metadata_album_id ON song_metadata(album_id);

-- Trigramas sobre "título artista": una consulta como "Espresso Sabrina
-- Carpenter" puntúa alto contra la canción correcta. La expresión debe ser
-- idéntica a la de SearchTracksTrigram (db/queries/catalog.sql).
CREATE INDEX IF NOT EXISTS idx_song_metadata_search_trgm ON song_metadata
    USING gin ((coalesce(track_name, '') || ' ' || coalesce(artist_name, '')) gin_trgm_ops);

CREATE INDEX IF NOT EXISTS idx_song_metadata_pending_embedding ON song_metadata(next_embedding_attempt_at)
    WHERE pending_embedding = TRUE;

-- +goose Down
-- Revierte el enlace y las tablas nuevas, pero nunca borra song_metadata.
DROP INDEX IF EXISTS idx_song_metadata_pending_embedding;
DROP INDEX IF EXISTS idx_song_metadata_search_trgm;
DROP INDEX IF EXISTS idx_song_metadata_album_id;
DROP INDEX IF EXISTS idx_song_metadata_artist_id;
CREATE INDEX IF NOT EXISTS idx_song_metadata_track_id ON song_metadata(track_id);
DROP INDEX IF EXISTS idx_song_metadata_spotify_track_id;

ALTER TABLE song_metadata
    DROP COLUMN IF EXISTS next_embedding_attempt_at,
    DROP COLUMN IF EXISTS embedding_attempts,
    DROP COLUMN IF EXISTS pending_embedding,
    DROP COLUMN IF EXISTS isrc,
    DROP COLUMN IF EXISTS album_id,
    DROP COLUMN IF EXISTS artist_id;

DROP TABLE IF EXISTS albums;
DROP TABLE IF EXISTS artists;
```

#### Artistas del catálogo histórico

El CSV no trae IDs de artista ni álbumes, así que se crea un artista por cada `artist_name` distinto (64.159 en el catálogo), con sus géneros agregados, y se enlaza `song_metadata.artist_id`:

- **Entorno nuevo:** lo hace `make ingest-songs` (§2.8). Inserta los artistas justo después del `COPY` y enlaza `artist_id` en el **mismo `UPDATE`** que calcula los embeddings, así la tabla se reescribe una sola vez.
  - Además quita el índice GIN de búsqueda antes de la carga y lo reconstruye al final, como ya hacía con el IVFFlat.
  - **Medido en un Postgres limpio:** migraciones + ingesta completa en **1 min 37 s**.
- **Volumen cargado antes de la Fase 3:** `make migrate-up && make backfill-artists` (`db/scripts/backfill_artists.sql`).
  - Es idempotente: solo inserta los nombres que faltan y solo actualiza las canciones sin `artist_id`; la segunda corrida tarda unos 3 s.
  - Si hay canciones por enlazar, quita y reconstruye el GIN de búsqueda.
  - **Medido:** **2 min 16 s** sobre 1.16M filas.
  - La primera versión mantenía el GIN fila por fila y tardaba ~18 min: el `UPDATE` no puede ser HOT porque `artist_id` está indexada, así que toca todos los índices.

> La definición del índice de búsqueda aparece en la migración (desde SEARCH-01, `20261117000012_unaccent_track_search.sql`, que reemplaza a `idx_song_metadata_search_trgm` por `idx_song_metadata_search_unaccent_trgm`) y en los dos scripts. Si cambia, hay que cambiarla en los tres sitios (y en `SearchTracksTrigram`). Los scripts necesitan la función `f_unaccent` que crea esa migración.

```sql
-- Crea los artistas del catálogo histórico a partir de song_metadata y
-- enlaza song_metadata.artist_id. Idempotente: solo inserta los nombres que
-- aún no existen y solo actualiza canciones sin artist_id.
-- Uso: make backfill-artists   (requiere make migrate-up)

\echo 'Creando artistas desde song_metadata...'
INSERT INTO artists (name, genres)
SELECT s.artist_name,
       coalesce(array_agg(DISTINCT s.genre) FILTER (WHERE s.genre IS NOT NULL), '{}')
FROM song_metadata s
WHERE s.artist_name IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM artists a WHERE a.name = s.artist_name)
GROUP BY s.artist_name;

-- Si hay canciones por enlazar, el UPDATE reescribe casi toda la tabla: es
-- mucho más rápido quitar el índice GIN de búsqueda (migración
-- 20261027000004) y reconstruirlo al final que mantenerlo fila por fila.
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM song_metadata WHERE artist_id IS NULL AND artist_name IS NOT NULL) THEN
    DROP INDEX IF EXISTS idx_song_metadata_search_unaccent_trgm;
  END IF;
END
$$;

-- Si hay homónimos (un artista de Spotify y otro del CSV), se prefiere el
-- del CSV (spotify_id NULL) y luego el más antiguo.
\echo 'Enlazando song_metadata.artist_id...'
UPDATE song_metadata s
SET artist_id = a.id
FROM (
    SELECT DISTINCT ON (name) name, id
    FROM artists
    ORDER BY name, (spotify_id IS NOT NULL), created_at
) a
WHERE s.artist_id IS NULL
  AND s.artist_name = a.name;

\echo 'Construyendo índice de búsqueda por trigramas (si se quitó)...'
CREATE INDEX IF NOT EXISTS idx_song_metadata_search_unaccent_trgm ON song_metadata
    USING gin (f_unaccent(coalesce(track_name, '') || ' ' || coalesce(artist_name, '')) gin_trgm_ops);

ANALYZE artists;
ANALYZE song_metadata;

\echo 'Backfill de artistas completado.'
```

#### `db/scripts/truncate_all.sql`

`make seed-down` excluye también `artists` y `albums`. `TRUNCATE ... CASCADE` sobre `artists` vaciaría `song_metadata` a través de la clave foránea `artist_id`, y con eso se perdería el catálogo.

---

### 4.3 Consultas SQL para SQLC (`db/queries/catalog.sql`)

- **Ninguna consulta selecciona `embedding`:** sqlc no conoce el tipo `vector` y lo mapearía a `interface{}`. Para leer se expone `embedding IS NOT NULL AS has_embedding`; para escribir se pasa el texto `'[a,b,...]'` y se castea con `::text::vector`, sin agregar dependencias de pgvector en Go.
- `GetTrack`, `GetArtist` y `GetAlbum` reciben el id local **o** el ID de Spotify; el otro se pasa vacío (`0`, `uuid.Nil` o `''`).
- `genres TEXT[]`: con `database/sql`, sqlc envuelve los arreglos en `pq.Array`. Por eso `github.com/lib/pq` es dependencia directa; solo se usa para eso, el driver sigue siendo pgx.

```sql
-- Consultas del catálogo musical (Fase 3). Ninguna selecciona la columna
-- embedding: sqlc no conoce el tipo vector, así que se expone como
-- has_embedding y se escribe como texto ('[a,b,...]'::vector).

-- La expresión f_unaccent(coalesce(track_name, '') || ' ' ||
-- coalesce(artist_name, '')) debe coincidir con la del índice
-- idx_song_metadata_search_unaccent_trgm. La consulta y el texto se comparan
-- sin tildes ("Zoe" encuentra a Zoé y es coincidencia exacta).
-- strict_word_similarity mide qué tan bien las palabras de la consulta aparecen
-- completas dentro del texto: "Yellow Coldplay" puntúa 1.0 contra "Yellow
-- Coldplay" y a "Espresso Sabrina Carpenter" le falta una palabra en "Nonsense
-- Sabrina Carpenter" (0.67). Los empates (casi siempre a 1.0) se resuelven
-- poniendo primero las coincidencias exactas (título, artista o título +
-- artista igual a la consulta), después la popularidad y al final
-- similarity(). Popularidad sola no basta: "Yellow" traería "Bodak Yellow"
-- antes que las canciones que se llaman "Yellow". exact también le dice al
-- servicio si la coincidencia es parcial ("Hoke" solo aparece dentro de
-- títulos) para consultar Spotify.

-- name: SearchTracksTrigram :many
SELECT
    s.id, s.track_id, s.track_name, s.artist_name, s.year, s.genre,
    s.popularity, s.duration_ms, s.pending_embedding,
    (s.embedding IS NOT NULL)::bool AS has_embedding,
    al.title AS album_title,
    strict_word_similarity(f_unaccent(sqlc.arg(query)::text), f_unaccent(coalesce(s.track_name, '') || ' ' || coalesce(s.artist_name, '')))::float8 AS score,
    (lower(f_unaccent(sqlc.arg(query)::text)) IN (
        lower(f_unaccent(coalesce(s.track_name, ''))),
        lower(f_unaccent(coalesce(s.artist_name, ''))),
        lower(f_unaccent(coalesce(s.track_name, '') || ' ' || coalesce(s.artist_name, '')))
    ))::bool AS exact
FROM song_metadata s
LEFT JOIN albums al ON al.id = s.album_id
WHERE f_unaccent(sqlc.arg(query)::text) <<% f_unaccent(coalesce(s.track_name, '') || ' ' || coalesce(s.artist_name, ''))
ORDER BY score DESC, exact DESC, s.popularity DESC NULLS LAST,
    similarity(f_unaccent(sqlc.arg(query)::text), f_unaccent(coalesce(s.track_name, '') || ' ' || coalesce(s.artist_name, ''))) DESC,
    s.id
LIMIT sqlc.arg(max_results);

-- name: SearchArtistsTrigram :many
SELECT
    id, spotify_id, name, genres, popularity, image_url, created_at,
    strict_word_similarity(f_unaccent(sqlc.arg(query)::text), f_unaccent(name))::float8 AS score
FROM artists
WHERE f_unaccent(sqlc.arg(query)::text) <<% f_unaccent(name)
ORDER BY score DESC, similarity(f_unaccent(sqlc.arg(query)::text), f_unaccent(name)) DESC, popularity DESC NULLS LAST, id
LIMIT sqlc.arg(max_results);

-- name: SearchAlbumsTrigram :many
SELECT
    id, spotify_id, title, artist_id, artist_name, release_year, album_type,
    image_url, total_tracks, created_at,
    strict_word_similarity(f_unaccent(sqlc.arg(query)::text), f_unaccent(title || ' ' || artist_name))::float8 AS score
FROM albums
WHERE f_unaccent(sqlc.arg(query)::text) <<% f_unaccent(title || ' ' || artist_name)
ORDER BY score DESC, similarity(f_unaccent(sqlc.arg(query)::text), f_unaccent(title || ' ' || artist_name)) DESC, id
LIMIT sqlc.arg(max_results);

-- GetTrack acepta el id local o el track_id de Spotify; el otro se pasa
-- vacío (0 / '') para que solo coincida uno de los dos índices.

-- name: GetTrack :one
SELECT
    s.id, s.track_id, s.track_name, s.artist_name, s.artist_id, s.album_id,
    s.isrc, s.year, s.genre, s.popularity, s.duration_ms,
    s.danceability, s.energy, s.key, s.loudness, s.mode, s.speechiness,
    s.acousticness, s.instrumentalness, s.liveness, s.valence, s.tempo,
    s.time_signature, s.pending_embedding,
    (s.embedding IS NOT NULL)::bool AS has_embedding,
    al.title AS album_title
FROM song_metadata s
LEFT JOIN albums al ON al.id = s.album_id
WHERE s.id = sqlc.arg(id)::int OR s.track_id = sqlc.arg(spotify_id)::text
LIMIT 1;

-- name: GetArtist :one
SELECT id, spotify_id, name, genres, popularity, image_url, created_at
FROM artists
WHERE id = sqlc.arg(id)::uuid OR spotify_id = sqlc.arg(spotify_id)::text
LIMIT 1;

-- name: GetAlbum :one
SELECT
    id, spotify_id, title, artist_id, artist_name, release_year, album_type,
    image_url, total_tracks, created_at
FROM albums
WHERE id = sqlc.arg(id)::uuid OR spotify_id = sqlc.arg(spotify_id)::text
LIMIT 1;

-- name: ListTracksByAlbum :many
SELECT
    id, track_id, track_name, artist_name, year, genre, popularity,
    duration_ms, pending_embedding,
    (embedding IS NOT NULL)::bool AS has_embedding
FROM song_metadata
WHERE album_id = $1
ORDER BY id;

-- --- Importación desde Spotify (CatalogImporter, dentro de una transacción) ---

-- name: GetArtistIDBySpotifyID :one
SELECT id FROM artists WHERE spotify_id = $1;

-- ClaimArtistByName asigna el spotify_id a un artista del CSV homónimo
-- (spotify_id NULL). No devuelve filas si no hay ninguno libre.
-- name: ClaimArtistByName :one
UPDATE artists
SET spotify_id = sqlc.arg(spotify_id),
    genres = CASE WHEN cardinality(sqlc.arg(genres)::text[]) > 0 THEN sqlc.arg(genres)::text[] ELSE genres END,
    popularity = coalesce(sqlc.narg(popularity), popularity),
    image_url = coalesce(sqlc.narg(image_url), image_url)
WHERE id = (
    SELECT a.id FROM artists a
    WHERE a.name = sqlc.arg(name) AND a.spotify_id IS NULL
    ORDER BY a.created_at
    LIMIT 1
    FOR UPDATE SKIP LOCKED
)
RETURNING id;

-- Los artistas simplificados de una búsqueda de canciones no traen géneros,
-- popularidad ni imagen: en conflicto no se pisan los valores conocidos.
-- name: UpsertArtistBySpotifyID :one
INSERT INTO artists (spotify_id, name, genres, popularity, image_url)
VALUES (sqlc.arg(spotify_id), sqlc.arg(name), sqlc.arg(genres)::text[], sqlc.narg(popularity), sqlc.narg(image_url))
ON CONFLICT (spotify_id) DO UPDATE SET
    name = EXCLUDED.name,
    genres = CASE WHEN cardinality(EXCLUDED.genres) > 0 THEN EXCLUDED.genres ELSE artists.genres END,
    popularity = coalesce(EXCLUDED.popularity, artists.popularity),
    image_url = coalesce(EXCLUDED.image_url, artists.image_url)
RETURNING id;

-- name: UpsertAlbum :one
INSERT INTO albums (
    spotify_id, title, artist_id, artist_name, release_year, album_type, image_url, total_tracks
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
ON CONFLICT (spotify_id) DO UPDATE SET
    title = EXCLUDED.title,
    artist_id = coalesce(EXCLUDED.artist_id, albums.artist_id),
    artist_name = EXCLUDED.artist_name,
    release_year = coalesce(EXCLUDED.release_year, albums.release_year),
    album_type = EXCLUDED.album_type,
    image_url = coalesce(EXCLUDED.image_url, albums.image_url),
    total_tracks = EXCLUDED.total_tracks
RETURNING id;

-- Una canción del CSV que ya tiene embedding conserva sus datos históricos;
-- solo se completan los enlaces y el ISRC. pending_embedding queda TRUE solo
-- si aún no hay vector.
-- name: UpsertSongFromSpotify :one
INSERT INTO song_metadata (
    track_id, track_name, artist_name, popularity, year, duration_ms,
    isrc, artist_id, album_id, pending_embedding
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, TRUE
)
ON CONFLICT (track_id) DO UPDATE SET
    track_name = coalesce(song_metadata.track_name, EXCLUDED.track_name),
    artist_name = coalesce(song_metadata.artist_name, EXCLUDED.artist_name),
    popularity = coalesce(EXCLUDED.popularity, song_metadata.popularity),
    year = coalesce(song_metadata.year, EXCLUDED.year),
    duration_ms = coalesce(song_metadata.duration_ms, EXCLUDED.duration_ms),
    isrc = coalesce(EXCLUDED.isrc, song_metadata.isrc),
    artist_id = coalesce(EXCLUDED.artist_id, song_metadata.artist_id),
    album_id = coalesce(EXCLUDED.album_id, song_metadata.album_id),
    pending_embedding = song_metadata.embedding IS NULL
RETURNING
    id, track_id, track_name, artist_name, year, genre, popularity, duration_ms,
    isrc, embedding_attempts, pending_embedding,
    (embedding IS NOT NULL)::bool AS has_embedding;

-- --- Worker de embeddings ---

-- name: ListPendingEmbeddingTracks :many
SELECT track_id, isrc, embedding_attempts
FROM song_metadata
WHERE pending_embedding = TRUE
  AND embedding_attempts < sqlc.arg(max_attempts)::int
  AND (next_embedding_attempt_at IS NULL OR next_embedding_attempt_at <= NOW())
ORDER BY next_embedding_attempt_at NULLS FIRST, id
LIMIT sqlc.arg(max_results);

-- name: UpdateSongAudioFeaturesAndEmbedding :execrows
UPDATE song_metadata
SET
    danceability = sqlc.narg(danceability),
    energy = sqlc.narg(energy),
    key = sqlc.narg(key),
    loudness = sqlc.narg(loudness),
    mode = sqlc.narg(mode),
    speechiness = sqlc.narg(speechiness),
    acousticness = sqlc.narg(acousticness),
    instrumentalness = sqlc.narg(instrumentalness),
    liveness = sqlc.narg(liveness),
    valence = sqlc.narg(valence),
    tempo = sqlc.narg(tempo),
    time_signature = sqlc.narg(time_signature),
    embedding = sqlc.arg(embedding)::text::vector,
    pending_embedding = FALSE,
    next_embedding_attempt_at = NULL
WHERE track_id = sqlc.arg(track_id) AND pending_embedding = TRUE;

-- Solo cuenta si embedding_attempts sigue siendo el que vio el worker: un
-- mismo track que llegó dos veces (cola y rescan) no consume dos intentos.
-- name: MarkEmbeddingAttemptFailed :exec
UPDATE song_metadata
SET embedding_attempts = embedding_attempts + 1,
    next_embedding_attempt_at = NOW() + make_interval(secs => sqlc.arg(retry_in_seconds)::float8)
WHERE track_id = sqlc.arg(track_id)
  AND pending_embedding = TRUE
  AND embedding_attempts = sqlc.arg(attempts)::int;

-- Medianas del catálogo para imputar los audio features que FreqBlog
-- devuelve nulos (speechiness, liveness y a veces instrumentalness).
-- name: GetCatalogFeatureMedians :one
SELECT
    coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY danceability), 0)::float8 AS danceability,
    coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY energy), 0)::float8 AS energy,
    coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY loudness), 0)::float8 AS loudness,
    coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY speechiness), 0)::float8 AS speechiness,
    coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY acousticness), 0)::float8 AS acousticness,
    coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY instrumentalness), 0)::float8 AS instrumentalness,
    coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY liveness), 0)::float8 AS liveness,
    coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY valence), 0)::float8 AS valence,
    coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY tempo), 0)::float8 AS tempo,
    coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY mode), 0)::float8 AS mode
FROM song_metadata;
```

---

### 4.4 Cliente de Spotify e Importación Transaccional

**Cliente:** `internal/adapters/secondary/spotify/client.go` (implementa `ports.MusicProvider`).

- **Token de aplicación:** `POST https://accounts.spotify.com/api/token` con `Authorization: Basic base64(client_id:client_secret)` y `grant_type=client_credentials`.
- **Caché del token:** protegida por un `sync.RWMutex` con doble comprobación. El token se renueva si le quedan menos de 60 s; ante un `401` se invalida y la petición se reintenta una vez.
- **Búsqueda:** `GET /v1/search?type=track|artist|album&q=...&limit=10&offset=...`, paginando hasta completar el `limit` pedido. Desde febrero de 2026, en Development Mode el máximo es 10 por página.
- **Discografía (SEARCH-02):**
  - `GET /v1/artists/{id}/albums?include_groups=album,single`: 10 por página como máximo; con `limit=50` responde 400.
  - `GET /v1/albums/{id}`: trae el álbum y sus primeras 50 pistas. El resto se pide a `GET /v1/albums/{id}/tracks` (50 por página). Las pistas vienen simplificadas: sin ISRC ni `popularity`, con `disc_number` y `track_number`.
  - *Get Artist's Top Tracks* responde **403** en Development Mode (comprobado 2026-11-17).
  - El servicio (`internal/core/services/artist_discography.go`) llama a estos endpoints dentro del presupuesto `SEARCH_ENRICH_BUDGET`. Las marcas `artists.albums_synced_at` y `artists.tracks_synced_at` se renuevan cada 7 días (`DiscographyTTL`); `albums.tracks_synced_at` se marca una sola vez, también si Spotify responde 404. Las llamadas simultáneas sobre el mismo artista o álbum se juntan con `singleflight`. Si Spotify falla, no se marca nada y se responde lo que hay en el catálogo.
- **`429 Too Many Requests`:** si `Retry-After` es ≤ 5 s, espera y reintenta una vez; si es mayor, devuelve el error.
- **Mapeo:**
  - artista principal (`artists[0]`);
  - álbum, con el año tomado de `release_date` y la imagen más ancha;
  - `external_ids.isrc`.
- **Campos opcionales:** `popularity` ya no viene en Development Mode y queda `null`. Los tracks de Spotify no traen género, así que `genre` también queda `null`.
- **Credenciales opcionales:** sin `SPOTIFY_CLIENT_ID` y `SPOTIFY_CLIENT_SECRET`, la búsqueda funciona solo con el catálogo local y el servidor lo avisa en el log al arrancar.

**Importación:** `internal/adapters/secondary/postgres/catalog_importer.go` (implementa `ports.CatalogImporter`). Cada búsqueda importa en **una transacción** (`BeginTx` + `sqlc.New(tx)`) con este orden por canción: artista → álbum (con su artista) → canción. Un error hace rollback de todo el lote.

Regla para resolver el artista (`upsertArtist`):
1. Si ya existe un artista con ese `spotify_id`, se actualiza. Los artistas simplificados no traen géneros, popularidad ni imagen; en ese caso se conservan los valores conocidos.
2. Si no, se **reclama** el artista del CSV con el mismo `name` y `spotify_id IS NULL` (`ClaimArtistByName`, con `FOR UPDATE SKIP LOCKED`) y se le asigna el `spotify_id`.
3. Si tampoco hay ninguno libre, se inserta un artista nuevo. Así, los homónimos de Spotify quedan como filas separadas.

---

### 4.5 Worker de Embeddings con FreqBlog

**Cliente:** `internal/adapters/secondary/freqblog/client.go` (implementa `ports.AudioFeaturesProvider`).

- `GET https://api.freqblog.com/v1/audio-features?ids=<hasta 100 ISRC o Spotify IDs>` con la cabecera `X-Api-Key: $FREQBLOG_API_KEY`.
- La respuesta tiene la forma de Spotify (`{"audio_features": [obj | null, ...]}`) y respeta el orden de la entrada. FreqBlog cobra solo por cada ID resuelto; el plan gratuito incluye 1.000 por mes.
- Campos que FreqBlog no mide en sus análisis propios:
  - `speechiness` y `liveness` llegan en `null`;
  - `instrumentalness` llega en `null` si el modelo aún no procesó la canción;
  - `time_signature` siempre se asume 4, así que se descarta;
  - `key = -1` (no detectada) se guarda como `NULL`.
- Los errores (`401`, `429`, red) se devuelven como `*freqblog.APIError` e incluyen el `Retry-After` si viene.

**Worker:** `internal/core/services/audio_features_worker.go`.

- **Cola:** canal de 5.000 `EmbeddingJob{TrackID, ISRC, Attempts}`. `Enqueue` no bloquea: si la cola está llena descarta el job, que sigue con `pending_embedding = TRUE` en la BD.
- **Lotes:** se envían al juntar **50 canciones** o cada **2 s**. El búfer deduplica por `track_id`.
- **Duplicados:** una canción puede llegar por la cola (búsqueda) y por el rescan. El worker recuerda durante 1 h las canciones ya procesadas y descarta las que vuelven a llegar por la cola, para no gastar cuota de FreqBlog dos veces. Además, `MarkEmbeddingAttemptFailed` solo suma si `embedding_attempts` sigue siendo el que vio el job (control optimista), así que un mismo fallo nunca cuenta doble.
- **Reanudación:** al arrancar y cada **1 min** lista con `ListPendingEmbeddingTracks` hasta 500 pendientes con `embedding_attempts < 5` cuyo `next_embedding_attempt_at` ya venció. Así recupera lo que quedó de una ejecución anterior y lo que se descartó por cola llena. El búfer deduplica por `track_id`, y lo que el worker ya procesó no se vuelve a consultar aunque llegue otra vez por la cola.
- **Sin resultado (`null`):** `MarkEmbeddingAttemptFailed` suma un intento y programa el siguiente con backoff `30 s · 2^intentos` (30 s, 1 min, 2 min, 4 min, 8 min). Tras **5 intentos** la canción deja de reintentarse y queda con `pending_embedding = TRUE`.
- **Error del proveedor:** el worker se pausa durante `Retry-After` o, si no viene, 1 min. **No consume intentos** y el lote se reintenta completo.
- **Vector:** se calcula en `BuildEmbedding`, con la misma normalización MinMax que la ingesta histórica:

  $$\text{loudness\_norm} = \frac{\text{loudness} + 58.1}{6.172 + 58.1} \qquad \text{tempo\_norm} = \frac{\text{tempo}}{250}$$

  $$\text{vector}(10) = [\text{danceability}, \text{energy}, \text{loudness\_norm}, \text{speechiness}, \text{acousticness}, \text{instrumentalness}, \text{liveness}, \text{valence}, \text{tempo\_norm}, \text{mode}]$$

  - **Imputación:** si un atributo llega nulo, se usa la mediana de esa columna en `song_metadata` (`GetCatalogFeatureMedians`, calculada una vez al arrancar el worker). En la columna acústica se guarda `NULL`; solo el vector lleva el valor imputado.
  - Cada componente se acota a $[0, 1]$.
- **Apagado elegante:** al cancelarse el contexto, el worker vacía el canal, envía el búfer con un plazo de 10 s y solo entonces `cmd/server.go` cierra el pool.
- **Sin clave:** si `FREQBLOG_API_KEY` no está definida, el worker no arranca y las canciones importadas quedan pendientes.

> **Limitación conocida:** los valores de FreqBlog salen de modelos propios y **no están en la misma escala que los de Spotify** (su energía tiene mediana ≈ 0.65 y su valencia ≈ 0.48). Los embeddings de las canciones importadas son aproximados y no del todo comparables con los 1.16M del CSV. Conviene tenerlo en cuenta al evaluar las recomendaciones.

---

### 4.6 Núcleo: `MusicService`

`internal/core/services/music_service.go` depende solo de los puertos (`ports.CatalogStore`, `CatalogImporter`, `MusicProvider` y `EmbeddingQueue`).

- **`Search(ctx, q, type, limit)`:**
  - Valida: `q` no vacío y de ≤ 200 caracteres; `type` ∈ {`track`, `artist`, `album`}, `track` por defecto; `limit` entre 1 y 50, 20 por defecto.
  - Aplica el flujo de §4.1.
- **`GetTrack(id)`:** acepta un entero positivo (id local) o un ID de Spotify (base62 de 22 caracteres). `audio_features` es `null` si la canción todavía no tiene ninguno.
- **`GetArtist(id)` / `GetAlbum(id)`:** aceptan un UUID local o un ID de Spotify. El detalle del álbum incluye sus pistas (`tracks`); desde SEARCH-02, si hay menos que `total_tracks`, las completa con Spotify una sola vez (§4.4).
- **`ArtistTracks(id, limit)` / `ArtistAlbums(id, limit)` (SEARCH-02, `artist_discography.go`):** `limit` de 1 a 50, 20 por defecto; `ErrNotFound` si el artista no existe. `ArtistAlbums` sincroniza los álbumes con Spotify cada `DiscographyTTL` (7 días). `ArtistTracks` responde las canciones del catálogo por `popularity` y, si hay menos que `limit`, las completa con las pistas de hasta 5 álbumes recientes (`maxAlbumsToFill`). Ambos trabajan dentro de `SEARCH_ENRICH_BUDGET` y, si Spotify falla, responden lo que hay en el catálogo.

Errores de dominio nuevos: `ErrNotFound` (404) y `ErrMusicProviderUnavailable` (502). Los de validación reutilizan `*ValidationError` (400).

---

### 4.7 Adaptadores HTTP Chi: Endpoints de Música Protegidos con JWT

Las rutas están en el grupo protegido por `AuthMiddleware` (`router.go`), en `handlers_music.go`. Las respuestas serializan directamente los tipos de `domain`, como ya hacía `UserProfile`, así que no hay DTOs nuevos.

| Método | Ruta | Descripción |
|---|---|---|
| `GET` | `/api/v1/music/search?q=&type=&limit=` | Búsqueda cache-through |
| `GET` | `/api/v1/music/tracks/{id}` | Detalle, audio features y estado del embedding |
| `GET` | `/api/v1/music/artists/{id}` | Detalle del artista |
| `GET` | `/api/v1/music/artists/{id}/tracks?limit=` | Canciones del artista (SEARCH-02) |
| `GET` | `/api/v1/music/artists/{id}/albums?limit=` | Álbumes y sencillos del artista (SEARCH-02) |
| `GET` | `/api/v1/music/albums/{id}` | Detalle del álbum con sus pistas |

| Error | HTTP | Mensaje |
|---|---|---|
| `*ValidationError`, `limit` no numérico | 400 | detalle |
| `ErrNotFound` | 404 | `no encontrado` |
| `ErrMusicProviderUnavailable` | 502 | `servicio de música no disponible` |
| otros | 500 | `error interno` |

#### Configuración (`.env`)

| Variable | Requerida | Default | Uso |
|---|---|---|---|
| `SPOTIFY_CLIENT_ID` / `SPOTIFY_CLIENT_SECRET` | No (ambas o ninguna) | — | Respaldo de la búsqueda en Spotify |
| `FREQBLOG_API_KEY` | No | — | Worker de embeddings |
| `SEARCH_FALLBACK_THRESHOLD` | No | `0.8` | Puntaje local mínimo, en $(0, 1]$, para no consultar Spotify |
| `SEARCH_ENRICH_BUDGET` | No | `2s` | Espera máxima de la búsqueda para completar imágenes con Spotify (§4.8) |

#### Pruebas (`make test`)

- `services/music_service_test.go`:
  - cache-hit;
  - consulta a Spotify por 0 resultados y por puntaje bajo, con encolado del ISRC;
  - degradación cuando Spotify o la importación fallan;
  - proveedor no configurado;
  - validaciones;
  - resolución de IDs y 404;
  - pistas del álbum.
- `services/audio_features_worker_test.go`:
  - fórmula del vector, imputación y acotado;
  - lote por tamaño y por tiempo;
  - backoff al no haber resultado;
  - un 429 no consume intentos;
  - reanudación al arrancar;
  - el shutdown envía el búfer;
  - cola llena y canciones con intentos agotados.
- `spotify/client_test.go` (con `httptest`):
  - mapeo;
  - caché y renovación del token;
  - paginación de 10 en 10;
  - 429 con espera corta y larga;
  - 401 → token nuevo;
  - credenciales inválidas.
- `freqblog/client_test.go` (con `httptest`):
  - mapeo de `null` y de `key = -1`;
  - lotes de 100;
  - 429 con `Retry-After`;
  - 401.

---

### 4.8 Imágenes en la Búsqueda: Enriquecimiento con Spotify

**Problema.** La barra de búsqueda mostraba los resultados sin imagen, salvo que la imagen ya estuviera en la BD:

- `Track` no tenía campos de imagen, aunque la portada se guardaba al importar.
- Los artistas que llegan dentro de una canción o un álbum vienen "simplificados" (sin imagen), y los del CSV nunca tuvieron.
- Las canciones del CSV no tienen álbum.
- Un cache-hit local nunca consulta Spotify, así que nada de esto se completaba.

**Respuesta.** Cada canción expone `album_image_url` y `artist_image_url` (con `LEFT JOIN` a `albums` y `artists`), y la búsqueda completa lo que falta **antes de responder**.

**Restricción de Spotify.** En febrero de 2026 Spotify eliminó, para las apps en Development Mode, los endpoints por lotes (*Get Several Artists/Albums/Tracks*). Hay que hacer una llamada por ID:

| Falta | Llamada | Efecto |
|---|---|---|
| Imagen de un artista con `spotify_id` | `GET /v1/artists/{id}` | Guarda `image_url`, `genres` y `popularity`, y marca `enriched_at` (aunque no haya imagen) |
| Álbum de una canción del CSV | `GET /v1/tracks/{id}` | Se importa con `ImportTracks`: crea el álbum con su portada, reclama al artista del CSV por nombre y enlaza `album_id`/`artist_id` sin pisar los datos históricos. Después encadena la imagen del artista |

Las portadas de las canciones del fallback de Spotify ya vienen en `/v1/search`: no cuestan llamadas extra.

**Ruta síncrona** (`CatalogEnricher.Resolve`, llamada desde `MusicService.enrichResults`):

- Corre sobre el resultado final, sea local o de Spotify. La falta de imágenes no cambia la decisión de consultar el fallback.
- Los jobs se deduplican por ID: 20 canciones del mismo artista generan una sola llamada. Corren en paralelo, como máximo **8 a la vez**.
- El presupuesto total es `SEARCH_ENRICH_BUDGET` (**2 s**). Al vencer, la búsqueda responde con lo que haya; lo pendiente sale en `null` y pasa al worker.
- Ante un 429 con `Retry-After` no se lanzan más llamadas en esa búsqueda.
- Las escrituras en la BD posteriores a una respuesta de Spotify usan un contexto propio (5 s) para no perder una llamada ya hecha si el presupuesto vence justo después.
- Un fallo del enriquecimiento nunca hace fallar la búsqueda.

**Detalle de canción (HOME-02).** `GET /music/tracks/{id}` (`MusicService.GetTrack`) usa la misma ruta síncrona: si a la canción le falta álbum o foto del artista, pide los mismos jobs dentro del presupuesto. Si la canción se enlazó, se **relee la fila** para devolver `album_id`, `artist_id`, `album_title` y `album_image_url` actualizados (`ImportedSong` no trae los IDs locales). Lo hacen también `/home` (§9) mediante el helper compartido `track_enrichment.go`. `ResolveTarget` (calificar o reseñar) usa la misma consulta `GetTrack` pero **no** enriquece: escribir un voto no debe esperar a Spotify. Las reseñas sí completan las imágenes, pero al armar la respuesta (`SummarizeTarget`, §6.4), no al resolver el objetivo. `GET /music/artists/{id}` también pide la imagen del artista si falta (`GetArtist` ahora lee `enriched_at` y `enrich_attempts`).

No hay *backfill* en lote: sin endpoints por lotes, enlazar las 1.16M canciones del CSV costaría una llamada por canción. Se enlazan cuando alguien las ve (búsqueda, `/home` o detalle).

**Cuándo no se vuelve a llamar:**

- un artista con `enriched_at`;
- un artista o una canción con **5 errores** del proveedor (`enrich_attempts` / `link_attempts`, con backoff `30 s · 2^intentos`);
- una canción que Spotify no encuentra (404): se agotan sus intentos de inmediato.

Los cortes por presupuesto y los 429 no consumen intentos.

**Worker de respaldo** (`catalog_enrichment_worker.go`):

- Recibe lo que no terminó dentro del presupuesto. `Enqueue` no bloquea; la cola admite 5.000 jobs.
- Toma lotes de 20 y los pasa por `FilterArtistsForEnrichment` / `FilterSongsForLinking`. Lo que no pasa el filtro se descarta: ya está enriquecido o enlazado, sin intentos o con el reintento sin vencer.
- Procesa **en serie**, con 250 ms entre llamadas, para no competir con las búsquedas por la cuota. Ante un 429 se pausa durante `Retry-After`; ante otro error, 1 min.
- Trabaja bajo demanda: no relee la BD. Si un job se pierde (cola llena, reinicio), la próxima búsqueda que muestre la entidad lo vuelve a intentar.

**Esquema** (`20261111000007_add_catalog_enrichment.sql`):

- `artists`: `enriched_at`, `enrich_attempts` y `next_enrich_attempt_at`.
- `song_metadata`: `link_attempts` y `next_link_attempt_at`.
- Los `DEFAULT` constantes no reescriben las 1.16M filas.

**Pruebas:**

- `music_service_test.go`:
  - la imagen del artista llega en la misma respuesta;
  - una canción del CSV se enlaza y encadena a su artista;
  - deduplicación;
  - presupuesto vencido → `null` y worker;
  - 429;
  - artistas ya enriquecidos o sin intentos;
  - búsqueda de artistas;
  - 404 de una canción;
  - imágenes del fallback;
  - detalle de canción: enlace del CSV con relectura, ya enlazada sin llamadas, sin Spotify, presupuesto vencido, y `ResolveTarget` sin llamadas.
- `catalog_enrichment_worker_test.go`:
  - solo se consulta lo que pasa el filtro;
  - encadenamiento;
  - pausa por 429 sin consumir intentos;
  - 404;
  - error del proveedor;
  - jobs ya procesados.
- `spotify/client_test.go`:
  - mapeo de `GetArtist`/`GetTrack`;
  - 404/400 → `ErrNotFound`;
  - `Retry-After`.

---

## 5. AUTH-02: Recuperación de Contraseña y Verificación de Correo

Figma muestra "¿Olvidaste tu contraseña?" en Iniciar sesión, pero no había endpoints de recuperación. Esta fase los añade, junto con la verificación del correo al registrarse.

### 5.1 Contrato HTTP

| Endpoint | Autenticación | Body | Respuestas |
|---|---|---|---|
| `POST /auth/password/forgot` | ninguna (máx. 3 enlaces/h por usuario) | `{ "email" }` | Siempre `200 { "message" }`; `400` si falta `email` |
| `POST /auth/password/reset` | token de recuperación del correo | `{ "token", "password" }` | `200` · `400` contraseña inválida · `401 "token inválido o expirado"` |
| `POST /auth/email/verify` | token de verificación del correo | `{ "token" }` | `200` · `401 "token inválido o expirado"` |
| `POST /auth/email/verify/resend` | Bearer | — | `200` (también si ya está verificado o se superó el límite) |

`forgot` no puede exigir credenciales, porque quien la usa no las tiene. `reset` y `verify` se autentican con el token de un solo uso que llega por correo. El perfil (`register`, `login`, `me`) incluye `email_verified`.

### 5.2 Esquema: `create_user_email_tokens_and_outbox`

- `users.email_verified_at TIMESTAMPTZ`. La migración marca como verificadas las cuentas existentes, y el seed también.
- `user_email_tokens (user_id, purpose, token_hash, expires_at, used_at)`:
  - `purpose` es el enum `email_token_purpose` (`password_reset` | `email_verification`). Toda consulta filtra por él, así que un token de verificación no sirve para el reset.
  - Solo se guarda el SHA-256 del token, igual que en `refresh_tokens`.
  - `ConsumeEmailToken` es un único `UPDATE … WHERE used_at IS NULL AND expires_at > NOW() RETURNING user_id`, así que dos peticiones concurrentes no pueden usar el mismo token.
- `email_outbox (to_address, subject, text_body, html_body, attempts, next_attempt_at, sent_at, failed_at, last_error)`, con un índice parcial sobre los pendientes.

### 5.3 Flujos

- **forgot** (`AccountEmailService.ForgotPassword`):
  - Normaliza el email. Si no existe o se superó el límite, no hace nada.
  - Si no, genera un token aleatorio (64 bytes, base64url) y, en **una transacción** (`postgres.AccountTx.IssueEmailToken`), invalida los enlaces pendientes, guarda el hash y encola el correo.
  - El handler responde lo mismo incluso ante un error interno, que solo se registra en el log.
- **reset**:
  - Valida la contraseña (`validatePassword`) y la hashea con bcrypt.
  - En una transacción:
    1. Consume el token.
    2. Actualiza la contraseña y marca el email como verificado.
    3. Revoca todos los refresh tokens y aplica el corte global de access tokens (`user_access_revocations`).
    4. Encola el aviso "Tu contraseña de JunkBox se cambió".
  - Una contraseña inválida no consume el token.
- **verificación**:
  - `AuthService.Register` llama a `SendVerification` tras crear el usuario. Si eso falla, el registro no falla: se puede reenviar.
  - `verify` consume el token y marca `email_verified_at`.
  - `resend` emite un enlace nuevo con el mismo límite de 3/h.

Los enlaces son `FRONTEND_URL/restablecer-contrasena#token=…` (30 min) y `FRONTEND_URL/verificar-correo#token=…` (24 h). El token va en el fragmento para que no llegue a logs ni al `Referer`. Las plantillas (texto + HTML) están en `internal/core/services/templates/` y se embeben con `embed`.

### 5.4 Envío de Correos: Outbox, SMTP, Mailpit y Resend

- **Outbox:** `EmailOutboxWorker` toma lotes de 10 cada 5 s con `SELECT … FOR UPDATE SKIP LOCKED` y marca el resultado en la misma transacción, así un correo no se envía dos veces.
  - Si un envío falla, reintenta con backoff de `30 s · 2^(intentos-1)` y lo marca como fallido tras 5 intentos.
  - La entrega es "al menos una vez": si el proceso muere entre el envío y el commit, el correo se reenvía.
  - La purga horaria borra los correos resueltos de más de 24 h (contienen enlaces con token) y los tokens expirados.
- **Drivers** (`MAIL_DRIVER`):
  - `log` (por defecto): escribe el correo en la consola.
  - `smtp`: adaptador `internal/adapters/secondary/smtp`, con `wneessen/go-mail`.
- **Desarrollo:** `make db-up` levanta **Mailpit** (`axllent/mailpit`, SMTP en `127.0.0.1:1025`, bandeja web en http://localhost:8025). La plantilla `.env.template` ya apunta a él.
- **Producción:** **Resend** por SMTP (`smtp.resend.com:587`, STARTTLS, usuario `resend`, contraseña = API key) con un dominio verificado (SPF/DKIM). Cambiar de proveedor es cambiar variables de entorno.

### 5.5 Decisiones

| Tema | Decisión | Motivo |
|---|---|---|
| Proveedor | Resend vía SMTP genérico | Entregabilidad de un proveedor transaccional sin atarse a su API; el mismo adaptador sirve para Mailpit. |
| Encolado | Outbox en PostgreSQL | Los correos sobreviven a reinicios y caídas del proveedor, y se encolan en la misma transacción que el token. |
| Verificación | No bloqueante | Bloquear el login complicaría el onboarding. Pendiente de confirmar con Producto. |
| Reset | Cierra todas las sesiones | Si alguien más tenía acceso a la cuenta, lo pierde. |
| Pantallas | Pendientes en Figma | "Recuperar contraseña", "Restablecer contraseña" y "Verificar correo" (leen `#token`), y el aviso "verifica tu correo" con botón de reenviar. |

---

## 6. Fase 4: Módulo de Calificaciones y Reseñas (WBS 1.3.3 y 1.3.4)

Esta fase implementa los entregables **1.3.3 (Desarrollo del módulo de calificaciones)** y **1.3.4 (Desarrollo del módulo de reseñas)** del WBS de Junkbox:
- Calificación de **0.5 a 5.0 estrellas en pasos de 0.5** (medias estrellas).
- Reseña textual que se puede publicar con o sin calificación.
- Soporte para **3 objetivos de catálogo**: canciones (`song_metadata`), álbumes (`albums`) y artistas (`artists`), con integridad referencial mediante claves foráneas mutuamente excluyentes (arco exclusivo con `CHECK`).
- **Número de votos y promedio** (`ratings_count`, `avg_rating`) mantenidos por un trigger de PostgreSQL en la misma transacción que el voto, sin recorrer la tabla (latencia muy por debajo de 1 segundo, criterio SMART).

---

### 6.1 Arquitectura del Módulo y Modelo Relacional

```mermaid
erDiagram
    USERS ||--o{ RATINGS : "asigna (0.5 a 5.0)"
    USERS ||--o{ REVIEWS : "redacta"

    RATINGS }o--o| SONG_METADATA : "califica canción"
    RATINGS }o--o| ALBUMS : "califica álbum"
    RATINGS }o--o| ARTISTS : "califica artista"

    REVIEWS }o--o| SONG_METADATA : "opina sobre canción"
    REVIEWS }o--o| ALBUMS : "opina sobre álbum"
    REVIEWS }o--o| ARTISTS : "opina sobre artista"

    SONG_METADATA {
        int id PK
        int ratings_count "Trigger"
        numeric ratings_sum "Trigger"
        numeric avg_rating "Trigger, NULL sin votos"
    }

    ALBUMS {
        uuid id PK
        int ratings_count "Trigger"
        numeric ratings_sum "Trigger"
        numeric avg_rating "Trigger, NULL sin votos"
    }

    ARTISTS {
        uuid id PK
        int ratings_count "Trigger"
        numeric ratings_sum "Trigger"
        numeric avg_rating "Trigger, NULL sin votos"
    }
```

#### Reglas de Integridad y Diseño
1. **Arco exclusivo:** en `ratings` y en `reviews`, exactamente una de `song_id`, `album_id` y `artist_id` es no nula (`CHECK (num_nonnulls(...) = 1)`).
2. **Unicidad por usuario:** un usuario tiene como máximo **1 voto** y **1 reseña** por objetivo (índices únicos parciales). Votar de nuevo reemplaza el puntaje (`UPSERT`); una segunda reseña se rechaza con `409`, y para cambiarla se usa `PUT`.
3. **Escala:** `0.5 <= score <= 5.0` y `score * 2 = trunc(score * 2)` (múltiplo de 0.5). Cero estrellas no es un voto válido.
4. **Reseña y voto no van enlazados:** `reviews` no tiene `rating_id`. El puntaje que acompaña a una reseña (`rating_score`) es el voto **actual** del autor sobre el mismo objetivo, obtenido con un `LEFT JOIN` por usuario y objetivo. Así no hay enlaces que queden huérfanos: si el autor borra su voto, la reseña muestra `null`; si vuelve a calificar, muestra el nuevo puntaje.
5. **Sin votos ≠ promedio 0:** `avg_rating` es `NULL` mientras `ratings_count = 0`.
6. **`likes_count`:** columna reservada para una fase futura; por ahora siempre vale 0 y no hay endpoints de likes.

#### Estadísticas por deltas
El trigger no recalcula `AVG(score)` sobre la tabla. Suma o resta el voto que cambia (`ratings_count ± 1`, `ratings_sum ± score`) y deriva `avg_rating = round(ratings_sum / ratings_count, 2)`. Así, cada voto cuesta O(1), y votos concurrentes sobre el mismo objetivo no se pisan: el `UPDATE` bloquea la fila del objetivo y, en `READ COMMITTED`, se reevalúa sobre la versión más reciente. Recalcular con `SELECT AVG(...)` en la sentencia sí podía perder votos concurrentes, porque cada transacción no ve el voto aún no confirmado de la otra.

---

### 6.2 Migración de Base de Datos: `create_ratings_and_reviews`

Ubicación: `db/migrations/20261104000006_create_ratings_and_reviews.sql`. Los `DEFAULT` constantes de las columnas nuevas no reescriben las 1.16M filas de `song_metadata`. El `Down` borra las tablas, las funciones y las columnas, pero nunca la tabla `song_metadata`.

```sql
-- +goose Up

-- Estadísticas desnormalizadas de calificaciones en el catálogo. Las mantiene
-- el trigger de ratings con deltas (no recorre la tabla en cada voto).
-- avg_rating es NULL mientras no haya votos. Los DEFAULT constantes no
-- reescriben las 1.16M filas de song_metadata.
ALTER TABLE song_metadata
    ADD COLUMN ratings_count INT NOT NULL DEFAULT 0,
    ADD COLUMN ratings_sum NUMERIC(12,1) NOT NULL DEFAULT 0,
    ADD COLUMN avg_rating NUMERIC(3,2);

ALTER TABLE albums
    ADD COLUMN ratings_count INT NOT NULL DEFAULT 0,
    ADD COLUMN ratings_sum NUMERIC(12,1) NOT NULL DEFAULT 0,
    ADD COLUMN avg_rating NUMERIC(3,2);

ALTER TABLE artists
    ADD COLUMN ratings_count INT NOT NULL DEFAULT 0,
    ADD COLUMN ratings_sum NUMERIC(12,1) NOT NULL DEFAULT 0,
    ADD COLUMN avg_rating NUMERIC(3,2);

-- Calificaciones: de 0.5 a 5.0 estrellas en pasos de 0.5. Cada fila apunta a
-- exactamente uno de canción, álbum o artista (arco exclusivo).
CREATE TABLE ratings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    song_id INT REFERENCES song_metadata(id) ON DELETE CASCADE,
    album_id UUID REFERENCES albums(id) ON DELETE CASCADE,
    artist_id UUID REFERENCES artists(id) ON DELETE CASCADE,
    score NUMERIC(2,1) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT ratings_single_target CHECK (num_nonnulls(song_id, album_id, artist_id) = 1),
    CONSTRAINT ratings_score_range CHECK (score >= 0.5 AND score <= 5.0 AND score * 2 = trunc(score * 2))
);

-- Un voto por usuario y objetivo (destino de los ON CONFLICT). El objetivo va
-- primero para que el mismo índice sirva al borrado en cascada del catálogo.
CREATE UNIQUE INDEX idx_ratings_song_user ON ratings(song_id, user_id) WHERE song_id IS NOT NULL;
CREATE UNIQUE INDEX idx_ratings_album_user ON ratings(album_id, user_id) WHERE album_id IS NOT NULL;
CREATE UNIQUE INDEX idx_ratings_artist_user ON ratings(artist_id, user_id) WHERE artist_id IS NOT NULL;
CREATE INDEX idx_ratings_user_id ON ratings(user_id);

CREATE TRIGGER trigger_ratings_updated_at
BEFORE UPDATE ON ratings
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

-- Reseñas: texto sobre un objetivo, una por usuario y objetivo. El puntaje
-- que se muestra junto a la reseña es el voto actual del autor sobre el mismo
-- objetivo (se obtiene con un JOIN; no hay enlace rating_id que pueda quedar
-- huérfano). likes_count queda reservado para una fase futura.
CREATE TABLE reviews (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    song_id INT REFERENCES song_metadata(id) ON DELETE CASCADE,
    album_id UUID REFERENCES albums(id) ON DELETE CASCADE,
    artist_id UUID REFERENCES artists(id) ON DELETE CASCADE,
    title VARCHAR(200),
    content TEXT NOT NULL,
    likes_count INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT reviews_single_target CHECK (num_nonnulls(song_id, album_id, artist_id) = 1),
    CONSTRAINT reviews_content_length CHECK (char_length(btrim(content)) BETWEEN 5 AND 5000)
);

CREATE UNIQUE INDEX idx_reviews_song_user ON reviews(song_id, user_id) WHERE song_id IS NOT NULL;
CREATE UNIQUE INDEX idx_reviews_album_user ON reviews(album_id, user_id) WHERE album_id IS NOT NULL;
CREATE UNIQUE INDEX idx_reviews_artist_user ON reviews(artist_id, user_id) WHERE artist_id IS NOT NULL;
CREATE INDEX idx_reviews_song_created ON reviews(song_id, created_at DESC) WHERE song_id IS NOT NULL;
CREATE INDEX idx_reviews_album_created ON reviews(album_id, created_at DESC) WHERE album_id IS NOT NULL;
CREATE INDEX idx_reviews_artist_created ON reviews(artist_id, created_at DESC) WHERE artist_id IS NOT NULL;
CREATE INDEX idx_reviews_user_id ON reviews(user_id);

CREATE TRIGGER trigger_reviews_updated_at
BEFORE UPDATE ON reviews
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

-- adjust_rating_stats suma (o resta) un voto a las estadísticas del objetivo.
-- El UPDATE bloquea la fila del objetivo y, en READ COMMITTED, se reevalúa
-- sobre la versión más reciente: votos concurrentes no se pisan.
-- +goose StatementBegin
CREATE FUNCTION adjust_rating_stats(p_song INT, p_album UUID, p_artist UUID, p_count INT, p_sum NUMERIC)
RETURNS VOID AS $$
BEGIN
    IF p_song IS NOT NULL THEN
        UPDATE song_metadata
        SET ratings_count = ratings_count + p_count,
            ratings_sum = ratings_sum + p_sum,
            avg_rating = round((ratings_sum + p_sum) / nullif(ratings_count + p_count, 0), 2)
        WHERE id = p_song;
    ELSIF p_album IS NOT NULL THEN
        UPDATE albums
        SET ratings_count = ratings_count + p_count,
            ratings_sum = ratings_sum + p_sum,
            avg_rating = round((ratings_sum + p_sum) / nullif(ratings_count + p_count, 0), 2)
        WHERE id = p_album;
    ELSIF p_artist IS NOT NULL THEN
        UPDATE artists
        SET ratings_count = ratings_count + p_count,
            ratings_sum = ratings_sum + p_sum,
            avg_rating = round((ratings_sum + p_sum) / nullif(ratings_count + p_count, 0), 2)
        WHERE id = p_artist;
    END IF;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION apply_rating_delta()
RETURNS TRIGGER AS $$
BEGIN
    IF TG_OP IN ('UPDATE', 'DELETE') THEN
        PERFORM adjust_rating_stats(OLD.song_id, OLD.album_id, OLD.artist_id, -1, -OLD.score);
    END IF;
    IF TG_OP IN ('INSERT', 'UPDATE') THEN
        PERFORM adjust_rating_stats(NEW.song_id, NEW.album_id, NEW.artist_id, 1, NEW.score);
    END IF;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER trigger_ratings_stats
AFTER INSERT OR DELETE OR UPDATE OF score, song_id, album_id, artist_id ON ratings
FOR EACH ROW
EXECUTE FUNCTION apply_rating_delta();

-- +goose Down
DROP TABLE IF EXISTS reviews;
DROP TABLE IF EXISTS ratings;
DROP FUNCTION IF EXISTS apply_rating_delta();
DROP FUNCTION IF EXISTS adjust_rating_stats(INT, UUID, UUID, INT, NUMERIC);

ALTER TABLE artists
    DROP COLUMN IF EXISTS avg_rating,
    DROP COLUMN IF EXISTS ratings_sum,
    DROP COLUMN IF EXISTS ratings_count;
ALTER TABLE albums
    DROP COLUMN IF EXISTS avg_rating,
    DROP COLUMN IF EXISTS ratings_sum,
    DROP COLUMN IF EXISTS ratings_count;
ALTER TABLE song_metadata
    DROP COLUMN IF EXISTS avg_rating,
    DROP COLUMN IF EXISTS ratings_sum,
    DROP COLUMN IF EXISTS ratings_count;
```

---

### 6.3 Consultas SQL para SQLC (`db/queries/ratings.sql` y `db/queries/reviews.sql`)

`sqlc.yaml` mapea `numeric` a `float64` (`*float64` si es nulable), así que `score`, `rating_score` y `avg_rating` llegan como números y no como `string`.

Los upserts son tres, uno por objetivo, porque cada `ON CONFLICT` necesita su propio índice único parcial. Las lecturas por objetivo usan una sola query con tres parámetros nulables: solo uno llega con valor, y PostgreSQL descarta las comparaciones con `NULL`.

#### `db/queries/ratings.sql`
```sql
-- Calificaciones (Fase 4). Un voto por usuario y objetivo: votar de nuevo
-- reemplaza el puntaje. Hay un upsert por objetivo porque cada ON CONFLICT
-- necesita su propio índice único parcial. El trigger trigger_ratings_stats
-- mantiene ratings_count / avg_rating del objetivo.
-- inserted distingue alta (201) de actualización (200): xmax = 0 solo en la
-- versión de fila recién insertada.

-- name: UpsertSongRating :one
INSERT INTO ratings (user_id, song_id, score)
VALUES (sqlc.arg(user_id), sqlc.arg(song_id)::int, sqlc.arg(score))
ON CONFLICT (song_id, user_id) WHERE song_id IS NOT NULL
DO UPDATE SET score = EXCLUDED.score
RETURNING id, user_id, song_id, album_id, artist_id, score, created_at, updated_at,
    (xmax::text = '0')::bool AS inserted;

-- name: UpsertAlbumRating :one
INSERT INTO ratings (user_id, album_id, score)
VALUES (sqlc.arg(user_id), sqlc.arg(album_id)::uuid, sqlc.arg(score))
ON CONFLICT (album_id, user_id) WHERE album_id IS NOT NULL
DO UPDATE SET score = EXCLUDED.score
RETURNING id, user_id, song_id, album_id, artist_id, score, created_at, updated_at,
    (xmax::text = '0')::bool AS inserted;

-- name: UpsertArtistRating :one
INSERT INTO ratings (user_id, artist_id, score)
VALUES (sqlc.arg(user_id), sqlc.arg(artist_id)::uuid, sqlc.arg(score))
ON CONFLICT (artist_id, user_id) WHERE artist_id IS NOT NULL
DO UPDATE SET score = EXCLUDED.score
RETURNING id, user_id, song_id, album_id, artist_id, score, created_at, updated_at,
    (xmax::text = '0')::bool AS inserted;

-- GetUserRating busca el voto del usuario sobre un objetivo. Solo uno de
-- song_id / album_id / artist_id llega con valor; las comparaciones con NULL
-- se descartan y queda la del índice único correspondiente.
-- name: GetUserRating :one
SELECT id, user_id, song_id, album_id, artist_id, score, created_at, updated_at
FROM ratings
WHERE user_id = sqlc.arg(user_id)
  AND (song_id = sqlc.narg(song_id)::int
       OR album_id = sqlc.narg(album_id)::uuid
       OR artist_id = sqlc.narg(artist_id)::uuid);

-- name: GetRatingByID :one
SELECT id, user_id, song_id, album_id, artist_id, score, created_at, updated_at
FROM ratings
WHERE id = $1;

-- name: DeleteRating :execrows
DELETE FROM ratings WHERE id = $1;
```

#### `db/queries/reviews.sql`
```sql
-- Reseñas (Fase 4). Una por usuario y objetivo; el índice único parcial
-- rechaza la segunda con 23505. rating_score es el voto actual del autor
-- sobre el mismo objetivo (NULL si no calificó).
-- En los filtros por objetivo solo uno de song_id / album_id / artist_id
-- llega con valor; las comparaciones con NULL se descartan.

-- name: CreateReview :one
INSERT INTO reviews (user_id, song_id, album_id, artist_id, title, content)
VALUES (
    sqlc.arg(user_id), sqlc.narg(song_id)::int, sqlc.narg(album_id)::uuid,
    sqlc.narg(artist_id)::uuid, sqlc.narg(title), sqlc.arg(content)
)
RETURNING id;

-- name: GetReviewByID :one
SELECT
    r.id, r.user_id, r.song_id, r.album_id, r.artist_id, r.title, r.content,
    r.likes_count, r.created_at, r.updated_at,
    u.username AS author_username,
    u.display_name AS author_display_name,
    u.avatar_url AS author_avatar_url,
    rat.score AS rating_score
FROM reviews r
JOIN users u ON u.id = r.user_id
LEFT JOIN ratings rat ON rat.user_id = r.user_id
    AND (rat.song_id = r.song_id OR rat.album_id = r.album_id OR rat.artist_id = r.artist_id)
WHERE r.id = $1;

-- name: ListReviewsByTarget :many
SELECT
    r.id, r.user_id, r.song_id, r.album_id, r.artist_id, r.title, r.content,
    r.likes_count, r.created_at, r.updated_at,
    u.username AS author_username,
    u.display_name AS author_display_name,
    u.avatar_url AS author_avatar_url,
    rat.score AS rating_score
FROM reviews r
JOIN users u ON u.id = r.user_id
LEFT JOIN ratings rat ON rat.user_id = r.user_id
    AND (rat.song_id = r.song_id OR rat.album_id = r.album_id OR rat.artist_id = r.artist_id)
WHERE r.song_id = sqlc.narg(song_id)::int
   OR r.album_id = sqlc.narg(album_id)::uuid
   OR r.artist_id = sqlc.narg(artist_id)::uuid
ORDER BY r.created_at DESC, r.id
LIMIT sqlc.arg(max_results) OFFSET sqlc.arg(skip);

-- name: CountReviewsByTarget :one
SELECT count(*)
FROM reviews
WHERE song_id = sqlc.narg(song_id)::int
   OR album_id = sqlc.narg(album_id)::uuid
   OR artist_id = sqlc.narg(artist_id)::uuid;

-- name: UpdateReview :execrows
UPDATE reviews
SET title = sqlc.narg(title), content = sqlc.arg(content)
WHERE id = sqlc.arg(id);

-- name: DeleteReview :execrows
DELETE FROM reviews WHERE id = $1;
```

Además, `GetTrack`, `GetArtist` y `GetAlbum` (`db/queries/catalog.sql`) devuelven `ratings_count` y `avg_rating`, que el detalle del catálogo expone como `"ratings": {"count", "average"}`.

---

### 6.4 Lógica de Negocio y Casos de Uso (`RatingService` y `ReviewService`)

Ubicación: `internal/core/services/rating_service.go` y `review_service.go`. Ambos dependen de los puertos de `internal/core/ports/review_ports.go`: `RatingStore`, `ReviewStore` (implementados por `*sqlc.Queries`), `TargetResolver` y, solo las reseñas, `TargetSummarizer` (los dos últimos los implementa `MusicService`).

#### Resolución del objetivo (`MusicService.ResolveTarget`)
`target_id` admite los mismos formatos que el detalle del catálogo: un entero o un ID de Spotify para canciones, y un UUID o un ID de Spotify para álbumes y artistas. `MusicService.ResolveTarget` reutiliza ese parseo y las queries `GetTrack`, `GetAlbum` y `GetArtist` para obtener el id local. Solo consulta el catálogo local: un ID de Spotify nunca importado devuelve `ErrNotFound` (404). Un `target_type` desconocido devuelve `400`.

#### `RatingService`
- **`Rate`:** valida `score` (obligatorio, de 0.5 a 5.0 y múltiplo de 0.5), resuelve el objetivo y hace el upsert. Devuelve si el voto es nuevo (`xmax = 0` en la fila devuelta), y el handler responde `201` o `200` según el caso.
- **`GetMine`:** el voto del usuario sobre el objetivo, o `ErrNotFound`.
- **`Delete`:** lee el voto por id: `ErrNotFound` si no existe y `ErrForbidden` si es de otro usuario. Después lo borra, y el trigger lo descuenta de las estadísticas.

#### `ReviewService`
- **Validación de texto:** aplica `strings.TrimSpace` a `title` y `content`. `content` debe tener entre 5 y 5000 caracteres (contados en runas; el mismo `CHECK` está en la BD). `title` admite hasta 200 caracteres, y si queda vacío se guarda como `NULL`.
- **`Create`:** resuelve el objetivo e inserta. El `23505` del índice único se traduce a `ErrReviewAlreadyExists` (409).
- **`List`:** `limit` de 1 a 50 (20 por defecto) y `page` desde 1. Devuelve `count` (reseñas de la página) y `total` (todas las del objetivo), de la más reciente a la más antigua.
- **`Update` / `Delete`:** primero leen la reseña para distinguir `404` (no existe) de `403` (es de otro usuario). `Update` reemplaza título y contenido (semántica `PUT`).
- **Resumen del objetivo (HOME-02):** cada reseña devuelve `target.summary` para que `ReviewCard` no pida el detalle. `MusicService.SummarizeTarget` devuelve `*domain.Track` (con el mismo enriquecimiento que `GET /music/tracks/{id}`), `*domain.Album` (sin pistas ni estadísticas, sin la consulta de pistas) o `*domain.Artist` (sin estadísticas, con la imagen completada si falta). `Get` (que también usan `Create` y `Update`) lo resuelve a partir de las columnas del objetivo; `List` lo resuelve **una vez** por página, porque todas las reseñas son del mismo objetivo, y lo repite en `ReviewPage.target` y en cada reseña. Un objetivo inexistente (`ErrNotFound`) deja `summary` fuera; otro error se propaga (500). `summary` es un puntero dentro de `TargetRef` (`any`, `omitempty`), así que las calificaciones, que también usan `TargetRef`, no cambian.

---

### 6.5 Adaptadores HTTP Chi: Endpoints de Calificaciones y Reseñas

Ubicación: `internal/adapters/primary/http/handlers_ratings.go`, `handlers_reviews.go` y `dto/review_dto.go`. **Todas las rutas van en el grupo protegido por `AuthMiddleware`**, igual que `/music/*`: sin sesión tampoco se puede ver el catálogo. La política de CORS (`router.go`) admite ahora `PUT` y `DELETE`.

| Método | Ruta | Éxito | Descripción |
|---|---|---|---|
| `POST` | `/api/v1/ratings` | 201 / 200 | Crea o reemplaza el voto. Body: `target_type`, `target_id`, `score` |
| `GET` | `/api/v1/ratings/my?target_type=&target_id=` | 200 | Voto del usuario sobre el objetivo (404 si no hay) |
| `DELETE` | `/api/v1/ratings/{id}` | 200 | Borra un voto propio |
| `POST` | `/api/v1/reviews` | 201 | Publica la reseña. Body: `target_type`, `target_id`, `title?`, `content` |
| `GET` | `/api/v1/reviews?target_type=&target_id=&limit=&page=` | 200 | Reseñas del objetivo, paginadas |
| `GET` | `/api/v1/reviews/{id}` | 200 | Detalle de una reseña |
| `PUT` | `/api/v1/reviews/{id}` | 200 | Reemplaza `title` y `content` de una reseña propia |
| `DELETE` | `/api/v1/reviews/{id}` | 200 | Borra una reseña propia |

Todas las respuestas usan `target: {"type", "id"}` con el id local, y las reseñas (`POST`, `GET`, `PUT`) devuelven el mismo objeto completo: autor, `rating_score` y timestamps. El formato detallado está en el README (endpoints 15–22).

| Error | HTTP | Mensaje |
|---|---|---|
| `*ValidationError`, JSON inválido, `{id}` no UUID | 400 | detalle |
| `ErrForbidden` | 403 | `no puedes modificar un recurso de otro usuario` |
| `ErrNotFound` | 404 | `no encontrado` |
| `ErrReviewAlreadyExists` | 409 | `ya publicaste una reseña para este objetivo; edítala con PUT` |

---

## 7. Guía de Verificación y Pruebas con cURL

### 1. Levantar Contenedor y Aplicar Migraciones

```bash
make db-up
make migrate-up
make seed-up
make run-server
```

### 2. Probar Registro de Usuario (`POST /api/v1/auth/register`)

```bash
curl -i -X POST http://localhost:8080/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{
    "username": "melomano_pro",
    "email": "melomano@junkbox.local",
    "password": "Password123!",
    "display_name": "Crítico Musical",
    "avatar_url": "https://api.dicebear.com/7.x/bottts/svg?seed=melomano"
  }'
```

_Respuesta esperada: `201 Created` con par de tokens y objeto de usuario (username y email normalizados a minúsculas). Repetir la petición responde `409 Conflict`; un username inválido (ej. `"x"`) responde `400 Bad Request` con el detalle._

---

### 3. Probar Inicio de Sesión (`POST /api/v1/auth/login`)

```bash
curl -i -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{
    "identifier": "cesar_beltran",
    "password": "Password123!"
  }'
```

_Respuesta esperada: `200 OK` retornando `access_token`, `refresh_token`, `expires_in: 900` y datos del perfil de César Beltrán. También funciona con `"identifier": "cesar@junkbox.local"`; una contraseña incorrecta responde `401`._

---

### 4. Consultar Perfil con Access Token (`GET /api/v1/auth/me`)

```bash
ACCESS_TOKEN="<pegar_token_aqui>"

curl -i -X GET http://localhost:8080/api/v1/auth/me \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

_Respuesta esperada: `200 OK` con `id`, `username`, `email`, `display_name`, `avatar_url` y `created_at`. Sin cabecera `Authorization` responde `401`._

---

### 5. Probar Rotación de Refresh Token (`POST /api/v1/auth/refresh`)

```bash
REFRESH_TOKEN="<pegar_refresh_token_aqui>"

curl -i -X POST http://localhost:8080/api/v1/auth/refresh \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d "{ \"refresh_token\": \"$REFRESH_TOKEN\" }"
```

_Respuesta esperada: `200 OK` con nuevo par de tokens. El access token enviado (la llave vieja, aunque haya expirado) queda revocado: usarlo en `/auth/me` responde `401`. Sin cabecera `Authorization`, o con un access de otro usuario, responde `401` y el refresh token no se gasta. Si se reintenta enviar el refresh token viejo, debe responder `401 Unauthorized` (`refresh token reutilizado; sesión revocada`). Al revocarse toda la familia, el refresh token **nuevo** también queda inválido y hay que volver a hacer login._

---

### 6. Probar Logout con Revocación Inmediata (`POST /api/v1/auth/logout`)

```bash
curl -i -X POST http://localhost:8080/api/v1/auth/logout \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d "{ \"refresh_token\": \"$REFRESH_TOKEN\", \"all_sessions\": false }"
```

_Respuesta esperada: `200 OK` con mensaje `{"message": "sesión cerrada"}`._

_Si inmediatamente se vuelve a intentar `GET /api/v1/auth/me` con ese mismo `$ACCESS_TOKEN`, debe retornar `401 Unauthorized` porque el token ha quedado registrado en la denylist (`revoked_access_tokens`)._

> Usa un `ACCESS_TOKEN`/`REFRESH_TOKEN` de un login nuevo: si en el paso 5 se probó el reuso, esa familia ya quedó revocada (el logout igual responde 200 por ser idempotente).

---

### 7. Probar Cierre de Todas las Sesiones (`all_sessions: true`)

Inicia sesión dos veces con el mismo usuario (sesiones A y B) y cierra la sesión A con `all_sessions: true`:

```bash
curl -i -X POST http://localhost:8080/api/v1/auth/logout \
  -H "Authorization: Bearer $ACCESS_TOKEN_A" \
  -H "Content-Type: application/json" \
  -d "{ \"refresh_token\": \"$REFRESH_TOKEN_A\", \"all_sessions\": true }"
```

_Respuesta esperada: `200 OK`. Después, `GET /auth/me` con `$ACCESS_TOKEN_B` y `POST /auth/refresh` con `$REFRESH_TOKEN_B` responden `401`. Un login posterior funciona con normalidad. Un login hecho en el mismo segundo del corte también queda invalidado (§3.5.3)._

---

### 8. Probar Búsqueda de Música en Catálogo Local (`GET /api/v1/music/search`)

Busca una canción que ya esté en el catálogo local (`song_metadata`):

```bash
curl -i -X GET "http://localhost:8080/api/v1/music/search?q=Yellow%20Coldplay&type=track&limit=5" \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

_Respuesta esperada: `200 OK` con `"source": "local_cache"` y "Yellow" de Coldplay entre los primeros resultados (puntaje 1.0), sin consultar Spotify. Sin la cabecera `Authorization: Bearer` responde `401`; con `type=playlist` o `limit=51`, `400`._

---

### 9. Probar Búsqueda con Fallback a Spotify API (Cache-Miss)

Requiere `SPOTIFY_CLIENT_ID` y `SPOTIFY_CLIENT_SECRET` en `.env`. Busca una canción que no esté en el CSV (posterior a 2023):

```bash
curl -i -X GET "http://localhost:8080/api/v1/music/search?q=Espresso%20Sabrina%20Carpenter&type=track&limit=5" \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

_Respuesta esperada: `200 OK` con `"source": "spotify_fallback"`. Localmente solo hay otras canciones de la artista, con puntaje 0.67 < 0.8. La canción, su artista y su álbum quedan guardados en una transacción, y la canción responde con `"pending_embedding": true` y `"has_embedding": false`. Una segunda búsqueda idéntica ya responde `local_cache`. Sin credenciales de Spotify, la misma búsqueda responde los resultados locales con `local_cache`._

---

### 10. Verificar el Cálculo Asíncrono de Embeddings por el Worker

Requiere `FREQBLOG_API_KEY`. Espera unos segundos y consulta el detalle:

```bash
TRACK_SPOTIFY_ID="<spotify_id_obtenido_en_paso_anterior>"

curl -i -X GET "http://localhost:8080/api/v1/music/tracks/$TRACK_SPOTIFY_ID" \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

_Respuesta esperada: `200 OK` con `"pending_embedding": false`, `"has_embedding": true` y `audio_features` poblados; `speechiness` y `liveness` en `null`, porque FreqBlog no los mide. Si FreqBlog aún no tenía el ISRC, la canción sigue pendiente y el worker la reintenta (30 s, 1 min, 2 min…). Se puede ver con:_

```bash
make db-shell
# SELECT track_id, isrc, pending_embedding, embedding_attempts, next_embedding_attempt_at
# FROM song_metadata WHERE track_id = '<spotify_id>';
```

El detalle del álbum incluye sus pistas:

```bash
curl -i "http://localhost:8080/api/v1/music/albums/<album_spotify_id_o_uuid>" -H "Authorization: Bearer $ACCESS_TOKEN"
```

---

### 11. Ingesta del Catálogo y Backfill de Artistas

En una base de datos nueva:

```bash
make migrate-up
make ingest-songs                       # usa data/spotify_data.csv; crea artistas y enlaza artist_id
make ingest-songs DATASET=otro.csv      # CSV en otra ubicación
```

Sobre un volumen que ya tenía el catálogo, basta con:

```bash
make migrate-up
make backfill-artists   # idempotente
```

_Salida esperada: en `ingest-songs`, `COPY 1159764`, `INSERT 0 64159` y `UPDATE 1159764` (~1 min 40 s). En `backfill-artists`, la primera vez `INSERT 0 64159` y `UPDATE 1159764` (~2 min 15 s); después, `INSERT 0 0` y `UPDATE 0`. Para comprobarlo: `SELECT count(*) FROM song_metadata WHERE artist_id IS NULL AND artist_name IS NOT NULL;` debe devolver `0`._

---

### 12. `make seed-down` Conserva el Catálogo

```bash
make seed-down   # confirmar con y
```

_`song_metadata`, `artists` y `albums` conservan sus filas; solo se vacían usuarios y tokens._

### 13. Recuperación de Contraseña con Mailpit

```bash
curl -s -X POST http://localhost:8080/api/v1/auth/password/forgot \
  -H "Content-Type: application/json" -d '{"email":"cesar@junkbox.local"}'
```

_Respuesta: `200` con el mensaje genérico. El correo aparece en http://localhost:8025. Un correo inexistente devuelve exactamente lo mismo y no envía nada. Copiar el token del enlace (`#token=…`):_

```bash
curl -s -X POST http://localhost:8080/api/v1/auth/password/reset \
  -H "Content-Type: application/json" -d '{"token":"<token>","password":"NuevaClave9$"}'
```

_Resultado esperado:_
- _Respuesta `200` y llega "Tu contraseña de JunkBox se cambió"._
- _Reusar el token: `401`._
- _Login con la contraseña anterior: `401`; con la nueva: `200`._
- _El access token y el refresh token anteriores quedan revocados (`401`)._

### 14. Verificación de Correo

_Registrar un usuario (§2): `user.email_verified` es `false` y llega "Confirma tu correo de JunkBox". Enviar el token a `POST /api/v1/auth/email/verify`: responde `200`, `GET /auth/me` muestra `email_verified: true` y reusar el token da `401`._

### 15. Reintentos del Outbox

```bash
docker stop mailpit-junkbox
curl -s -X POST http://localhost:8080/api/v1/auth/password/forgot -H "Content-Type: application/json" -d '{"email":"cesar@junkbox.local"}'
docker start mailpit-junkbox   # el correo llega en el siguiente reintento (~30 s)
```

---

### 16. Asignar Calificación con Media Estrella (`POST /api/v1/ratings`)

Con `ACCESS_TOKEN` de `cesar_beltran` (paso 3), califica con 4.5 estrellas la canción 10924:

```bash
curl -i -X POST http://localhost:8080/api/v1/ratings \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"target_type":"song","target_id":"10924","score":4.5}'
```

_Respuesta esperada: `201 Created` con el voto (`score: 4.5`, `target: {"type":"song","id":"10924"}`). En la BD (`make db-shell`), `SELECT ratings_count, ratings_sum, avg_rating FROM song_metadata WHERE id = 10924;` devuelve `1 | 4.5 | 4.50`._

---

### 17. Validar Rechazo de Score Fuera de Rango o Paso Inválido

```bash
for s in 6.0 4.3 0; do
  curl -s -X POST http://localhost:8080/api/v1/ratings \
    -H "Authorization: Bearer $ACCESS_TOKEN" \
    -H "Content-Type: application/json" \
    -d "{\"target_type\":\"song\",\"target_id\":\"10924\",\"score\":$s}"; echo
done
```

_Respuesta esperada: `400 Bad Request` en los tres casos con `{"error":"la calificación debe estar entre 0.5 y 5.0 en incrementos de 0.5"}`. Sin `score` el mensaje es `score es requerido`, y con un `target_id` inexistente la respuesta es `404`. La BD no cambia._

---

### 18. Reemplazar el Voto (Upsert) y Calificar por ID de Spotify

```bash
# El mismo usuario cambia su voto a 5.0
curl -i -X POST http://localhost:8080/api/v1/ratings \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"target_type":"song","target_id":"10924","score":5.0}'

# Otro usuario califica la misma canción usando su ID de Spotify.
# ACCESS_TOKEN_CARLOS: login de carlos_andrade como en el paso 3.
SPOTIFY_ID="<track_id de: SELECT track_id FROM song_metadata WHERE id = 10924;>"
curl -i -X POST http://localhost:8080/api/v1/ratings \
  -H "Authorization: Bearer $ACCESS_TOKEN_CARLOS" \
  -H "Content-Type: application/json" \
  -d "{\"target_type\":\"song\",\"target_id\":\"$SPOTIFY_ID\",\"score\":3.5}"
```

_Respuesta esperada: la primera petición devuelve `200 OK` con el **mismo** `id` del paso 16 y `score: 5`. La segunda devuelve `201 Created` con `target.id: "10924"` (el ID local). La BD queda en `2 | 8.5 | 4.25`, y `GET /api/v1/music/tracks/10924` incluye `"ratings": {"count": 2, "average": 4.25}`._

---

### 19. Publicar Reseña y Rechazar Duplicado (`POST /api/v1/reviews`)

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
REVIEW_ID="<id de la respuesta>"

# Segunda reseña del mismo usuario sobre la misma canción
curl -i -X POST http://localhost:8080/api/v1/reviews \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"target_type":"song","target_id":"10924","content":"Otra opinión distinta"}'
```

_Respuesta esperada: `201 Created` con la reseña completa y `rating_score: 5` (el voto actual del autor); después, `409 Conflict`._

---

### 20. Publicar Reseña sin Calificación

```bash
ALBUM_ID="<uuid de un álbum>"

curl -i -X POST http://localhost:8080/api/v1/reviews \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d "{
    \"target_type\": \"album\",
    \"target_id\": \"$ALBUM_ID\",
    \"content\": \"Aún estoy asimilando el concepto del disco, pero la producción suena impecable.\"
  }"
```

_Respuesta esperada: `201 Created` con `title: null` y `rating_score: null`. Las estadísticas del álbum no cambian._

---

### 21. Listar, Editar y Autorización

```bash
curl -i "http://localhost:8080/api/v1/reviews?target_type=song&target_id=10924&limit=10&page=1" \
  -H "Authorization: Bearer $ACCESS_TOKEN"

# Otro usuario intenta editar o borrar la reseña
curl -i -X PUT "http://localhost:8080/api/v1/reviews/$REVIEW_ID" \
  -H "Authorization: Bearer $ACCESS_TOKEN_CARLOS" \
  -H "Content-Type: application/json" \
  -d '{"content":"Edición ajena"}'

# El autor la edita (sin title: queda sin título)
curl -i -X PUT "http://localhost:8080/api/v1/reviews/$REVIEW_ID" \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"content":"Tras escucharla varias veces más, sigue siendo una joya."}'
```

_Respuesta esperada: el listado devuelve `200 OK` con `count: 1`, `total: 1` y el autor de cada reseña; la edición ajena, `403 Forbidden`; y la del autor, `200 OK` con `title: null` y `updated_at` actualizado. `limit=0` o `page=0` devuelven `400`._

---

### 22. Eliminar Calificación y Verificar el Trigger

```bash
RATING_ID="<id del voto del paso 16>"
curl -i -X DELETE "http://localhost:8080/api/v1/ratings/$RATING_ID" \
  -H "Authorization: Bearer $ACCESS_TOKEN"
curl -i "http://localhost:8080/api/v1/reviews/$REVIEW_ID" \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

_Respuesta esperada: `200 OK {"message": "calificación eliminada"}`. La BD pasa a `1 | 3.5 | 3.50` (solo queda el voto de carlos), y la reseña se conserva con `rating_score: null`. Al borrar también el último voto, la BD queda en `0 | 0.0 | NULL`, y el detalle de la canción muestra `"ratings": {"count": 0, "average": null}`._

**Concurrencia:** lanza muchos `POST /ratings` en paralelo sobre el mismo objetivo con varios usuarios del seed (p. ej. `xargs -P 20`). Después compara `ratings_count, ratings_sum, avg_rating` del objetivo con `SELECT count(*), sum(score), round(avg(score), 2) FROM ratings WHERE ...`: deben coincidir.

---

## 8. Fase 5: Multi-réplica en Kubernetes (revertida)

El 2026-11-08 (commit `2d05563`) se añadió un despliegue local de 4 réplicas en kind, detrás de Envoy Gateway, con un Job de migraciones y Postgres/Mailpit fuera del cluster. El código se adaptó para que las réplicas no se pisaran: el worker de embeddings y el de enriquecimiento reservaban sus pendientes con un *lease* (`UPDATE … FOR UPDATE SKIP LOCKED`) y cada respuesta llevaba el header `X-Instance`.

**El 2026-11-16 se revirtió: el proyecto corre con una sola instancia.** Se quitaron:

- `deploy/` (manifiestos de Kustomize, Gateway, overlays por réplica y secretos), los targets `k8s-*` del `Makefile` y las secciones de Kubernetes del README.
- Los *leases*. El worker de embeddings vuelve a listar los pendientes (`ListPendingEmbeddingTracks`, §4.5). El de enriquecimiento filtra con `FilterArtistsForEnrichment` / `FilterSongsForLinking`, que conservan las condiciones (sin imagen o sin álbum, con intentos y con el reintento vencido) pero no reservan (§4.8).
- El header `X-Instance`.

Se conservan:

- El `Dockerfile` (imágenes `server` y `migrate`), para empaquetar la instancia; ver "Imagen Docker" en el README.
- Los bloqueos que también hacen falta con un solo proceso: el outbox de correo (`ClaimDueEmails`, enviar y marcar en la misma transacción, §5) y `ClaimArtistByName` (búsquedas concurrentes, §4.4).
- Las columnas `next_*_attempt_at` / `*_attempts`, que siguen controlando el backoff (no hubo migración).

Si se vuelve a desplegar con varias instancias, los workers en segundo plano deberán coordinarse otra vez (leases o un solo proceso de workers).

---

## 9. HOME-01: Recomendaciones del Feed de Inicio

La sección "Hecho para tus oídos" del frontend usaba una plantilla fija de 8 canciones, igual para todos. `GET /api/v1/home` la reemplaza con recomendaciones del motor de contenido. Las decisiones de producto y el contrato para el frontend están en [`docs/solicitudes.md` (HOME-01)](docs/solicitudes.md); aquí se documenta la implementación.

> **PREF-02:** la selección ya no se calcula en cada petición. Se guarda por usuario (`home_selections`) y se renueva según su frecuencia de recomendaciones. El cálculo de esta sección (semilla, similares, populares) no cambió, pero ahora pide 50 canciones. Ver §25.

### 9.1 Origen: el Motor de `../recommendation-engine`

El notebook `recommendation_engine.ipynb` define `recommend_songs(track_name, artist_name, top_k, genre, min_year, max_year)`:

1. Busca la canción objetivo y lee su `embedding` (10 dimensiones, ver §2.8).
2. Ordena el catálogo por distancia coseno (`embedding <=> objetivo`), excluye el propio objetivo y, si se pasa `genre`, filtra por género (también admite rango de años).

El backend no llama al notebook: la función es una sola consulta SQL y se portó a `db/queries/recommendations.sql` (Go + sqlc), sobre la misma tabla `song_metadata` y el mismo índice. Diferencias con el notebook:

- La semilla se identifica por `id` (no por título y artista, que tienen homónimos).
- El género se compara con `=` y no con `LOWER(...)`: el valor viene del mismo catálogo y así se puede usar `idx_song_metadata_genre`.
- Se excluyen también los duplicados de la semilla (mismo título y artista con otro `track_id`) y lo que el usuario ya calificó o reseñó.
- No se usan los filtros de año.

### 9.2 Flujo de `GET /api/v1/home`

```
GET /home ──► GetRecommendationSeed(user)
                 │ última canción calificada o reseñada, con embedding (updated_at DESC)
                 ├─ sin semilla ───────────────────────────────► ListPopularTracks ─► strategy=popular
                 └─ semilla ─► RecommendSimilarTracks(genre = seed.genre | NULL)
                                 ├─ 0 filas y había género ─► repetir sin género
                                 └─ 0 filas ─────────────────► ListPopularTracks ─► strategy=popular
                                 └─ filas ─► strategy=similar_to_last, seed
              ──► imágenes que faltan: CatalogEnricher.Resolve (presupuesto) + worker de respaldo (§4.8)
```

- **Semilla.** Unión de `ratings` y `reviews` del usuario con `song_id` no nulo, ordenada por `updated_at`. Los votos y reseñas de álbumes o artistas no cuentan. Si la canción más reciente no tiene embedding (importada de Spotify y aún pendiente en el worker de §4.5), la consulta toma la siguiente que sí lo tenga.
- **Género.** Solo `song_metadata.genre` (82 géneros del CSV). Las canciones importadas no tienen género y usan la variante sin filtro.
- **Populares.** Por `popularity` (Spotify), sin lo que el usuario ya calificó o reseñó y sin repetir título y artista.
- **Imágenes.** El mismo enriquecimiento síncrono acotado que la búsqueda (§4.8). Se extrajo a `internal/core/services/track_enrichment.go` y lo comparten `MusicService` y `RecommendationService`.

### 9.3 Consultas SQL (`db/queries/recommendations.sql`)

| Query | Qué hace |
|---|---|
| `GetRecommendationSeed` | Última canción con embedding que el usuario calificó o reseñó. Devuelve el embedding como texto (`embedding::text`), porque sqlc no conoce el tipo `vector` |
| `RecommendSimilarTracks` | Port de `recommend_songs`. CTE `MATERIALIZED` con los `max_results` más cercanos y reordenado final por distancia. `genre` NULL desactiva el filtro |
| `ListPopularTracks` | Respaldo. Toma `max_results × 4` candidatos del índice de popularidad, deduplica por título y artista, y devuelve los `max_results` más populares |

Las dos consultas de canciones devuelven exactamente las mismas columnas (las de `SearchTracksTrigram` sin `score`), así que el servicio convierte `RecommendSimilarTracksRow` en `ListPopularTracksRow` y usa un solo mapeo.

Migración `20261116000009_add_popularity_index.sql`: índice parcial `idx_song_metadata_popularity (popularity DESC NULLS LAST, id) WHERE embedding IS NOT NULL`. Sin él, ordenar las 1.16M filas por popularidad tardaba **~630 ms**; con él, `ListPopularTracks` tarda **~12 ms**. Se crea en ~1 s.

### 9.4 IVFFlat con Filtro de Género: `iterative_scan`

El índice `idx_song_metadata_embedding_ivfflat` (`lists = 1000`, §2.8) revisa por defecto una sola lista (`ivfflat.probes = 1`, ~1.160 canciones) y **después** aplica el `WHERE`. Con un filtro de género casi todos los candidatos se descartan:

| Consulta (semilla `id = 1000`, `LIMIT 8`) | Resultados | Tiempo |
|---|---|---|
| Sin género | 8 | ~1 ms |
| `genre = 'rock'`, configuración por defecto | **1** | ~65 ms |
| `genre = 'rock'`, `ivfflat.iterative_scan = relaxed_order` | 8 | ~2,5 ms |

pgvector 0.8 (la imagen usa 0.8.7) añade el *iterative index scan*: si después de filtrar faltan filas para el `LIMIT`, sigue revisando listas. `relaxed_order` puede entregar las filas un poco desordenadas, por eso la consulta las reordena por distancia fuera del CTE materializado (es el patrón que recomienda la documentación de pgvector).

El ajuste se aplica solo a esta consulta: `postgres.RecommendationStore.RecommendSimilarTracks` abre una transacción de solo lectura, ejecuta `SET LOCAL ivfflat.iterative_scan = relaxed_order` y luego la consulta. `SET LOCAL` termina con la transacción, así que la conexión vuelve al pool sin el cambio y la búsqueda no se ve afectada.

Alternativas descartadas: búsqueda exacta dentro del género (desactivar el índice vectorial; resultados exactos, pero cientos de ms y depende del planificador) y subir `ivfflat.probes` (no garantiza llenar el `LIMIT` en géneros pequeños y hay que calibrarlo).

### 9.5 Código

| Capa | Archivo |
|---|---|
| Dominio | `internal/core/domain/recommendation.go`: `HomeFeed`, `HomeSection`, `RecommendationSeed`, `HomeItem` (`type` + `Track` embebido, para que el JSON quede plano) |
| Puerto | `internal/core/ports/recommendation_ports.go`: `RecommendationStore` |
| Adaptador secundario | `internal/adapters/secondary/postgres/recommendation_store.go` (transacción con `iterative_scan`) |
| Servicio | `internal/core/services/recommendation_service.go`: `RecommendationService.Home` (semilla, reintento sin género, respaldo a populares, imágenes) |
| Enriquecimiento compartido | `internal/core/services/track_enrichment.go` |
| Adaptador primario | `internal/adapters/primary/http/handlers_home.go`; ruta `GET /home` en el grupo protegido de `router.go` (`RouterOptions.Home`). `parseLimit` lo comparte con la búsqueda |
| Cableado | `cmd/server.go`: `services.NewRecommendationService(postgres.NewRecommendationStore(db), enrich)`, con la misma configuración de enriquecimiento que la búsqueda |

### 9.6 Decisiones

| Tema | Elegido | Alternativas consideradas |
|---|---|---|
| Contrato | `GET /home` con `sections` (propuesta de HOME-01) + `strategy` y `seed` | `GET /recommendations` plano; ambos endpoints |
| Semilla | Solo canciones; `updated_at` | Derivar una canción de un álbum o artista calificado; `created_at` |
| Sin semilla utilizable | Retroceder a la anterior con embedding y luego populares | Lista vacía; usar solo la última |
| Género | `song_metadata.genre` | Géneros del artista en Spotify (otra taxonomía, casi nunca coinciden) |
| Índice con filtro | `iterative_scan = relaxed_order` en una transacción | Búsqueda exacta en el género; subir `probes` |
| Filtros extra | Duplicados de la semilla y lo ya calificado o reseñado | Deduplicar también entre resultados; ninguno (literal) |
| Imágenes | Enriquecimiento síncrono acotado como en la búsqueda | Solo lo que ya esté en BD (tarjetas sin imagen al principio) |
| Ubicación | `RecommendationService` propio | Método de `MusicService`; microservicio Python con el notebook (otro despliegue en el camino de la petición) |
| Respaldo | `popularity` de Spotify | Mejor calificadas en Junkbox (hoy casi no hay votos) |

**Limitación conocida:** las canciones importadas desde Spotify tienen embeddings calculados con FreqBlog, que no están del todo en la escala del CSV (§4.5). Con una de ellas como semilla, las recomendaciones son menos acertadas (en la prueba manual, una canción importada de Sleeping With Sirens devolvió sobre todo `chicago-house`).

**Siguiente paso:** el criterio SMART §4.1 prevé recomendaciones por lotes. El reemplazo natural es calcular un perfil por usuario (promedio de los embeddings de sus canciones ponderado por calificación) en un proceso periódico y usarlo en lugar de la última canción; solo cambiaría `RecommendationService` y sus consultas, no el contrato.

### 9.7 Verificación

```bash
make migrate-up && make sqlc && go test ./...
make run-server

ACCESS_TOKEN=$(curl -s -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"identifier":"omar_delangel","password":"Password123!"}' | jq -r .access_token)

# Sin actividad: populares
curl -s http://localhost:8080/api/v1/home -H "Authorization: Bearer $ACCESS_TOKEN" | jq '.sections[0] | {strategy, seed}'

# Calificar una canción con género y volver a pedir el feed: similares del mismo género
curl -s -X POST http://localhost:8080/api/v1/ratings -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H "Content-Type: application/json" -d '{"target_type":"song","target_id":"1083842","score":4.5}'
curl -s http://localhost:8080/api/v1/home -H "Authorization: Bearer $ACCESS_TOKEN" \
  | jq '.sections[0] | {strategy, seed, genres: [.items[].genre]}'
```

Qué debe pasar:

- Sin actividad: `strategy: "popular"` y `seed: null`.
- Tras calificar la canción `1083842` (género `emo`): `strategy: "similar_to_last"`, `seed.id = 1083842` y 8 canciones `emo`, sin la semilla.
- `?limit=0` o `?limit=51` → `400`; sin Bearer → `401`.
- Tests: `recommendation_service_test.go` y `handlers_home_test.go`.

---

## 10. Fase 6: Módulo Social y Feeds de Reseñas (HOME-04)

Las pestañas "Para ti" y "Siguiendo" de Inicio necesitaban reseñas con Me gusta, comentarios y si el usuario sigue al autor. Antes de esta fase solo existían las reseñas (`likes_count` reservado, siempre en 0). Esta fase añade seguidores, Me gusta, comentarios en hilos y `GET /api/v1/feed`. El contrato para el frontend está en [`docs/solicitudes.md` (HOME-04)](docs/solicitudes.md) y los ejemplos, en el README (endpoints 24–27).

### 10.1 Esquema: `create_social`

Migración `20261116000010_create_social.sql`:

| Tabla / cambio | Detalle |
|---|---|
| `follows (follower_id, followee_id, created_at)` | PK `(follower_id, followee_id)`, `CHECK` contra seguirse a sí mismo, índices `(follower_id, created_at DESC, followee_id DESC)` y `(followee_id, created_at DESC, follower_id DESC)` para las listas con keyset |
| `review_likes (review_id, user_id, created_at)` | PK `(review_id, user_id)`: un Me gusta por usuario |
| `review_comments` | `parent_id` NULL = raíz. `content` NULL solo si `deleted_at` tiene valor (`CHECK`), 1–1000 caracteres si no. El trigger `check_comment_parent` exige que una respuesta apunte a un raíz de la misma reseña. `user_id` es `NULL` solo en un raíz eliminado cuyo autor eliminó la cuenta (USER-05, §26.2) |
| `reviews.comments_count` | Comentarios visibles (raíces y respuestas) |
| `reviews.popularity_score` | Columna generada `likes_count + 2 * comments_count` |
| Índices de `reviews` | `(created_at DESC, id DESC)` y `(user_id, created_at DESC, id DESC)` |

Los contadores se mantienen con triggers de deltas, igual que `adjust_rating_stats` (§6.2): el `UPDATE` bloquea la fila de la reseña, así que Me gusta concurrentes no se pisan, y nunca se recorre la tabla. El de comentarios suma al insertar uno visible, resta al borrar uno visible y ajusta cuando cambia `deleted_at`. Todas las FKs son `ON DELETE CASCADE`: borrar una reseña o un usuario borra sus Me gusta, comentarios y seguimientos. `db/scripts/truncate_all.sql` ya vacía las tablas nuevas, porque recorre todas las del esquema.

### 10.2 Feeds: Día Local, Popularidad y Cursor

`db/queries/feed.sql` tiene dos consultas con las mismas columnas que `ListReviewsByTarget`, así que `FeedService` reutiliza `reviewFromRow` y el resumen del objetivo (HOME-02). Los resúmenes de una página se piden una vez por objetivo y en paralelo (8 a la vez), porque cada uno puede esperar a Spotify con su propio presupuesto.

- **"Para ti" (`ListPopularFeed`)** ordena por `((created_at AT TIME ZONE tz)::date, popularity_score, created_at, id)`, todo descendente, y excluye las reseñas propias. "Las del día y luego las del anterior" sale del mismo orden: no hay un corte por día y los días sin reseñas se saltan solos.
- **"Siguiendo" (`ListFollowingFeed`)** hace `JOIN follows` con el usuario y ordena por `(created_at, id)` descendente.
- **Zona horaria.** `?tz=` (IANA) se valida con `time.LoadLocation` (el binario embebe `time/tzdata`, así que no depende de la imagen) y se pasa a Postgres. Sin `tz` se usa `FEED_DEFAULT_TIMEZONE` (`America/Mazatlan`), que `config` valida al arrancar.
- **Cursor keyset.** Se pide `limit + 1` filas para saber si hay otra página. `next_cursor` es la última fila entregada en JSON y base64url (`cursor.go`): `scope` (`feed:popular`, `feed:following`, `comments:<reseña>`, `replies:<comentario>`, `followers:<usuario>`, `following:<usuario>`), y la fecha y el id de la fila; en "Para ti" también `tz`, el día local y el puntaje. La consulta continúa con una comparación de filas (`(día, puntaje, fecha, id) < (cursor…)`). Un cursor mal formado, de otro listado o generado con otra `tz` es un `400`. El día del cursor se calcula en Go con la misma zona; viaja como texto (`AAAA-MM-DD`) para que el driver no lo convierta de zona.

**Limitaciones conocidas:**

- Si los Me gusta o comentarios de una reseña cambian mientras el usuario pagina "Para ti", su puntaje cambia de posición y la reseña puede repetirse o saltarse entre páginas. Es lo normal en un keyset sobre un valor que cambia; el frontend deduplica por `id`.
- El día local depende de `tz` y no es indexable. Con el volumen actual (pocas reseñas por día) Postgres ordena las candidatas en memoria. Si crece, la alternativa es acotar cada página a un rango de `created_at` (el día del cursor en esa zona) y usar `idx_reviews_created`.

### 10.3 Seguidores y Me Gusta

`SocialService` (`social_service.go`):

- `/users/{id}` acepta UUID o username. Los usernames no admiten guiones (`^[a-z0-9_.]{3,50}$`), así que no se confunden con un UUID. `GetPublicProfile` cuenta seguidores, seguidos y reseñas con subconsultas sobre los índices.
- `Follow`/`Unfollow` son idempotentes (`ON CONFLICT DO NOTHING` / `DELETE`) y devuelven el perfil actualizado. Seguirse a uno mismo es `400` (además del `CHECK`).
- `Like`/`Unlike` comprueban que la reseña exista, escriben y releen `likes_count` (el trigger ya lo actualizó). Un `23503` (la reseña se borró a la vez) se traduce a `404`.

### 10.4 Comentarios en Hilos

`CommentService` (`comment_service.go`) y `postgres.CommentRemover`:

- **Un nivel.** Si `parent_id` apunta a una respuesta, el comentario se cuelga de su raíz. El padre debe ser de la misma reseña y no estar eliminado.
- **Borrado.** Solo el autor (`403`). Dentro de una transacción se bloquea el comentario (`FOR UPDATE`): si es un raíz con respuestas, queda con `deleted_at` y sin contenido; si no, se borra. Si era la última respuesta de un raíz ya eliminado, también se borra el raíz. Una respuesta que llega a la vez espera, porque su FK toma `FOR KEY SHARE` sobre el raíz. Si el raíz se borró, la inserción falla con `23503` y se responde `404`.
- **Listados.** Raíces (con `replies_count`) y respuestas, del más antiguo al más nuevo, con el mismo cursor keyset.

### 10.5 Código

| Capa | Archivo |
|---|---|
| Esquema | `db/migrations/20261116000010_create_social.sql` |
| Queries | `db/queries/feed.sql`, `social.sql`, `comments.sql`; `reviews.sql` añade `comments_count`, `popularity_score`, `liked_by_me`, `following_author` (con `viewer_id`) y `GetReviewOwner` |
| Dominio | `internal/core/domain/social.go`; `Review` gana `comments_count`, `liked_by_me`, `saved_by_me` (siempre `false`) y `following_author` |
| Puertos | `internal/core/ports/social_ports.go` (`FeedStore`, `SocialStore`, `CommentStore`, `CommentRemover`) |
| Servicios | `feed_service.go`, `social_service.go`, `comment_service.go`, `cursor.go`. `ReviewService.Get/List` reciben al usuario que pide |
| Adaptadores | `postgres/comment_remover.go`; `http/handlers_social.go` y `handlers_comments.go` (`SocialHandler`), rutas en `router.go` (`RouterOptions.Social`) |
| Configuración | `FEED_DEFAULT_TIMEZONE` en `config.go` y `.env.template`; `main.go` importa `time/tzdata` |

### 10.6 Decisiones

| Tema | Elegido | Alternativas consideradas |
|---|---|---|
| Alcance | Seguidores, Me gusta y comentarios | Incluir guardados (`saved_by_me` queda en `false`) |
| Popularidad | `likes + 2·comentarios` (columna generada) | Solo Me gusta; `likes + comentarios`; contar un comentario por autor |
| Día | Zona del cliente (`?tz=`), default `America/Mazatlan` | Zona fija; UTC (el día cambiaría a las 17:00 en Sinaloa) |
| Paginación | Cursor opaco keyset | `page`/`limit` con OFFSET (se repiten o saltan elementos al llegar reseñas nuevas) |
| Hilos | Un nivel; responder a una respuesta cuelga del raíz | Profundidad ilimitada (consultas recursivas) |
| Borrado de comentario | Lógico si es un raíz con respuestas, físico si no | Cascada (el autor del raíz borraría lo que escribieron otros) |
| Seguidores | Seguir/dejar, listas y perfil con contadores | Solo seguir/dejar |
| Rutas de usuario | UUID o username | Solo UUID |
| "Para ti" | Todos los tipos de objetivo, sin las reseñas propias | Solo canciones; incluir las propias |

### 10.7 Verificación

```bash
make migrate-up && make sqlc && go vet ./... && go test ./...
make run-server
```

Con los usuarios del seed (A = `cesar_beltran`, B = `carlos_andrade`, C = `omar_delangel`):

1. B y C publican reseñas. Se pasan dos de ellas a "ayer" en la BD (`UPDATE reviews SET created_at = created_at - interval '1 day' WHERE id IN (…)`). A también publica una.
2. A y B dan Me gusta a una de C. A, C y A comentan una de B (incluida una respuesta a una respuesta).
3. `GET /feed?tab=popular&tz=America/Mazatlan` como A: primero las de hoy (la de B con 3 comentarios, puntaje 6, antes que la de C con 2 Me gusta), luego las de ayer. La de A no aparece. Con `limit=1` y `next_cursor` se recorren todas sin repetir.
4. `tab=following` sale vacío; tras `POST /users/carlos_andrade/follow` trae solo las de B, de la más nueva a la más antigua, con `following_author: true`.
5. `tz=Mars/Base`, un cursor de `popular` usado en `following`, el mismo cursor con otra `tz` y seguirse a sí mismo → `400`.
6. Borrar el raíz con respuestas lo deja como `deleted: true` y `comments_count` baja de 3 a 2.

Resultado de la prueba del 2026-11-16: todo coincidió. Los datos de prueba se borraron al final.

---

## 11. HOME-05: Sugerencias de Usuarios

El panel de escritorio "Conecta por lo que suena" sugiere usuarios con gustos parecidos, con un motivo ("También escucha Hoke") y un botón Seguir. `GET /api/v1/users/suggestions` lo alimenta. Los perfiles públicos y los seguidores existen desde HOME-04 (§10). El contrato para el frontend está en [`docs/solicitudes.md` (HOME-05)](docs/solicitudes.md) y el ejemplo, en el README (endpoint 28).

### 11.1 Señales y Orden

"Le gusta" es una **calificación de 3.5 o más** (`SuggestionMinScore`). Las reseñas sin voto no cuentan.

1. **Artistas en común** (`common_artists`). Un artista le gusta a un usuario si calificó con ≥ 3.5 al artista, a un álbum suyo (`albums.artist_id`) o a una canción suya (`song_metadata.artist_id`). Dos usuarios comparten tantos artistas como coincidencias haya. Más artistas en común = más arriba; el desempate es la similitud acústica.
2. **Perfil acústico** (`similar_taste`). Promedio de los embeddings de 10 dimensiones (§2.8) de las canciones y álbumes que calificó con ≥ 3.5, ponderado por la calificación. Un álbum aporta el promedio de sus pistas con embedding como un solo elemento. Los usuarios sin artistas en común se ordenan por similitud coseno (`1 - (a <=> b)`).
3. **Populares** (`popular`). Se calculan al leer: sirven para completar la lista y para los usuarios sin cálculo.

### 11.2 Cálculo por Lotes

`postgres.SuggestionRefresher.RefreshSuggestions` reconstruye, en **una transacción**, `user_taste_profiles` y `user_suggestions` (migración `20261117000011_create_user_suggestions.sql`). Así el endpoint nunca ve las tablas a medio llenar. Todo es SQL (`db/queries/suggestions.sql`):

- `InsertTasteProfiles` expande cada embedding (`embedding::real[]` con `unnest … WITH ORDINALITY`), calcula la media ponderada por dimensión y la vuelve a armar como `vector`.
- `InsertSuggestions` cruza los artistas que le gustan a cada usuario (`common`) y compara todos los perfiles entre sí (`acoustic`). Une ambos con `FULL JOIN`, numera con `row_number()` y guarda hasta 100 por usuario: se guardan de más porque al leer se quitan los que ya sigue. `common_artist_ids` guarda los 3 artistas en común más populares, para el texto.

> **PREF-02:** el worker ya solo reconstruye `user_taste_profiles`. Las sugerencias de cada usuario se calculan al pedirlas, según su frecuencia, con `InsertSuggestionsForUser` (la misma consulta acotada a un usuario). Ver §25.

Lo ejecuta `SuggestionWorker` dentro del servidor, al arrancar y cada `SUGGESTIONS_REFRESH_INTERVAL` (default 1 h, mínimo 1 min). También `junkbox-backend suggestions refresh` (`make suggestions-refresh`). El proyecto corre con una sola instancia (§8), así que no hace falta coordinar varias ejecuciones. Un error se registra en el log y se siguen sirviendo las sugerencias anteriores. Con los datos del seed tarda ~80 ms.

**Limitación conocida:** `acoustic` compara cada par de usuarios (O(n²)) y `common` hace un self-join de los artistas que les gustan. Con el volumen del proyecto basta. Con miles de usuarios activos habría que acotarlo: un índice vectorial sobre `user_taste_profiles` (k vecinos por usuario) y un tope de artistas por usuario.

### 11.3 Lectura

`SuggestionService.Suggestions`:

1. `ListSuggestionsForUser` lee las precalculadas en orden y quita a los que el usuario ya sigue (`NOT EXISTS follows`). Seguir a alguien lo saca del panel sin esperar al recálculo. Las filas de usuarios borrados desaparecen por `ON DELETE CASCADE`.
2. `ListArtistsByIDs` trae, en una sola consulta, los nombres y fotos de los artistas en común de toda la página.
3. Si faltan elementos para llegar a `limit`, `ListPopularUsers` completa con los usuarios con más seguidores (desempate: más reseñas), sin el propio usuario, sin los que sigue y sin los ya sugeridos. Un usuario nuevo, sin fila precalculada, recibe solo populares (`computed_at: null`). *(PREF-02: ahora la primera visita calcula las suyas y `computed_at` es cuándo se calcularon, aunque no dejaran ninguna.)*

El texto del motivo se arma en el servicio: "También escucha A", "También escucha A y B" y "También escucha A, B y N más". Para `similar_taste`, "Gustos parecidos a los tuyos"; para los populares, "Popular en JunkBox". La ruta fija `/users/suggestions` se registra antes que `/users/{id}`; chi la prefiere, así que un usuario llamado `suggestions` solo es accesible por UUID.

### 11.4 Código

| Capa | Archivo |
|---|---|
| Esquema | `db/migrations/20261117000011_create_user_suggestions.sql` (`user_taste_profiles`, `user_suggestions`) |
| Queries | `db/queries/suggestions.sql` |
| Dominio | `SuggestionPage`, `UserSuggestion`, `SuggestionReason`, `SuggestionArtist` en `internal/core/domain/social.go` |
| Puertos | `SuggestionStore` y `SuggestionRefresher` en `internal/core/ports/social_ports.go` |
| Servicio y worker | `internal/core/services/suggestion_service.go` |
| Adaptadores | `postgres/suggestion_store.go`; `SocialHandler.Suggestions` en `http/handlers_social.go` |
| CLI y configuración | `cmd/suggestions.go`, `make suggestions-refresh`, `SUGGESTIONS_REFRESH_INTERVAL` |

### 11.5 Decisiones

| Tema | Elegido | Alternativas consideradas |
|---|---|---|
| Señal | Híbrida: artistas en común y, después, perfil acústico | Solo artistas (pocos usuarios coinciden con pocos datos); solo perfil acústico (motivo vago) |
| Combinación | Artistas primero; el perfil acústico rellena | Puntaje ponderado (pesos arbitrarios; el motivo tendría que elegir una señal) |
| "Le gusta" | Calificación ≥ 3.5 | Incluir las reseñas (una reseña negativa contaría como interés) |
| Perfil acústico | Canciones y álbumes | Solo canciones |
| Respaldo | Completar con populares | Solo personalizadas (panel vacío para usuarios nuevos) |
| `reason` | Estructurado + texto | Solo texto |
| Cálculo | Por lotes: worker en el servidor + subcomando | Al pedirlo (más costoso con más usuarios); solo cron externo |
| Frescura | Filtrar los seguidos al leer; populares para quien no tiene cálculo | Recalcular a un usuario al calificar |

### 11.6 Verificación

```bash
make migrate-up && make sqlc && go test ./...
make run-server
```

Con los usuarios del seed (2026-11-16):

1. César califica *Paradise* (Coldplay) con 5. Carlos, *Hymn for the Weekend* (Coldplay) con 4.5. Omar, una pieza clásica con 4. Raymundo, *Clocks* (Coldplay) con 2.0, que no cuenta como "le gusta".
2. `make suggestions-refresh` → `3 perfiles acústicos y 6 sugerencias`.
3. `GET /users/suggestions?limit=5` como César: Carlos (`common_artists`, "También escucha Coldplay"), Omar (`similar_taste`), y Raymundo y otros como `popular`.
4. `POST /users/carlos_andrade/follow` y se repite la consulta: Carlos ya no aparece, sin recalcular.
5. Como Raymundo (sin gustos): solo populares y `computed_at: null`.
6. `limit=0` → `400`; sin Bearer → `401`. `GET /users/omar_delangel` sigue funcionando.

Al final se borraron las calificaciones y el seguimiento de prueba y se recalculó.

---

## 12. SEARCH-03: Calificación en los Listados

Cada canción, álbum y artista de los listados trae `ratings: { count, average }`, con la misma forma que el detalle. `average` es `null` sin votos. Decisión y contrato en [`docs/solicitudes.md` (SEARCH-03)](docs/solicitudes.md).

### 12.1 Origen de los Datos

No hay consultas nuevas. Las estadísticas ya existían en el catálogo (`ratings_count` y `avg_rating` en `song_metadata`, `albums` y `artists`, mantenidas por el trigger de calificaciones, §6), así que las consultas de los listados solo leen dos columnas más de la misma fila:

- `db/queries/catalog.sql`: `SearchTracksTrigram`, `SearchArtistsTrigram`, `SearchAlbumsTrigram`, las pistas del álbum y la discografía (SEARCH-02).
- `db/queries/recommendations.sql`: las canciones de `GET /home`.
- `postgres/catalog_importer.go`: las filas que devuelve la importación (respaldo de Spotify y completado de álbumes) también traen las estadísticas, por si la canción ya existía y tenía votos.

`MusicService` las convierte con `ratingStats(count, avg)`, que siempre devuelve el objeto.

### 12.2 Dónde Aparece

| Respuesta | `ratings` |
|---|---|
| `GET /music/search` (los tres tipos) | En cada elemento |
| `GET /music/artists/{id}/tracks` y `/albums` | En cada elemento |
| `GET /music/albums/{id}` | En el álbum y en cada pista |
| `GET /home` | En cada canción |
| `GET /music/tracks/{id}`, `/artists/{id}` | Ya lo traían |
| `target.summary` de las reseñas | **No** (decisión de HOME-02) |

`Track.Ratings`, `Album.Ratings` y `Artist.Ratings` son punteros con `omitempty`: `SummarizeTarget` los deja en `nil` para que el resumen salga sin ellos.

### 12.3 Verificación

- `go test ./...`: `TestSearchTraeCalificaciones`, `TestDiscografiaYPistasTraenCalificaciones`, `TestGetTrackTraeCalificaciones`, `TestHomeTraeCalificaciones` y `TestSummarizeTargetCancionCompletaCaratula` (el resumen sale sin `ratings`).
- `make test-db`: `TestImportTraeLasCalificacionesExistentes` (`postgres/catalog_importer_test.go`).

---

## 13. SEARCH-04: Búsqueda de Usuarios

`GET /api/v1/users/search?q=&limit=` busca usuarios por `username` o `display_name`, sin distinguir mayúsculas ni tildes. Decisiones de producto y contrato en [`docs/solicitudes.md` (SEARCH-04)](docs/solicitudes.md); formato en el README (endpoint 29).

### 13.1 Esquema: `users_search`

`db/migrations/20261117000015_users_search.sql` crea un índice GIN de trigramas sobre la misma expresión que usa la consulta:

```sql
CREATE INDEX IF NOT EXISTS idx_users_search_trgm ON users
    USING gin (lower(f_unaccent(username || ' ' || coalesce(display_name, ''))) gin_trgm_ops);
```

Usa `f_unaccent`, de la migración `20261117000012` (SEARCH-01). Sirve para los prefijos (`LIKE 'q%'`, desde 3 caracteres) y para la coincidencia aproximada (`<<%`). Si cambia la expresión, hay que cambiarla también en `SearchUsers`.

### 13.2 Consulta `SearchUsers` (`db/queries/social.sql`)

- **Normalización:** `q` pasa por `lower(f_unaccent(...))`. Para los `LIKE`, `\`, `%` y `_` se escapan, así que se tratan como texto literal (sin el escape, "%" devolvía a todos los usuarios).
- **Coincide** si el texto `username + ' ' + display_name` empieza por `q`, si alguna palabra empieza por `q` (`LIKE '% q%'`) o si `q <<% texto` (`strict_word_similarity` ≥ 0.5, tolera erratas).
- **Excluye** a quien busca (`viewer_id`).
- **Orden:** username exacto → comienzo del username → comienzo de una palabra → `strict_word_similarity` → número de seguidores → `username`.
- **`followed_by_me`:** `EXISTS` sobre `follows` con `viewer_id`.

### 13.3 Código

| Capa | Archivo |
|---|---|
| Esquema | `db/migrations/20261117000015_users_search.sql` |
| Query | `SearchUsers` en `db/queries/social.sql` |
| Dominio | `UserSearchResult` y `UserSearchEntry` en `internal/core/domain/social.go` |
| Servicio | `SocialService.SearchUsers` en `social_service.go`: `q` recortada, obligatoria y de ≤ 100 caracteres; `limit` de 1 a 50, 20 por defecto |
| Adaptador primario | `SocialHandler.SearchUsers` en `handlers_social.go`; ruta `GET /users/search` en el grupo protegido de `router.go`, declarada antes de `/users/{id}` |

Como chi prefiere la ruta fija, un usuario llamado `search` (o `suggestions`) solo sería accesible por UUID en `/users/{id}`. Desde USER-01 esos usernames están reservados (§14).

### 13.4 Verificación

- `go test ./...`: `TestSearchUsersMapeaYPasaElViewer`, `TestSearchUsersSinResultadosDevuelveListaVacia` y `TestSearchUsersValidaciones` (`social_service_test.go`).
- `make test-db`: `TestSearchUsersContraPostgres` (`postgres/users_search_test.go`): orden, exclusión de quien busca, `followed_by_me`, tildes y mayúsculas, erratas y escape de `%`, `_` y `\`.
- `EXPLAIN`: la consulta usa `idx_users_search_trgm`.

---

## 14. USER-01: Editar el Perfil

Configuración permite cambiar el nombre visible, el username, la foto y el correo. Contrato en el README (endpoints 30–32) y decisiones en [`docs/solicitudes.md` (USER-01)](docs/solicitudes.md).

### 14.1 Esquema: `user_profile_edit`

`db/migrations/20261203000016_user_profile_edit.sql`:

- **Nombre obligatorio:** rellena con el `username` los `display_name` nulos o en blanco y después añade `NOT NULL` y `CHECK (btrim(display_name) <> '')` (`users_display_name_not_blank`). sqlc pasa `DisplayName` de `sql.NullString` a `string` en todas las filas que lo leen.
- **`users.username_changed_at`** (`TIMESTAMPTZ`, `NULL` = nunca lo cambió): base del límite de frecuencia.
- **Cambio de correo:** valor `email_change` en `email_token_purpose` y columna `user_email_tokens.new_email`, con `CHECK ((purpose = 'email_change') = (new_email IS NOT NULL))`. El correo pendiente vive en el token, así que caduca y se purga con él (`PurgeExpiredEmailTokens`).
- **Down:** borra los tokens `email_change`, las columnas y los `CHECK`, y quita el `NOT NULL`. No revierte el backfill y deja `email_change` en el enum, porque Postgres no permite quitar valores de un enum.

`ALTER TYPE … ADD VALUE` corre dentro de la transacción de goose porque el valor no se usa en ella; el `CHECK` compara `purpose::text` por la misma razón.

### 14.2 Edición del Perfil (`PATCH /users/me`)

- **Ausente frente a `null`:** `dto.UpdateProfileRequest` usa `json.RawMessage`. Un campo ausente queda en `nil` (no cambia) y uno enviado como `null` queda como `"null"`. El handler rechaza `null` en `display_name` y `username`; en `avatar_url`, `null` borra la foto (desde USER-03 vuelve al robot por defecto, §16). `decodeBody` rechaza campos desconocidos, así que `email` responde 400.
- **Una sola consulta:** `UpdateUserProfile` (`db/queries/users.sql`) aplica solo lo enviado (`COALESCE` con `sqlc.narg` y la bandera `set_avatar_url` para poder poner `NULL`). Si el username cambia de verdad, exige `username_changed_at IS NULL OR username_changed_at <= NOW() - cooldown` en el mismo `WHERE` y renueva la fecha. Así, dos peticiones simultáneas no pueden saltarse el límite, y un cambio rechazado no aplica tampoco el resto de campos.
- **Sin filas:** `ProfileService.Update` relee al usuario. Si no existe, devuelve `ErrInvalidCredentials` (401, como `Me`). Si existe, el cooldown no ha pasado y devuelve `*domain.RateLimitError` con `RetryAt = username_changed_at + cooldown`; `writeServiceError` responde 429 con `Retry-After`.
- **`23505`:** la única restricción `UNIQUE` que puede romper la consulta es la del username, y se traduce a `ErrUsernameTaken` (409 `"el username ya está registrado"`).
- **Validación:** reutiliza las funciones que se extrajeron de `validateRegister` (`validateUsername`, `validateDisplayName`, `validateAvatarURL`), con los reservados incluidos.
- **Token vigente:** el claim `username` del access token queda desactualizado hasta el siguiente refresh. Es inocuo: el núcleo no lo lee y `Refresh` relee al usuario.
- **Rutas:** `/users/me` es fija, así que chi la prefiere a `/users/{id}`; "me" no puede ser un username porque tiene menos de 3 caracteres. `GET /users/me` no existe y cae en `/users/{id}`, que responde 400; el perfil propio se lee con `GET /auth/me`.

### 14.3 Cambio de Correo

**Pedir (`AccountEmailService.RequestEmailChange`, Bearer):**
1. Valida el correo (`validateEmail`).
2. Compara la contraseña antes de mirar si el correo está ocupado, para que una sesión robada no sirva para averiguar qué correos existen.
3. Rechaza el mismo correo (400) y uno ocupado (`ErrEmailTaken`, 409).
4. Aplica el límite de 3 por hora (`CountRecentEmailTokens` con `email_change`, 429).
5. `IssueEmailToken` invalida el enlace anterior, guarda el token con `new_email` y encola en el outbox el correo `email_change`, **dirigido al correo nuevo** (`emailTemplate.renderTo`). El enlace apunta a `FRONTEND_URL/confirmar-correo#token=…` y vale `EMAIL_VERIFICATION_TTL` (24 h).

**Confirmar (`postgres.AccountTx.ConfirmEmailChange`, sin Bearer), en una transacción:**
1. `ConsumeEmailChangeToken` lo marca como usado y devuelve `user_id` y `new_email` (un único `UPDATE`, como `ConsumeEmailToken`).
2. `UpdateUserEmail`: si otra cuenta registró el correo entretanto, el `23505` se traduce a `ErrEmailTaken` y se revierte todo, incluido el consumo del token.
3. `MarkEmailVerified`.
4. `InvalidateEmailTokens` para `password_reset` y `email_verification`, porque esos enlaces iban al correo anterior.
5. `RevokeAllRefreshTokensByUser` y `RevokeAllUserAccessTokens`: se cierran todas las sesiones, como en el reset de contraseña.
6. Encola el aviso `email_changed` al correo anterior, con el nuevo enmascarado (`maskEmail`: `n****@dominio`).

### 14.4 Nombre Visible Obligatorio

El registro exige `display_name`: el handler responde 400 si falta, y `validateDisplayName` también si queda vacío tras el `trim`. Los tipos de dominio que lo exponen (`UserProfile`, `PublicProfile` y `ReviewAuthor`, con lo que lo embeben: `FollowEntry`, `UserSearchEntry` y `UserSuggestion`) pasan de `*string` a `string`. El JSON conserva la forma, pero `display_name` ya nunca es `null`. `greetingName` sigue cayendo al username por si acaso.

### 14.5 Código

| Capa | Archivo |
|---|---|
| Esquema | `db/migrations/20261203000016_user_profile_edit.sql` |
| Queries | `UpdateUserProfile` y `UpdateUserEmail` en `db/queries/users.sql`; `InsertEmailToken` (con `new_email`) y `ConsumeEmailChangeToken` en `db/queries/user_email_tokens.sql` |
| Dominio | `ErrUsernameTaken`, `ErrEmailTaken` y `RateLimitError` en `domain/user.go`; `PurposeEmailChange` en `domain/email.go` |
| Puertos | `ProfileStore` en `ports/auth_ports.go`; `IssuedEmailToken.NewEmail` y `AccountTx.ConfirmEmailChange` en `ports/mail_ports.go` |
| Servicios | `profile_service.go` (`ProfileService.Update`); `RequestEmailChange` y `ConfirmEmailChange` en `account_email_service.go`; validadores compartidos y `reservedUsernames` en `auth_service.go`; `renderTo` y `maskEmail` en `emails.go`; plantillas `email_change` y `email_changed` |
| Adaptadores | `postgres/account_tx.go` (`ConfirmEmailChange`), `postgres/tx.go` (`isUniqueViolation`); `http/handlers_profile.go` (`ProfileHandler`), `dto/profile_dto.go`; `writeServiceError` añade 409 y 429; rutas en `router.go` (`RouterOptions.Profile`) y `PATCH` en CORS |
| Configuración | `USERNAME_CHANGE_COOLDOWN` en `config.go` y `.env.template`; cableado en `cmd/server.go` |

### 14.6 Decisiones

| Tema | Elegido | Alternativas consideradas |
|---|---|---|
| Método | `PATCH /users/me` parcial (ausente = no cambia) | `PUT` parcial (incoherente con `PUT /reviews/{id}`); `PUT` de reemplazo |
| Respuesta | `UserProfile`, igual que `/auth/me` | `UserProfile` + `pending_email` |
| Nombre visible | Obligatorio en el registro y en la edición; backfill + `NOT NULL` | Solo validar en la aplicación (seguirían llegando `null`) |
| Límite del username | `USERNAME_CHANGE_COOLDOWN` (30 días), 429 con `Retry-After` | 7 días fijos; 400 de validación |
| Usernames reservados | `search` y `suggestions` en el registro y en la edición | Solo en la edición; no reservar |
| Foto | Solo URL `http(s)` | Subida al backend; URL firmada de un proveedor |
| Correo pendiente | Columna `new_email` en el token | `users.pending_email` (dos lugares con estado) |
| Pedir cambio de correo | Bearer + contraseña; 409 si está ocupado; 429 al superar el límite | Solo Bearer; respuesta silenciosa |
| Confirmación | Endpoint propio sin Bearer; avisa al correo anterior, marca verificado, invalida reset y verificación y cierra todas las sesiones | Reusar `/auth/email/verify`; emitir tokens nuevos |

### 14.7 Verificación

- `go test ./...`:
  - `profile_service_test.go`: solo lo enviado, avatar puesto y borrado, validaciones (incluido el reservado), username normalizado, 409, cooldown, mismo username, cooldown 0 y usuario borrado.
  - `account_email_service_test.go`: el enlace va al correo nuevo y nada cambia antes de confirmar; errores (contraseña antes que ocupado); límite por hora; confirmación (verificado, sesiones, aviso enmascarado al anterior, reset invalidado, un solo uso); token de otro propósito; correo ocupado entretanto; `maskEmail`.
  - `auth_service_test.go`: registro sin nombre, en blanco o largo, recorte y usernames reservados.
  - `handlers_profile_test.go`: ausente frente a `null`, rechazos sin tocar la BD, 409, 429 con `Retry-After`, Bearer obligatorio y confirmación sin Bearer.
  - `handlers_auth_test.go`: registro sin `display_name`.
  - `router_test.go`: preflight `PATCH`.
  - `config_test.go`: `USERNAME_CHANGE_COOLDOWN`.
- `make test-db`: `TestUpdateUserProfileContraPostgres` (cooldown atómico, `UNIQUE`, avatar y `CHECK` del nombre) y `TestConfirmEmailChangeContraPostgres` (efectos de la transacción, un solo uso, correo ocupado entretanto y `CHECK` de `new_email`) en `postgres/user_profile_test.go`.

---

## 15. USER-02: Cambiar la Contraseña con Sesión Iniciada

`POST /api/v1/auth/password/change { current_password, new_password }` con Bearer. Contrato en el README (endpoint 33) y decisiones en [`docs/solicitudes.md` (USER-02)](docs/solicitudes.md).

### 15.1 Esquema: `password_attempts`

`db/migrations/20261204000017_password_attempts.sql` crea `password_attempts (id, user_id → users ON DELETE CASCADE, created_at)` con el índice `(user_id, created_at)`. Cada fila es una contraseña actual incorrecta. Las consultas están en `db/queries/password_attempts.sql`:
- `CountRecentPasswordAttempts`: devuelve los intentos de la última hora y el más antiguo de ellos (`COALESCE(MIN(created_at), NOW())`), para calcular `Retry-After`. Es una ventana deslizante: cada intento deja de contar una hora después de hacerse.
- `InsertPasswordAttempt` y `DeletePasswordAttempts`.
- `PurgeOldPasswordAttempts`: la ejecuta la purga horaria de `cmd/server.go` y borra los de más de una hora.

### 15.2 Flujo

`AuthService.ChangePassword` (`internal/core/services/password_change.go`):

1. Lee al usuario. Si no existe, devuelve `ErrInvalidCredentials` (401, como `Me`).
2. **Límite:** si hay 5 intentos en la última hora, devuelve `*domain.RateLimitError` (429). Esto va **antes** de bcrypt: no se gasta CPU con quien está adivinando, y ni la contraseña correcta pasa mientras dure el bloqueo.
3. **Contraseña actual:** si no coincide, registra el intento y devuelve `domain.ErrWrongPassword`. Se traduce a 401 con el mensaje `"la contraseña actual es incorrecta"`, distinto del `"no autorizado"` del middleware, para que el cliente no lo confunda con una sesión expirada.
4. **Contraseña nueva:** `validatePassword` y una segunda comparación con bcrypt para rechazar que sea igual a la actual (400). Ninguno de los dos casos cuenta como intento.
5. **`PasswordChangeTx.ChangePassword`** (`postgres.AccountTx`), en una transacción, como `ResetPassword`:
   - `UpdateUserPassword`;
   - `RevokeAllRefreshTokensByUser` y `RevokeAllUserAccessTokens` (corte global);
   - `InvalidateEmailTokens(password_reset)`;
   - `DeletePasswordAttempts`;
   - encola `password_changed`, cuyo texto ya dice "cerramos todas tus sesiones".

   Devuelve el `revoked_before` del corte.
6. Espera al segundo siguiente al corte (§15.3) y emite un par nuevo con una familia nueva (`issuePair`).

La sesión de la petición también se cierra: el access token no dice a qué familia de refresh tokens pertenece, así que no se puede cerrar "las demás" de forma selectiva. Por eso se cierran todas y se reemite un par. La respuesta es `{ message, access_token, refresh_token, expires_in }` (`dto.PasswordChangedResponse`).

### 15.3 El Token Reemitido y el Corte Global

`RevocationChecker` revoca todo access token cuyo `iat`, que va en segundos, **no sea posterior** al corte truncado a segundos (§3.5.3). Un token emitido en el mismo segundo del corte nacería revocado, y el cliente recibiría un 401 en su siguiente petición.

`waitPastCut` espera hasta `corte truncado + 1 s` antes de llamar a `issuePair`. Con relojes sincronizados son menos de 1 s (0,5 s de media). Si la espera calculada supera `maxCutWait` (2 s), señal de que el reloj de la BD va adelantado respecto al del servidor, se registra en el log y se espera solo 2 s. `now` y `sleep` son campos de `AuthService` para poder probarlo sin dormir.

Las alternativas eran:
- Registrar el corte 1 s en el pasado: un token robado emitido en ese último segundo sobreviviría hasta su `exp`.
- Guardar el `jti` nuevo como excepción al corte: una consulta más en cada petición autenticada.

### 15.4 Código

| Capa | Archivo |
|---|---|
| Esquema y queries | `db/migrations/20261204000017_password_attempts.sql`, `db/queries/password_attempts.sql` |
| Dominio | `ErrWrongPassword` en `domain/user.go` (reutiliza `RateLimitError` de USER-01) |
| Puertos | `PasswordAttemptStore` y `PasswordChangeTx` en `ports/auth_ports.go` |
| Servicio | `password_change.go`: `SetPasswordChange`, `ChangePassword`, `waitPastCut` |
| Adaptadores | `postgres/account_tx.go` (`ChangePassword`); `http/handlers_auth.go` (`AuthHandler.ChangePassword`, 401 de `ErrWrongPassword`); `dto/auth_dto.go` (`ChangePasswordRequest`, `PasswordChangedResponse`); ruta en el grupo protegido de `router.go` |
| Cableado | `cmd/server.go`: `authSvc.SetPasswordChange(postgres.NewAccountTx(db), queries)` y la purga de intentos |

### 15.5 Decisiones

| Tema | Elegido | Alternativas consideradas |
|---|---|---|
| Sesiones | Cerrar todas y reemitir un par | Cerrar todas sin reemitir; no cerrar; que lo elija el usuario |
| Respuesta | `message` + tokens | `AuthResponse` (sin `message`) |
| Efectos | Aviso por correo, invalidar enlaces de recuperación, todo en una transacción | — |
| Contraseña actual incorrecta | 401 con mensaje propio | 400 (no choca con el interceptor de 401); 403; campo `code` |
| Misma contraseña | Rechazar (400) | Permitir |
| Límite | 5 por hora por usuario, solo en esta ruta, en una tabla | Columnas en `users` (ventana fija); en memoria; incluir `POST /users/me/email`; configurable |
| Token reemitido | Esperar al segundo siguiente al corte | Corte 1 s en el pasado; excepción por `jti` |

### 15.6 Verificación

- `go test ./...`:
  - `password_change_test.go` (servicio): cambio completo (hash, sesiones cerradas, familia nueva, aviso, espera de 500 ms), sin espera si ya pasó el segundo, espera acotada, contraseña actual incorrecta, límite (bloquea incluso la correcta y no cuenta), el acierto borra los intentos, nueva inválida o igual y usuario borrado.
  - `handlers_auth_test.go`: Bearer obligatorio, campos requeridos y extra, 401 con mensaje propio y forma de la respuesta.
- `make test-db`: `TestChangePasswordContraPostgres` (`postgres/password_change_test.go`):
  - ventana de una hora y el intento más antiguo;
  - efectos de la transacción;
  - el corte devuelto es el guardado;
  - purga.
- Migración probada en ambos sentidos.
- Prueba manual contra el servidor local (2026-12-04), con un usuario temporal que después se borró:
  - actual incorrecta → 401 con mensaje propio;
  - misma contraseña → 400;
  - cambio → 200 en ≈1,5 s;
  - `/auth/me` con el token nuevo al instante → 200 y con el anterior → 401;
  - login con la nueva → 200;
  - 5 fallos → 401 y el sexto → 429 con `Retry-After: 3599`;
  - el aviso llegó a Mailpit.

---

## 16. USER-03: Avatar por Defecto

Toda cuenta tiene avatar: si no elige uno, recibe el robot "bottts" de DiceBear con su username como semilla, como los usuarios del seed. Decisiones en [`docs/solicitudes.md` (USER-03)](docs/solicitudes.md).

- **URL:** la constante `defaultAvatarBase` (`https://api.dicebear.com/7.x/bottts/svg?seed=`) y `defaultAvatarURL(username)` en `auth_service.go`. No es configurable. El username no necesita escaparse, porque solo admite `[a-z0-9_.]`.
- **Registro:** si `avatar_url` falta o queda vacío tras el `trim`, `Register` guarda el robot del username ya normalizado.
- **`PATCH /users/me`:** `avatar_url: null` o `""` vuelve al robot. Se resuelve en la propia consulta, sin otra lectura: `COALESCE(narg(avatar_url), default_avatar_base || COALESCE(narg(username), username))`, así que si el username cambia en el mismo UPDATE se usa el nuevo. `ProfileService` pasa `defaultAvatarBase` como parámetro para que la URL viva en un solo sitio de Go. Cambiar solo el username no toca el avatar guardado: el robot se conserva aunque su semilla ya no coincida.
- **Migración `20261205000018_default_avatar.sql`:** rellena los `avatar_url` nulos o en blanco con el robot de su username (repite la URL base, porque una migración no puede leer la constante) y después pone `NOT NULL`. El `Down` quita el `NOT NULL`, pero no revierte el relleno. En la base local afectó a 2 cuentas.
- **Tipos:** sqlc pasa `AvatarUrl` a `string` y `AvatarURL` es `string` en `UserProfile`, `PublicProfile` y `ReviewAuthor` (y en lo que lo embebe). El JSON ya nunca trae `null`.

| Tema | Elegido | Alternativas consideradas |
|---|---|---|
| Dónde vive | Se guarda al registrarse | Calcularlo al responder (sin relleno, pero en todos los mapeos y sin poder distinguir "sin foto"); solo el frontend |
| Semilla | `username`, como el seed y el respaldo del frontend | `id` (estable, pero distinto del robot que ya mostraba el frontend) |
| URL | Constante en el código | Variable de entorno con `{seed}` |
| Cuentas existentes | Relleno + `NOT NULL` | Dejarlas en `NULL` |
| `avatar_url: null` en el PATCH | Vuelve al robot (cambia lo documentado en USER-01) | Dejar `NULL` |
| Cambio de username | Conservar el robot guardado | Regenerarlo si seguía siendo el robot |

**Verificación:**
- `go test ./...`:
  - `TestRegisterAvatarPorDefecto` (ausente y en blanco) y `TestRegisterAvatarPropio`;
  - en `profile_service_test.go`: `TestProfileUpdateAvatar` (`null` y vacío vuelven al robot), `TestProfileUpdateAvatarPorDefectoConUsernameNuevo` y `TestProfileUpdateUsernameConservaElRobot`;
  - `TestPatchUsersMeDistingueAusenteYNull`.
- `make test-db`: `TestUpdateUserProfileContraPostgres`, que cubre el robot del username resultante, que el avatar se conserva al cambiar el username y el `NOT NULL`.
- Migración probada en ambos sentidos.
- Prueba manual contra el servidor local, con un usuario temporal que después se borró:
  - registro sin avatar → robot con `seed=u03_prueba`;
  - foto propia → se respeta;
  - `null` junto con el username `u03_nuevo` → robot con `seed=u03_nuevo`.

---

## 17. PREF-01: Preferencias del Usuario

`GET` y `PATCH /api/v1/users/me/preferences` guardan la "Frecuencia de recomendaciones" de Configuración: `weekly` (por defecto), `every_3_days`, `daily` o `never`. Contrato en el README (endpoints 34 y 35) y decisiones en [`docs/solicitudes.md` (PREF-01)](docs/solicitudes.md).

**Efecto (PREF-02, §25):** decide cada cuánto se renuevan "Hecho para tus oídos" y las sugerencias de usuarios. La leen `RecommendationService` y `SuggestionService` (`recommendationFrequency`). El contrato de estos endpoints no cambió.

- **Esquema (`20261205000019_user_preferences.sql`):** `user_preferences (user_id PK → users ON DELETE CASCADE, recommendation_frequency TEXT NOT NULL DEFAULT 'weekly' CHECK (…), updated_at)`, con el trigger `set_updated_at`. Es una fila por usuario y una columna tipada por preferencia; las futuras se añaden como columnas. Se eligió `TEXT` + `CHECK` en lugar de un `ENUM`, porque cambiar la lista es un `ALTER` del `CHECK` y se puede revertir.
- **Sin fila = valores por defecto.** No hay relleno ni se crea la fila al leer: `PreferencesService.Get` traduce `sql.ErrNoRows` a `domain.DefaultUserPreferences`. El valor por defecto está en tres sitios que deben coincidir: el `DEFAULT` de la columna, `domain.DefaultUserPreferences` y el `COALESCE` del `INSERT` en `UpsertUserPreferences`. Lo mismo pasa con la lista de valores: el `CHECK` y `domain.RecommendationFrequencies`.
- **PATCH parcial:** `UpsertUserPreferences` (`INSERT … ON CONFLICT (user_id) DO UPDATE`) aplica `COALESCE(narg, valor actual)`. Una preferencia que no se envía no se pisa, y un cliente que no conozca una preferencia futura no la resetea. Esa es la razón de usar `PATCH` y no el `PUT` pedido. Un `PATCH {}` no escribe y devuelve lo guardado.
- **Validación:** el handler usa `json.RawMessage` y `requiredString` (de USER-01), así que `null` o un valor que no sea texto responde 400. El servicio comprueba la lista con `slices.Contains`, y un campo desconocido responde 400 por `decodeBody`. Si el usuario se borró con un token vigente, la clave foránea falla y se traduce a `ErrInvalidCredentials` (401).

| Capa | Archivo |
|---|---|
| Esquema y queries | `db/migrations/20261205000019_user_preferences.sql`, `db/queries/user_preferences.sql` |
| Dominio | `domain/preferences.go` |
| Puerto | `PreferencesStore` en `ports/auth_ports.go` |
| Servicio | `services/preferences_service.go` |
| Adaptadores | `http/handlers_preferences.go` (`PreferencesHandler`), `dto/profile_dto.go` (`UpdatePreferencesRequest`); rutas en el grupo protegido de `router.go` (`RouterOptions.Preferences`), antes de `/users/{id}` |

| Tema | Elegido | Alternativas consideradas |
|---|---|---|
| Efecto | Solo guardarla | Refresco periódico de `/home` (cambia HOME-01); correo de recomendaciones (otra función) |
| Dónde | Tabla `user_preferences` | Columna en `users`; JSONB genérico |
| Tipo | `TEXT` + `CHECK` | `ENUM` (no se puede quitar un valor) |
| Escritura | `PATCH` parcial | `PUT` de reemplazo (lo pedido); `PUT` parcial |
| Respuesta | Solo las preferencias | + `updated_at` |
| `null` | 400 | Volver al valor por defecto |
| Aviso de "sin efecto" | En la documentación | Campo `applied` en la respuesta |

**Verificación:**
- `go test ./...`:
  - `preferences_service_test.go`: valores por defecto sin fila y sin escribir, los cuatro valores, PATCH vacío sin escritura y valores inválidos.
  - `TestPreferencesHTTP`: Bearer obligatorio, forma del JSON y los 400.
- `make test-db`: `TestUserPreferencesContraPostgres`, que cubre la fila ausente, el upsert parcial, el `CHECK` y el borrado en cascada.
- Migración probada en ambos sentidos.
- Prueba manual contra el servidor local, con un usuario temporal que después se borró:
  - `GET` → `weekly`;
  - `PATCH daily` y después `GET` → `daily`;
  - `monthly` → 400;
  - el preflight `PATCH` desde `http://localhost:5173` está permitido.

---

## 18. SPOT-01: Vinculación de la Cuenta de Spotify

El reproductor del frontend usa el Web Playback SDK, que necesita un token **del usuario** (Premium, scope `streaming`). Hasta ahora el backend solo tenía el token de la app (Client Credentials, §4). SPOT-01 añade el flujo Authorization Code con PKCE, guarda los tokens cifrados y los renueva en el servidor. Contrato en el README (endpoints 36 a 39 y el campo `spotify` del perfil) y decisiones en [`docs/solicitudes.md` (SPOT-01)](docs/solicitudes.md).

### 18.1 Flujo

```
Frontend ──GET /spotify/link (Bearer)──▶ Backend: state + code_verifier → spotify_oauth_states
         ◀──────── { authorize_url } ───
Navegador ─────────────────────────────▶ accounts.spotify.com/authorize (show_dialog=true)
Spotify ──302 /spotify/callback?code&state──▶ Backend (sin Bearer):
         consume el state → canjea code + verifier → GET /v1/me → upsert spotify_links
Backend ──302 {FRONTEND_URL}/configuracion?spotify=linked | error&reason=…
Frontend ──GET /spotify/token (Bearer)──▶ Backend: descifra; renueva si quedan < 5 min
```

- **El callback no lleva Bearer.** La autenticación viaja en `Authorization` y no hay cookies, así que el usuario solo se puede identificar por el `state`. Se guarda su SHA-256 (como en `user_email_tokens`) y se consume con `DELETE … RETURNING` antes de mirar el resultado: un `state` sirve una sola vez, incluso si el usuario canceló.
- **PKCE además del secreto.** Es un cliente confidencial, así que PKCE es opcional, pero cuesta poco: un `code_verifier` de 64 bytes aleatorios, guardado cifrado y ligado al hash del `state`. El canje y la renovación envían Basic (`client_id:secret`) y `client_id` en el formulario.
- **Límite de states:** antes de insertar uno, `PruneSpotifyOAuthStates` borra los vencidos del usuario y deja como mucho 4 vigentes (los más recientes). La purga horaria (`cmd/server.go`) borra los vencidos de todos.

### 18.2 Esquema (`20261209000020_spotify_links.sql`)

- `spotify_links (user_id PK → users ON DELETE CASCADE, spotify_user_id UNIQUE, display_name, product, scopes, access_token_enc, refresh_token_enc, expires_at, linked_at, updated_at)`. `UNIQUE(spotify_user_id)` impide vincular una cuenta de Spotify a dos usuarios. `UpsertSpotifyLink` hace `ON CONFLICT (user_id)`, así que volver a vincular reemplaza, y la otra violación (`23505`) se traduce a `ErrSpotifyAccountTaken`. `display_name` y `product` admiten `NULL` porque `/v1/me` puede omitirlos. `product` se guarda pero no se expone (ver 18.7).
- `spotify_oauth_states (state_hash PK, user_id → users ON DELETE CASCADE, code_verifier_enc, expires_at, created_at)`.

### 18.3 Cifrado

`security.TokenCipher`: AES-256-GCM con nonce aleatorio. El valor guardado es `"<id de clave>:" + base64url(nonce‖ciphertext)`. `SPOTIFY_TOKEN_KEYS` es una lista `id:hex`: la primera clave cifra y todas descifran, así que para rotar se antepone una nueva y la vieja se retira cuando ya no queden valores suyos (cada renovación vuelve a cifrar con la actual, así que en una hora de uso se migran los usuarios activos). El AAD liga cada valor a su fila y columna (`spotify_links:<user_id>:access|refresh`; el verifier, al hash del state): un valor copiado a otra fila no se descifra.

### 18.4 Renovación

`SpotifyLinkService.Token`:

1. Limitador en memoria por usuario (`golang.org/x/time/rate`, 30 por minuto con ráfaga de 30). Hay una sola instancia, así que no hace falta compartir el contador. Los limitadores inactivos se descartan cuando el mapa pasa de 1024 entradas.
2. Lectura sin bloqueo: si al token le quedan más de 5 minutos, se descifra y se entrega.
3. Si no, `singleflight` por usuario (las pestañas simultáneas comparten una renovación) y, dentro, `SpotifyLinkTx.WithLockedLink` (`SELECT … FOR UPDATE`). Con la fila bloqueada se vuelve a comprobar el vencimiento, por si otra vía ya renovó. La renovación corre con `context.WithoutCancel` y 20 s de timeout, para que la cancelación de la primera petición no haga fallar a las que comparten el resultado.
4. Al renovar: si Spotify no devuelve `refresh_token` o `scope`, se conservan los anteriores. Se aprovecha para releer `/v1/me` y actualizar `display_name` (y `product`, aunque en Development Mode no llega); si falla, se conservan los anteriores sin impedir el token.
5. `invalid_grant` → el usuario quitó el acceso: se borra la vinculación (la transacción se confirma) y se responde 404.
6. Error temporal (red, 429, 5xx → `*domain.SpotifyUnavailableError`): si el token actual aún dura más de 30 s se entrega ese; si no, 503 con el `Retry-After` de Spotify o 5 s.

### 18.5 Código

| Capa | Archivo |
|---|---|
| Configuración | `config/config.go` (`SpotifyLink*`, `SpotifyTokenKeys`, `validateSpotifyLink`, `parseEncryptionKeys`) |
| Esquema y queries | `db/migrations/20261209000020_spotify_links.sql`, `db/queries/spotify.sql` |
| Dominio | `domain/spotify.go`; `UserProfile.Spotify` en `domain/user.go` |
| Puertos | `ports/spotify_ports.go` (`TokenCipher`, `SpotifyUserAuth`, `SpotifyLinkStore`, `SpotifyLinkSummaryStore`, `SpotifyLinkTx`) |
| Servicio | `services/spotify_link_service.go`; `SetSpotifyLinks` en `AuthService` y `ProfileService` |
| Adaptadores | `security/cipher.go`, `spotify/user_auth.go` (`UserAuthClient`, `UserScopes`), `postgres/spotify_link_tx.go`, `http/handlers_spotify.go`; rutas en `router.go` (`RouterOptions.Spotify`; el callback fuera del grupo protegido) |

El perfil se completa con una consulta aparte por PK (`GetSpotifyLinkSummary`) en lugar de un `LEFT JOIN`, para no cambiar el tipo `sqlc.User` que devuelven `GetUserByID`, `GetUserByEmail` y `UpdateUserProfile` y que usa medio servicio. Se hace en login, `/auth/me` y `PATCH /users/me`; el registro siempre devuelve `null`. `POST /auth/refresh` y `/auth/password/change` no devuelven perfil.

### 18.6 Decisiones

| Tema | Elegido | Alternativas consideradas |
|---|---|---|
| Dónde vive el enlace | Backend | PKCE en el navegador con `localStorage` (no sobrevive a otro dispositivo; tokens expuestos a XSS) |
| App de Spotify | Una aparte (`SPOTIFY_LINK_*`) | La misma de Client Credentials |
| Scopes | `streaming user-read-email user-read-private user-modify-playback-state user-read-playback-state` (`user-read-email` desde SPOT-02; el Web Playback SDK lo exige) | Solo `streaming` (sin `product` ni reproducir en el dispositivo del SDK) |
| Sin configurar | Rutas montadas que responden 503 | No montarlas (404 indistinguible de "no vinculado") |
| Clave | Dedicada, con id y rotación | Derivada de `JWT_SECRET` |
| Qué se cifra | Access, refresh y verifier | Solo el refresh |
| Cuenta por usuario | `UNIQUE(spotify_user_id)` | Permitir compartirla |
| States | Tabla con hash | Mapa en memoria; state firmado con HMAC |
| Cuentas Free | Se guardan; el SDK detecta si no son Premium | Rechazarlas en el callback |
| `product` en el perfil | No se expone (siempre sería `null` en Development Mode) | Dejarlo nullable; deducirlo con un `403 Premium required`; que lo informe el frontend |
| `invalid_grant` | Borrar y 404 | 409 `relink_required` |
| Spotify caído | 503 + `Retry-After` (o el token actual si aún dura) | 502 |
| Desvincular | 204 idempotente; solo borrado local | 404 sin vinculación |
| Logout global / cambio de contraseña | No desvinculan | Desvincular |

### 18.7 Verificación

- `go test -race ./...`:
  - `config_test.go`: las cuatro variables juntas, URIs de redirección (localhost, http no loopback, relativa) y formato de claves.
  - `cipher_test.go`: ida y vuelta, otro AAD, manipulación y rotación.
  - `user_auth_test.go`: URL de autorización, PKCE S256 contra un `httptest.Server`, conservación del refresh, `invalid_grant`, 403 de `/v1/me` y errores temporales con `Retry-After`.
  - `spotify_link_service_test.go`: flujo completo, states vencidos y reusados, cancelación, cuenta ajena, cuenta Free, renovación, rotación, revocación, Spotify caído con y sin token vigente, 10 renovaciones simultáneas → 1 llamada a Spotify y límite de 30 por minuto.
  - `handlers_spotify_test.go`: Bearer obligatorio salvo en el callback, redirecciones, `Cache-Control: no-store`, 404/204/503 y `Retry-After`.
- `make test-db`: `TestSpotifyLinksContraPostgres` (prune de states, consumo único, upsert, `UNIQUE`, `FOR UPDATE` con commit y rollback, cascada).
- Migración probada en ambos sentidos.
- Prueba manual el 2026-12-09 con una cuenta Premium real (detalle en `docs/solicitudes.md`): vinculación, token aceptado por Spotify, tokens cifrados en la base, renovación real con 5 peticiones simultáneas (un solo token nuevo) y desvinculación.
- **Hallazgo:** con la app en Development Mode, `/v1/me` no devuelve `product` (ni `country` ni `email`). Por eso `UserProfile.spotify` quedó como `{ display_name }`: `GetSpotifyLinkSummary` solo lee `display_name`, y `product` se sigue guardando en `spotify_links` por si Spotify lo devuelve algún día. El frontend detecta Premium con el evento `account_error` del SDK.

---

## 19. CAT-01: Sincronización Completa de la Discografía

Dos piezas: identificar en Spotify a los artistas del CSV (que no tienen `spotify_id`) y sincronizar en segundo plano la discografía completa de un artista. Contrato en el README (endpoints 13 y 13.3) y decisiones en [`docs/solicitudes.md` (CAT-01)](docs/solicitudes.md).

### 19.1 Identificar artistas del CSV (`services/artist_resolver.go`)

Las canciones del CSV traen su `track_id` de Spotify, así que no hace falta buscar por nombre (en SEARCH-02 resultó ruidoso). `ArtistResolver.Resolve`:

1. Si hay `spotify_resolve_next_at` en el futuro, no llama a Spotify y devuelve `ErrArtistNotOnSpotify`.
2. `ListArtistSongsForResolve`: hasta 3 canciones con `track_id`, por `popularity`.
3. Por cada una, `GET /v1/tracks/{id}`. Si no existe, pasa a la siguiente. Si el artista principal es otro (una colaboración), también. Los nombres se comparan con `normalizeName` (minúsculas, sin marcas diacríticas con NFD y con los espacios colapsados).
4. Con una coincidencia: `SetArtistSpotifyID` (solo si sigue en NULL) y se importa esa pista, que queda enlazada a su álbum.
5. Sin coincidencias: `MarkArtistResolveFailed` con 7 días. Ante un error de Spotify, backoff de 30 s·2^intentos (hasta 7 días); un 429 o un corte por tiempo no cuentan como intento.
6. Si `SetArtistSpotifyID` viola el `UNIQUE` (otro artista ya tiene ese ID), se trata como sin coincidencia.

`MusicService.resolveArtist` lo llama desde `artist()` (detalle y resumen de reseñas) y desde `artistRow` (`/albums`, `/tracks`, `/sync`), con el presupuesto de enriquecimiento y `singleflight` por artista. Después relee la fila, así que la foto se completa en la misma petición.

Columnas nuevas en `artists`: `spotify_resolve_attempts` y `spotify_resolve_next_at`.

### 19.2 Cola (`catalog_sync_jobs`)

`(id, artist_id → artists ON DELETE CASCADE, requested_by → users ON DELETE SET NULL, source 'manual'|'auto', status 'queued'|'running'|'done'|'failed', last_error, created_at, started_at, finished_at)`, con un índice único parcial `(artist_id) WHERE status IN ('queued','running')`: como mucho una activa por artista. `InsertCatalogSyncJob` hace `ON CONFLICT … DO NOTHING` (sin filas = ya estaba en cola).

- `GetArtistSyncState` resume en una consulta la activa, la última exitosa y la última terminada. Las fechas nulas llegan como época Unix (`coalesce(…, 'epoch')`), porque sqlc genera `time.Time` no nulo.
- `ClaimNextCatalogSyncJob` toma primero las manuales (`FOR UPDATE SKIP LOCKED`).
- `RequeueRunningCatalogSyncJobs` devuelve a la cola, al arrancar, las que quedaron en curso. El worker no cierra una sincronización interrumpida por el apagado.
- La purga horaria borra el historial de más de 30 días.

### 19.3 Disparo y límites (`services/catalog_sync.go`)

- **Automático** (`GetArtist` → `discography`): encola si el artista tiene `spotify_id`, no hay una activa, no hay una exitosa en los últimos 7 días (`SyncFreshFor`), la última no falló hace menos de 1 hora y hay menos de 20 activas (`SyncAutoQueueLimit`).
- **Manual** (`RequestArtistSync`): `queued`/`syncing` si ya hay una activa, `fresh` si es reciente, `429` si el usuario pidió 20 en 24 h (solo cuentan las manuales) y `503` con 100 activas.
- `discography` se calcula de la cola:
  - una activa → `syncing`;
  - si no, la última falló → `failed`;
  - si no, hubo alguna exitosa → `done`, con `synced_at`;
  - si no, `idle`.
- Solo existe con Spotify configurado; sin él, el campo se omite.

### 19.4 Worker (`services/discography_sync_worker.go`)

De uno en uno, con un cliente de Spotify propio (la misma app) creado con `spotify.Config.MinInterval = 500ms`. Un `RoundTripper` con `rate.Limiter` espacia cada petición HTTP, páginas y token incluidos. Por sincronización:

1. Identificar al artista si hace falta (19.1).
2. Foto (`CatalogEnricher.EnrichArtist`), si falta. Un fallo aquí no detiene el resto.
3. `ArtistAlbums` sin tope (`maxDiscographyAlbums`) → `ImportAlbums` → `MarkArtistAlbumsSynced`.
4. `ListAlbumsToFillByArtist` (los que tienen menos pistas que `total_tracks` y no están marcados) → `AlbumWithTracks` → `ImportTracksDeferred` → `MarkAlbumTracksSynced`. Un álbum que falla no detiene a los demás, pero la sincronización termina `failed` (con "N de M álbumes sin completar") y el artista no se marca.
5. `MarkArtistTracksSynced` → `done`.

Todas las llamadas pasan por `call`: ante un 429 espera el `Retry-After` y reintenta (hasta 3 veces). Si la espera supera `MaxPause` (10 min), devuelve `pauseError`: la sincronización falla y `Run` se pausa hasta esa hora.

### 19.5 Embeddings diferidos

El worker de embeddings relee de la base todas las canciones con `pending_embedding = TRUE`, así que no encolarlas no basta. `UpsertSongFromSpotify` recibe `defer_embedding`:

- Con `TRUE`, una canción **nueva** entra con `pending_embedding = FALSE` y sin vector ("diferida"; antes no había ninguna en ese estado) y una existente conserva su estado.
- Con `FALSE` (búsqueda, SEARCH-02), se vuelve a `embedding IS NULL`, así que una importación normal también la pasa a pendiente.

`MusicService.undeferEmbedding` (`UndeferSongEmbedding` + `Enqueue`) se llama en `trackDetail` y en `ResolveTarget` (calificar o reseñar) cuando la canción no tiene vector ni está pendiente.

### 19.6 Error de paginación corregido (SEARCH-02)

`Client.ArtistAlbums` paraba en la primera página con menos de 10 elementos. Spotify devuelve páginas incompletas aunque haya más: The Weeknd, `offset=10` → 5 elementos con `next` no nulo y `total: 81`. Así solo llegaban los álbumes y nunca los sencillos. Ahora solo se para cuando `next` es nulo o la página viene vacía, y el offset avanza de 10 en 10, como el `next` de Spotify.

### 19.7 Código

| Capa | Archivo |
|---|---|
| Esquema y queries | `db/migrations/20261210000021_catalog_sync.sql`, `db/queries/catalog_sync.sql`, `db/queries/catalog.sql` (`GetArtist`, `UpsertSongFromSpotify`, `ListArtistSongsForResolve`, `SetArtistSpotifyID`, `MarkArtistResolveFailed`, `UndeferSongEmbedding`) |
| Dominio | `domain/music.go` (`ErrArtistNotOnSpotify`, `ErrCatalogSyncUnavailable`, `SyncQueueFullError`, `DiscographyStatus`, `Artist.Discography`) |
| Puertos | `ports/music_ports.go` (`ArtistResolveStore`, `CatalogSyncStore`, `CatalogImporter.ImportTracksDeferred`, `CatalogStore.UndeferSongEmbedding`) |
| Servicios | `services/artist_resolver.go`, `services/catalog_sync.go`, `services/discography_sync_worker.go`; ganchos en `music_service.go` y `artist_discography.go` |
| Adaptadores | `spotify/client.go` (`MinInterval`, paginación), `postgres/catalog_importer.go` (`ImportTracksDeferred`), `http/handlers_music.go` (`SyncArtist`), `router.go`, `handlers_auth.go` (409 y 503) |
| Arranque | `cmd/server.go`: resolvedor, worker con cliente propio y purga |

### 19.8 Verificación

- `go test -race ./...`:
  - `catalog_sync_test.go`: resolución (colaboración antes que la propia, sin coincidencia, canción inexistente, errores y 429, próximo intento, ID ya tomado, normalización), detalle con resolución y foto en la misma petición, siete casos del disparo automático, `RequestArtistSync` (encola, estados, fallo reciente, límite diario, cola llena, 409, 404, 503), canciones diferidas y el worker (completo, álbum que falla, 429 corto y largo, artista sin identificar, apagado).
  - `client_test.go`: `MinInterval` y paginación tras una página incompleta.
  - `handlers_music_sync_test.go`: Bearer, 503 y mapeo de errores.
- `make test-db`: `TestCatalogSyncJobsContraPostgres` (una activa por artista, manuales primero, estado, recuperación, purga) y `TestResolucionYEmbeddingsDiferidosContraPostgres` (orden por popularidad, intentos, `UNIQUE`, enlace por `track_id`, diferidas y su paso a pendientes).
- Migración probada en ambos sentidos.
- Prueba manual contra Spotify real: ver `docs/solicitudes.md` (CAT-01).

---

## 20. RATE-01: Reparto de Votos por Estrellas

`ratings.distribution` en los tres detalles (canción, álbum y artista): votos por media estrella, siempre con las 10 claves (`"0.5"` … `"5"`). Contrato en el README (endpoints 12 a 14) y decisiones en [`docs/solicitudes.md` (RATE-01)](docs/solicitudes.md). Cómo agrupar las medias estrellas para mostrarlas lo decide el frontend.

- **Cálculo al vuelo, solo en el detalle.** `GetSongRatingDistribution`, `GetAlbumRatingDistribution` y `GetArtistRatingDistribution` (`db/queries/ratings.sql`) hacen `SELECT score, count(*) … WHERE <objetivo> = $1 GROUP BY score`. Hay una consulta por tipo para que cada una use su índice parcial `(objetivo, user_id)` (comprobado con `EXPLAIN`). No hay migración: el trigger y las columnas desnormalizadas no cambian.
- **Coherencia.** `MusicService.detailRatings` reemplaza en el detalle el `count` y el `average` de las columnas desnormalizadas por los calculados con las filas del reparto (`ratingsFromDistribution`). Así `count` es siempre la suma del reparto aunque llegue un voto entre las dos lecturas.
- **Redondeo.** `average` se redondea con aritmética entera (suma en medias estrellas, mitad hacia arriba), igual que `round(numeric, 2)` del trigger. La prueba contra Postgres lo compara con `avg_rating`, incluido 4.625 → 4.63.
- **Dónde no.** `GetTrack`, `GetAlbum` y `GetArtist` lo añaden. `trackDetail` y `artist()`, que también usa `SummarizeTarget`, no lo consultan. Los listados usan `ratingStats` sin reparto, y el campo se omite (`omitempty`).
- `domain.RatingScores` enumera los 10 puntajes. El `CHECK` de `ratings.score` admite exactamente esos.

| Capa | Archivo |
|---|---|
| Queries | `db/queries/ratings.sql` |
| Dominio | `domain/review.go` (`RatingStats.Distribution`, `RatingScores`) |
| Puerto | `CatalogStore` en `ports/music_ports.go` |
| Servicio | `services/rating_distribution.go`; llamadas en `GetTrack`, `GetAlbum` y `GetArtist` (`music_service.go`) |

**Verificación:** `rating_distribution_test.go` (unitarias), `TestRepartoDeVotosContraPostgres` (`make test-db`), `EXPLAIN` de las tres consultas y prueba manual por la API (detalle en `docs/solicitudes.md`).

---

## 21. REV-01: Reseñas Guardadas

Me gusta, comentarios y seguidores ya existían (HOME-04, §17 del módulo social). REV-01 añade los guardados. Decisiones en [`docs/solicitudes.md` (REV-01)](docs/solicitudes.md); contrato en el README (26.1 y 26.2).

- **Esquema (`20261210000022_review_saves.sql`):**
  - Tabla `review_saves (review_id → reviews ON DELETE CASCADE, user_id → users ON DELETE CASCADE, created_at)`, con PK `(review_id, user_id)` (idempotencia con `ON CONFLICT DO NOTHING`) e índice `(user_id, created_at DESC, review_id DESC)` para el listado.
  - `reviews.saves_count` lo mantiene `apply_review_save_delta` con deltas, como `likes_count`. Es interno y no sale en la API.
- **Popularidad:** `popularity_score` es una columna generada; para cambiar su fórmula hay que recrearla (reescribe `reviews`). Ahora vale `2·likes + 3·guardados + 4·comentarios`, el doble de `likes + 1,5·guardados + 2·comentarios`, para seguir en enteros. El orden es el mismo. No hay índices sobre la columna y el cursor de "Para ti" lleva el puntaje, así que los cursores emitidos antes del despliegue quedan desalineados una página.
- **`updated_at` (corrección):** `trigger_reviews_updated_at` era `BEFORE UPDATE`, así que también saltaba con los `UPDATE` de los contadores (Me gusta, comentarios y ahora guardados). Ahora es `BEFORE UPDATE OF title, content, song_id, album_id, artist_id`.
- **`saved_by_me`:** un `EXISTS` sobre `review_saves` en las cuatro consultas que devuelven reseñas (`GetReviewByID`, `ListReviewsByTarget`, `ListPopularFeed`, `ListFollowingFeed`), en la misma posición, para que sus filas sigan convirtiéndose a `ListReviewsByTargetRow`.
- **Listado:** `ListSavedReviews` (`feed.sql`) tiene las mismas columnas más `saved_at`, con keyset `(saved_at, review_id)`. `FeedService.Saved` lo convierte, reutiliza `reviews()` (resúmenes de los objetivos en paralelo) y añade `SavedAt`. El cursor tiene su propio scope (`saved-reviews`).
- **Guardar:** `SocialService.Save/Unsave`, como `setLike`: comprueba que la reseña existe (404) y traduce la violación de FK (reseña borrada a la vez) a 404.

| Capa | Archivo |
|---|---|
| Esquema y queries | `db/migrations/20261210000022_review_saves.sql`, `db/queries/social.sql` (`SaveReview`, `UnsaveReview`), `db/queries/feed.sql` (`ListSavedReviews`), `saved_by_me` en `reviews.sql` y `feed.sql` |
| Dominio | `domain/review.go` (`Review.SavedAt`), `domain/social.go` (`SaveResult`, `SavedReviewsPage`) |
| Puertos | `SocialStore` y `FeedStore` en `ports/social_ports.go` |
| Servicios | `social_service.go` (`Save`, `Unsave`), `feed_service.go` (`Saved`), `review_service.go` (`reviewFromRow`) |
| HTTP | `handlers_social.go` (`Save`, `Unsave`, `SavedReviews`), rutas en `router.go` (`/users/me/saved-reviews` antes de `/users/{id}`) |

**Verificación:** unitarias (`social_service_test.go`, `feed_service_test.go`, `router_test.go`), `TestGuardadosContraPostgres` (`make test-db`), migración en ambos sentidos y prueba manual por la API (detalle en `docs/solicitudes.md`).

---

## 22. REV-02: Consultar Mi Reseña de un Objetivo

`GET /reviews/my?target_type=&target_id=` y `review_id` en el `409` de `POST /reviews`. Decisiones en [`docs/solicitudes.md` (REV-02)](docs/solicitudes.md); contrato en el README (18 y 20.1).

- **Consulta:** `GetUserReviewIDByTarget` (`reviews.sql`) devuelve el `id` con el mismo filtro de objetivo que `GetUserRating`. El planificador usa `idx_reviews_user_id` y filtra entre las reseñas del usuario, que son pocas.
- **`ReviewService.GetMine`:** resuelve el objetivo (`ResolveTarget`: `400` si es inválido, `404 ErrNotFound` si no existe) y busca el `id`. Sin fila devuelve `ErrReviewNotFoundForTarget`, que da un `404` con su propio mensaje. Con fila delega en `Get`, así que la respuesta es la del endpoint 20. Si la reseña se borra entre las dos lecturas, también responde `ErrReviewNotFoundForTarget`.
- **`409` con `id`:** ante la violación del índice único, `Create` busca la existente con la misma consulta y devuelve `*domain.ReviewExistsError{ReviewID}`. Su método `Is` lo hace igual a `ErrReviewAlreadyExists`, así que el código que comparaba con ese error sigue funcionando. `writeServiceError` lo traduce a `dto.ReviewConflictResponse`. Si la existente no se puede leer, el `409` sale sin `review_id`.
- **Ruta:** `/reviews/my` va antes de `/reviews/{id}`; chi prefiere la ruta fija de todos modos.

| Capa | Archivo |
|---|---|
| Query | `db/queries/reviews.sql` (`GetUserReviewIDByTarget`) |
| Dominio | `domain/review.go` (`ErrReviewNotFoundForTarget`, `ReviewExistsError`) |
| Puerto | `ReviewStore` en `ports/review_ports.go` |
| Servicio | `review_service.go` (`GetMine`, `existingReview`) |
| HTTP | `handlers_reviews.go` (`Mine`), `handlers_auth.go` (mapeo de errores, `msgReviewExists`), `dto/auth_dto.go` (`ReviewConflictResponse`), `router.go` |

**Verificación:** unitarias (`review_service_test.go`, `handlers_reviews_mine_test.go`, `router_test.go`), `TestMiResenaContraPostgres` (`make test-db`) y prueba manual por la API (detalle en `docs/solicitudes.md`).

---

## 23. ART-01: Contadores del Catálogo del Artista

Producto decidió no mostrar ubicación ni oyentes mensuales: Spotify no los da y las fuentes externas se descartaron por ahora (decisión y alternativas en [`docs/solicitudes.md` (ART-01)](docs/solicitudes.md)). Lo único nuevo son `releases_count` y `tracks_count` en `GET /music/artists/{id}`.

- **`GetArtistCatalogCounts`** (`catalog.sql`) hace dos `count(*)` con subconsultas, sobre `albums.artist_id` y `song_metadata.artist_id`. Usan `idx_albums_artist_id` y `idx_song_metadata_artist_id`, la segunda con *index only scan*: ≈ 1,7 ms con The Weeknd (61 y 400). Cuentan los mismos conjuntos que `ListAlbumsByArtist` y `ListTracksByArtist`, sin el tope de 50.
- **Solo en el detalle:** `MusicService.GetArtist` los añade después del reparto de votos. `artist()`, que también usan `SummarizeTarget` y la búsqueda, no los consulta. Los campos son punteros con `omitempty`, así que fuera del detalle no aparecen.
- **Sin caché ni columnas desnormalizadas:** la consulta es barata y así los números siempre coinciden con lo que importó la última sincronización (CAT-01).

| Capa | Archivo |
|---|---|
| Query | `db/queries/catalog.sql` (`GetArtistCatalogCounts`) |
| Dominio | `domain/music.go` (`Artist.ReleasesCount`, `Artist.TracksCount`) |
| Puerto | `CatalogStore` en `ports/music_ports.go` |
| Servicio | `music_service.go` (`GetArtist`) |

**Verificación:** `TestGetArtistTraeContadoresDelCatalogo` (unitaria), `TestContadoresDelArtistaContraPostgres` (`make test-db`), `EXPLAIN ANALYZE` y prueba manual por la API (detalle en `docs/solicitudes.md`).

## 24. AUTH-07: Límite de Intentos al Iniciar Sesión

`POST /auth/login` limita los fallos para frenar la fuerza bruta. El contrato está en el README (endpoint 3) y las decisiones en [`docs/solicitudes.md` (AUTH-07)](docs/solicitudes.md).

### 24.1 Límites

Ventana deslizante de 15 minutos (`loginAttemptWindow`), con tres contadores que se comprueban juntos:

| Contador | Clave | Límite | Contra qué |
|---|---|---|---|
| Cuenta+IP | `account_key` + `ip` | 5 | Quien adivina la contraseña de una cuenta |
| Cuenta | `account_key` | 50 | Fuerza bruta distribuida en muchas IPs |
| IP | `ip` | 20 | Quien prueba muchas cuentas desde una IP |

- **`account_key`:** `user:<uuid>` si la cuenta existe (el email y el username comparten contador), o `id:<identificador normalizado>` si no. El prefijo evita que escribir el UUID de alguien como identificador cuente contra su cuenta. Está en `domain.LoginAccountKey` y `domain.LoginIdentifierKey`.
- **`ip`:** la IPv4 tal cual, o el prefijo `/64` de una IPv6 (`loginIPKey`).
- **¿Por qué cuenta+IP y no solo la cuenta?** Con 5 fallos por cuenta, cualquiera podría dejar a otra persona sin poder entrar. Para hacerlo ahora hacen falta 10 IPs (el tope de 50), y la víctima siempre puede recuperar la contraseña por correo.
- Las cifras son constantes en `services/login_limit.go`, como `maxPasswordAttemptsPerHour` en USER-02.

### 24.2 Esquema y Queries

`db/migrations/20261211000023_login_attempts.sql` crea `login_attempts (id, account_key, ip, created_at, cleared_at)` con índices `(account_key, created_at)` e `(ip, created_at)`. No tiene FK a `users`, porque los identificadores inexistentes también cuentan. Las queries están en `db/queries/login_attempts.sql`:

- `InsertLoginAttempt` devuelve el `id`.
- `CountRecentLoginAttempts`: los tres conteos con `COUNT(*) FILTER`, cada uno con su intento más antiguo (`NOW()` si no hay), sin contar `exclude_id`. Las filas con `cleared_at` solo cuentan para la IP.
- `DeleteLoginAttempt` y `ClearLoginAttempts` (marca `cleared_at` en los de la cuenta).
- `PurgeOldLoginAttempts`: la ejecuta la purga horaria de `cmd/server.go` y borra los de más de 15 minutos.

### 24.3 Flujo de `AuthService.Login`

1. Normaliza el identificador y busca al usuario. Un error de BD distinto de `sql.ErrNoRows` es un 500 y no cuenta como intento.
2. **Reserva** (`reserveLoginAttempt`): inserta el intento *antes* de bcrypt y después cuenta los demás. Si contara primero, N peticiones en paralelo verían todas el contador sin el intento de las otras y probarían N contraseñas durante los ~250 ms de bcrypt. Como se inserta antes, cada una ve a las demás. En una carrera se puede rechazar alguna que habría cabido, pero nunca pasan más de las permitidas.
3. Si algún contador llegó a su límite, borra su propio intento (los rechazados no cuentan, así el bloqueo no se alarga solo) y devuelve `*domain.RateLimitError` sin comparar la contraseña. Ni la correcta pasa, y una cuenta inexistente recibe lo mismo. `RetryAt` es el más tardío de los `oldest + 15 min` de los contadores agotados. El mensaje redondea los minutos hacia arriba (`ceilMinutes`, mínimo 1).
4. Compara con bcrypt (o con `dummyHash` si la cuenta no existe). Si falla, la fila reservada queda como fallo.
5. **Correcto** (`clearLoginFailures`): borra la fila reservada y marca los fallos de la cuenta. No se borran, porque siguen contando para la IP: si se borraran, un atacante con una cuenta propia podría reiniciar el límite de su IP entrando a ella. Un error al limpiar solo se registra en el log y no impide entrar.

Para retirar filas se usa `context.WithoutCancel`: si el cliente corta la conexión, su intento no debe quedar contando como fallo. `ResetPassword` y `ChangePassword` (`postgres.AccountTx`) también llaman a `ClearLoginAttempts` dentro de su transacción.

### 24.4 IP del Cliente (`middleware.ClientIP`)

Sustituye a `chi middleware.RealIP`, que acepta `X-Forwarded-For` y `X-Real-IP` de cualquiera: con él, el límite por IP se esquivaba cambiando la cabecera. `ClientIP(cfg.TrustedProxies)` deja en `r.RemoteAddr` la IP sin puerto:

- Si la conexión no viene de un proxy de `TRUSTED_PROXIES`, se usa la IP de la conexión.
- Si viene de uno, recorre `X-Forwarded-For` de derecha a izquierda saltando los proxies de confianza. La primera IP que no es de confianza es la del cliente. Lo que queda a su izquierda lo pudo escribir el propio cliente. Una entrada malformada corta el recorrido.
- Con `TRUSTED_PROXIES` vacía y una petición con `X-Forwarded-For`, avisa una sola vez en el log: detrás de un proxy, todos los usuarios compartirían el límite por IP.
- **Modo por saltos (DEPLOY-02):** con `TRUSTED_PROXY_HOPS=N` (excluyente con `TRUSTED_PROXIES`), la IP del cliente es la entrada N de `X-Forwarded-For` contando desde la derecha, sin mirar la IP de la conexión. Es para proxies sin IP conocidas, como el router de Heroku (`N=1`). Si faltan entradas o esa está malformada, se usa la IP de la conexión y se avisa una vez.

El handler pasa la IP al servicio con `requestIP(r)`.

### 24.5 Código

| Capa | Archivo |
|---|---|
| Esquema y queries | `db/migrations/20261211000023_login_attempts.sql`, `db/queries/login_attempts.sql` |
| Dominio | `domain/user.go` (`LoginAccountKey`, `LoginIdentifierKey`; reutiliza `RateLimitError`) |
| Puerto | `LoginAttemptStore` en `ports/auth_ports.go` |
| Servicio | `login_limit.go` (límites, reserva, limpieza, `loginIPKey`, `ceilMinutes`); `auth_service.go` (`Login` recibe la IP) |
| Adaptadores | `middleware/client_ip.go`; `router.go` (`RouterOptions.TrustedProxies`); `handlers_auth.go` (`requestIP`); `postgres/account_tx.go` (reinicio en `ResetPassword` y `ChangePassword`) |
| Configuración | `config.go` (`TRUSTED_PROXIES`) |
| Cableado | `cmd/server.go`: `authSvc.SetLoginAttempts(queries)`, `TrustedProxies` y la purga |

### 24.6 Verificación

- Unitarias: `login_limit_test.go` (5 fallos por cuenta+IP y otra IP libre; ventana deslizante; email y username comparten contador; inexistente cuenta igual; UUID como identificador; tope por cuenta; límite por IP; el login correcto reinicia la cuenta pero no la IP; `loginIPKey`; `ceilMinutes`), `client_ip_test.go` y `TestTrustedProxies`.
- Contra PostgreSQL (`make test-db`): `TestLoginAttemptsContraPostgres` (conteos, `exclude_id`, `cleared_at`, purga) y `TestAccountTxReiniciaIntentosDeLogin`.
- Prueba manual: 5 × `401` y luego `429` con `Retry-After: 899` y `"demasiados intentos; inténtalo de nuevo en 15 minutos"`. Un `X-Forwarded-For` falso no cambió la IP contada y salió el aviso en el log.

## 25. PREF-02: La Frecuencia de Recomendaciones Tiene Efecto

La frecuencia de PREF-01 decide cada cuánto se renuevan "Hecho para tus oídos" (`GET /home`) y las sugerencias de usuarios (`GET /users/suggestions`). Contrato en el README (endpoints 23 y 28) y decisiones en [`docs/solicitudes.md` (PREF-02)](docs/solicitudes.md).

### 25.1 Calendario (`services/refresh_schedule.go`)

`nextRefresh(frequency, computedAt, loc)` devuelve la primera renovación posterior al cálculo, siempre a medianoche en la zona `loc`:

| Frecuencia | Siguiente renovación |
|---|---|
| `daily` | La medianoche siguiente |
| `every_3_days` | La siguiente medianoche cuyo día civil, contado desde 1970-01-01, es múltiplo de 3 (el mismo ciclo para todos) |
| `weekly` (y valores desconocidos) | El lunes siguiente a las 00:00; calculada un lunes, el de la semana próxima |
| `never` | `nil` |

- Los días se cuentan con la fecha civil en UTC (`time.Date(y, m, d, …, UTC)`), así que el DST no mueve el ciclo.
- Si la medianoche no existe por un cambio de horario (America/Santiago, 2026-09-06), `time.Date` devuelve una hora del día anterior. Se avanza de hora en hora hasta el primer instante del día que toca, para no renovar antes.
- `refreshDue` es `now >= nextRefresh`. `next_refresh_at` no se guarda: se deriva al leer, así que cambiar la frecuencia (`PATCH`) no toca nada más.
- La zona sale de `?tz=` (validada con `loadTimezone`, como el feed) o de `FEED_DEFAULT_TIMEZONE`. Se guarda con cada cálculo, y la fecha de una selección se calcula con **su** zona, no con la de la petición. La zona de la petición solo se usa al calcular una selección nueva.

### 25.2 Esquema (`20261211000024_recommendation_refresh.sql`)

- `home_selections (user_id PK → users ON DELETE CASCADE, strategy CHECK (similar_to_last | popular), seed_id, track_ids INT[], timezone, computed_at)`.
- `user_suggestion_refreshes (user_id PK → users ON DELETE CASCADE, timezone, computed_at)`. Hace falta aparte de `user_suggestions` porque un cálculo puede no dejar ninguna fila.
- `computed_at` lo pone el servicio (`s.now()`), no `NOW()`, para que los tests controlen el reloj.

### 25.3 `GET /home` (`RecommendationService.Home`)

1. Valida `limit` y `tz` y lee la frecuencia (sin fila de preferencias = `weekly`).
2. Si hay selección guardada y no está vencida (`stale`), la sirve:
   - `ListHomeTracksByIDs` rehidrata hasta `limit` canciones en el orden guardado (`array_position`), sin lo ya calificado o reseñado, con las mismas columnas que `ListPopularTracks`.
   - `GetHomeSeed` trae la semilla. Si la canción ya no existe, `seed` es `null`.
   - Si no queda ninguna canción (el usuario votó las 50), se recalcula.
3. `stale` es `true` si venció o si la selección es `popular` y `GetRecommendationSeed` devuelve una semilla con `activity_at` posterior a `computed_at`. Esa comparación evita recalcular en bucle cuando la semilla ya existía y no dio similares. Se aplica también con `never`.
4. Para recalcular, `selectTracks` sigue el mismo flujo de HOME-01 con `MaxResults = 50`. `UpsertHomeSelection` guarda la selección y se responden las primeras `limit`, con imágenes solo para esas. Si guardar falla, se registra en el log y se responde igual.

Dos peticiones simultáneas cuando vence la selección pueden calcular las dos. El `UPSERT` deja la última y no hay daño, así que no se coordinan.

### 25.4 `GET /users/suggestions` (`SuggestionService.Suggestions`)

`ensureFresh` lee `GetSuggestionRefresh`, que devuelve la zona, `computed_at`, `stored` (filas guardadas) y `new_likes` (calificaciones ≥ 3.5 posteriores al cálculo). Recalcula si nunca hubo cálculo, si venció, o si `stored = 0` y `new_likes`.

`postgres.SuggestionRefresher.RefreshUserSuggestions` hace todo en una transacción:

1. `UpsertSuggestionRefresh` va **primero**: bloquea la fila del usuario, así que dos cálculos simultáneos del mismo usuario se hacen uno detrás del otro.
2. `InsertTasteProfiles` con `user_id`: recalcula su perfil acústico. Si no le gusta nada con embedding, `DeleteTasteProfileForUser`.
3. `DeleteSuggestionsForUser` + `InsertSuggestionsForUser`: la consulta de HOME-05 acotada a ese usuario en `common` y `acoustic`.

Si el cálculo falla, se registra en el log y se sirven las sugerencias anteriores con su `computed_at` (o solo populares si nunca hubo). Quitar a los seguidos y completar con populares sigue en vivo, como en HOME-05.

El worker (`RefreshTasteProfiles`) solo reconstruye `user_taste_profiles` (`DELETE` + `INSERT … ON CONFLICT DO UPDATE`). El `ON CONFLICT` cubre que coincida con el cálculo de un usuario: el worker borra todas las filas y el cálculo del usuario espera esa fila. Al confirmarse el worker, el `INSERT` del usuario actualiza la fila nueva en lugar de chocar con ella. `TestUserSuggestionsContraPostgres` lanza cuatro cálculos del mismo usuario y el worker a la vez.

### 25.5 Código

| Capa | Archivo |
|---|---|
| Esquema | `db/migrations/20261211000024_recommendation_refresh.sql` |
| Queries | `recommendations.sql` (`GetRecommendationSeed` con `activity_at`; `GetHomeSelection`, `UpsertHomeSelection`, `ListHomeTracksByIDs`, `GetHomeSeed`); `suggestions.sql` (`InsertTasteProfiles` con `user_id` opcional y `ON CONFLICT`, `DeleteTasteProfileForUser`, `DeleteSuggestionsForUser`, `InsertSuggestionsForUser`, `UpsertSuggestionRefresh`, `GetSuggestionRefresh`) |
| Dominio | `HomeSection.NextRefreshAt` (`recommendation.go`), `SuggestionPage.NextRefreshAt` (`social.go`) |
| Puertos | `RecommendationStore` amplía; `SuggestionStore` amplía; `SuggestionRefresher` pasa a `RefreshTasteProfiles` y `RefreshUserSuggestions` (`UserSuggestionRefresh`) |
| Servicios | `refresh_schedule.go` (calendario, `recommendationFrequency`); `recommendation_service.go`; `suggestion_service.go` |
| Adaptadores | `postgres/recommendation_store.go`, `postgres/suggestion_store.go`; `handlers_home.go` y `handlers_social.go` leen `tz` |
| Cableado | `cmd/server.go` y `cmd/suggestions.go` pasan `cfg.FeedDefaultTimezone` |

### 25.6 Verificación

- Unitarias: `refresh_schedule_test.go`, `recommendation_refresh_test.go`, y los tests de HOME-01, HOME-05 y del handler de `/home` adaptados.
- Contra PostgreSQL (`make test-db`): `TestHomeSelectionContraPostgres` y `TestUserSuggestionsContraPostgres`. Migración probada en ambos sentidos.
- Prueba manual con un usuario temporal (detalle en `docs/solicitudes.md`): primera visita `popular` con `next_refresh_at` del lunes; renovación al calificar la primera canción; lo calificado sale sin recalcular; `daily`, `never` y vencimientos forzados moviendo `computed_at` en la BD; sugerencias calculadas una vez y recalculadas al vencer; `tz` inválida → `400`.


## 26. USER-05: Eliminar la Cuenta

`DELETE /users/me` elimina la cuenta de forma inmediata y definitiva tras confirmar la contraseña. Contrato en el README (endpoint 40) y decisiones en [`docs/solicitudes.md` (USER-05)](docs/solicitudes.md).

### 26.1 Qué cae en cascada y qué no

Casi todo cuelga de `users` con `ON DELETE CASCADE`: reseñas (y con ellas los comentarios, Me gusta y guardados de otras personas), calificaciones, Me gusta, guardados, seguimientos en los dos sentidos, refresh tokens, revocaciones, `spotify_links`, `user_email_tokens`, `password_attempts`, `user_consents`, `user_preferences`, perfiles acústicos, sugerencias (las suyas y las que lo sugieren a otros) y las selecciones de PREF-02. `catalog_sync_jobs.requested_by` pasa a `NULL`.

**Promedios y contadores:** no hace falta código. Los triggers por fila (`apply_rating_delta`, `apply_review_like_delta`, `apply_review_save_delta`, `apply_review_comment_delta`) también se disparan en los borrados en cascada. Si la reseña también se está borrando, su `UPDATE` no encuentra la fila. Los seguidores se cuentan en vivo.

**Lo que no se borra:**
- `login_attempts` (sin FK): sus filas `user:<uuid>` se quedan hasta la purga de 15 minutos. Ese UUID no se reutiliza, así que ya no afectan a ninguna cuenta, y siguen contando para el límite por IP. Borrarlas permitiría reiniciar ese límite creando y eliminando cuentas.
- `email_outbox`: el aviso de eliminación y los correos ya enviados (no tiene FK).

### 26.2 Comentarios (`20261212000025_account_deletion.sql`)

Con la cascada, sus raíces se llevarían las respuestas de otras personas (`parent_id ON DELETE CASCADE`). Para tratarlos como en `CommentRemover`:

- `review_comments.user_id` admite `NULL`, con FK `ON DELETE SET NULL` y un `CHECK review_comments_author` que solo permite `NULL` en raíces eliminados.
- El trigger `BEFORE DELETE ON users` (`prepare_user_comments_deletion`):
  1. bloquea sus raíces (`FOR UPDATE`); una respuesta nueva toma `FOR KEY SHARE` sobre su raíz y espera;
  2. marca como eliminados sus raíces con respuestas de otras personas;
  3. borra sus respuestas, y después los raíces ya eliminados que se quedaron sin respuestas;
  4. borra el resto de sus raíces.
  Así el `SET NULL` solo alcanza a raíces eliminados.
- Va en un trigger, y no en la transacción de Go, para que **cualquier** `DELETE FROM users` (las limpiezas de los tests o un borrado a mano) respete el `CHECK`. Sin el trigger, borrar a alguien con comentarios visibles fallaría.
- `GetComment`, `ListRootComments` y `ListReplies` usan `LEFT JOIN users`. `domain.Comment.Author` pasa a `*ReviewAuthor` y es `nil` sin autor (`commentAuthor`). `CreateComment` usa `sqlc.arg(user_id)::uuid` para que el parámetro siga sin ser nulo.
- La migración de bajada borra los raíces sin autor (con sus respuestas) antes de volver a `NOT NULL`.

### 26.3 Flujo

`AuthService.DeleteAccount` (`services/account_deletion.go`):
1. Busca al usuario. Si ya no existe, devuelve `ErrInvalidCredentials` (401).
2. `checkCurrentPassword` es el mismo helper que `ChangePassword`, con el mismo contador `password_attempts` (5 por hora → `RateLimitError`; fallo → `ErrWrongPassword`, que cuenta como intento).
3. `AccountDeletionTx.DeleteAccount` (`postgres.AccountTx`), en una transacción:
   - `LockUserForDeletion` bloquea la fila: una escritura suya que llegue a la vez espera por su FK y falla al confirmarse el borrado.
   - `HasSpotifyLink` decide si el aviso incluye el enlace a spotify.com/account/apps.
   - `DeletePendingEmailsForUser` borra los correos sin enviar a su dirección o a la nueva de un cambio pendiente, sin distinguir mayúsculas y salvo que sea de otra cuenta.
   - `DeleteUser` dispara el trigger y la cascada.
   - Encola el aviso (`account_deleted.txt/html`).
   Si el usuario desapareció entre medias, devuelve `ErrNotFound`, que el servicio convierte en 401.

El handler responde `204` sin cuerpo y traduce `ErrWrongPassword` a `403 "contraseña incorrecta"`. No pasa por `writeServiceError`, que lo convierte en 401 para el cambio de contraseña.

### 26.4 Sesiones

- **Access tokens:** el middleware usa `GetUserAccessState` (`users LEFT JOIN user_access_revocations`). Sin fila, el usuario ya no existe y el token se rechaza. Sigue siendo una sola consulta para el corte global, así que los access tokens de todos los dispositivos dejan de servir al instante.
- **Refresh tokens:** caen en cascada.
- **Escrituras en curso:** una que pasó el middleware justo antes del borrado falla por la FK hacia `users`. `writeServiceError` traduce un `23503` sobre `*_user_id_fkey` o `follows_follower_id_fkey` (`isDeletedUserFK`) a `401` en lugar de `500`. Los servicios que ya traducen el `23503` a `404` (Me gusta, guardar, seguir, comentar) responden `404` en ese caso límite.

### 26.5 Código

| Capa | Archivo |
|---|---|
| Esquema | `db/migrations/20261212000025_account_deletion.sql` |
| Queries | `account_deletion.sql` (nuevo); `revoked_tokens.sql` (`GetUserAccessState`); `comments.sql` (`LEFT JOIN`) |
| Dominio | `Comment.Author` es `*ReviewAuthor` (`social.go`) |
| Puerto | `AccountDeletionTx` en `ports/auth_ports.go` |
| Servicios | `account_deletion.go`; `password_change.go` (`checkCurrentPassword`); `comment_service.go` (`commentAuthor`); `emails.go` y `templates/account_deleted.*` |
| Adaptadores | `postgres/account_tx.go` (`DeleteAccount`); `handlers_auth.go` (`DeleteAccount`, `isDeletedUserFK`); `dto/auth_dto.go`; `router.go`; `middleware/auth_middleware.go` |
| Cableado | `cmd/server.go`: `authSvc.SetAccountDeletion(accountTx)` |

### 26.6 Verificación

- **Unitarias:** `account_deletion_test.go` (borrado y aviso, enlace de Spotify, contraseña incorrecta, límite compartido con `ChangePassword`, cuenta ya eliminada), `handlers_account_deletion_test.go` (`400`, `401`, `403`, `204`, `429`, FK → `401`) y el caso "usuario eliminado" de `TestRevocationChecker`.
- **Contra PostgreSQL (`make test-db`):** `TestDeleteAccountContraPostgres` cubre:
  - la desaparición de todo lo suyo;
  - el promedio de la canción y los contadores de una reseña ajena;
  - los cuatro casos de hilos;
  - el `CHECK`;
  - el outbox;
  - el correo y el username libres;
  - el segundo borrado (`ErrNotFound`).
  Migración probada en ambos sentidos.
- **Prueba manual:**
  - `400` sin `password`, `403` con una contraseña incorrecta, `204` con la correcta y `401` con el mismo token después.
  - El correo y el username sirvieron para registrarse otra vez.
  - Su raíz con respuesta quedó con `author: null`, `likes_count` bajó de 1 a 0, `comments_count` de 2 a 1 y el promedio de la canción volvió a `NULL`.
  - El aviso quedó en el outbox.

## 27. USER-06: Subir la Foto de Perfil desde el Dispositivo

`POST /users/me/avatar` recibe una imagen (`multipart/form-data`), la procesa y la pone como foto de perfil. `GET /avatars/{id}.jpg|png` la sirve. Contrato en el README (endpoint 41) y decisiones en [`docs/solicitudes.md` (USER-06)](docs/solicitudes.md).

### 27.1 Almacenamiento (`20261212000026_user_avatars.sql`)

`user_avatars (id PK, user_id UNIQUE → users ON DELETE CASCADE, content_type CHECK (image/jpeg | image/png), data BYTEA, created_at)`:

- **En la BD y no en disco:** Render borra el disco en cada deploy, y así las fotos entran en los backups y caen con la cuenta (USER-05).
- **Una sola foto por usuario:** la que está en uso. `ReplaceUserAvatar` hace `INSERT … ON CONFLICT (user_id) DO UPDATE` con un `id` nuevo, así que la URL anterior deja de existir.
- **Peso:** una foto de 512×512 ocupa unos 25–60 KB en JPEG.

`postgres.AvatarTx.ReplaceAvatar` actualiza primero `users.avatar_url` (`SetUploadedAvatarURL`; si no hay fila, `ErrNotFound`) y después guarda la foto, en una transacción.

**Limpieza con `PATCH /users/me`:** `UpdateUserProfile` pasa a ser un CTE. El `UPDATE` va en `updated`, y `dropped` borra la foto si se envió `avatar_url` (`set_avatar_url`) y el nuevo valor ya no contiene su `id`.
- El `DELETE` usa `USING updated`, así que si el `UPDATE` no se aplica (cooldown del username), tampoco se borra.
- Reenviar la misma URL la conserva.
- La consulta devuelve `UpdateUserProfileRow` (mismos campos que `User`). `ProfileStore` cambió y el servicio la convierte con `sqlc.User(row)`.

### 27.2 Procesado (`services/avatar_image.go`)

`processAvatar(data, crop)`:
1. `sniffImage` mira los bytes mágicos (`FF D8 FF`, firma PNG, `RIFF…WEBP`). Lo demás es `400` de formato.
2. `DecodeConfig` lee las dimensiones de la cabecera. Más de 10 000 px por lado o 40 MP es `400 "la imagen es demasiado grande"`, antes de reservar memoria para decodificar.
3. Decodifica con `image/jpeg`, `image/png` (un APNG da su primer fotograma) o `golang.org/x/image/webp` (sin WebP animado).
4. `jpegOrientation` lee la etiqueta EXIF Orientation (0x0112). Es un lector mínimo propio: recorre los segmentos hasta SOS, busca el APP1 `Exif`, admite los dos órdenes de bytes y devuelve 1 ante cualquier dato inválido.
5. **Recorte:**
   - `clampCrop` ajusta el recorte pedido a la imagen **orientada**. Sin recorte o con `size <= 0`, usa el cuadrado central.
   - `orientedToSource` pasa ese cuadrado a coordenadas de la imagen guardada.
   - `draw.CatmullRom.Scale` lo reduce a `min(lado, 512)`.
   - `orient` gira o refleja solo ese resultado (cuadrado y pequeño), en lugar de la imagen completa.
6. Si `dst.Opaque()`, codifica JPEG con calidad 85; si no, PNG con `BestCompression`. Volver a codificar descarta el EXIF, incluido el GPS.

WebP no se codifica: en Go puro solo se puede leer, y la imagen se compila con `CGO_ENABLED=0`.

### 27.3 Servicio y handler

- **`AvatarService.Upload`:**
  1. Sin `PUBLIC_BASE_URL` → `ErrAvatarUploadDisabled` (503).
  2. `userLimiter` (ráfaga de 5, 10 por hora, en memoria) → `RateLimitError`.
  3. Un semáforo de 2 (`maxConcurrentAvatars`) acota la memoria: decodificar una imagen de 40 MP ocupa unos 160 MB.
  4. Procesa y guarda con la URL `PUBLIC_BASE_URL + AvatarPath(id, tipo)`.
  5. Devuelve el `UserProfile` (con `spotify`, como el resto).
- **`AvatarService.Get`:** `ErrNotFound` si no existe o la extensión no coincide con el tipo guardado.
- **`AvatarHandler.Upload`:**
  - Lee el formulario en streaming (`MultipartReader`) bajo un `MaxBytesReader` de 5 MB + 64 KB.
  - El archivo se lee con `LimitReader(5 MB + 1)`: un byte de más, o el `MaxBytesError`, da `413`.
  - `x`, `y` y `size` se leen como enteros (si no lo son, `400`) y solo cuentan si llegan los tres. Los campos desconocidos se descartan.
- **`AvatarHandler.Serve`:** ruta pública. Responde con `Content-Type` guardado, `Cache-Control: public, max-age=31536000, immutable` y `nosniff`.

### 27.4 Código

| Capa | Archivo |
|---|---|
| Esquema y queries | `db/migrations/20261212000026_user_avatars.sql`, `db/queries/avatars.sql`; `users.sql` (`UpdateUserProfile` con CTE) |
| Configuración | `config.go` (`PUBLIC_BASE_URL`, `validatePublicBaseURL`) |
| Dominio | `ErrAvatarUploadDisabled` (`user.go`) |
| Puertos | `AvatarStore`, `AvatarTx`; `ProfileStore.UpdateUserProfile` devuelve `UpdateUserProfileRow` |
| Servicios | `avatar_image.go` (procesado y EXIF), `avatar_service.go` |
| Adaptadores | `postgres/avatar_tx.go`; `handlers_avatar.go`; `router.go` (`RouterOptions.Avatars`); 503 en `writeServiceError` |
| Cableado | `cmd/server.go` (`NewAvatarService`, aviso en el log sin `PUBLIC_BASE_URL`) |
| Dependencia | `golang.org/x/image` (WebP y `draw`) |

### 27.5 Verificación

- **Unitarias:**
  - `avatar_image_test.go`: recorte central, sin agrandar, transparencia → PNG, WebP, formatos no admitidos, dimensiones excesivas con un PNG que solo tiene cabecera, EXIF 6 en los dos órdenes de bytes, recorte con orientación, `clampCrop`, `jpegOrientation` y `orient`.
  - `avatar_service_test.go`: subir, servir, reemplazar, errores y límite.
  - `handlers_avatar_test.go`: `200` con recorte, caché, `404`, `400`, `413`, `503` y `429`.
  - `TestPublicBaseURL`.
- **Contra PostgreSQL (`make test-db`):** `TestAvatarsContraPostgres` cubre:
  - el reemplazo y el `CHECK`;
  - un usuario inexistente;
  - `PATCH` sin avatar, con la misma URL y dentro del cooldown: se conserva;
  - `PATCH` con `null` o un enlace: se borra;
  - la cascada.
  Migración probada en ambos sentidos.
- **Prueba manual:**
  - Un JPEG de 3000 px y 1,3 MB → `200` en 0,3 s; se sirvió como JPEG de 512×512 y 25 KB con las cabeceras de caché.
  - Un PNG con recorte de 300 → 300×300; la foto anterior → `404`.
  - Un archivo de 9,3 MB → `413`; un HEIC chico → `400`; sin token → `401`.
  - `PATCH avatar_url: null` → robot, y la foto subida → `404`.
  - La sexta subida seguida → `429` con `Retry-After`.

## 28. PROF-01: Reseñas de un Usuario

`GET /users/{id}/reviews` lista las reseñas de un usuario para la pestaña "Mis Reseñas" del perfil, con la misma tarjeta del feed. Contrato en el README (endpoint 25.1) y decisiones en [`docs/solicitudes.md` (PROF-01)](docs/solicitudes.md).

- **Queries (`feed.sql`):**
  - `ListUserReviews` devuelve las mismas columnas que `ListFollowingFeed`, filtradas por `user_id` y con keyset sobre `(created_at, id)`. Usa `idx_reviews_user_created`, que ya existía, así que no hubo migración.
  - `target_type` es un `sqlc.narg` que se compara con `song_id`, `album_id` o `artist_id IS NOT NULL`.
  - `CountUserReviews` aplica el mismo filtro.
  - `ResolveUserID` (UUID o username) evita los conteos de `GetPublicProfile`.
- **Servicio (`FeedService.UserReviews`):**
  - Valida `limit` (`pageLimit`) y `target_type`.
  - Interpreta `{id}` con `parseUserRef`, que ahora comparte con `SocialService.Profile`.
  - Resuelve el usuario (`404` si no existe).
  - El cursor tiene el scope `user-reviews:<id>:<filtro>`, así que uno de otro usuario o de otro filtro da `400`.
  - Las filas se convierten a `ListReviewsByTargetRow`, que tiene los mismos campos, y pasan por `FeedService.reviews`, que adjunta `target.summary`.
- **Respuesta:** `UserReviewsPage { user_id, target_type, limit, total, next_cursor, reviews }`.
- **Handler y ruta:** `SocialHandler.UserReviews` está en el grupo protegido, junto a `/followers` y `/following`.

**Verificación:**
- **Unitarias:**
  - `TestUserReviews`: por username y por UUID, paginación, filtro en las dos consultas, cursor de otro filtro o de otro usuario, `404`, `400` y lista vacía.
  - `TestUserReviewsHTTP` y la ruta en `TestRutasSocialesRequierenBearer`.
- **Contra PostgreSQL:** `TestUserReviewsContraPostgres` cubre el orden, el cursor, los filtros, los totales, los campos sociales, la calificación del autor y `ResolveUserID`. `EXPLAIN` confirma que usa `idx_reviews_user_created`.
- **Prueba manual con los datos de seed:**
  - `limit=1` dio `total: 2` y un cursor, y la segunda página trajo la más antigua.
  - `target_type=album` dio una lista vacía con `total: 0`.
  - El cursor con otro filtro dio `400`, un usuario inexistente `404` y sin token `401`.

## 29. PROF-02: Historial de Calificaciones de un Usuario

`GET /users/{id}/ratings` lista las calificaciones de un usuario, del último cambio de puntaje al más antiguo, para "Historial de Calificaciones". Contrato en el README (endpoint 25.2) y decisiones en [`docs/solicitudes.md` (PROF-02)](docs/solicitudes.md).

**Migración (`20261212000027_ratings_history.sql`):**
- **Índice:** `idx_ratings_user_updated (user_id, updated_at DESC, id DESC)`.
- **Trigger:** `trigger_ratings_updated_at` pasa a tener `WHEN (OLD.score IS DISTINCT FROM NEW.score)`. El upsert de `POST /ratings` hace `DO UPDATE` aunque el puntaje sea el mismo, así que antes repetir un voto cambiaba `updated_at`. Ahora `updated_at` significa "cambió el puntaje". El upsert sigue devolviendo la fila (`200`).
- **Efecto en PREF-02:** `GetRecommendationSeed.activity_at` y `GetSuggestionRefresh.new_likes` comparan `updated_at`, así que repetir un voto ya no cuenta como actividad nueva.
- La migración de bajada restaura el trigger anterior.

**Queries (`ratings.sql`):**
- `ListUserRatings`:
  - keyset sobre `(updated_at, id)`;
  - `target_type` opcional, como en PROF-01;
  - `review_id` sale de un `LEFT JOIN reviews` del mismo usuario y objetivo (índices únicos parciales de `reviews`).
- `CountUserRatings` aplica el mismo filtro.

**Servicio (`FeedService.UserRatings`):**
- Comparte con `UserReviews` el helper `userListQuery`, que valida `limit` y `target_type`, resuelve el usuario con `ResolveUserID` (`404`) y decodifica el cursor ligado a `kind:usuario:filtro`. Por eso un cursor de reseñas no sirve para calificaciones.
- Adjunta `target.summary` con `summarizeTargets`.
- El cursor guarda `updated_at` en el campo de fecha de `keysetCursor`.
- No depende de quién pide: no hay campos del usuario que pide y cualquiera con sesión lo ve.

**Respuesta:** `UserRatingsPage { user_id, target_type, limit, total, next_cursor, ratings: [UserRating] }`. Cada `UserRating` lleva `id`, `score`, `created_at`, `updated_at`, `review_id` y `target`.

**Verificación:**
- **Unitarias:** `TestUserRatings` (paginación, cursor sobre `updated_at`, filtro, cursores de otro filtro o del listado de reseñas, `404`, `400`, lista vacía), `TestUserRatingsHTTP` y la ruta en `TestRutasSocialesRequierenBearer`.
- **Contra PostgreSQL:** `TestUserRatingsContraPostgres` cubre:
  - el orden por último voto;
  - que el mismo puntaje no cambie `updated_at` ni el orden, y que cambiarlo sí suba la calificación;
  - el cursor, los filtros y los totales;
  - `review_id`, sin contar la reseña ajena.
  `EXPLAIN` confirma que usa `idx_ratings_user_updated`. Migración probada en ambos sentidos.
- **Prueba manual:**
  - Tres votos aparecieron en orden inverso, con `review_id` solo en el álbum reseñado y `summary` en todos.
  - Repetir 4 en una canción no la movió; cambiarla a 2 la subió.
  - `target_type=album` dio `total: 1`; un usuario inexistente dio `404` y sin token `401`.

## 30. PROF-03: Estadísticas de Calificaciones del Perfil

`GET /users/{id}` añade `ratings_count`, `average_score` y `five_star_count` (totales), más `ratings_by_type` con lo mismo para `song`, `album` y `artist`. Lo usan ProfileStats y "Una vida en canciones". Contrato en el README (sección de seguidores) y decisiones en [`docs/solicitudes.md` (PROF-03)](docs/solicitudes.md).

**Migración (`20261212000028_user_rating_stats.sql`):**
- **Tabla `user_rating_stats`:**
  - clave primaria `(user_id, target_type)`, con `target_type` en `song | album | artist`;
  - columnas `ratings_count`, `score_halves BIGINT` (suma de score×2: entera y exacta) y `five_star_count`, todas con `CHECK >= 0`;
  - borrado en cascada desde `users`.
- **Trigger `trigger_ratings_user_stats`:**
  - corre `AFTER INSERT OR DELETE OR UPDATE OF score, user_id, song_id, album_id, artist_id ON ratings` y llama a `apply_user_rating_delta`, que resta el voto viejo y suma el nuevo con `adjust_user_rating_stats`;
  - es el mismo patrón de deltas que `adjust_rating_stats` (§6.2): O(1) por voto y sin perder votos concurrentes, porque el `UPDATE` bloquea la fila.
  - **Sumar** hace `INSERT … ON CONFLICT DO UPDATE`.
  - **Restar** hace solo `UPDATE`. En la cascada de USER-05 los votos se borran mientras se borra el usuario, y un `INSERT` fallaría por la FK. Si la fila de stats ya se borró, el `UPDATE` no toca nada.
- **Relleno:** un `INSERT … SELECT … GROUP BY` desde `ratings`.
- **Down:** borra el trigger, las funciones y la tabla.

**Query:** `GetPublicProfile` hace `CROSS JOIN LATERAL` sobre las filas del usuario en `user_rating_stats` (como mucho 3, por la clave primaria). Con `sum(...) FILTER (WHERE target_type = …)` y `coalesce(…, 0)` devuelve 9 columnas: `song_ratings`, `song_halves`, `song_five_star` y lo mismo para `album_` y `artist_`.

**Servicio:**
- `SocialService.Profile` arma `RatingsByType` con `ratingSummary` y suma los tres tipos para el `RatingSummary` embebido en `PublicProfile`.
- El promedio sale de `roundedAverage(halves, count)`, extraído de `ratingsFromDistribution` (RATE-01). Redondea a 2 decimales, la mitad hacia arriba, con aritmética entera, y devuelve `nil` sin votos. Catálogo y perfil redondean igual.
- Follow y Unfollow devuelven el perfil, así que también traen los campos nuevos.

**Verificación:**
- **Unitarias:** `TestProfileRatingStats` (totales, desglose, redondeo de 33 medias / 4 votos a 4,13, tipo sin votos con `null`, forma del JSON con `average_score: null` presente) y `TestProfileSinCalificaciones`.
- **Contra PostgreSQL:** `TestUserRatingStatsContraPostgres` compara la tabla con un agregado real sobre `ratings` tras insertar votos de los tres tipos, repetir un puntaje, cambiarlo (5 → 3,5 mueve el 5 estrellas), borrar un voto y eliminar al usuario. Tras eliminarlo, la cascada no falla, no quedan filas suyas y las de otra persona siguen cuadrando.
- **Migración:** probada en ambos sentidos; el relleno cuadra con `ratings`.
- **Prueba manual** con un usuario temporal, borrado con `DELETE /users/me`:
  - Sin votos, todo en 0 / `null`.
  - Canción 5, canción 2,5 y álbum 4 → `3`, `3.83`, `1`.
  - Repetir el 5 no cambió nada; pasarlo a 3 → `3.17` y 0 de 5 estrellas.
  - Tras borrar la cuenta, los contadores del resto siguieron cuadrando con `ratings`.

## 31. PLAY-01: Vista Previa de 30 s

Todas las canciones traen `preview_url: string | null`, el enlace estable `{PUBLIC_BASE_URL}/api/v1/music/tracks/{id}/preview`. Esa ruta pública redirige (302) al MP3 de 30 s de Deezer, buscado por ISRC. Contrato en el README (endpoint 42) y decisiones en [`docs/solicitudes.md` (PLAY-01)](docs/solicitudes.md).

**Migración (`20261212000029_track_previews.sql`):** columnas nuevas en `song_metadata`:
- `deezer_id BIGINT`, `preview_url TEXT`, `preview_expires_at TIMESTAMPTZ`, `preview_checked_at TIMESTAMPTZ`;
- `preview_status TEXT NOT NULL DEFAULT 'unknown'` con `CHECK IN ('unknown', 'found', 'not_found')`. El default constante no reescribe la tabla.

**Queries:**
- Las 7 consultas de canciones (`SearchTracksTrigram`, `GetTrack`, `ListTracksByAlbum`, `ListTracksByArtist`, `RecommendSimilarTracks`, `ListPopularTracks`, `ListHomeTracksByIDs`) y el `RETURNING` de `UpsertSongFromSpotify` devuelven `has_preview = isrc IS NOT NULL AND preview_status <> 'not_found'`. En las tres de recomendaciones va en la misma posición, para que la conversión `sqlc.ListPopularTracksRow(r)` siga compilando.
- `db/queries/previews.sql`: `GetTrackPreview` (id local o de Spotify), `SaveTrackPreview` (marca `found`) y `MarkTrackPreviewNotFound` (borra la caché).

**Listados (`services/preview_service.go`, `PreviewLinks`):**
- `domain.Track` gana `PreviewURL *string` (`json:"preview_url"`, siempre presente) y `HasPreview bool` (`json:"-"`). Cada conversión de fila copia `HasPreview`.
- `PreviewLinks.fill` arma `PreviewURL` justo antes de responder: `Search`, `ArtistTracks`, `GetAlbum`, `trackDetail` (que usan `GetTrack` y `SummarizeTarget`) y `RecommendationService.items`. Con base vacía (sin `PUBLIC_BASE_URL` o con `DEEZER_ENABLED=false`) siempre es `nil`.
- `applyTrackEnrichment` hereda `HasPreview` de la canción recién enlazada con Spotify: una canción del CSV que se enlaza dentro del presupuesto sale con enlace en la misma respuesta.

**Resolución (`PreviewService.Resolve`):**
1. Lee la fila. Sin ISRC o con `not_found` → `domain.ErrPreviewNotFound`, sin llamar a Deezer.
2. Si el enlace guardado vence en más de 2 minutos (`previewRefreshMargin`), lo devuelve.
3. Si no, consulta Deezer dentro de un `singleflight` por canción. Usa `context.WithoutCancel` y un tope de 10 s, para que los demás oyentes no fallen si el primero se va.
4. Pide por `deezer_id` si lo hay. Si Deezer ya no tiene ese id, o no lo hay, pide por ISRC.
5. "No encontrada" → `MarkTrackPreviewNotFound`. Cualquier otro error → `*domain.PreviewUnavailableError` con el `Retry-After` del proveedor, sin guardar nada. Éxito → `SaveTrackPreview`; si la firma no traía caducidad, se guarda sin `preview_expires_at` (no queda vigente).

**Cliente (`adapters/secondary/deezer`):**
- `GET /track/isrc:{isrc}` y `GET /track/{id}`, con timeout de 5 s y un `rate.Limiter` de 40 peticiones cada 5 s (Deezer admite 50 por IP).
- Deezer responde `200` también a los errores. `error.code 800` o `preview: ""` → `ErrPreviewNotFound`. Los códigos 4 (cuota) y 700 (ocupado) → `APIError` con 5 s de espera. HTTP distinto de 200 → `APIError` con su `Retry-After`.
- La caducidad sale de `hdnea=exp=<unix>~…` en el enlace (hoy unos 15 minutos).

**HTTP:**
- `PreviewHandler.Preview` se monta en `GET` y `HEAD /api/v1/music/tracks/{id}/preview`, fuera del grupo con Bearer, y responde `302` con `Cache-Control: no-store`.
- `middleware.IPRateLimit(PREVIEW_IP_LIMIT)`: un `rate.Limiter` por IP (la que deja `ClientIP`), en memoria, porque hay una sola instancia. Las IP sin actividad en 10 minutos se olvidan. GET y HEAD comparten el mismo limitador.
- `writeServiceError`: `ErrPreviewNotFound` → `404`; `PreviewUnavailableError` → `503` con `Retry-After` (5 s si Deezer no indicó otro). CORS admite `HEAD`.

**Configuración:** `DEEZER_ENABLED` (default `true`; con `false` la ruta no se monta), `DEEZER_API_URL` (default `https://api.deezer.com`, validada como origen) y `PREVIEW_IP_LIMIT` (default 60; 0 = sin límite; negativo = error). Nuevo `boolOr` en `config`.

**Verificación:**
- **Unitarias:**
  - `deezer/client_test.go` (encontrada, no encontrada, errores temporales, caducidad).
  - `preview_service_test.go` (caché, renovación, vuelta al ISRC, marcado, errores temporales, `PreviewLinks`, forma del JSON).
  - Pruebas de `preview_url` en `music_service_test.go` y `recommendation_service_test.go`.
  - `ip_rate_limit_test.go` y `handlers_preview_test.go`.
- **Contra PostgreSQL:** `TestTrackPreviewsContraPostgres`, dentro de una transacción revertida.
- **Migración:** probada en ambos sentidos.
- **Prueba manual con Deezer real:** `302` en 0,57 s la primera vez y 0,02 s desde la caché; el MP3 responde `200 audio/mpeg`; sin ISRC → `404`; al pasar el límite → `429`.

## 32. REV-03: Fragmento de la Reseña

Las reseñas de canciones pueden llevar `snippet_start_ms` y `snippet_duration_ms`, el fragmento que eligió el autor ("Elige tus 30 segundos"). Contrato en el README (endpoints 18 y 21) y decisiones en [`docs/solicitudes.md` (REV-03)](docs/solicitudes.md).

**Migración (`20261213000030_review_snippets.sql`):** `snippet_start_ms INT` y `snippet_duration_ms INT` en `reviews`, con cuatro `CHECK`:
- `reviews_snippet_together`: los dos nulos o los dos con valor.
- `reviews_snippet_song_only`: solo con `song_id`.
- `reviews_snippet_start`: `>= 0`.
- `reviews_snippet_duration`: `BETWEEN 5000 AND 30000`.

Que el fragmento termine antes del final de la canción depende de `song_metadata.duration_ms` y se valida solo en el servicio.

**Queries:**
- `CreateReview` y `UpdateReview` reciben los dos campos (`sqlc.narg`). `UpdateReview` los reemplaza: sin ellos, el fragmento se quita.
- Las 6 consultas que devuelven reseñas (`GetReviewByID` y `ListReviewsByTarget` en `reviews.sql`, y `ListPopularFeed`, `ListFollowingFeed`, `ListSavedReviews` y `ListUserReviews` en `feed.sql`) traen las dos columnas justo después de `popularity_score`. Así las conversiones `sqlc.ListReviewsByTargetRow(r)` siguen compilando; `ListSavedReviews`, que se convierte campo por campo, los copia a mano.
- Nuevas: `GetSongDuration` (al publicar) y `GetReviewSong` (canción y duración de una reseña, al editar).

**Servicio (`services/review_snippet.go`):**
1. `snippetShape` valida lo que no depende de la canción: que vayan juntos, la duración y el inicio.
2. `Create`: después de la forma, rechaza un fragmento con `target_type` distinto de `song` antes de resolver el objetivo. Luego `checkSnippetForSong` compara con `duration_ms`.
3. `Update`: forma, después `checkOwner` (el `403` va antes que leer la canción) y luego `checkSnippetForReview`, que rechaza reseñas sin `song_id`.
4. `snippetFitsSong` suma en `int64` para que inicio + duración no desborde, y rechaza una canción sin duración.
- `domain.Review` gana `SnippetStartMs` y `SnippetDurationMs` (`*int32`, siempre en el JSON) y `reviewFromRow` los copia. Los DTO los reciben como `*int32`: un número con decimales falla al decodificar (`400 "solicitud inválida"`).

**Verificación:**
- **Unitarias:** `review_snippet_test.go` (cada regla, límites exactos, álbum y artista, canción sin duración, edición, quitar al omitir, `403` primero) y `TestFragmentoDeResenaHTTP`.
- **Contra PostgreSQL:** `TestReviewSnippetsContraPostgres` (los `CHECK` directo contra la tabla; las 6 consultas devuelven el fragmento; `UpdateReview` sin él lo quita).
- **Migración:** probada en ambos sentidos.
- **Prueba manual** con dos usuarios del seed: reseña con fragmento visible en Para ti, guardadas, reseñas del usuario, del objetivo y `/reviews/my`; `400` al pasarse del final y en un álbum; PUT sin fragmento lo quita. Datos de prueba borrados.

