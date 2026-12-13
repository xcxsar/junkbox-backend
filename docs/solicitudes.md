# Solicitudes del frontend

Registro de las peticiones del equipo de frontend al backend: qué se pidió, qué se decidió y cómo quedó el contrato de la API. Cada solicitud conserva su ID original.

---

### AUTH-03 · Aceptación de términos y privacidad

- **Estado:** Resuelta · **Opción elegida:** (a) · **Fecha:** 2026-11-12
- **Responsable:** Backend

#### Qué se pidió

El formulario de registro tiene la casilla "Acepto los Términos de Servicio y la Política de Privacidad", pero `RegisterRequest` no tenía ese campo y, por `DisallowUnknownFields`, enviar `terms_accepted` devolvía `400 "solicitud inválida"`. Se pidió (a) aceptar `terms_accepted` como obligatorio y, opcionalmente, guardar fecha y versión, o (b) confirmar que bastaba con validarlo en el frontend.

#### Decisión

Se implementó la **opción (a)**, guardando fecha y versión:

- Validar solo en el frontend no basta: cualquier cliente que llame directo a la API podría crear una cuenta sin aceptar.
- Guardar fecha y versión sirve como evidencia del consentimiento (LFPDPPP).
- **La versión la define el servidor** (`TERMS_VERSION`), no el cliente, para que no se pueda enviar una versión arbitraria.
- Solo se guarda fecha y versión; no se guardan IP ni User-Agent, para minimizar los datos personales.

#### Contrato de la API

`POST /api/v1/auth/register`

```json
{
  "username": "melomano",
  "email": "melomano@junkbox.local",
  "password": "Password123!",
  "display_name": "Crítico Musical",
  "avatar_url": "https://…",
  "terms_accepted": true
}
```

| Caso | Respuesta |
| --- | --- |
| `terms_accepted: true` y datos válidos | `201` con `access_token`, `refresh_token`, `expires_in` y `user` (sin cambios) |
| `terms_accepted: false` | `400 {"error": "debes aceptar los Términos de Servicio y la Política de Privacidad"}` |
| `terms_accepted` ausente | `400` con el mismo mensaje (ausente cuenta como `false`) |

La validación de términos se hace antes que las demás, así que si la casilla no está marcada, ese es el error que llega aunque otros campos también fallen.

#### Persistencia

- Migración `db/migrations/20261112000008_create_user_consents.sql`: tabla `user_consents (user_id, document, version, accepted_at)` con `document` ∈ {`terms`, `privacy`}. Se guarda una fila por documento para poder versionarlos por separado más adelante.
- El usuario y sus consentimientos se insertan en **una sola transacción** (`internal/adapters/secondary/postgres/registration_tx.go`), así que no puede quedar una cuenta sin consentimiento registrado.
- La versión sale de la variable `TERMS_VERSION` (default `"2026-11-12"`, máx. 50 caracteres), definida en `.env.template`.
- Los usuarios del seed (cuentas internas del equipo) no tienen filas en `user_consents`.

#### Qué tiene que hacer el frontend

1. Añadir `"terms_accepted": true` al body de registro (hoy no se envía).
2. Mantener el botón "Crear cuenta" deshabilitado hasta marcar la casilla. El backend también lo valida.
3. Mostrar el mensaje del `400` si llegara (por ejemplo, desde un cliente desactualizado).
4. Cuando se publique una nueva versión de `/terminos` o `/privacidad`, avisar a backend para actualizar `TERMS_VERSION`.

#### Pendiente / fuera de alcance

- Revisión legal del texto de `/terminos` y `/privacidad` (propuesta LFPDPPP).
- Pedir que los usuarios existentes vuelvan a aceptar cuando cambie la versión (requeriría un endpoint y un flujo nuevos).

#### Verificación

- `go test ./...`: `TestRegisterSinAceptarTerminos`, versión guardada en `TestRegisterOK`, `TestRegisterExigeTerminos` (handler) y `TestTermsVersion` (config).
- Prueba manual contra Postgres: `true` → `201` y dos filas (`terms`, `privacy`, `2026-11-12`); `false` y campo ausente → `400`. `migrate-down`/`migrate-up` aplican sin errores.

---

### AUTH-06 · El registro acepta correos con dominio sin punto

- **Estado:** Resuelta · **Fecha:** 2026-11-12
- **Responsable:** Backend

#### Qué se pidió

`validateRegister` (`internal/core/services/auth_service.go`) validaba el correo solo con `net/mail.ParseAddress`, que acepta `usuario@dominio` sin punto. Así se podían crear cuentas con correos inexistentes (p. ej. `agsdafsafsdfs@fdsafsadfas`). Se pidió exigir que el dominio tenga al menos un punto y un TLD de 2 o más letras, y responder `400 {"error": "email inválido"}` si no, o confirmar por escrito que se seguirían aceptando.

#### Decisión

Se implementó en el backend: ya no se aceptan estos correos. La validación del frontend (`EMAIL_PATTERN`) no basta porque la API se puede llamar directamente.

Regla nueva (además de `ParseAddress` y el máximo de 255 caracteres):

- El dominio debe tener al menos un punto.
- El último segmento (TLD) debe tener 2 o más letras, o ser un TLD internacional en punycode (`xn--…`), para no rechazar dominios reales con caracteres no latinos.
- Se rechazan los literales IP (`usuario@[127.0.0.1]`) y los TLD numéricos.

#### Contrato de la API

`POST /api/v1/auth/register`: si el correo no cumple la regla responde `400 {"error": "email inválido"}`, el mismo mensaje que ya existía para los correos mal formados.

| Correo | Resultado |
| --- | --- |
| `agsdafsafsdfs@fdsafsadfas` | `400` (dominio sin punto) |
| `a@b.c` | `400` (TLD de 1 letra) |
| `a@b.123` | `400` (TLD numérico) |
| `a@[127.0.0.1]` | `400` (literal IP) |
| `x@junkbox.local` | aceptado |
| `a@sub.dominio.mx` | aceptado |
| `a@xn--80ak6aa92e.xn--p1ai` | aceptado (punycode) |

#### Impacto en el frontend

Ninguno funcional: `EMAIL_PATTERN` en `auth.validation.ts` ya exige `usuario@dominio.tld` y es coherente con la regla del backend. El cambio solo afecta al registro: login y recuperación de contraseña no validan el formato, así que una cuenta ya creada con un correo así podría seguir entrando.

#### Pendiente / fuera de alcance

- Cuentas existentes: en la base de datos local hay **0** cuentas que incumplan la regla. Para revisar otros entornos:
  ```sql
  SELECT id, username, email FROM users
  WHERE email !~ '@[^@]+\.([a-z]{2,63}|xn--[a-z0-9-]+)$';
  ```
- No se comprueba que el dominio exista (registros MX). La verificación por correo sigue siendo la que confirma que el buzón es real.

#### Verificación

- `go test ./...`: casos nuevos en `TestRegisterValidaciones` (sin punto, TLD de 1 letra, TLD numérico, literal IP) y `TestRegisterEmailsValidos` (dominio `.local` del seed, subdominio y punycode).
- Prueba manual contra el servidor local: `agsdafsafsdfs@fdsafsadfas` → `400 {"error":"email inválido"}`; `…@dominio.mx` → `201` (el usuario de prueba se borró).

---

### AUTH-07 · Límite de intentos al iniciar sesión

- **Estado:** Resuelta · **Fecha:** 2026-12-11
- **Responsable:** Backend

#### Qué se pidió

`POST /auth/login` no limitaba los intentos fallidos, y con el sitio publicado cualquiera podía probar contraseñas sin límite contra una cuenta. Se pidió contar los fallos por cuenta (`identifier` normalizado) y por IP, por ejemplo 5 en 15 minutos por cuenta y 20 por IP, y responder `429` con `Retry-After` mientras durara el bloqueo. Además, se pidió no revelar si la cuenta existe (un identificador inexistente cuenta igual), que un inicio de sesión correcto reiniciara el contador de la cuenta, y reutilizar el mecanismo de `password_attempts` (USER-02) si convenía.

#### Decisión

| Tema | Elegido | Alternativas consideradas |
|---|---|---|
| Almacenamiento | Tabla nueva `login_attempts` | Generalizar `password_attempts` (va por `user_id` y una cuenta inexistente no lo tiene); en memoria (se pierde al reiniciar) |
| Clave de la cuenta | `user_id` si existe (email y username comparten contador); si no, el identificador normalizado | Siempre el identificador (10 intentos: 5 por email y 5 por username) |
| Ventana | Deslizante de 15 min, como USER-02 | Bloqueo fijo de 15 min desde el 5.º fallo |
| Límite por cuenta | **5 por cuenta+IP**, con un tope de 50 por cuenta desde todas las IPs | 5 por cuenta, como en la solicitud: cualquiera podría bloquear a otra persona a propósito |
| Límite por IP | 20, con las IPv6 agrupadas por `/64` | IP exacta (con IPv6 se esquiva) |
| IP del cliente | `X-Forwarded-For` solo de proxies en `TRUSTED_PROXIES` | Solo `RemoteAddr` (con un proxy delante, todos compartirían la IP); dejar `RealIP` (se falsifica) |
| Login correcto | Marca los fallos de la cuenta (`cleared_at`): dejan de contar para ella y siguen contando para la IP | Borrarlos (entrar a una cuenta propia reiniciaría el límite de la IP) |
| Durante el bloqueo | `429` sin comparar la contraseña, aunque sea correcta; el intento no cuenta | Contarlo también (un cliente que reintenta nunca saldría) |
| Otros flujos | Recuperar la contraseña por correo y cambiarla con sesión iniciada también reinician la cuenta | — |
| Configuración | Constantes | Variables de entorno |
| N del mensaje | Minutos redondeados hacia arriba, mínimo 1 | `humanDuration` (redondea al más cercano y puede prometer menos tiempo del real) |

Se aparta de la solicitud en un punto: el límite de 5 es por **cuenta+IP**, no solo por cuenta. Con 5 por cuenta, cualquiera podría dejar a otra persona sin poder entrar con solo fallar 5 veces cada 15 minutos. Para el frontend no cambia nada: recibe el mismo `429`.

También se cambió cómo se obtiene la IP del cliente: `chi middleware.RealIP` aceptaba `X-Forwarded-For` de cualquiera, y con eso el límite por IP se esquivaba.

#### Contrato de la API

`POST /api/v1/auth/login`, en una ventana deslizante de 15 minutos: con 5 fallos de la misma cuenta desde la misma IP, 50 de la cuenta desde cualquier IP o 20 desde la IP contra cualquier cuenta, responde:

```
HTTP/1.1 429 Too Many Requests
Retry-After: 899

{ "error": "demasiados intentos; inténtalo de nuevo en 15 minutos" }
```

- `Retry-After` va en segundos, hasta que sale de la ventana el fallo más antiguo. `N` es ese tiempo en minutos redondeado hacia arriba (mínimo 1; "1 minuto" en singular).
- Mientras dura, ni la contraseña correcta pasa. Un identificador inexistente recibe exactamente lo mismo.
- Fuera del bloqueo nada cambia: `401 { "error": "credenciales inválidas" }`.

#### Impacto en el frontend

El que se pidió: Iniciar sesión muestra el `error` del `429` y deshabilita el botón hasta que se cumple `Retry-After`, con el mismo patrón que "Cambiar contraseña". El `429` del login no indica sesión expirada.

#### Despliegue

- Migración nueva: `20261211000023_login_attempts.sql`.
- **`TRUSTED_PROXIES`:** si el backend está detrás de un proxy inverso o un túnel, hay que poner su IP o CIDR (p. ej. `TRUSTED_PROXIES=127.0.0.1,::1` si el proxy corre en la misma máquina). Sin ella, todo el tráfico llega con la IP del proxy y el límite de 20 por IP bloquearía a todos los usuarios a la vez. El servidor lo avisa en el log la primera vez que llega un `X-Forwarded-For` sin proxies configurados.

#### Pendiente / fuera de alcance

- No se avisa por correo al dueño de una cuenta bloqueada: se podría usar para inundarle el buzón.
- `POST /auth/password/forgot` y `POST /auth/register` no tienen límite por IP.

#### Verificación

- `go test ./...`: `login_limit_test.go` (cada contador, ventana deslizante, email y username, identificador inexistente y con forma de UUID, reinicio que conserva la IP, agrupación de IPv6, redondeo de minutos), `client_ip_test.go` (XFF de proxy confiable y no confiable, falsificado, varias cabeceras, malformado, IPv6) y `TestTrustedProxies`.
- `make test-db`: `TestLoginAttemptsContraPostgres` y `TestAccountTxReiniciaIntentosDeLogin`.
- Prueba manual contra el servidor local: 5 × `401` y luego `429` con `Retry-After: 899` y el mensaje esperado. Un `X-Forwarded-For` falso no cambió la IP contada y salió el aviso en el log. Las filas de prueba se borraron.

---

### HOME-01 · Endpoint de recomendaciones / feed de Inicio

- **Estado:** Resuelta · **Fecha:** 2026-11-16
- **Responsable:** Backend

#### Qué se pidió

La sección "Hecho para tus oídos" (`MusicCard`, nodo `14244:50349`) necesitaba una lista de canciones o álbumes recomendados, pero no existía ningún endpoint. El frontend usaba una plantilla fija de 8 IDs del dataset (`features/home/data/homeTemplate.ts`) con un `GET /music/tracks/{id}` por cada ID, así que todos los usuarios veían lo mismo. Se propuso `GET /api/v1/home` con Bearer y respuesta `{ "sections": [ { "id", "title", "items": [ { "type": "track" | "album", … } ] } ] }`.

#### Decisión

Se implementó `GET /api/v1/home` con el contrato propuesto. Por ahora la sección usa **solo** la función `recommend_songs` de `../recommendation-engine` (similitud coseno con pgvector sobre el embedding de 10 dimensiones):

- **Semilla:** la última canción que el usuario **calificó o reseñó** (la más reciente por `updated_at`, así que editar una reseña o cambiar un voto también cuenta). Las calificaciones y reseñas de álbumes o artistas no cuentan. Si esa canción aún no tiene embedding (p. ej. recién importada de Spotify), se usa la anterior que sí lo tenga.
- **Género:** si la semilla tiene género en el catálogo (`song_metadata.genre`, el del CSV), se recomiendan canciones de ese género. Si no lo tiene (canciones importadas de Spotify), se usa la variante sin género. No se usan los géneros del artista en Spotify porque siguen otra taxonomía (`pop rap`, `reggaeton colombiano`) que casi nunca coincide con la del catálogo.
- **Filtros:** no se recomiendan la propia semilla, sus duplicados (mismo título y artista con otro `track_id`; hay ~7.600 en el catálogo) ni las canciones que el usuario ya calificó o reseñó.
- **Respaldo:** sin semilla (usuario nuevo o sin actividad en canciones) se responden las canciones más populares (`popularity` de Spotify), sin las que ya calificó o reseñó y sin repetir título y artista. Si el filtro de género deja la lista vacía, se repite sin género antes de caer en populares.
- **Imágenes:** igual que la búsqueda, las portadas y fotos de artista que faltan se piden a Spotify antes de responder (con presupuesto de tiempo); lo que no alcanza sale en `null` y lo completa el worker de respaldo.
- **Campos extra:** cada sección trae `strategy` (`similar_to_last` o `popular`) y `seed` (la canción semilla, `null` en populares), para que el frontend pueda mostrar "Porque calificaste X". Son aditivos: no rompen el contrato propuesto.
- Por ahora solo hay elementos de tipo `track`.

#### Contrato de la API

`GET /api/v1/home?limit=8` (Bearer). `limit` es opcional, de 1 a 50, default 8.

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
          "pending_embedding": false
        }
      ]
    }
  ]
}
```

Cada elemento lleva `type` y, al mismo nivel, los mismos campos que una canción de `GET /music/search` (`TrackSummary`).

| Caso | Respuesta |
| --- | --- |
| Usuario con una canción calificada o reseñada | `200`, `strategy: "similar_to_last"` y `seed` con esa canción |
| Usuario sin actividad en canciones | `200`, `strategy: "popular"`, `seed: null` |
| `limit` no entero, `0` o fuera de 1–50 | `400 {"error": "limit debe ser un entero"}` / `400 {"error": "limit debe estar entre 1 y 50"}` |
| Sin Bearer, token expirado o revocado | `401 {"error": "no autorizado"}` |

`items` nunca es `null` (como mucho `[]`).

#### Qué tiene que hacer el frontend

1. Cambiar `homeService.getRecommendations()` para llamar a `GET /api/v1/home` y leer `sections[0].items`.
2. Quitar la plantilla `features/home/data/homeTemplate.ts` y las 8 llamadas a `GET /music/tracks/{id}`.
3. Opcional: usar `seed` para un subtítulo ("Porque calificaste *The Bomb Dot Com V2.0*") cuando `strategy` sea `similar_to_last`.
4. Después de que el usuario califique o reseñe una canción, volver a pedir `/home` para que el feed cambie.

#### Pendiente / fuera de alcance

- Personalizar con el perfil completo del usuario (varias canciones, promedio de embeddings ponderado por su calificación) mediante procesos por lotes, según el criterio SMART §4.1.
- Elementos de tipo `album` y más secciones.
- Los embeddings de las canciones importadas desde Spotify vienen de FreqBlog y no están del todo en la misma escala que los del CSV (`implementacion.md` §4.5): con una de esas canciones como semilla las recomendaciones son menos acertadas.

#### Verificación

- `go test ./...`: `recommendation_service_test.go` (semilla con y sin género, reintento sin género, populares, error de BD, `limit`, imágenes) y `handlers_home_test.go` (401, 400 y forma del JSON).
- Prueba manual contra el servidor local: un usuario que calificó una canción `emo` recibió 8 canciones `emo` con portada y foto (≈0,95 s la primera vez por las llamadas a Spotify, ≈45 ms después). Un usuario sin actividad recibió populares. Con una canción sin género como semilla se recomendaron canciones de varios géneros. La calificación de prueba se borró.

---

### HOME-02 · Carátula en el resumen de canción

- **Estado:** Resuelta · **Fecha:** 2026-11-16
- **Responsable:** Backend

#### Qué se pidió

`MusicCard` y `ReviewCard` muestran carátula, pero se reportó que `TrackSummary`/`TrackDetail` no traían imagen y que las canciones del CSV no tenían álbum de Spotify vinculado (las 8 de la plantilla tenían `album_id: null`, comprobado 2026-11-06). Se pidió añadir `image_url` (la carátula del álbum o sencillo) a `Track` y `TrackDetail`, también en `/music/search?type=track`, y enlazar las canciones del dataset con su álbum.

#### Decisión

La mayor parte ya estaba resuelta desde el 2026-11-12 (posterior a la comprobación del 2026-11-06):

- `Track` trae **`album_image_url`** (carátula) y `artist_image_url` (foto del artista) en `/music/search?type=track`, en las pistas de `/music/albums/{id}` y en `/home` (HOME-01).
- La búsqueda y `/home` enlazan en el momento las canciones del CSV con su álbum de Spotify (`album_id` y `album_title` quedan guardados) y piden las imágenes que faltan antes de responder.

Lo que faltaba era **`GET /music/tracks/{id}`**: solo leía la base de datos, así que una canción del CSV que nadie había buscado salía sin carátula ni álbum. Ahora el detalle completa la carátula y la foto igual que la búsqueda, y devuelve `album_id`, `album_title` y `album_image_url` ya enlazados.

Además, para que `ReviewCard` no tenga que pedir el detalle de cada canción, **las reseñas traen el resumen de su objetivo** en `target.summary`:

- En `POST /reviews`, `GET /reviews`, `GET /reviews/{id}` y `PUT /reviews/{id}`, en cada reseña. En `GET /reviews` también en `target` de la página; como todas las reseñas de la página son del mismo objetivo, se calcula una sola vez.
- Para los tres tipos de objetivo, con los mismos objetos que ya conoce el frontend: canción → `TrackSummary` (con `album_image_url` y `artist_image_url`); álbum → `AlbumSummary` sin `tracks` ni `ratings`; artista → `Artist` sin `ratings`.
- Las imágenes que faltan se completan con Spotify igual que en el detalle. `GET /music/artists/{id}` también completa ahora la foto del artista.
- Es aditivo: `target.type` y `target.id` no cambian, y las calificaciones no traen `summary`.

Otras decisiones:

- **Se mantiene el nombre `album_image_url`** y no se agrega `image_url`: sería un campo duplicado, y en una canción `image_url` es ambiguo junto a `artist_image_url`.
- **No hay enlace en lote** de las 1.16M canciones: Spotify (Development Mode) ya no tiene endpoints por lotes, así que serían 1.16M llamadas. Cada canción se enlaza la primera vez que se muestra (búsqueda, `/home` o detalle) y queda guardada.
- Calificar o reseñar no llama a Spotify; solo leer el detalle.

#### Contrato de la API

Sin campos nuevos. `GET /api/v1/music/tracks/{id}`:

```json
{
  "id": 1,
  "track_name": "I Won't Give Up",
  "artist_name": "Jason Mraz",
  "album_id": "1847347e-5054-48c1-ba3b-b83eb60becb6",
  "album_title": "Love Is a Four Letter Word (Deluxe Edition)",
  "album_image_url": "https://i.scdn.co/image/ab67616d0000b27346e379c721504777a62bd9b8",
  "artist_image_url": "https://i.scdn.co/image/ab6761610000e5ebead36c5fd05aae7d7f3463c6",
  "…": "resto de campos sin cambios"
}
```

| Caso | `album_image_url` |
| --- | --- |
| Canción ya enlazada | URL de la carátula (sin llamar a Spotify) |
| Canción del CSV no enlazada, Spotify responde dentro del presupuesto (2 s) | URL de la carátula; `album_id` y `album_title` también llegan |
| Spotify no responde a tiempo | `null` en esta respuesta; el worker la enlaza y la siguiente lectura ya la trae |
| La canción no existe en Spotify o no tiene álbum con imagen | `null` |

Reseñas (`POST`/`GET`/`PUT /api/v1/reviews…`):

```json
{
  "id": "a65bd2e0-f5ce-4e39-8bf4-66b38bdb0bfa",
  "target": {
    "type": "song",
    "id": "3",
    "summary": {
      "id": 3,
      "spotify_id": "7BRCa8MPiyuvr2VU3O9W0F",
      "track_name": "Do Not Let Me Go",
      "artist_name": "Joshua Hyslop",
      "album_title": "Where The Mountain Meets The Valley",
      "album_image_url": "https://i.scdn.co/image/ab67616d0000b273e6655a69a59d319e2d3b00b4",
      "artist_image_url": "https://i.scdn.co/image/ab6761610000e5ebfc8d3ec0f5fb1e2e6cda01aa",
      "year": 2012,
      "genre": "acoustic",
      "…": "resto de campos de TrackSummary"
    }
  },
  "content": "…",
  "…": "resto de campos de la reseña sin cambios"
}
```

| `target.type` | `target.summary` |
| --- | --- |
| `song` | `TrackSummary` (como en `/music/search?type=track`) |
| `album` | Álbum como en `/music/albums/{id}`, sin `tracks` ni `ratings` (`image_url` es la carátula) |
| `artist` | Artista como en `/music/artists/{id}`, sin `ratings` |
| objetivo borrado | `summary` ausente |

#### Qué tiene que hacer el frontend

1. Leer la carátula de `album_image_url` (no `image_url`) en `Track` y `TrackDetail`, incluidos los resultados del Buscador.
2. Quitar los álbumes fijados a mano en la plantilla de Inicio y sus llamadas a `/music/albums/{id}` o `/music/search?type=album`: Inicio ya usa `GET /home` (HOME-01), que trae la carátula.
3. Mantener el recuadro neutro cuando `album_image_url` sea `null`.
4. En `ReviewCard`, leer título, artista y carátula de `review.target.summary` y quitar la petición a `/music/tracks/{id}` (o a álbum/artista) por cada reseña.

#### Pendiente / fuera de alcance

- Enlace en lote de todo el dataset (ver arriba).

#### Verificación

- `go test ./...`: casos nuevos en `music_service_test.go` (`TestGetTrackEnlazaCancionDelCSVConSuAlbum`, `TestGetTrackYaEnlazadaNoConsultaSpotify`, `TestGetTrackSinSpotifyRespondeLoDelCatalogo`, `TestGetTrackRespetaElPresupuestoYDelegaAlWorker`, `TestResolveTargetNoConsultaSpotify`, `TestSummarizeTarget*`, `TestGetArtistYaEnriquecidoNoConsultaSpotify`) y en `review_service_test.go` (`TestReviewTraeElResumenDeSuObjetivo`, `TestListReviewsResumeElObjetivoUnaVez`, `TestReviewObjetivoInexistenteSaleSinResumen`, `TestReviewErrorAlResumirSePropaga`).
- Prueba manual contra el servidor local: `GET /music/tracks/1` (canción del CSV sin álbum) respondió con carátula, `album_id` y `album_title` en ≈0,8 s; la segunda lectura, en ≈40 ms sin llamar a Spotify. Calificar la canción `3` (sin álbum) no la enlazó. Reseñar después esa canción, un álbum y un artista sin foto devolvió los tres resúmenes con imagen (la canción quedó enlazada y la foto del artista guardada); `GET /reviews` de la canción respondió en ≈35 ms con el resumen en la página y en la reseña. Las respuestas de calificaciones no cambiaron. Las calificaciones y reseñas de prueba se borraron.

---

### HOME-03 · Detalle de varias canciones en una llamada

- **Estado:** No necesaria (cerrada) · **Fecha:** 2026-11-16
- **Responsable:** Backend

#### Qué se pidió

La plantilla de Inicio hacía una petición `GET /music/tracks/{id}` por canción (unas 12). Se pidió `GET /api/v1/music/tracks?ids=<id1>,<id2>,…` (hasta unos 50 IDs, locales o de Spotify) → `200 { "results": [TrackSummary…] }`, omitiendo los IDs que no existan y con `400` si la lista está vacía o es demasiado larga. La propia solicitud indicaba que dejaba de importar si HOME-01 devolvía los datos completos.

#### Decisión

No se implementa: después de HOME-01 y HOME-02 ya no hay ninguna pantalla que tenga que resolver una lista de IDs de canciones.

- **Inicio:** `GET /api/v1/home` (HOME-01) devuelve en una sola llamada `sections[0].items`. Cada elemento es `type` más **el mismo objeto `TrackSummary`** que devuelven la búsqueda y el detalle, con `album_image_url` y `artist_image_url` ya completados. La plantilla de 8 IDs, sus `GET /music/tracks/{id}` y las llamadas de álbum de la alternativa de HOME-02 dejan de hacer falta. Eso cubre las ~12 peticiones.
- **Reseñas:** desde HOME-02, cada reseña trae `target.summary`, así que `ReviewCard` tampoco tiene que pedir canciones.
- **Resto de la API:** la búsqueda, el detalle de álbum (con sus pistas), `/home` y las reseñas ya devuelven los objetos completos. Ningún endpoint devuelve solo IDs de canciones.
- **Costo:** cada ID sin carátula puede requerir enlazar la canción con Spotify (una llamada por ID, porque Development Mode ya no tiene endpoints por lotes). Con 50 IDs serían hasta 50–100 llamadas dentro del presupuesto de 2 s, o habría que responder sin imágenes. Sin un caso de uso real, no compensa.

#### Qué tiene que hacer el frontend

1. En Inicio, usar `GET /api/v1/home` (HOME-01) y quitar las peticiones en paralelo a `/music/tracks/{id}` de la plantilla.
2. En `ReviewCard`, usar `review.target.summary` (HOME-02).
3. La renovación única y compartida del token sigue siendo buena práctica, pero ya no se dispara por estas ráfagas de peticiones.

#### Cuándo retomarla

Si aparece una pantalla que guarde listas de canciones por ID (p. ej. canciones guardadas o listas del usuario), es preferible que ese endpoint devuelva los resúmenes embebidos, como las reseñas. Si aun así hiciera falta el endpoint genérico, el contrato propuesto sirve tal cual (`ids` separados por coma, máximo 50, IDs inexistentes omitidos, `400` si la lista está vacía o es demasiado larga). Las imágenes deberían salir de la base de datos y, como mucho, completarse con el mismo presupuesto acotado.

#### Verificación

- Revisado en el código: los elementos de `/home` se construyen con `domain.Track` (`internal/core/services/recommendation_service.go`), el mismo tipo de `/music/search?type=track`. Las reseñas incluyen `target.summary` (`internal/core/services/review_service.go`).
- Sin cambios de código.

---

### HOME-04 · Feed de reseñas "Para ti (Popular)" y "Siguiendo"

- **Estado:** Resuelta · **Fecha:** 2026-11-16
- **Responsable:** Backend

#### Qué se pidió

Las tabs de Inicio y `ReviewCard` (nodo `14296:10728`) necesitan reseñas con autor, canción, calificación, texto, número de Me gusta y de comentarios, si el usuario sigue al autor y si la guardó. El backend no tenía seguidores, Me gusta ni comentarios. Se pidió como mínimo `GET /api/v1/feed?tab=popular|following&cursor=…` con paginación por cursor.

Producto definió el orden:

- **Para ti:** las reseñas del día ordenadas por popularidad; cuando se acaban las de un día, siguen las del anterior.
- **Siguiendo:** las reseñas de los usuarios que sigues, de la más nueva a la más antigua.

#### Decisión

Se implementó el feed y, para alimentarlo, la parte del módulo social que faltaba:

- **Seguidores:** seguir y dejar de seguir, listas de seguidores y seguidos, y perfil público con contadores.
- **Me gusta** en reseñas.
- **Comentarios** en hilos de un nivel (comentario raíz → respuestas).

Reglas del feed:

- **Popularidad** = `likes_count + 2 × comments_count`; un comentario vale el doble porque cuesta más escribirlo. Desempate: la más nueva.
- **"El día"** se calcula en la zona horaria del cliente (`?tz=`, IANA). Sin `tz` se usa `America/Mazatlan`.
- **"Para ti"** no incluye tus propias reseñas. Ambas tabs incluyen reseñas de canciones, álbumes y artistas.
- **Paginación por cursor opaco** (keyset): estable aunque lleguen reseñas nuevas mientras se pagina.
- **Guardados:** quedan fuera de esta solicitud. `saved_by_me` se envía siempre `false` para que la tarjeta no cambie cuando existan.

`ReviewCard` recibe el mismo objeto en todas partes: `GET /reviews`, `GET /reviews/{id}`, `POST`/`PUT` y el feed traen ahora `likes_count`, `comments_count`, `liked_by_me`, `saved_by_me` y `following_author`, además de `target.summary` (HOME-02) y `rating_score`.

#### Contrato de la API

`GET /api/v1/feed?tab=popular&tz=America/Mazatlan&limit=20&cursor=…`

| Parámetro | Valores |
| --- | --- |
| `tab` | `popular` o `following` (obligatorio) |
| `tz` | Zona IANA, solo para `popular`. Default `America/Mazatlan` |
| `limit` | 1–50, default 20 |
| `cursor` | `next_cursor` de la página anterior; omitirlo pide la primera |

```json
{
  "tab": "popular",
  "timezone": "America/Mazatlan",
  "limit": 20,
  "next_cursor": "eyJzIjoiZmVlZDpwb3B1bGFyIiwi…",
  "reviews": [
    {
      "id": "…",
      "target": { "type": "song", "id": "3", "summary": { "track_name": "Do Not Let Me Go", "album_image_url": "https://i.scdn.co/image/…", "…": "…" } },
      "title": null,
      "content": "…",
      "rating_score": 4.5,
      "likes_count": 2,
      "comments_count": 1,
      "liked_by_me": true,
      "saved_by_me": false,
      "following_author": false,
      "author": { "id": "…", "username": "omar_delangel", "display_name": "Omar Del Angel Villa", "avatar_url": "…" },
      "created_at": "…",
      "updated_at": "…"
    }
  ]
}
```

| Caso | Respuesta |
| --- | --- |
| Página con más resultados | `200`, `next_cursor` con valor |
| Última página | `200`, `next_cursor: null` |
| "Siguiendo" sin seguir a nadie | `200`, `reviews: []` |
| `tab` inválido, `tz` inválida, `limit` fuera de 1–50 | `400` |
| Cursor mal formado, de la otra tab o de otra `tz` | `400` |
| Sin Bearer | `401` |

Endpoints sociales nuevos (detalle y ejemplos en el README, endpoints 25–27):

| Método | Ruta | Respuesta |
| --- | --- | --- |
| `GET` | `/users/{id}` (UUID o username) | Perfil: `followers_count`, `following_count`, `reviews_count`, `followed_by_me`, `is_me`; desde PROF-03 también `ratings_count`, `average_score`, `five_star_count` y `ratings_by_type` |
| `POST` / `DELETE` | `/users/{id}/follow` | Perfil actualizado; idempotente; seguirte a ti mismo → `400` |
| `GET` | `/users/{id}/followers`, `/users/{id}/following` | `{ users, next_cursor }` |
| `POST` / `DELETE` | `/reviews/{id}/like` | `{ review_id, liked, likes_count }`; idempotente |
| `GET` / `POST` | `/reviews/{id}/comments` | Raíces paginadas / crear (`content`, `parent_id` opcional) → `201` |
| `GET` | `/comments/{id}/replies` | Respuestas paginadas |
| `PUT` / `DELETE` | `/comments/{id}` | Solo el autor (`403` si no) |

Un raíz borrado que tiene respuestas sale como `deleted: true` y `content: null`.

#### Qué tiene que hacer el frontend

1. Mostrar las tabs "Para ti" y "Siguiendo" con `GET /feed?tab=popular&tz=<zona del navegador>` y `GET /feed?tab=following`. La zona sale de `Intl.DateTimeFormat().resolvedOptions().timeZone`.
2. Paginación infinita: enviar `next_cursor` tal cual y parar cuando sea `null`. Deduplicar por `id`: si una reseña gana Me gusta mientras se pagina "Para ti", puede cambiar de página. Si cambia la zona, empezar sin cursor.
3. En `ReviewCard`: autor (`author`), objetivo (`target.summary`), `rating_score`, `content`, `likes_count`/`liked_by_me` (botón con `POST`/`DELETE /reviews/{id}/like`), `comments_count`, `following_author` (botón con `POST`/`DELETE /users/{author.id}/follow`). Ocultar "guardar" mientras `saved_by_me` no tenga endpoint.
4. `rating_score` va de 0.5 a 5.0 en pasos de 0.5 (no de 1 a 5) y es `null` si el autor no calificó.

#### Pendiente / fuera de alcance

- Guardados (`saved_by_me` y su listado).
- Me gusta en comentarios, menciones y notificaciones (las notificaciones están fuera del alcance del proyecto).
- Si el volumen crece, acotar "Para ti" por rango de fechas para usar el índice (ver `implementacion.md` §10.2).

#### Verificación

- `go test ./...`: `feed_service_test.go` (cursor de ida y vuelta, día local del cursor, última página, un resumen por objetivo, "Siguiendo", validaciones de `tab`, `tz`, cursor y `limit`), `social_service_test.go`, `comment_service_test.go`, `TestReviewCamposSocialesSonDelViewer`, `TestRutasSocialesRequierenBearer` y `TestFeedDefaultTimezone`. La migración aplica y revierte (`migrate-down`/`up`).
- Prueba manual contra Postgres con los usuarios del seed (`implementacion.md` §10.7): orden por día y puntaje, exclusión de las propias, recorrido completo con `limit=1`, "Siguiendo" antes y después de seguir, errores `400` y borrado lógico. Los datos de prueba se borraron.

---

### HOME-05 · Sugerencias de usuarios ("Conecta por lo que suena")

- **Estado:** Resuelta · **Fecha:** 2026-11-16
- **Responsable:** Backend

#### Qué se pidió

El panel de escritorio sugiere usuarios con gustos parecidos ("También escucha Hoke") con un botón Seguir. No había usuarios públicos ni seguidores en la API. Se propuso `GET /api/v1/users/suggestions?limit=…` → `{ id, username, display_name, avatar_url, reason }`.

#### Decisión

Se implementó `GET /api/v1/users/suggestions` con el contrato propuesto. `reason` es un objeto, con el texto listo para mostrar y los datos para armar otro. Los perfiles y seguidores ya existían desde HOME-04.

- **"Gustos parecidos"** combina dos señales:
  1. **Artistas en común:** artistas que ambos calificaron con 3.5 o más (al artista, a un álbum suyo o a una canción suya). Van primero; más artistas en común = más arriba.
  2. **Perfil acústico:** el promedio de los embeddings de las canciones y álbumes que cada uno calificó con 3.5 o más (el mismo motor de recomendaciones de HOME-01). Rellena con usuarios sin artistas en común.
- **"Le gusta"** es una calificación de 3.5 o más. Las reseñas sin voto no cuentan.
- **Respaldo:** si no hay suficientes coincidencias, se completa con los usuarios con más seguidores ("Popular en JunkBox"). Así el panel nunca sale vacío, ni siquiera para un usuario nuevo.
- **Cálculo por lotes:** el servidor recalcula al arrancar y cada hora (`SUGGESTIONS_REFRESH_INTERVAL`); `make suggestions-refresh` lo fuerza. Al leer se quitan los usuarios que ya sigues, así que seguir a alguien lo saca del panel al instante.
- Nunca se sugiere al propio usuario ni a quien ya sigue.

#### Contrato de la API

`GET /api/v1/users/suggestions?limit=5` (Bearer). `limit` de 1 a 50, default 10.

```json
{
  "limit": 5,
  "computed_at": "2026-11-17T05:26:49Z",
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
    }
  ]
}
```

| `reason.type` | `reason.text` | Otros campos |
| --- | --- | --- |
| `common_artists` | "También escucha Hoke" / "… Hoke y Feid" / "… Hoke, Feid y 3 más" | `common_count`, `artists` (hasta 3, los más populares), `similarity` |
| `similar_taste` | "Gustos parecidos a los tuyos" | `similarity` (0 a 1) |
| `popular` | "Popular en JunkBox" | — |

| Caso | Respuesta |
| --- | --- |
| Usuario con gustos registrados | `200`, primero las personalizadas, luego populares hasta `limit` |
| Usuario nuevo o sin calificaciones ≥ 3.5 | `200`, solo populares, `computed_at: null` |
| `limit` no entero, `0` o fuera de 1–50 | `400` |
| Sin Bearer | `401` |

#### Qué tiene que hacer el frontend

1. Mostrar el panel con `GET /users/suggestions?limit=<n>`. Usar `reason.text` tal cual o componer otro texto con `reason.artists` (`name`, `image_url`).
2. Botón Seguir: `POST /users/{id}/follow` (HOME-04). Quitar la tarjeta en el momento; al volver a pedir la lista ya no aparece.
3. `artists[].image_url` puede ser `null` (no se piden fotos a Spotify en esta ruta): usar un placeholder.
4. Las sugerencias personalizadas cambian como mucho cada hora; no hace falta pedirlas a cada rato.

#### Pendiente / fuera de alcance

- Recalcular a un usuario en cuanto califica (hoy espera a la siguiente ronda horaria).
- Escalar el cálculo con un índice vectorial si crece el número de usuarios (`implementacion.md` §11.2).
- El username `suggestions` queda reservado de hecho: `/users/suggestions` es esta ruta, así que ese perfil solo se abre por UUID.

#### Verificación

- `go test ./...`: `suggestion_service_test.go` (textos del motivo, relleno con populares sin repetir, usuario sin cálculo, `limit`, umbral del cálculo), `TestRutasSocialesRequierenBearer` y `TestSuggestionsRefreshInterval`. La migración aplica y revierte.
- Prueba manual contra Postgres con los usuarios del seed (`implementacion.md` §11.6): artistas en común primero, luego perfil acústico y populares; seguir a alguien lo quita sin recalcular; un usuario sin gustos recibe populares. Los datos de prueba se borraron.

---

### HOME-06 · Vista previa de audio

- **Estado:** Descartada · **Fecha:** 2026-11-16 · **Revertida por PLAY-01 (2026-12-12)**
- **Responsable:** Backend y Producto

> El 2026-12-12 el propietario decidió dar 30 s de cada canción a quien no vincula Spotify o no tiene Premium. `preview_url` se añadió con Deezer como fuente; ver PLAY-01.

#### Qué se pidió

`MiniPlayer`, `SnippetPlayer` ("Fragmento · 30 s") y el botón QuickPlay de `MusicCard` reproducen audio, pero ninguna respuesta trae una URL de vista previa, y Spotify dejó de enviar `preview_url` a las apps nuevas. Se pidió decidir si habría reproducción y de qué fuente, y en ese caso añadir `preview_url: string | null` a `TrackSummary`.

#### Decisión

Se descarta. El 2026-11-06 el propietario decidió reproducir **canciones completas con el Web Playback SDK de Spotify** (requiere Premium), a partir del enlace de cuenta de Configuración (SPOT-01). Con eso, la vista previa de 30 s deja de ser necesaria para el reproductor.

- No se añade `preview_url` a `TrackSummary`. Además, Spotify ya no lo envía a esta app, así que el campo saldría siempre `null`.
- Para reproducir, el frontend ya tiene `spotify_id` en `TrackSummary` y `TrackDetail`, que es lo que necesita el SDK (`spotify:track:<spotify_id>`).

#### Qué tiene que hacer el frontend

1. Mantener ocultos `SnippetPlayer` ("Fragmento · 30 s") y el QuickPlay decorativo hasta que exista el reproductor del SDK.
2. Conectar `MiniPlayer` y QuickPlay al Web Playback SDK cuando se resuelva SPOT-01, usando `spotify_id`.

#### Pendiente / fuera de alcance

- SPOT-01 (enlace de la cuenta de Spotify y token de usuario para el SDK) se atiende como solicitud aparte.
- Una canción importada de un dataset sin `spotify_id` válido no se podrá reproducir; hoy todas las del catálogo tienen el ID de Spotify.

#### Verificación

- Sin cambios de código.

---

### SEARCH-01 · Un nombre de artista que coincide con palabras de títulos no consulta Spotify

- **Estado:** Resuelta · **Fecha:** 2026-11-17
- **Responsable:** Backend

#### Qué se pidió

`type=track` busca con `strict_word_similarity` sobre "título + artista" y solo consulta Spotify si el mejor puntaje es menor que 0.8. Se reportaron dos casos límite (comprobados 2026-11-06):

- **"Hoke"**, un artista que no está en el dataset, puntúa 1.0 contra títulos como "Deewane Hoke Hum", así que nunca se consultaba Spotify ni aparecían sus canciones.
- **"Blinding Lights"** sola ponía primero versiones de otros artistas: empatan a 1.0 y el desempate por `similarity` favorecía los nombres de artista cortos.

Se propusieron dos opciones: traer las canciones del artista cuando `type=artist` coincide exactamente, u ordenar por `popularity` antes que por `similarity`.

#### Decisión

Se midieron las alternativas contra el catálogo local (1.16M canciones) el 2026-11-17:

| Alternativa | Resultado | Veredicto |
| --- | --- | --- |
| `popularity` antes que `similarity` | Arregla "Blinding Lights" (The Weeknd pasa del 6.º al 1.º), "Hello" (Adele), "Halo" (Beyoncé) y "Shape of You" (Ed Sheeran), pero rompe las consultas de una palabra: "Yellow" → *Bodak Yellow*, "Stay" → *Stay With Me*, "Yellow Coldplay" → una versión *fingerstyle* antes que la de Coldplay | Descartada tal cual |
| **Coincidencia exacta y después `popularity`** | Arregla los mismos casos sin esas regresiones | **Adoptada** |
| Artista exacto → sus canciones de Spotify | *Get Artist's Top Tracks* no es una opción segura en Development Mode. Habría que buscar el artista y después sus canciones (1–3 llamadas extra por búsqueda) y solo cubre nombres de artista | Descartada |
| **Coincidencia parcial → Spotify** | Reusa el respaldo de Spotify que ya existe. De 17 consultas de prueba, solo "Hoke", "Weeknd", "Bad Bunny" y "Tiny Desk" van a Spotify. Bad Bunny tampoco figura como artista principal en el dataset, así que también mejora | **Adoptada** |

Cómo queda `type=track` (`artist` y `album` no cambian):

- **Tildes:** la búsqueda de canciones las ignora tanto en el filtro y el puntaje como en la comparación exacta. Antes, "Zoe" no encontraba **ninguna** de las 56 canciones de Zoé (puntaje 0.33, no pasaba el filtro) y "Beyonce" no encontraba a Beyoncé. Se añadió la extensión `unaccent` con una función `f_unaccent` IMMUTABLE, y el índice GIN de búsqueda se reconstruyó sobre ella (migración `20261117000012`, ≈9 s en local). `type=artist` y `type=album` también las ignoran (migración `20261117000013`, índices `idx_artists_name_unaccent_trgm` e `idx_albums_search_unaccent_trgm`).
- Una canción es **coincidencia exacta** si su título, su artista o "título artista" es la consulta, sin distinguir mayúsculas ni tildes.
- **Orden:** puntaje, después las exactas, después `popularity` y al final `similarity`.
- **Cuándo se consulta Spotify:** además de los casos de antes (sin resultados o puntaje < 0.8), cuando la mejor canción local no es exacta. Entonces se responden primero las canciones de Spotify y después las locales que no repite, hasta `limit`, con `source: "spotify_fallback"`. Si Spotify falla o no trae nada, se responden las locales como antes.
- Lo que llega de Spotify se guarda como siempre. La segunda búsqueda de "Hoke" ya es exacta (sus canciones quedan con `artist_name = "Hoke"`) y responde `local_cache`.

#### Contrato de la API

Sin campos nuevos. Cambian el orden de `/music/search?type=track` y los casos en que responde `source: "spotify_fallback"`.

| Consulta | Antes | Ahora |
| --- | --- | --- |
| `Hoke` (1.ª vez) | `local_cache`: "Kitni Bechain Hoke", "Deewane Hoke Hum"… | `spotify_fallback`: canciones de Hoke primero y después las locales |
| `Hoke` (2.ª vez) | igual que la 1.ª | `local_cache`: "Olympique – Hoke", "Infrarrojo / Ultravioleta – Hoke", después las locales |
| `Blinding Lights` | Roostz, Lofiwaala, Vendredi… | The Weeknd, Revelries, Saint Asonia… |
| `Stay` | BTS, EXO, EDX… | Zedd, Rihanna, BLACKPINK… |
| `Zoe` | ninguna canción de Zoé | Zoé: "Labios Rotos - En Vivo", "Azul", "Soñé - En Vivo"… (`local_cache`) |
| `Beyonce` | sin canciones de Beyoncé | Beyoncé: "CUFF IT", "AMERICA HAS A PROBLEM"… (`local_cache`) |

Las canciones que llegan de Spotify tienen `popularity: null` (Development Mode ya no la envía), así que dentro de un empate quedan después de las del dataset.

#### Qué tiene que hacer el frontend

Nada obligatorio. El Buscador puede mantener las tres búsquedas (`track`, `album`, `artist`) de `FrontEnd/implementacion.md` §6, y la lista de canciones ya trae las del artista desde la primera búsqueda.

#### Pendiente / fuera de alcance

- Una consulta que nunca es exacta en el catálogo ("Weeknd", "Tiny Desk") consulta Spotify en cada búsqueda: el cache-through no la convierte en `local_cache`. La primera página de Spotify puede traer canciones cuyo título contiene la palabra ("WEEKND – Bohemio") antes que las del artista.

#### Verificación

- `go test ./...`: casos nuevos en `music_service_test.go` (`TestSearchCoincidenciaParcialConsultaSpotifyYMezcla`, `TestSearchCoincidenciaExactaNoConsultaSpotify`, `TestSearchCoincidenciaParcialSpotifyFallaRespondeLocales`).
- Prueba manual contra el servidor local: `Hoke` respondió `spotify_fallback` en ≈1,8 s (búsqueda, importación e imágenes) y la segunda vez `local_cache` en ≈35 ms, con las canciones de Hoke primero. `Blinding Lights`, `Yellow`, `Stay`, `The Weeknd` y `Yellow Coldplay` responden `local_cache` con el orden de la tabla. `Weeknd` responde `spotify_fallback`.
- `EXPLAIN ANALYZE` de la consulta con "Love" y "Blinding Lights The Weeknd": el orden nuevo no cambia el plan (mismo *Bitmap Index Scan*) ni los tiempos (≈550 ms y ≈47 ms). Con `f_unaccent` la consulta usa `idx_song_metadata_search_unaccent_trgm` y los tiempos se mantienen ("Love" ≈330 ms, "Blinding Lights The Weeknd" ≈50 ms, "Yellow Coldplay" ≈15 ms, "Grain" ≈135 ms).
- Sin tildes, contra el servidor local: `Zoe` y `zoé` devuelven las mismas canciones de Zoé, `Cancion` trae "Canción" y "Cancion", y `Beyonce` trae las de Beyoncé (todas `local_cache`). En artistas, `Zoe` trae primero a Zoé y `Beyonce` a Beyoncé; en álbumes, `Zoe` trae los de Zoé (consultas < 1 ms con los índices nuevos). Las dos migraciones se probaron en ambos sentidos (`down` restaura los índices originales y quita `unaccent`).

---

### SEARCH-02 · Canciones y álbumes de un artista

- **Estado:** Resuelta · **Fecha:** 2026-11-17
- **Responsable:** Backend

#### Qué se pidió

El Buscador (tarjeta Artistas) y la futura Ficha de Artista (`14244:52049`) necesitan la discografía, pero `GET /music/artists/{id}` no la trae. Se pidió:

- `GET /music/artists/{id}/tracks?limit=` (por popularidad).
- `GET /music/artists/{id}/albums?limit=` (con `image_url`).
- `404` si el artista no existe.
- Completar desde Spotify la lista de pistas de `GET /music/albums/{id}`: "BBO" de Hoke tenía `total_tracks: 11` y `tracks[]` traía 1 (comprobado 2026-11-06).

#### Decisión

Medido contra Spotify (Development Mode) y el catálogo local el 2026-11-17:

| Fuente | Resultado |
| --- | --- |
| *Get Artist's Top Tracks* | **403**: Spotify lo quitó para Development Mode. No hay forma directa de pedir los "éxitos" de un artista |
| Búsqueda `artist:"Hoke"` | Errática: `total 5`, y la página siguiente repite resultados. La búsqueda simple "Hoke" trae 3–4 canciones suyas por cada 10 |
| `GET /v1/artists/{id}/albums` | Funciona, 10 por página. The Weeknd tiene 81 álbumes y sencillos, Zoé 43 y Hoke 27 |
| `GET /v1/albums/{id}` | Trae el álbum y hasta 50 pistas en una llamada (BBO: 11) |

Con eso:

- **Álbumes del artista:** se piden a Spotify la primera vez y luego cada 7 días (hasta 50, `album,single`), se guardan y se responden desde la base. Orden: año descendente y, dentro del mismo año, álbumes antes que sencillos.
- **Canciones del artista:** primero las del catálogo, por `popularity`. Si hay menos que `limit`, se completan con las pistas de sus álbumes más recientes (primero álbumes, luego sencillos, hasta 5 álbumes), una vez por semana. Se descartó la búsqueda por el ruido medido.
- **Pistas de un álbum:** si hay menos que `total_tracks`, se piden a Spotify una sola vez por álbum y quedan guardadas en orden de disco y pista (columnas nuevas `disc_number` y `track_number`).
- Todo ocurre antes de responder, con el presupuesto de 2 s (`SEARCH_ENRICH_BUDGET`). Si Spotify falla o no alcanza, se responde lo que hay y se reintenta en la siguiente petición. Las canciones importadas se encolan para su embedding.
- Migración `20261117000014_artist_discography.sql`: marcas `albums_synced_at` y `tracks_synced_at` en `artists`, `tracks_synced_at` en `albums`, y `disc_number`/`track_number` en `song_metadata`.

#### Contrato de la API

`GET /api/v1/music/artists/{id}/tracks?limit=` (`id`: UUID local o ID de Spotify; `limit` 1–50, por defecto 20):

```json
{
  "count": 20,
  "results": [
    {
      "id": 1160032,
      "spotify_id": "…",
      "track_name": "Aimbot",
      "artist_name": "Hoke",
      "album_title": "TRES CREUS",
      "album_image_url": "https://i.scdn.co/image/…",
      "artist_image_url": "https://i.scdn.co/image/…",
      "popularity": null,
      "…": "resto de campos de Track, como en /music/search?type=track"
    }
  ]
}
```

`GET /api/v1/music/artists/{id}/albums?limit=`:

```json
{
  "count": 8,
  "results": [
    {
      "id": "…",
      "spotify_id": "…",
      "title": "TRES CREUS",
      "artist_id": "…",
      "artist_name": "Hoke",
      "release_year": 2024,
      "album_type": "album",
      "image_url": "https://i.scdn.co/image/…",
      "total_tracks": 10,
      "created_at": "…"
    }
  ]
}
```

| Caso | Respuesta |
| --- | --- |
| Artista inexistente | `404 {"error": "no encontrado"}` |
| `limit` fuera de 1–50 o `id` inválido | `400` |
| Spotify falla o no está configurado | `200` con lo que hay en el catálogo |

`GET /music/albums/{id}` no cambia de forma: `tracks[]` llega completo y en orden de disco y pista.

#### Qué tiene que hacer el frontend

1. Usar `/music/artists/{id}/tracks` y `/music/artists/{id}/albums` en la tarjeta Artistas y en la Ficha de Artista, y quitar la alternativa de `FrontEnd/implementacion.md` §7 (búsquedas filtradas por `artist_name`).
2. Esperar que la primera visita a un artista o álbum nuevo tarde más (medido: ≈1,9 s los álbumes de Hoke, ≈0,4 s sus canciones). Las siguientes salen de la base en ≈40–70 ms.
3. Mantener el recuadro neutro cuando `image_url` o `album_image_url` sean `null`.

#### Pendiente / fuera de alcance

- **No hay "éxitos" reales** para artistas fuera del dataset: Spotify no envía `popularity` en Development Mode, así que sus canciones salen en orden de álbum (del más reciente al más antiguo).
- La discografía se limita a 50 lanzamientos propios (`album,single`), sin recopilaciones ni apariciones (`appears_on`).
- Un álbum cuyo artista principal en Spotify es otro (una colaboración) queda asociado a ese otro artista.
- Una misma canción puede aparecer dos veces si existe en el dataset y en otro lanzamiento con distinto ID de Spotify.
- La sincronización completa del catálogo quedó resuelta después en CAT-01. Esa solicitud también corrigió un error de esta: la paginación de los álbumes se cortaba en la primera página incompleta de Spotify (The Weeknd salía con 15 de 81).

#### Verificación

- `go test ./...`: `artist_discography_test.go` (sincronización única y por TTL, Spotify caído, artista sin `spotify_id`, completar canciones con pistas de álbumes respetando `limit` y el tope de 5, pistas de otro artista que no cuentan, 404 y `limit` inválido, y completitud del álbum: faltantes, ya sincronizado, 404 en Spotify, Spotify caído) y `client_test.go` (paginación de `ArtistAlbums` y de `AlbumWithTracks`, y mapeo de `track_number`).
- Migración probada en ambos sentidos.
- Prueba manual contra el servidor local:
  - Hoke: álbumes de 2 a 27 (1.ª llamada ≈1,9 s, después ≈4 ms) y canciones de 2 a 20 (≈0,4 s, después ≈3 ms).
  - "BBO": 11 de 11 pistas en orden.
  - "Aztlán" de Zoé: de 1 a 12 pistas (≈0,2 s).
  - The Weeknd: 5 canciones del dataset por popularidad, con portada y sin consultar Spotify. Sus álbumes salen desde "Hurry Up Tomorrow" (2025).
  - Artista inexistente → 404; `limit=0` o `51` → 400.

---

### SEARCH-03 · Calificación en los resultados

- **Estado:** Resuelta · **Fecha:** 2026-11-17
- **Responsable:** Backend

#### Qué se pidió

Figma muestra "★ 4,6" en cada canción, álbum y artista, pero los resultados de búsqueda no traían `ratings` (solo el detalle). Se pidió añadir `ratings: { count, average | null }` a cada elemento de `results`.

#### Decisión

Se añade en **todos los listados**, no solo en la búsqueda, para que cualquier tarjeta pueda mostrar la estrella con el mismo objeto. Las estadísticas ya existían en el catálogo (`ratings_count` y `avg_rating` en canciones, álbumes y artistas, actualizadas por el trigger de calificaciones), así que solo se leen dos columnas más de la misma fila, sin consultas extra.

- Siempre llega el objeto. `average` es `null` si nadie ha calificado el elemento, con la misma forma que el detalle.
- Las canciones que llegan del respaldo de Spotify o al completar álbumes también lo traen (`{0, null}` si son nuevas).
- Los resúmenes de reseñas (`target.summary`) siguen **sin** `ratings`, como se decidió en HOME-02.

#### Contrato de la API

Cada elemento lleva:

```json
"ratings": { "count": 3, "average": 4.67 }
```

| Endpoint | Elementos con `ratings` |
| --- | --- |
| `GET /music/search?type=track|artist|album` | cada canción, artista o álbum de `results` |
| `GET /music/artists/{id}/tracks` y `/albums` (SEARCH-02) | cada elemento de `results` |
| `GET /music/albums/{id}` | el álbum (ya lo tenía) y cada pista de `tracks[]` |
| `GET /home` | cada canción de `sections[].items` |
| `GET /music/tracks/{id}`, `/artists/{id}` | sin cambios (ya lo tenían) |
| `target.summary` de las reseñas | no lo trae |

Es un cambio aditivo: ningún campo cambia de nombre ni de tipo.

#### Qué tiene que hacer el frontend

1. Mostrar la estrella con `ratings.average` en filas y tarjetas, y ocultarla cuando sea `null`.
2. Quitar la petición al detalle que hacía el álbum destacado solo para obtener la calificación.

#### Pendiente / fuera de alcance

- Nada.

#### Verificación

- `go test ./...`: `TestSearchTraeCalificaciones` (los tres tipos, con y sin calificaciones), `TestDiscografiaYPistasTraenCalificaciones`, `TestGetTrackTraeCalificaciones`, `TestHomeTraeCalificaciones` y `TestSummarizeTargetCancionCompletaCaratula`, que ahora comprueba que el resumen sale sin `ratings`.
- Integración (`make test-db`): `TestImportTraeLasCalificacionesExistentes` (`internal/adapters/secondary/postgres/catalog_importer_test.go`). Importa una canción, la califica junto con su álbum y su artista, la vuelve a importar y comprueba que `ImportTracks`, `ImportAlbums` e `ImportArtists` devuelven esas calificaciones, que es el camino del respaldo de Spotify y de completar álbumes. Sin la lectura de `ratings_count`/`avg_rating` en el importador, la prueba falla.
- Prueba manual contra el servidor local con un usuario temporal que calificó "Olympique" (4,5), el álbum "BBO" (4) y al artista Hoke (5): las tres aparecen con sus `ratings` en la búsqueda, la discografía, el detalle del álbum y sus pistas; los elementos sin calificar salen con `{"count": 0, "average": null}` (también en `/home`); y el `target.summary` de una reseña salió sin `ratings`. Las calificaciones, la reseña y el usuario de prueba se borraron, y las estadísticas volvieron a 0.

---

### SEARCH-04 · Búsqueda de usuarios

- **Estado:** Resuelta · **Fecha:** 2026-11-17
- **Responsable:** Backend y Producto

#### Qué se pidió

La pestaña "Usuarios" del Buscador no tenía endpoint (el frontend la mostraba deshabilitada). Se pidió `GET /api/v1/users/search?q=&limit=` → `{ results: [ { id, username, display_name, avatar_url } ] }`.

#### Decisión

Decisiones de producto tomadas el 2026-11-17:

| Tema | Decisión |
| --- | --- |
| Cómo coincide | Prefijo + trigramas, sin tildes ni mayúsculas: el comienzo del username, el comienzo de cualquier palabra del nombre visible ("beltran" → "César David Beltrán Loredo") o de forma aproximada, que tolera erratas ("Raymundo Sanches" → `raymundo_sanchez`) |
| Orden | Username exacto → comienzo del username → comienzo de una palabra del nombre → parecido → más seguidores |
| Campos | Los pedidos más `followed_by_me`, para el botón Seguir/Siguiendo (igual que las listas de seguidores) |
| Quien busca | Se excluye de los resultados |
| Correo sin verificar | Se incluyen todos los usuarios, como en perfiles, sugerencias y feeds |

Implementación:
- Migración `20261117000015_users_search.sql`: índice GIN de trigramas sobre `lower(f_unaccent(username || ' ' || coalesce(display_name, '')))`, que sirve para los prefijos y para la coincidencia aproximada.
- Consulta `SearchUsers` (`db/queries/social.sql`): `%`, `_` y `\` en `q` se tratan como texto literal.

#### Contrato de la API

`GET /api/v1/users/search?q=&limit=` (requiere JWT): `q` es obligatoria (hasta 100 caracteres) y `limit` va de 1 a 50 (por defecto 20).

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

| Caso | Respuesta |
| --- | --- |
| Sin coincidencias | `200` con `results: []` |
| `q` vacía o de más de 100 caracteres, `limit` fuera de 1–50 | `400` |
| Sin token | `401` |

`query` y `count` se añaden por coherencia con `/music/search` (aditivo). El username `search` queda accesible solo por UUID en `/users/{id}`, igual que `suggestions`. Los usernames válidos admiten letras, números, `_` y `.`, así que alguien podría registrarlo. *(Actualización: desde USER-01 ambos están reservados en el registro y en la edición.)*

#### Qué tiene que hacer el frontend

1. Habilitar la pestaña "Usuarios" y llamar a `/users/search` con la misma consulta del Buscador.
2. Usar `followed_by_me` para mostrar "Seguir"/"Siguiendo" en cada fila. Seguir o dejar de seguir sigue siendo `POST`/`DELETE /users/{id}/follow`.
3. Mostrar el avatar por defecto cuando `avatar_url` sea `null`. *(Actualización: desde USER-03 `avatar_url` nunca es `null`.)*

#### Pendiente / fuera de alcance

- No hay paginación por cursor; `limit` llega hasta 50.
- Con 1–2 caracteres el índice no se usa y se recorre `users`, lo que es aceptable mientras haya pocos usuarios.
- Con palabras cortas la tolerancia a erratas es menor: "garsia" no encuentra "García" (puntaje 0,40 < 0,5), "montserat" sí encuentra "Montserrat" (0,75).

#### Verificación

- `go test ./...`: `TestSearchUsersMapeaYPasaElViewer`, `TestSearchUsersSinResultadosDevuelveListaVacia` y `TestSearchUsersValidaciones` (`social_service_test.go`).
- `make test-db`: `TestSearchUsersContraPostgres` (`internal/adapters/secondary/postgres/users_search_test.go`) crea usuarios temporales y comprueba:
  - el orden y la exclusión de quien busca;
  - `followed_by_me`;
  - que no distingue tildes ni mayúsculas;
  - que tolera erratas;
  - que `%`, `_` y `\` no coinciden con nadie. Sin el escape, "%" devolvía a todos los usuarios: comprobado quitándolo a propósito.
- `EXPLAIN`: la consulta usa `idx_users_search_trgm`.
- Prueba manual contra el servidor local con el usuario `xcxsar`: "cesar_beltran", "ce" y "beltran" → `cesar_beltran`; "sanchez" y "Raymundo Sanches" → `raymundo_sanchez`; "xcxsar" (uno mismo) → `[]`; `q` vacía → `400`. Respuestas en 20–40 ms.

---

### USER-01 · Editar el perfil

- **Estado:** Resuelta · **Fecha:** 2026-12-03
- **Responsable:** Backend

#### Qué se pidió

Configuración permite cambiar el nombre visible (puede repetirse entre usuarios), el username, el correo y la foto, pero no había ningún endpoint para actualizar el usuario. Se pidió:

- `PUT /api/v1/users/me` (o `PATCH` si se añade al CORS), con Bearer y todos los campos opcionales: `{ display_name?: string | null, username?: string, avatar_url?: string | null }`, con las reglas del registro. Respuesta `200 UserProfile`; errores `400`, `401` y `409 "el username ya está registrado"`.
- Cambiar el correo con verificación: `POST /api/v1/users/me/email { email, password }` envía un enlace al correo nuevo y el cambio solo se aplica al confirmarlo.

Mientras tanto, "Guardar cambios" y "Cambiar foto" quedaban deshabilitados con la nota "Pendiente del backend".

#### Decisión

| Tema | Decisión |
| --- | --- |
| Método | `PATCH /users/me` parcial: un campo ausente no cambia. Se añade `PATCH` al CORS |
| Respuesta | `200 UserProfile`, el mismo de `/auth/me` |
| Nombre visible | **Obligatorio siempre**: no se acepta vacío, solo espacios ni `null`, tampoco en el registro. Las cuentas que no tenían nombre toman su username |
| Username | Reglas del registro; `409` si está ocupado; un cambio cada `USERNAME_CHANGE_COOLDOWN` (30 días por defecto, `429` antes). `search` y `suggestions` quedan reservados |
| Foto | Solo URL `http(s)`; no hay subida de archivos |
| Correo | Con Bearer y contraseña; el enlace va al correo nuevo (24 h, 3 por hora). Se confirma en un endpoint propio sin Bearer, que cierra todas las sesiones y avisa al correo anterior |

#### Contrato de la API

Formato completo en el README (endpoints 30–32).

`PATCH /api/v1/users/me` (Bearer), todos opcionales:

```json
{ "display_name": "César B.", "username": "cesar_b", "avatar_url": null }
```

| Campo | Ausente | `null` | Valor |
| --- | --- | --- | --- |
| `display_name` | No cambia | `400` | 1–100 caracteres (se recortan los espacios); vacío → `400` |
| `username` | No cambia | `400` | Reglas del registro, sin `search` ni `suggestions` |
| `avatar_url` | No cambia | Borra la foto *(desde USER-03: vuelve al robot por defecto)* | URL `http(s)`; `""` también la borra |

| Caso | Respuesta |
| --- | --- |
| OK | `200 UserProfile` |
| Validación, `email` en el cuerpo | `400` |
| Sin token | `401` |
| Username ocupado | `409 {"error": "el username ya está registrado"}` |
| Username cambiado hace menos de 30 días | `429` con la fecha en el mensaje y `Retry-After` (segundos) |

`POST /api/v1/users/me/email` (Bearer) `{ "email", "password" }` → `200 { "message": "Te enviamos un enlace a <correo> para confirmar el cambio." }`. Errores: `400` (inválido o igual al actual), `401 "credenciales inválidas"` (contraseña incorrecta), `409 "el email ya está registrado"` y `429` (más de 3 por hora).

`POST /api/v1/users/me/email/confirm` (sin Bearer) `{ "token" }` → `200 { "message": "Correo actualizado. Inicia sesión de nuevo." }`. Errores: `401 "token inválido o expirado"` y `409` si otra cuenta tomó el correo entretanto.

**Cambio incompatible:** `POST /auth/register` exige ahora `display_name`. Sin él, o vacío, responde `400 "username, email, password y display_name son requeridos"`. Además, `display_name` ya nunca llega como `null` en perfiles, reseñas, comentarios, búsquedas ni sugerencias.

#### Qué tiene que hacer el frontend

1. **Registro:** hacer obligatorio el nombre visible en el formulario.
2. **Configuración:** habilitar "Guardar cambios" con `PATCH /users/me`, enviando solo los campos que cambiaron. Actualizar la sesión con el `UserProfile` de la respuesta.
3. Mostrar el `409` del username junto al campo y, ante un `429`, el mensaje (incluye la fecha en la que podrá volver a cambiarlo).
4. **"Cambiar foto":** pedir o generar una URL (p. ej. Dicebear) y enviarla en `avatar_url`; `null` la quita. *(Desde USER-03, quitarla vuelve al robot por defecto.)*
5. **Cambio de correo:** pedir el correo nuevo y la contraseña, llamar a `POST /users/me/email` y mostrar el mensaje.
6. Crear la ruta `/confirmar-correo`: leer el token del fragmento (`#token=`), llamar a `POST /users/me/email/confirm` y, con `200`, cerrar la sesión local y llevar al login.

#### Pendiente / fuera de alcance

- No hay subida de imágenes: la foto es una URL.
- No hay cambio de contraseña con sesión iniciada (solo la recuperación por correo). *(Actualización: resuelto en USER-02.)*
- No hay una forma de ver ni cancelar un cambio de correo pendiente; caduca solo a las 24 h o lo reemplaza uno nuevo.
- Los enlaces antiguos a `/users/{username}` dejan de funcionar tras cambiar el username (los de UUID siguen funcionando).

#### Verificación

- `go test ./...`: `profile_service_test.go`, las pruebas de cambio de correo de `account_email_service_test.go`, `handlers_profile_test.go`, las del registro sin nombre (`auth_service_test.go` y `handlers_auth_test.go`), el preflight `PATCH` (`router_test.go`) y `TestUsernameChangeCooldown` (`config_test.go`).
- `make test-db`: `TestUpdateUserProfileContraPostgres` y `TestConfirmEmailChangeContraPostgres` (`internal/adapters/secondary/postgres/user_profile_test.go`).

---

### USER-02 · Cambiar la contraseña con sesión iniciada

- **Estado:** Resuelta · **Fecha:** 2026-12-04
- **Responsable:** Backend

#### Qué se pidió

Solo existía el restablecimiento por correo. Se pidió `POST /api/v1/auth/password/change { current_password, new_password }` con Bearer → `200 { message }`, con `401` si la actual no coincide y `400` si la nueva no cumple `validatePassword`. Opcionalmente, cerrar las demás sesiones.

Mientras tanto, por decisión del propietario, "Cambiar contraseña" enviaba el enlace de recuperación (`/auth/password/forgot`) al correo del usuario.

#### Decisión

| Tema | Decisión |
| --- | --- |
| Sesiones | Se cierran **todas** y se devuelve un par de tokens nuevo, para que el usuario siga dentro en este dispositivo. El access token no sabe a qué sesión pertenece, así que "las demás" no se pueden cerrar de forma selectiva |
| Respuesta | `{ message, access_token, refresh_token, expires_in }` |
| Efectos | En una transacción: aviso por correo ("Tu contraseña de JunkBox se cambió") e invalidación de los enlaces de recuperación pendientes |
| Contraseña actual incorrecta | `401` con el mensaje propio `"la contraseña actual es incorrecta"` |
| Misma contraseña | `400` |
| Fuerza bruta | 5 contraseñas actuales incorrectas por usuario y hora → `429` con `Retry-After`; mientras dure, ni la correcta pasa |

#### Contrato de la API

Formato completo en el README (endpoint 33).

```json
{ "current_password": "Password123!", "new_password": "NuevaClave9$" }
```

| Caso | Respuesta |
| --- | --- |
| OK | `200 { "message": "Contraseña actualizada. Cerramos tus otras sesiones.", "access_token", "refresh_token", "expires_in" }` |
| Falta un campo; nueva inválida o igual a la actual | `400` |
| Contraseña actual incorrecta | `401 {"error": "la contraseña actual es incorrecta"}` |
| Sin token o token inválido | `401 {"error": "no autorizado"}` |
| 5 contraseñas actuales incorrectas en la última hora | `429` con `Retry-After` (segundos) |

La respuesta tarda entre 0,5 y 1,5 s: hay tres operaciones bcrypt y una espera para que el access token nuevo no nazca revocado por el cierre de sesiones.

#### Qué tiene que hacer el frontend

1. Reemplazar la alternativa (enviar el enlace de `/auth/password/forgot`) por un formulario con la contraseña actual y la nueva que llame a este endpoint.
2. Con `200`, **guardar el `access_token` y el `refresh_token` nuevos**: los anteriores quedan revocados.
3. **Excluir esta respuesta del interceptor de 401:** `"la contraseña actual es incorrecta"` es un error del formulario, no una sesión expirada. Mostrarlo junto al campo sin refrescar el token ni cerrar la sesión.
4. Ante `429`, mostrar el mensaje (dice cuánto falta) y deshabilitar el envío durante `Retry-After` segundos.
5. Mostrar un indicador de carga: la respuesta puede tardar hasta 1,5 s.

#### Pendiente / fuera de alcance

- El límite de intentos solo cubre esta ruta. `POST /users/me/email` (USER-01) también pide la contraseña y sigue sin límite propio, más allá de los 3 enlaces por hora.
- El login tampoco tiene límite de intentos.
- El límite cuenta por usuario, no por IP.

#### Verificación

- `go test ./...`: `password_change_test.go` (servicio) y `TestChangePasswordHTTP` / `TestPasswordChangedResponse` (`handlers_auth_test.go`).
- `make test-db`: `TestChangePasswordContraPostgres` (`internal/adapters/secondary/postgres/password_change_test.go`). Migración probada en ambos sentidos.
- Prueba manual contra el servidor local con un usuario temporal (borrado al terminar): actual incorrecta → 401 con su mensaje; misma contraseña → 400; cambio → 200 en ≈1,5 s; el token nuevo funciona al instante y el anterior responde 401; el login funciona con la nueva; cinco fallos y el sexto → 429 con `Retry-After: 3599`; el aviso llegó a Mailpit.

---

### USER-03 · Avatar por defecto

- **Estado:** Resuelta · **Fecha:** 2026-12-04
- **Responsable:** Backend

#### Qué se pidió

El propietario quiere el robot de DiceBear (`bottts`, como los usuarios del seed) para toda cuenta nueva, pero el backend guardaba `avatar_url = NULL` si el registro no lo enviaba. Se pidió que el backend asignara `https://api.dicebear.com/7.x/bottts/svg?seed=<username>` cuando falta `avatar_url`, o que confirmara que bastaba con que lo enviara el frontend.

Mientras tanto, el registro del frontend enviaba esa URL, y `Avatar` la usaba como respaldo si `avatar_url` era `null` o no cargaba.

#### Decisión

| Tema | Decisión |
| --- | --- |
| Quién lo pone | El backend, al registrarse, si `avatar_url` falta o está vacío. Lo guarda en la BD |
| Semilla | El `username` (ya en minúsculas), igual que hacía el frontend: el robot no cambia de aspecto |
| URL | Fija: `https://api.dicebear.com/7.x/bottts/svg?seed=<username>` |
| Cuentas existentes | Se rellenaron con el robot de su username, y `avatar_url` pasó a ser obligatorio en la BD |
| Quitar la foto (`PATCH /users/me` con `avatar_url: null` o `""`) | Vuelve al robot, en lugar de dejar la cuenta sin avatar. **Cambia el contrato de USER-01** |
| Cambio de username | El robot guardado se conserva; no se regenera |

#### Contrato de la API

- `POST /auth/register`: `avatar_url` sigue siendo opcional; si falta o está vacío, la respuesta trae el robot.
- `PATCH /users/me`: `avatar_url: null` o `""` → el robot del username resultante (el nuevo, si también se cambia en la misma petición).
- **`avatar_url` ya nunca es `null`** en ninguna respuesta: perfiles, `/auth/me`, reseñas, comentarios, seguidores, sugerencias y búsqueda de usuarios.

#### Qué tiene que hacer el frontend

1. Puede dejar de enviar la URL del robot en el registro. Seguir enviándola no hace daño, porque da el mismo resultado.
2. Tratar `avatar_url` como string, no como `string | null`.
3. En Configuración, "Quitar foto" ahora significa "volver al robot". Ajustar el texto si hace falta.
4. Conservar el respaldo de `Avatar` solo para cuando la imagen no carga (p. ej. una URL propia caída o DiceBear no disponible).

#### Pendiente / fuera de alcance

- Las imágenes se sirven desde DiceBear: si su servicio no está disponible, el respaldo del frontend es lo único que queda.
- Los usuarios del seed conservan sus semillas cortas (`seed=cesar`, etc.).

#### Verificación

- `go test ./...` y `make test-db`; migración probada en ambos sentidos (detalle en `implementacion.md` §16).
- En la base local, el relleno dio robot a las 2 cuentas que no tenían avatar.
- Prueba manual contra el servidor local con un usuario temporal (borrado al terminar):
  - registro sin avatar → `seed=u03_prueba`;
  - foto propia → se respeta;
  - `null` junto con el username `u03_nuevo` → `seed=u03_nuevo`.

---

### PREF-01 · Frecuencia de recomendaciones

- **Estado:** Resuelta · **Fecha:** 2026-12-04 *(Actualización: tiene efecto desde PREF-02.)*
- **Responsable:** Backend y Producto

#### Qué se pidió

Configuración tiene "Frecuencia de recomendaciones" (Semanal por defecto, Cada 3 días, Diario y Nunca), pero no había dónde guardarla. Se pidió `GET`/`PUT /api/v1/users/me/preferences` → `{ recommendation_frequency: "weekly" | "every_3_days" | "daily" | "never" }`.

Mientras tanto, la sección se mostraba deshabilitada con "Semanal" marcado.

#### Decisión

Hoy nada en el backend tiene una frecuencia: `GET /home` calcula las recomendaciones en cada petición (HOME-01) y no hay correos de recomendaciones. Decisiones de producto tomadas el 2026-12-04:

| Tema | Decisión |
| --- | --- |
| Efecto | **Solo se guarda.** Se decidirá qué controla (refresco periódico de Inicio, correo de recomendaciones…) cuando exista esa función; el contrato no cambiará |
| Dónde | Tabla `user_preferences`, una fila por usuario; sin fila valen los valores por defecto |
| Escritura | **`PATCH`** parcial, en lugar del `PUT` pedido: cuando haya más preferencias, un cliente que no conozca una nueva no la reseteará |
| `null` | `400`; para volver a "Semanal" se envía `"weekly"` |

#### Contrato de la API

Formato completo en el README (endpoints 34 y 35).

`GET /api/v1/users/me/preferences` (Bearer):

```json
{ "recommendation_frequency": "weekly" }
```

`PATCH /api/v1/users/me/preferences` (Bearer), solo con lo que cambia:

```json
{ "recommendation_frequency": "every_3_days" }
```

| Caso | Respuesta |
| --- | --- |
| OK (`GET` o `PATCH`) | `200` con todas las preferencias |
| Nunca guardadas | `200 { "recommendation_frequency": "weekly" }` |
| Valor fuera de la lista, `null`, campo desconocido | `400` |
| Sin token | `401` |

#### Qué tiene que hacer el frontend

1. Habilitar la sección: leer con `GET` al abrir Configuración y guardar con **`PATCH`** (no `PUT`) al cambiar la opción.
2. Mapear las opciones: Semanal → `weekly`, Cada 3 días → `every_3_days`, Diario → `daily`, Nunca → `never`.
3. **Indicar que todavía no tiene efecto** (p. ej. "Próximamente"): el valor se guarda, pero no cambia las recomendaciones.

#### Pendiente / fuera de alcance

- Que la frecuencia tenga efecto. Habrá que decidir qué controla y qué significa "Nunca" (¿ocultar "Hecho para tus oídos"?). *(Actualización: resuelto en PREF-02. "Nunca" mantiene la última selección.)*
- Otras preferencias: se añadirán como columnas de `user_preferences` y como campos del mismo objeto.

#### Verificación

- `go test ./...` y `make test-db`; migración probada en ambos sentidos (detalle en `implementacion.md` §17).
- Prueba manual contra el servidor local con un usuario temporal (borrado al terminar):
  - `GET` → `weekly`;
  - `PATCH daily` y después `GET` → `daily`;
  - `monthly` → `400`;
  - el preflight `PATCH` desde el origen del frontend está permitido.

---

### PREF-02 · Que la frecuencia de recomendaciones tenga efecto

- **Estado:** Resuelta · **Fecha:** 2026-12-11
- **Responsable:** Backend

#### Qué se pidió

PREF-01 guardaba `recommendation_frequency` (`weekly`, `every_3_days`, `daily`, `never`), pero el backend no la usaba, así que la opción de Configuración no hacía nada. Se pidió que la frecuencia decidiera cada cuánto se renuevan para cada usuario "Hecho para tus oídos" (`GET /home`) y "Conecta por lo que suena" (`GET /users/suggestions`). Con `never` no se recalcula: se mantiene la última selección o, si nunca hubo una, se usa la estrategia `popular`. Como opcional, se pidió `next_refresh_at` (ISO o `null`) en `GET /home`.

#### Decisión

Hasta ahora `GET /home` calculaba en cada petición y no guardaba nada, y las sugerencias se recalculaban para todos cada hora. Para aplicar la frecuencia hubo que guardar la selección de cada usuario.

| Tema | Elegido | Alternativas consideradas |
|---|---|---|
| Cuándo se recalcula `/home` | Al pedirlo, si venció o no hay selección | Worker por lotes (calcula también para quien no entra); ambos |
| Qué se guarda | IDs de hasta 50 canciones, estrategia, semilla, zona y fecha; las canciones se rehidratan al leer | La respuesta completa en JSON (imágenes y calificaciones congeladas) |
| Lo calificado entre renovaciones | Sale de la lista y se rellena con las siguientes de la selección | Dejarlo (recomendaría algo ya votado) |
| Calendario | **Alineado:** `daily` cada medianoche, `weekly` cada lunes a las 00:00, `every_3_days` la medianoche de días fijos (ciclo de 3 días desde 1970-01-01, el mismo para todos) | Contar desde el último cálculo; la medianoche tras cumplirse N días |
| Zona | `?tz=` (IANA) o `FEED_DEFAULT_TIMEZONE`; la zona se guarda con la selección y decide su fecha | Solo la de por defecto; guardarla en preferencias |
| Populares y primera semilla | Una selección de populares se renueva en cuanto aparece una semilla posterior, aunque no haya vencido (también con `never`) | Esperar siempre a la fecha (con `never`, populares para siempre) |
| Cambio de frecuencia | No invalida: la fecha se recalcula con la nueva desde `computed_at` | Renovar en la siguiente visita |
| Sugerencias | Al pedirlas, por usuario y con la misma `tz`; el worker horario solo recalcula los perfiles acústicos | El worker renueva a los vencidos (no conoce la zona de cada uno) |
| Qué sigue en vivo en sugerencias | Quitar a los que ya sigues y completar con populares | Congelar todo (alguien seguido seguiría apareciendo) |
| `next_refresh_at` | En la sección `made_for_you` de `/home` **y** en la página de sugerencias | Solo en `/home`; en la raíz de `/home` |

Además:

- Si el último cálculo de sugerencias no dejó ninguna personalizada y el usuario califica algo con 3.5 o más, se recalcula sin esperar la fecha. Es lo mismo que con las populares de `/home`.
- Si el usuario ya calificó las 50 canciones guardadas, se recalcula aunque no haya vencido, para no dejar la sección vacía.
- `computed_at` de las sugerencias ahora dice cuándo se calcularon las de ese usuario, aunque no hayan dejado ninguna. Es `null` solo si nunca se pudieron calcular.
- `make suggestions-refresh` (y el worker) recalculan solo los perfiles acústicos.

#### Contrato de la API

Formato completo en el README (endpoints 23, 28, 34 y 35).

`GET /api/v1/home?limit=&tz=`: la sección gana `next_refresh_at`.

```json
{
  "sections": [
    {
      "id": "made_for_you",
      "title": "Hecho para tus oídos",
      "strategy": "similar_to_last",
      "seed": { "id": 1083842, "...": "..." },
      "next_refresh_at": "2026-12-14T00:00:00-07:00",
      "items": [ "..." ]
    }
  ]
}
```

`GET /api/v1/users/suggestions?limit=&tz=`: la página gana `next_refresh_at`, junto a `computed_at`.

| Caso | `next_refresh_at` |
|---|---|
| `daily` | La próxima medianoche, en la zona en que se calculó |
| `every_3_days` | La próxima medianoche del ciclo |
| `weekly` o sin preferencias | El próximo lunes a las 00:00 |
| `never` | `null` |

- La renovación ocurre en la primera visita posterior a `next_refresh_at`. Mientras tanto, la respuesta es la misma, salvo lo que el usuario califica o reseña (sale de la lista) y lo que se calcula en vivo en las sugerencias.
- `tz` inválida → `400`. Sin `tz` se usa `America/Mazatlan`.

#### Impacto en el frontend

Ninguno obligatorio. Recomendado:

1. Enviar `tz` (la zona del navegador, `Intl.DateTimeFormat().resolvedOptions().timeZone`) en `GET /home` y `GET /users/suggestions`. Si no, la renovación será a medianoche de Mazatlán.
2. Si llega `next_refresh_at`, mostrar "Se actualiza el …" bajo el título de la sección (convertido a la hora local). Con `null`, no mostrar nada o mostrar "No se actualiza".
3. Quitar el aviso "Próximamente" de Configuración que pedía PREF-01.

#### Pendiente / fuera de alcance

- No hay correo ni notificación de recomendaciones nuevas.
- Los perfiles acústicos de los demás usuarios se actualizan cada hora, así que una sugerencia "por gustos parecidos" puede usar un perfil de hasta 1 h de antigüedad.

#### Verificación

- `go test ./...`: `refresh_schedule_test.go` (cada frecuencia, zona, fin del DST, medianoche inexistente en Santiago), `recommendation_refresh_test.go` (selección guardada, lo calificado sale y se rellena, vencimiento con la zona guardada, cambio de frecuencia, `never`, populares con semilla nueva, todas calificadas, recálculo de sugerencias, lista vacía con gustos nuevos, error al recalcular, `tz` inválida) y el handler de `/home`.
- `make test-db`: `TestHomeSelectionContraPostgres` y `TestUserSuggestionsContraPostgres` (incluye cálculos simultáneos del mismo usuario y del worker). Migración probada en ambos sentidos.
- Prueba manual contra el servidor local con un usuario temporal (borrado al terminar):
  1. Primera visita: `popular`, `next_refresh_at` el lunes 2026-12-14 00:00 −07:00; la segunda visita devuelve lo mismo.
  2. Tras calificar la canción `1083842`, se renueva a `similar_to_last` (tres canciones `emo`).
  3. Al calificar la primera recomendada, sale y entra la siguiente, sin recalcular.
  4. `PATCH daily`: misma selección, `next_refresh_at` a la medianoche siguiente.
  5. Con `computed_at` un día atrás, se recalcula con la `tz` de la petición (`Europe/Madrid`).
  6. `never` con `computed_at` un año atrás: no se recalcula y `next_refresh_at` es `null`.
  7. Sugerencias: se calculan en la primera visita y no en la segunda; vencidas, se recalculan. `tz=Mars/Base` → `400` en ambos endpoints.

---

### USER-05 · Eliminar la cuenta

- **Estado:** Resuelta · **Fecha:** 2026-12-12
- **Responsable:** Backend

#### Qué se pidió

La Política de Privacidad promete el derecho de Cancelación, pero no había forma de eliminar una cuenta. Configuración › Privacidad ya tiene "Eliminar cuenta", que pide la contraseña actual. Se pidió `DELETE /api/v1/users/me` (Bearer) con `{ "password": "…" }` → `204`. Debía verificar la contraseña, borrar al usuario y todo lo suyo (las respuestas de otros a sus comentarios, como en el borrado de comentarios), recalcular promedios y contadores, revocar sus refresh tokens y su vínculo con Spotify, y dejar libres el correo y el username. Errores: `400` sin `password`, `403 "contraseña incorrecta"` (no `401`) y `401` sin sesión.

#### Decisión

| Tema | Elegido | Alternativas consideradas |
|---|---|---|
| Tipo de borrado | Inmediato y definitivo: se borra la fila de `users` y la cascada hace el resto | Periodo de gracia de 30 días (el correo y el username seguirían ocupados); anonimizar la fila |
| Raíz suyo con respuestas de otros | Queda como "comentario eliminado" con `author: null` (`user_id` admite `NULL` solo en raíces eliminados) | Cuenta fantasma "Usuario eliminado"; borrar el hilo entero |
| Autor de otros raíces eliminados | Sin cambios: siguen mostrando a su autor si la cuenta existe | `author: null` en todo raíz eliminado |
| Fuerza bruta | El mismo contador que el cambio de contraseña (5 por hora, `429` con `Retry-After`) | Contador propio; sin límite |
| Access tokens vigentes | El middleware rechaza el token de un usuario que ya no existe (la misma consulta del corte global) | Aceptar 15 minutos de ventana; revocar solo el token de la petición |
| Consentimientos (`user_consents`) | Se borran con la cuenta | Conservarlos anonimizados como evidencia |
| Aviso por correo | "Tu cuenta de JunkBox fue eliminada", encolado en la misma transacción | Ninguno |
| Correos pendientes | Se borran los no enviados a su correo o al de un cambio pendiente | Dejarlos (llegarían enlaces muertos) |
| Sus reseñas | Se borran con lo que otros les pusieron, como en `DELETE /reviews/{id}` | Conservarlas vacías como "reseña eliminada" |
| Spotify | Se borra el vínculo; como Spotify no permite revocar el acceso, el aviso incluye spotify.com/account/apps si estaba vinculado | Solo documentarlo |

Además:

- **Trigger `BEFORE DELETE` en `users`:** prepara los comentarios. Así cualquier borrado de un usuario, también uno a mano, los deja bien.
- **Escritura en curso al borrar:** responde `401`, no `500`.
- **`login_attempts`:** no se borran. Caducan en 15 minutos y siguen contando para el límite por IP de AUTH-07.

#### Contrato de la API

Formato completo en el README (endpoint 40).

`DELETE /api/v1/users/me`

```json
{ "password": "Password123!" }
```

| Caso | Respuesta |
|---|---|
| Contraseña correcta | `204 No Content`, sin cuerpo |
| Falta `password` o cuerpo inválido | `400` |
| Sin token, token inválido o cuenta ya eliminada | `401 "no autorizado"` |
| Contraseña incorrecta | `403 "contraseña incorrecta"` (cuenta como intento) |
| 5 contraseñas incorrectas en una hora (con el cambio de contraseña) | `429` con `Retry-After` |

Después del `204`, cualquier petición con los tokens de esa cuenta, en cualquier dispositivo, responde `401`.

**Cambio en comentarios** (`GET /reviews/{id}/comments`, `GET /comments/{id}/replies`): un raíz con `deleted: true` puede traer `author: null` si su autor eliminó la cuenta.

#### Impacto en el frontend

1. Cambiar `ACCOUNT_DELETION_AVAILABLE` a `true`.
2. Tras el `204`, borrar los tokens guardados y llevar al inicio. No hace falta llamar a `/auth/logout`, que respondería `401`.
3. Mostrar el `403` como error del campo de contraseña, sin cerrar la sesión, y el `429` como en el cambio de contraseña.
4. En los hilos, tolerar `author: null` en un comentario eliminado (p. ej. sin avatar ni nombre).

#### Pendiente / fuera de alcance

- No hay periodo de gracia ni forma de recuperar una cuenta eliminada.
- El aviso y los correos ya enviados quedan en `email_outbox`, que no tiene purga.

#### Verificación

- `go test ./...`: `account_deletion_test.go`, `handlers_account_deletion_test.go` y el caso "usuario eliminado" de `TestRevocationChecker`.
- `make test-db`: `TestDeleteAccountContraPostgres`. Cubre todo lo suyo borrado, el promedio y los contadores recalculados, los cuatro casos de hilos, el outbox, el correo y el username libres y el segundo borrado. Migración probada en ambos sentidos.
- Prueba manual contra el servidor local con usuarios temporales (borrados al terminar):
  1. `400` sin `password`, `403` con una incorrecta, `204` con la correcta y `401` con el mismo token después.
  2. Registro de nuevo con el mismo correo y username → `201`.
  3. Su comentario con una respuesta quedó como eliminado con `author: null`. La reseña ajena bajó de 1 a 0 Me gusta y de 2 a 1 comentarios, y el promedio de la canción volvió a `NULL`.
  4. El aviso "Tu cuenta de JunkBox fue eliminada" quedó en el outbox.

---

### USER-06 · Subir la foto de perfil desde el dispositivo

- **Estado:** Resuelta · **Fecha:** 2026-12-12
- **Responsable:** Backend

#### Qué se pidió

`PATCH /users/me` solo aceptaba `avatar_url` como enlace, y un usuario normal no tiene su foto publicada en internet. Se pidió `POST /api/v1/users/me/avatar` (Bearer, `multipart/form-data`, campo `file`):
- JPEG, PNG o WebP, comprobando el tipo real por el contenido.
- Máximo 5 MB.
- Recomendado: recortar en cuadrado y redimensionar a unos 512×512.
- Una URL pública y estable, también en Render.

Debía responder `200 UserProfile`. Errores: `400` de formato, `413` y `401`, y opcionalmente `429`.

#### Decisión

| Tema | Elegido | Alternativas consideradas |
|---|---|---|
| Dónde se guardan | En PostgreSQL (`user_avatars`), servidas por el backend | Almacenamiento de objetos S3/R2 (cuenta y credenciales nuevas); disco persistente de Render (de pago, sin deploys sin caída) |
| Formato guardado | JPEG (calidad 85), o PNG si tiene transparencia | Siempre JPEG (pierde la transparencia); WebP con una librería WASM (en Go puro no se puede codificar) |
| Recorte | Opcional del cliente: `x`, `y`, `size` en píxeles de la imagen ya orientada; sin ellos, el cuadrado central | Siempre el cuadrado central |
| Recorte fuera de la imagen | Se ajusta a los bordes sin avisar | `400` |
| URL | `PUBLIC_BASE_URL` + `/api/v1/avatars/{id}.jpg\|png`, con un id nuevo en cada subida (inmutable, caché de un año) | Derivarla del `Host` de la petición (falsificable); guardar una ruta relativa (cambia el contrato) |
| Fotos giradas del celular | Lector EXIF propio y mínimo (solo Orientation) | Una librería EXIF; ignorarla |
| Límite de subidas | `429`: ráfaga de 5 y 10 por hora, en memoria | En la BD; sin límite |
| Dimensiones | Máximo 40 MP o 10 000 px por lado; las chicas no se agrandan | Rechazar también las menores de 128 px |
| Foto anterior | Se borra al subir otra, y también si `PATCH` pone un enlace o vuelve al robot | Conservarla |

Además:

- **Concurrencia:** como mucho se procesan 2 imágenes a la vez, para acotar la memoria en Render.
- **Metadatos:** volver a codificar la imagen descarta el EXIF, incluida la ubicación GPS.
- **Sin `PUBLIC_BASE_URL`:** la subida responde `503`. Las fotos ya guardadas se siguen sirviendo.

#### Contrato de la API

Formato completo en el README (endpoint 41).

`POST /api/v1/users/me/avatar` (`multipart/form-data`): `file` (obligatorio, hasta 5 MB); `x`, `y`, `size` (opcionales, enteros, los tres juntos).

| Caso | Respuesta |
|---|---|
| Imagen válida | `200` con el `UserProfile` y el `avatar_url` nuevo |
| No es JPEG, PNG ni WebP (o está dañada, o es WebP animado) | `400 "formato de imagen no admitido; usa JPEG, PNG o WebP"` |
| Más de 40 MP o de 10 000 px por lado | `400 "la imagen es demasiado grande"` |
| Falta `file` o no es `multipart/form-data` | `400 "falta la imagen en el campo file (multipart/form-data)"` |
| `x`, `y` o `size` no son enteros | `400 "x, y y size deben ser números enteros"` |
| Sin token | `401` |
| Más de 5 MB | `413 "la imagen no puede superar 5 MB"` |
| 5 subidas seguidas (se recuperan 10 por hora) | `429` con `Retry-After` |
| Servidor sin `PUBLIC_BASE_URL` | `503` |

`GET /api/v1/avatars/{id}.jpg|png`: pública, `Cache-Control: public, max-age=31536000, immutable`. Responde `404` si la foto se reemplazó o se quitó.

`PATCH /users/me` con `avatar_url` (un enlace o `null`) borra la foto subida.

#### Impacto en el frontend

1. "Cambiar foto" abre el selector (`accept="image/jpeg,image/png,image/webp"`) y envía `FormData` con `file`. No hay que poner el `Content-Type` a mano: el navegador añade el `boundary`.
2. Si hay un editor de recorte, configurarlo con relación 1:1 y enviar `x`, `y` y `size` del área en píxeles naturales (p. ej. `croppedAreaPixels`). Sin editor, el servidor toma el cuadrado central.
3. Tras el `200`, usar el `UserProfile` devuelto. La URL cambia en cada subida, así que no hace falta romper la caché.
4. iPhone: Safari suele convertir HEIC a JPEG al elegir de la galería. Si llega un HEIC, la respuesta es el `400` de formato.
5. Configurar `PUBLIC_BASE_URL` en Render con la URL del servicio.

#### Pendiente / fuera de alcance

- No hay HEIC ni GIF.
- Si cambia el dominio del backend, las URL ya guardadas apuntan al anterior. Se corrige con un `UPDATE` sobre `users.avatar_url`.

#### Verificación

- `go test ./...`: `avatar_image_test.go`, `avatar_service_test.go`, `handlers_avatar_test.go` y `TestPublicBaseURL`.
- `make test-db`: `TestAvatarsContraPostgres` (reemplazo, limpieza con `PATCH`, cooldown, cascada). Migración probada en ambos sentidos.
- Prueba manual contra el servidor local con usuarios temporales (borrados al terminar):
  1. JPEG de 3000 px → `200`, servido como JPEG de 512×512 y 25 KB con caché inmutable.
  2. PNG con recorte de 300 → 300×300; la foto anterior → `404`.
  3. 9,3 MB → `413`; HEIC → `400`; sin token → `401`.
  4. `PATCH avatar_url: null` → robot, y la foto → `404`.
  5. La sexta subida seguida → `429` con `Retry-After`.

---

### PROF-01 · Listar las reseñas de un usuario

- **Estado:** Resuelta · **Fecha:** 2026-12-12
- **Responsable:** Backend

#### Qué se pidió

`GET /api/v1/users/{id}/reviews?limit=&cursor=` (Bearer; `{id}` es UUID o username), de la más reciente a la más antigua. Debía responder `200 { user_id, limit, next_cursor, reviews: [Review] }` con el mismo `Review` del feed, para llenar la pestaña "Mis Reseñas" reutilizando su tarjeta. Errores: `400` (limit o cursor), `401` y `404`.

#### Decisión

| Tema | Elegido | Alternativas consideradas |
|---|---|---|
| Orden | Fecha de publicación (`created_at`): editar no reordena y el cursor es estable | Última edición (`updated_at`): una edición movería la reseña entre páginas |
| Filtro por tipo | `?target_type=song\|album\|artist` opcional, para sub-pestañas | Sin filtro |
| Total | `total` en la respuesta, con el filtro aplicado | Tomarlo de `reviews_count` del perfil |
| Alias `me` | No: se usa el id o el username propio (de `/auth/me`) | Aceptar `me` solo aquí (inconsistente con `/users/{id}`) |

Además:

- **Eco del filtro:** la respuesta incluye `target_type` (`null` sin filtro).
- **Cursor:** va ligado al usuario y al filtro, como en `/followers`.
- **Sin migración:** el índice `(user_id, created_at DESC, id DESC)` ya existía.

#### Contrato de la API

Formato completo en el README (endpoint 25.1).

`GET /api/v1/users/{id}/reviews?target_type=&limit=&cursor=`

```json
{
  "user_id": "b1000000-0000-0000-0000-000000000001",
  "target_type": null,
  "limit": 20,
  "total": 2,
  "next_cursor": null,
  "reviews": [ "Review, igual que en GET /feed" ]
}
```

| Caso | Respuesta |
|---|---|
| Usuario existente | `200` (lista vacía si no tiene reseñas) |
| `limit` fuera de 1–50, `cursor` inválido o de otro listado, `target_type` desconocido, `{id}` mal formado | `400` |
| Sin token | `401` |
| El usuario no existe | `404` |

#### Impacto en el frontend

1. La pestaña "Mis Reseñas" pide `/users/{id}/reviews` con el id del perfil abierto (el propio en "Mis Reseñas") y pagina con `next_cursor`.
2. Reutiliza la tarjeta del feed. El número de la pestaña sale de `total`.
3. Opcional: sub-pestañas Canciones, Álbumes y Artistas con `target_type`. Al cambiar de sub-pestaña se empieza sin cursor.

#### Pendiente / fuera de alcance

- Las calificaciones sin reseña no aparecen: no son reseñas.

#### Verificación

- `go test ./...`: `TestUserReviews`, `TestUserReviewsHTTP` y la ruta en `TestRutasSocialesRequierenBearer`.
- `make test-db`: `TestUserReviewsContraPostgres` (orden, cursor, filtro, totales, campos sociales). `EXPLAIN` usa `idx_reviews_user_created`.
- Prueba manual con los datos de seed:
  - Paginación con `limit=1`, `total: 2`.
  - `target_type=album` vacío con `total: 0`.
  - Cursor con otro filtro → `400`, usuario inexistente → `404`, sin token → `401`.

---

### PROF-02 · Listar las calificaciones de un usuario

- **Estado:** Resuelta · **Fecha:** 2026-12-12
- **Responsable:** Backend

#### Qué se pidió

`GET /api/v1/users/{id}/ratings?limit=&cursor=` (Bearer; UUID o username), de la más reciente a la más antigua. Debía responder `200 { user_id, limit, next_cursor, ratings: [{ id, score, created_at, updated_at, target: { type, id, summary } }] }` para llenar "Historial de Calificaciones". Errores: `400`, `401` y `404`.

#### Decisión

| Tema | Elegido | Alternativas consideradas |
|---|---|---|
| Quién lo ve | Cualquiera con sesión (perfil público) | Solo el propio usuario; una preferencia de privacidad |
| Orden | Último cambio de puntaje (`updated_at`): cambiar el puntaje sube la calificación | Primera vez (`created_at`), como en PROF-01 |
| Repetir el mismo voto | Ya no cambia `updated_at`: el trigger solo salta si cambia `score` | Dejarlo (un clic repetido la subía al principio) |
| Filtro y total | `target_type` opcional y `total`, igual que PROF-01 | Solo lo pedido |
| Enlace a la reseña | `review_id` (o `null`) en cada calificación | Que el frontend lo cruce con `/users/{id}/reviews` |

Además:

- **Índice nuevo:** `(user_id, updated_at DESC, id DESC)`.
- **Efecto en PREF-02:** repetir un voto ya no cuenta como actividad nueva para "Hecho para tus oídos" ni para las sugerencias.

#### Contrato de la API

Formato completo en el README (endpoint 25.2).

`GET /api/v1/users/{id}/ratings?target_type=&limit=&cursor=`

```json
{
  "user_id": "…",
  "target_type": null,
  "limit": 20,
  "total": 3,
  "next_cursor": null,
  "ratings": [
    { "id": "…", "score": 3.5, "created_at": "…", "updated_at": "…", "review_id": "…",
      "target": { "type": "album", "id": "…", "summary": { "…": "…" } } }
  ]
}
```

| Caso | Respuesta |
|---|---|
| Usuario existente | `200` (lista vacía si no calificó nada) |
| `limit`, `cursor` (incluido uno de otro listado o filtro), `target_type` o `{id}` inválidos | `400` |
| Sin token | `401` |
| El usuario no existe | `404` |

`POST /ratings`: repetir el mismo puntaje responde `200` como antes, pero ya no cambia `updated_at`.

#### Impacto en el frontend

1. "Historial de Calificaciones" pide `/users/{id}/ratings` con el id del perfil abierto y pagina con `next_cursor`. Puede mostrar `updated_at` como "calificado el…".
2. Si `review_id` no es `null`, la tarjeta puede enlazar a la reseña.
3. Opcional: sub-pestañas con `target_type`, como en "Mis Reseñas".
4. Si un puntaje cambia mientras se pagina, esa calificación no aparece en las páginas siguientes hasta recargar.

#### Pendiente / fuera de alcance

- Las calificaciones sin reseña ahora son públicas en el perfil. Conviene mencionarlo en la Política de Privacidad.
- No hay historial de puntajes anteriores: se muestra solo el puntaje vigente.

#### Verificación

- `go test ./...`: `TestUserRatings`, `TestUserRatingsHTTP` y la ruta en `TestRutasSocialesRequierenBearer`.
- `make test-db`: `TestUserRatingsContraPostgres` (orden, mismo voto, cambio de puntaje, cursor, filtros, totales, `review_id`). `EXPLAIN` usa `idx_ratings_user_updated`. Migración probada en ambos sentidos.
- Prueba manual contra el servidor local con un usuario temporal (borrado al terminar):
  1. Tres votos salieron en orden inverso, con `review_id` solo en el álbum reseñado y `summary` en todos.
  2. Repetir el mismo puntaje no movió la calificación; cambiarlo la subió.
  3. Filtro `album` → `total: 1`; inexistente → `404`; sin token → `401`.

---

### PROF-03 · Estadísticas de calificaciones del perfil

- **Estado:** Resuelta · **Fecha:** 2026-12-12
- **Responsable:** Backend

#### Qué se pidió

`GET /users/{id}` ya traía `reviews_count`, `followers_count` y `following_count`. Faltaban los datos de calificaciones para ProfileStats y "Una vida en canciones": añadir `ratings_count`, `average_score | null` y `five_star_count`.

#### Decisión

| Tema | Elegido | Alternativas consideradas |
|---|---|---|
| Qué votos cuentan | Totales de canciones, álbumes y artistas, más un desglose `ratings_by_type` | Todos sin desglose; solo canciones |
| Forma del desglose | Objeto con las tres claves siempre (`song`, `album`, `artist`), un tipo sin votos con 0 y `null` | Array solo con los tipos votados |
| Redondeo de `average_score` | 2 decimales, la mitad hacia arriba, con aritmética entera (como `rating.average` del catálogo) | 1 decimal; sin redondear |
| Cálculo | Contadores en la tabla `user_rating_stats`, mantenidos por un trigger sobre `ratings` | Agregado al vuelo en cada vista; columnas en `users` |
| `five_star_count` | Solo `score = 5.0` | `score ≥ 4.5` |
| Desincronización | Nada; un test de Postgres compara los contadores con un agregado real | Job de reconciliación periódica |

Además:

- **Tabla:** `user_rating_stats (user_id, target_type)` con `ratings_count`, `score_halves` (suma de score×2) y `five_star_count`. La migración la rellena con los votos existentes.
- **Trigger:** al sumar hace upsert; al restar solo `UPDATE`, para que la cascada de USER-05 no intente crear filas de un usuario que se está borrando.

#### Contrato de la API

Formato completo en el README (sección de seguidores, `GET /users/{id}`). Campos nuevos:

```json
{
  "ratings_count": 4,
  "average_score": 4.13,
  "five_star_count": 2,
  "ratings_by_type": {
    "song":   { "ratings_count": 3, "average_score": 3.83, "five_star_count": 1 },
    "album":  { "ratings_count": 1, "average_score": 5,    "five_star_count": 1 },
    "artist": { "ratings_count": 0, "average_score": null, "five_star_count": 0 }
  }
}
```

Los mismos campos llegan en las respuestas de `POST` y `DELETE /users/{id}/follow`, que devuelven el perfil. Los errores no cambian.

#### Impacto en el frontend

1. ProfileStats lee `ratings_count`, `average_score` (mostrar "—" si es `null`) y `five_star_count`.
2. "Una vida en canciones" puede usar `ratings_by_type.song` si solo quiere canciones.
3. `ratings_count` coincide con `total` de `GET /users/{id}/ratings` sin filtro, y cada tipo con el `total` filtrado.

#### Pendiente / fuera de alcance

- No hay reparto por media estrella en el perfil (como `distribution` del catálogo). Si un gráfico lo necesita, es otra solicitud.

#### Verificación

- `go test ./...`: `TestProfileRatingStats` (totales, desglose, redondeo, `null` en un tipo sin votos, forma del JSON) y `TestProfileSinCalificaciones`.
- `make test-db`: `TestUserRatingStatsContraPostgres` compara los contadores con un agregado real tras insertar, repetir el puntaje, cambiarlo, borrar un voto y eliminar al usuario. La migración probada en ambos sentidos, con el relleno cuadrando con `ratings`.
- Prueba manual contra el servidor local con un usuario temporal (borrado al terminar con `DELETE /users/me`):
  1. Sin votos: 0, `null` y 0 en los totales y en los tres tipos.
  2. Canción 5, canción 2,5 y álbum 4 → `3`, `3.83`, `1`; canciones `2`, `3.75`, `1`.
  3. Repetir el 5 no cambió nada; cambiarlo a 3 → `3.17` y `0` de 5 estrellas.
  4. Al borrar la cuenta, sus filas desaparecieron y los contadores del resto siguieron cuadrando.

---

### SPOT-01 · Enlazar la cuenta de Spotify del usuario

- **Estado:** Resuelta · **Fecha:** 2026-12-09
- **Responsable:** Backend

#### Qué se pidió

El `MiniPlayer` (Figma `14296:15070` móvil, `14296:14858` escritorio) usa el Web Playback SDK, que necesita un token **del usuario** con Premium (scope `streaming`). El backend solo tenía credenciales de la app (Client Credentials). Se pidió:

- `GET /api/v1/spotify/link` → `{ authorize_url }`;
- `GET /api/v1/spotify/callback` que guarde los tokens cifrados y redirija a `{FRONTEND_URL}/configuracion`;
- `GET /api/v1/spotify/token` → `{ access_token, expires_in }` (404 si no está vinculado);
- `DELETE /api/v1/spotify/link`;
- opcionalmente, `spotify` en `GET /auth/me`.

La alternativa era PKCE en el navegador con los tokens en `localStorage`.

#### Decisión

Decisiones tomadas el 2026-12-08 y el 2026-12-09:

| Tema | Decisión |
| --- | --- |
| Dónde | **En el backend**, no en el navegador: el enlace sirve en cualquier dispositivo y el `refresh_token` nunca llega al navegador |
| Flujo | Authorization Code **con PKCE** y el secreto de la app; `show_dialog=true` para poder elegir otra cuenta al volver a vincular |
| App de Spotify | Una aparte de la de búsqueda (`SPOTIFY_LINK_*` en `.env`) |
| Scopes | `streaming user-read-private user-modify-playback-state user-read-playback-state`. Añadir uno más adelante obliga a vincular de nuevo (SPOT-02 añadió `user-read-email`) |
| Cifrado | AES-256-GCM con clave dedicada y rotable (`SPOTIFY_TOKEN_KEYS`); se cifran el access y el refresh token |
| Cuenta por usuario | Una cuenta de Spotify solo puede estar vinculada a un usuario de Junkbox |
| Volver a vincular | Permitido: reemplaza la vinculación anterior |
| Cuentas Free | Se vinculan. El backend no sabe si la cuenta es Premium (ver "`product`" más abajo): lo detecta el SDK |
| Renovación | En el servidor, cuando quedan menos de 5 minutos; también actualiza `display_name` |
| Acceso revocado desde Spotify | Se borra la vinculación y `/token` responde 404 |
| Spotify caído | 503 con `Retry-After` |
| Límites | 5 URLs de vinculación pendientes por usuario; 30 peticiones de token por minuto |
| Desvincular | 204 siempre; cerrar sesión o cambiar la contraseña **no** desvincula |
| Perfil | `spotify: { display_name } \| null` en `/auth/me`, registro, login y `PATCH /users/me`, sin `linked` (redundante) ni `product` |
| `product` | **No se expone** (decidido el 2026-12-09, tras la prueba manual): con la app en Development Mode Spotify no lo devuelve y siempre sería `null`. Se sigue guardando por si algún día llega; volver a exponerlo sería un campo nuevo, sin romper nada |
| Sin configurar | Las rutas responden 503 |

#### Contrato de la API

Formato completo en el README (endpoints 36 a 39 y el endpoint 5).

| Endpoint | Respuesta |
| --- | --- |
| `GET /api/v1/spotify/link` (Bearer) | `200 { "authorize_url": "https://accounts.spotify.com/authorize?…" }` |
| `GET /api/v1/spotify/callback` (sin Bearer, lo abre Spotify) | `302` a `{FRONTEND_URL}/configuracion?spotify=linked` o `?spotify=error&reason=…` |
| `GET /api/v1/spotify/token` (Bearer) | `200 { "access_token": "…", "expires_in": 3412 }` · `404` no vinculado · `429` · `503` |
| `DELETE /api/v1/spotify/link` (Bearer) | `204` |

`reason` del callback:

| `reason` | Qué pasó | Mensaje sugerido |
| --- | --- | --- |
| `denied` | El usuario canceló en Spotify | "No se vinculó tu cuenta" |
| `expired` | El enlace venció (10 min) o ya se usó | "El enlace venció; inténtalo de nuevo" |
| `already_linked` | Esa cuenta de Spotify ya está en otro usuario de Junkbox | "Esa cuenta de Spotify ya está vinculada a otro usuario" |
| `not_allowed` | La app de Spotify está en Development Mode y la cuenta no está autorizada | "Tu cuenta de Spotify aún no tiene acceso" |
| `failed` | Cualquier otro error | "No se pudo vincular; inténtalo más tarde" |

`not_allowed` no estaba en la lista acordada: se añadió porque en Development Mode es el fallo más probable y el frontend no podría explicarlo con `failed`.

#### Qué tiene que hacer el frontend

1. **Vincular:** `GET /spotify/link` con Bearer y navegar a `authorize_url` (`window.location.assign`, no `fetch`).
2. **Volver a Configuración:** leer `?spotify=` y `?reason=`, mostrar el mensaje y limpiar la URL. Después, refrescar `/auth/me`.
3. **Mostrar el estado** con `user.spotify` (`null` = no vinculado). El backend no dice si la cuenta es Premium: con una cuenta vinculada, iniciar el SDK siempre. Si emite `account_error`, mostrar "El reproductor necesita Spotify Premium".
4. **SDK:** en `getOAuthToken(cb)`, llamar a `GET /spotify/token` y pasar `access_token`. No guardar el token: pedirlo cuando el SDK lo pida.
   - `404` → tratar como no vinculado (también ocurre si el usuario quitó el acceso desde Spotify).
   - `503` o `429` → reintentar tras `Retry-After`.
5. **Desvincular:** `DELETE /spotify/link` y refrescar `/auth/me`. Opcionalmente enlazar a spotify.com/account/apps para retirar el permiso del todo.

Solo cambia `features/spotify/`, como preveía la solicitud.

#### Pendiente / fuera de alcance

- **Sin `product`.** `GET /v1/me` de una app en Development Mode solo devuelve `account_id`, `display_name`, `external_urls`, `href`, `id`, `images`, `type` y `uri`: no trae `product` (ni `country` ni `email`), aunque se pida `user-read-private`. Por eso se quitó del perfil. Se descartaron deducirlo con un endpoint de reproducción que responda `403 Premium required` (truco no documentado, con efectos en la reproducción) y que el frontend informe al backend el resultado del SDK (el backend no lo necesita).
- Development Mode limita cuántas cuentas pueden vincularse (cada una se añade a mano en *User Management*). Para abrirlo a todos los usuarios hay que pedir la extensión de cuota a Spotify.
- No se probó contra Spotify real que, al quitar el acceso desde spotify.com/account/apps, la renovación responda `invalid_grant`; está cubierto por pruebas con un Spotify simulado.

#### Verificación

- `go test -race ./...` y `make test-db`; migración probada en ambos sentidos (detalle en `implementacion.md` §18).
- Prueba manual el 2026-12-09 con una cuenta Premium real y la app aparte en Development Mode, con un usuario temporal (borrado al terminar):
  - `GET /spotify/link` → autorizar en Spotify → redirección a `/configuracion?spotify=linked`;
  - `/auth/me` → `spotify: { display_name: "…", product: null }` (después se quitó `product`, ver arriba);
  - `GET /spotify/token` → `200` con `Cache-Control: no-store` y `expires_in` ≈ 3580; Spotify acepta ese token en `/v1/me` y en `/v1/me/player/devices`;
  - en la base, el access y el refresh token están cifrados (`v1:…`, sin el texto en claro);
  - con el token a 2 minutos de vencer, 5 peticiones simultáneas devolvieron el mismo token nuevo (`expires_in` 3600), que Spotify acepta: la renovación con PKCE y secreto funciona;
  - `DELETE /spotify/link` → `204` dos veces; después `/token` → `404` y `/auth/me` → `spotify: null`.

---

### CAT-01 · Sincronizar la discografía de un artista desde Spotify

- **Estado:** Resuelta · **Fecha:** 2026-12-10
- **Responsable:** Backend

#### Qué se pidió

La única forma de traer datos de Spotify era `/music/search`, que solo consulta Spotify sin buenos resultados locales. En la prueba del 2026-11-06, los álbumes de artistas con canciones del CSV de títulos parecidos quedaban incompletos (Will Of The People 0 de 10, After Hours 2 de 14, los sencillos de Knights of Cydonia y Blinding Lights 0), y Muse y The Weeknd no tenían foto. Se pidió `POST /api/v1/music/artists/{id}/sync` (o hacerlo al abrir el detalle) para importar el artista con su foto, todos sus álbumes y sencillos y todas sus canciones enlazadas a su álbum. Si una canción ya existía (mismo `track_id`), debía quedar enlazada. Respuesta `200 { artist, albums }` o `202`; errores `404` y `502`.

#### Decisión

Antes de implementar se midió qué faltaba, porque SEARCH-02 y HOME-02 (posteriores a la prueba) ya cubrían la foto, los álbumes y las pistas bajo demanda. Faltaban dos cosas:

- **Los artistas del CSV sin `spotify_id`** (Muse) nunca recibían foto ni discografía: solo se identificaban cuando una de sus canciones se enlazaba al mostrarse.
- **La discografía completa:** SEARCH-02 tiene un tope de 50 lanzamientos y completa las pistas álbum por álbum.

Decisiones tomadas el 2026-12-09:

| Tema | Decisión |
| --- | --- |
| Identificar artistas del CSV | **Automático** al abrir el artista (detalle, `/albums`, `/tracks`, `/sync`): `GET /v1/tracks/{track_id}` de hasta 3 de sus canciones más populares; se toma el artista principal de la primera cuyo nombre coincida sin distinguir mayúsculas ni tildes. Sin coincidencia, no se reintenta en 7 días; ante un error de Spotify, backoff como con la foto |
| Qué se importa | **Todos** los álbumes y sencillos, paginando sin tope; sin recopilaciones ni apariciones (`appears_on`) |
| Pistas | De **todos** los lanzamientos, salvo los que ya las tienen completas |
| Disparo | **Las dos vías:** `POST /sync` y automático al abrir el detalle |
| Ejecución | En **segundo plano** (`202`), con la cola en una tabla (`catalog_sync_jobs`) que sobrevive a reinicios |
| Frescura | Una sincronización exitosa vale **7 días**, el mismo plazo que SEARCH-02 |
| Progreso | Campo `discography: { status, synced_at }` en el detalle del artista |
| Canciones del CSV fuera de los álbumes | **Bajo demanda**, como hasta ahora (no se enlazan una por una en la sincronización) |
| Duplicados CSV/Spotify con distinto `track_id` | **Fuera de alcance** (sin ISRC en el CSV no hay clave fiable) |
| Respuesta | `202 { status }` en lugar de `200 { artist, albums }` (con 60+ lanzamientos y sus pistas, la respuesta sería enorme y tardaría) |
| Artista no identificable | `409` |
| Embeddings | Las canciones nuevas **no** se encolan en FreqBlog (1.000 al mes en el plan gratuito); pasan a pendientes al abrirlas o calificarlas |

Límites (Spotify limita por app en una ventana móvil de 30 s, sin cifra publicada, y la sincronización usa la misma app que la búsqueda):

| Límite | Valor |
| --- | --- |
| Ritmo del worker | Una sincronización a la vez, con 500 ms entre llamadas |
| 429 de Spotify | Espera el `Retry-After` y sigue; si pasa de 10 min, la sincronización falla y el worker se pausa hasta entonces |
| Por usuario | 20 `POST /sync` en 24 h → `429` |
| Cola | 100 activas → `503`; el disparo automático solo encola con menos de 20 |
| Tras un fallo | El automático espera 1 hora; el manual no |

#### Contrato de la API

Formato completo en el README (endpoints 13 y 13.3).

`POST /api/v1/music/artists/{id}/sync` (Bearer) → `202 { "status": "queued" | "syncing" | "fresh" }`

| Caso | Respuesta |
| --- | --- |
| Encolada (o ya en cola) | `202 { "status": "queued" }` |
| En curso | `202 { "status": "syncing" }` |
| Sincronizada hace menos de 7 días | `202 { "status": "fresh" }` |
| Artista inexistente | `404` |
| Artista del CSV no identificable en Spotify | `409` |
| Más de 20 en 24 h | `429` con `Retry-After` |
| Spotify sin configurar o cola llena | `503` (con `Retry-After` si es la cola) |

`GET /api/v1/music/artists/{id}` añade:

```json
"discography": { "status": "idle" | "syncing" | "done" | "failed", "synced_at": "…" | null }
```

#### Qué tiene que hacer el frontend

1. **Quitar la cascada de §7.3** (búsquedas por álbum). Ya sobraba con SEARCH-02 y ahora la discografía completa llega sola.
2. En la ficha de artista, leer `discography.status`. Con `syncing`, mostrar la discografía que ya hay y volver a pedir `/albums` (y `/tracks`) cuando el estado pase a `done`, consultando el detalle cada 5–10 s mientras dure. Un artista grande tarda unos 30 s.
3. Si hace falta un botón "Actualizar discografía", llamar a `POST /sync`. Con `fresh` no hay nada que hacer; con `409`, el artista no está en Spotify.
4. Las canciones nuevas no tienen embedding hasta que alguien las abre o las califica, así que aún no aparecen en las recomendaciones.

#### Pendiente / fuera de alcance

- **Duplicados:** una canción del CSV cuya versión de Spotify tiene otro `track_id` (de un sencillo o de una reedición) aparece dos veces, sin enlazar. Fusionarlas obligaría a mover calificaciones y reseñas, y un falso positivo mezclaría versiones distintas.
- **Canciones del CSV fuera de los álbumes sincronizados** (23 de Muse y 21 de The Weeknd tras la prueba): se enlazan una por una al mostrarse, como hasta ahora.
- Spotify omite algunos lanzamientos en sus páginas: The Weeknd tiene `total: 81`, pero solo llegan unos 61. A eso se suman las colaboraciones cuyo artista principal es otro, que quedan asociadas a ese otro artista (como en SEARCH-02).
- Un artista del CSV cuyo `spotify_id` ya pertenece a otro artista del catálogo (un homónimo con otra grafía) no se fusiona: queda sin identificar.

#### Verificación

- `go test -race ./...` y `make test-db`; migración `20261210000021_catalog_sync.sql` probada en ambos sentidos (detalle en `implementacion.md` §19).
- Prueba manual el 2026-12-10 contra Spotify real (Development Mode), con un usuario temporal borrado al terminar:
  - **Muse** (del CSV, sin `spotify_id` ni foto): al abrir el detalle quedó identificado (`12Chz98pHFMPJEknJQMWvI`), con foto, y con la sincronización automática encolada (`discography.status: "syncing"`).
  - La primera ejecución destapó el error de paginación de SEARCH-02: Muse salía con 14 lanzamientos, sin sencillos. Una vez corregido, `POST /sync` para Muse y para The Weeknd → `202 queued`. Repetirlo con la sincronización en cola devolvió `queued` sin duplicarla; después de terminar, `fresh`.
  - Ambas terminaron en unos 26 s, sin ningún 429:
    - **Muse:** 57 lanzamientos (43 sencillos), todos completos; 352 canciones, 23 sin álbum.
    - **The Weeknd:** 61 lanzamientos; 400 canciones, 21 sin álbum.
  - Los casos de la solicitud: Will Of The People 10 de 10, After Hours 14 de 14, Starboy 18 de 18, Hurry Up Tomorrow 22 de 22, y los sencillos Knights of Cydonia 5 de 5 y Blinding Lights 4 de 4.
  - Las canciones pendientes de embedding siguieron en 226 (las 374 nuevas quedaron diferidas). Abrir una diferida la pasó a pendiente.
  - `/artists/{Muse}/albums?limit=50` → 50.

---

### RATE-01 · Reparto de votos por estrellas

- **Estado:** Resuelta · **Fecha:** 2026-12-10
- **Responsable:** Backend

#### Qué se pidió

"La comunidad opina" (Figma) muestra barras con el porcentaje de votos por estrella (5 ★ 72 %, 4 ★ 19 %…), pero `ratings` solo traía `count` y `average`. Se pidió `distribution: { "5": n, "4.5": n, …, "0.5": n }` (o agrupado por estrella entera) en el detalle de canción, álbum y artista. Mientras tanto, por decisión del propietario, el frontend no mostraba las barras.

#### Decisión

Decisiones tomadas el 2026-12-10:

| Tema | Decisión |
| --- | --- |
| Granularidad | **10 grupos de media estrella** (`"0.5"` … `"5"`), sin pérdida de información. **Cómo agruparlos para mostrarlos lo decide el frontend** (p. ej. en 5 barras de estrella entera, y a cuál va cada media) |
| Forma | Objeto con claves de texto, como en la solicitud; **siempre las 10 claves**, con `0` si no hay votos |
| Contenido | Solo conteos; los porcentajes los calcula el frontend |
| Dónde | **Solo en el detalle** de canción, álbum y artista. En listados (búsqueda, discografía, pistas del álbum, Inicio) se omite el campo; tampoco va en `target.summary` |
| Cálculo | En cada consulta del detalle, con un `GROUP BY score` sobre `ratings` que usa los índices parciales existentes. No hace falta migración ni tocar el trigger |
| Coherencia | `count` y `average` del detalle se calculan con los mismos votos que el reparto, así que siempre cuadran |
| Sin votos | Las 10 claves en `0` (`average` sigue en `null`) |
| Artistas | Solo los votos directos al artista, igual que `count` y `average` |

#### Contrato de la API

Formato completo en el README (endpoints 12, 13 y 14). En `GET /api/v1/music/tracks/{id}`, `/music/albums/{id}` y `/music/artists/{id}`:

```json
"ratings": {
  "count": 3,
  "average": 4.5,
  "distribution": { "0.5": 0, "1": 0, "1.5": 0, "2": 0, "2.5": 0, "3": 0, "3.5": 0, "4": 1, "4.5": 1, "5": 1 }
}
```

Es aditivo: `count` y `average` no cambian de forma. Los listados siguen con `{ count, average }`.

#### Qué tiene que hacer el frontend

1. **Volver a mostrar las barras** de "La comunidad opina" en las fichas de canción, álbum y artista, con `ratings.distribution`.
2. **Decidir cómo agrupar las medias estrellas** si se muestran 5 barras. Por ejemplo, 4.5 con 4 o con 5, y qué hacer con 0.5, que no tiene estrella entera. El backend no agrupa.
3. Calcular los porcentajes como `distribution[clave] / count`, y con `count: 0` mostrar las barras vacías (todas las claves vienen en `0`).
4. Tras votar, volver a pedir el detalle: `POST /ratings` no devuelve las estadísticas.

#### Pendiente / fuera de alcance

- El reparto en listados. Si algún día hace falta, conviene guardarlo calculado (una columna `INT[10]` mantenida por el trigger) en lugar de calcularlo por fila.

#### Verificación

- `go test -race ./...`:
  - `rating_distribution_test.go`: conteos y redondeo, incluido 4.625 → 4.63 como `round(numeric)`; forma del JSON y su omisión fuera del detalle; los tres detalles; ceros sin votos; listas y resúmenes sin consultar el reparto; errores.
  - Los dos casos previos del detalle se adaptaron a que `count` y `average` salen del reparto.
- `make test-db`: `TestRepartoDeVotosContraPostgres`, con el `MusicService` real. Tras votar, cambiar y borrar votos, `count` y `average` del detalle coinciden con los del trigger, y álbum y artista cuentan solo sus votos directos.
- Las tres consultas usan sus índices parciales (`EXPLAIN`).
- Prueba manual por la API, con tres usuarios temporales (borrados al terminar) sobre "Uprising" de Muse:
  - sin votos → las 10 claves en `0`;
  - votos 5, 4.5 y 0.5 → `count: 3`, `average: 3.33` y el reparto correspondiente;
  - cambiar el 0.5 por un 4 → `average: 4.5`;
  - la búsqueda sigue con `{ count, average }`;
  - al borrar los usuarios, la canción volvió a `count: 0`.

---

### REV-01 · Me gusta, comentarios, guardar y seguir en las reseñas

- **Estado:** Resuelta · **Fecha:** 2026-12-10
- **Responsable:** Backend y Producto

#### Qué se pidió

`ReviewCard` (Figma) tiene "128 Me gusta", "24 comentarios", guardar y "Seguir / Siguiendo", pero `likes_count` estaba reservado (siempre 0) y no había comentarios, guardados ni seguidores. Se pidió, como mínimo, `POST/DELETE /reviews/{id}/like` y `liked_by_me`. Mientras tanto, el frontend mostraba los contadores y botones deshabilitados.

#### Decisión

La solicitud es anterior al módulo social (HOME-04, 2026-11-16), que ya resolvió casi todo:

| Lo pedido | Dónde quedó |
| --- | --- |
| Me gusta (`POST/DELETE /reviews/{id}/like`), `likes_count`, `liked_by_me` | HOME-04, endpoint 26 |
| Comentarios y `comments_count` | HOME-04, endpoint 27 |
| Seguir / Siguiendo (`POST/DELETE /users/{id}/follow`) y `following_author` | HOME-04, endpoint 25 |
| **Guardar** | **Nuevo en REV-01** (antes `saved_by_me` siempre valía `false`) |

Decisiones sobre los guardados, tomadas el 2026-12-10:

| Tema | Decisión |
| --- | --- |
| Alcance | Marcar y quitar, y un listado de guardados |
| Esquema | Tabla `review_saves (review_id, user_id, created_at)`, en cascada con la reseña y con el usuario |
| Privacidad | El autor no se entera, nadie ve los guardados de otro y **no hay contador público** |
| Popularidad | Los guardados **sí** cuentan en "Para ti", con peso **1,5** (más que un Me gusta, menos que un comentario). Para eso hay un contador interno `saves_count` que no sale en la API |
| Endpoints | `POST/DELETE /reviews/{id}/save`, como el Me gusta |
| Propias | Se pueden guardar las reseñas propias |
| Listado | `GET /users/me/saved-reviews`, del guardado más reciente al más antiguo, con cursor; cada reseña con `saved_at`. Sin tope de guardados |
| `saved_by_me` | Real en todos los endpoints que devuelven reseñas |

Al implementarlo apareció un error que ya existía: el trigger de `reviews` cambiaba `updated_at` con **cualquier** `UPDATE`, así que cada Me gusta o comentario cambiaba la fecha de edición de la reseña, y un guardado habría delatado al que guarda. Ahora `updated_at` solo cambia al editar la reseña.

#### Contrato de la API

Formato completo en el README (endpoints 18, 24, 26.1 y 26.2).

| Endpoint | Respuesta |
| --- | --- |
| `POST /api/v1/reviews/{id}/save` | `200 { "review_id": "…", "saved": true }` (idempotente) |
| `DELETE /api/v1/reviews/{id}/save` | `200 { "review_id": "…", "saved": false }` (idempotente) |
| Reseña inexistente | `404` |
| `GET /api/v1/users/me/saved-reviews?limit=&cursor=` | `200 { "limit", "next_cursor", "reviews": [Review + "saved_at"] }` |

En toda reseña (18–21, 24 y el listado), `saved_by_me` es ahora real.

#### Qué tiene que hacer el frontend

1. **Habilitar los botones de `ReviewCard`:**
   - Me gusta con `liked_by_me` y `likes_count` (endpoint 26; la respuesta trae el contador actualizado).
   - Comentarios con `comments_count` y el endpoint 27.
   - "Seguir / Siguiendo" con `following_author` y `POST/DELETE /users/{id}/follow`. En las reseñas propias (`author.id` = el usuario) conviene ocultarlo, porque seguirse a uno mismo es `400`.
   - Guardar con `saved_by_me` y `POST/DELETE /reviews/{id}/save`.
2. **No mostrar contador de guardados:** no existe.
3. **Pantalla de guardados**, si el diseño la tiene: `GET /users/me/saved-reviews`, paginando con `next_cursor`.
4. `updated_at` ya no cambia con Me gusta ni comentarios. Si se usaba para "editada", ahora es fiable.

#### Pendiente / fuera de alcance

- Notificaciones (al autor por Me gusta o comentarios): no hay sistema de notificaciones.
- El cambio de peso en la popularidad no se aplica a los cursores de "Para ti" abiertos durante el despliegue: su página siguiente puede repetir o saltarse alguna reseña. Se arregla al recargar.

#### Verificación

- `go test -race ./...`:
  - `social_service_test.go`: guardar idempotente, sin contador en la respuesta, 404 y la carrera con el borrado.
  - `feed_service_test.go`: listado por fecha de guardado, cursor, `saved_at` y `saved_by_me`, validación de cursor y `limit`.
  - `router_test.go`: las tres rutas exigen Bearer.
- `make test-db`: `TestGuardadosContraPostgres`:
  - idempotencia y `saves_count`;
  - pesos 2/3/4 en `popularity_score`;
  - Me gusta, guardado y comentario no cambian `updated_at`; editar sí;
  - `saved_by_me` por usuario;
  - orden de "Para ti" (comentario > guardado > Me gusta);
  - listado con cursor y por usuario;
  - quitar, y cascada al borrar la reseña o el usuario.
- Migración `20261210000022_review_saves.sql` probada en ambos sentidos.
- Prueba manual por la API con dos usuarios temporales (borrados al terminar):
  - el lector dio Me gusta, comentó, siguió al autor y guardó (dos veces) su reseña;
  - la tarjeta del lector quedó con los cuatro estados en `true` y los contadores en 1; la del autor, con todo en `false` y sin contador de guardados;
  - `updated_at` no cambió;
  - el lector tiene 1 guardado (con `saved_at` y `target.summary`) y el autor 0; "Siguiendo" refleja `saved_by_me`;
  - quitar (dos veces) → `200`; guardar una reseña inexistente → `404`.

---

### REV-02 · Consultar mi reseña de un objetivo

- **Estado:** Resuelta · **Fecha:** 2026-12-10
- **Responsable:** Backend

#### Qué se pidió

Para editar la reseña propia (o tras un `409` al publicar) el frontend necesita su `id`, pero solo existía `GET /reviews?target…`, paginado de 50 en 50. Se pidió `GET /api/v1/reviews/my?target_type=&target_id=` → `200 Review` o `404`, igual que `/ratings/my`. Mientras tanto, el frontend recorría todas las páginas de `GET /reviews` buscando su `author.id`.

#### Decisión

Decisiones tomadas el 2026-12-10:

| Tema | Decisión |
| --- | --- |
| Ruta | `GET /reviews/my`, por simetría con `/ratings/my` |
| Respuesta | El mismo objeto que `GET /reviews/{id}` (con `target.summary`, `rating_score`, contadores, `liked_by_me` y `saved_by_me`) |
| Dos `404` | El mismo código, con mensajes distintos: "no has publicado una reseña de este objetivo" (el objetivo existe) o "no encontrado" (el objetivo no existe) |
| `409` al publicar | Ahora trae `review_id`, el `id` de la reseña que ya existe. Es aditivo: `error` no cambia |

#### Contrato de la API

Formato completo en el README (endpoints 18 y 20.1).

| Caso | Respuesta |
| --- | --- |
| `GET /api/v1/reviews/my?target_type=&target_id=` con reseña | `200 Review` |
| Sin reseña propia del objetivo | `404 { "error": "no has publicado una reseña de este objetivo" }` |
| Objetivo inexistente | `404 { "error": "no encontrado" }` |
| `target_type` o `target_id` inválidos | `400` |
| `POST /api/v1/reviews` repetida | `409 { "error": "…edítala con PUT", "review_id": "…" }` |

#### Qué tiene que hacer el frontend

1. **Quitar la alternativa de §8** (recorrer `GET /reviews` buscando `author.id`).
2. Para editar la reseña propia, pedir `GET /reviews/my?target_type=&target_id=`. Un `404` significa que no hay reseña: el frontend solo debe mirar el código, los mensajes son orientativos.
3. Tras un `409` al publicar, usar `review_id` de la respuesta para ir al `PUT /reviews/{id}`, sin otra llamada.

#### Verificación

- `go test -race ./...`:
  - `review_service_test.go`: encontrada, sin reseña propia aunque otro usuario sí la tenga, otro objetivo, objetivo inexistente, tipo inválido, y el `409` con y sin `id` recuperable.
  - `handlers_reviews_mine_test.go`: Bearer, `/reviews/my` no cae en `/reviews/{id}`, los dos mensajes del `404`, el `400` y el cuerpo del `409`.
- `make test-db`: `TestMiResenaContraPostgres`, con los servicios reales: canción, álbum y artista; la reseña de otro usuario y la de otro objetivo no se confunden; el `409` lleva el `id` real. La consulta usa el índice por `user_id` (`EXPLAIN`).
- Prueba manual por la API, con un usuario temporal (borrado al terminar):
  - sin reseña → `404` con su mensaje;
  - publicar y consultar → misma reseña, con `target.summary`;
  - publicar otra vez → `409` con el `review_id` correcto;
  - objetivo inexistente → `404 "no encontrado"`; tipo inválido o sin `target_id` → `400`;
  - `GET /reviews/{id}` sigue igual.

---

### ART-01 · Ubicación y oyentes del artista

- **Estado:** Resuelta (sin ubicación ni oyentes; con contadores del catálogo) · **Fecha:** 2026-12-10
- **Responsable:** Backend y Producto

#### Qué se pidió

La ficha de artista (Figma) muestra "Rap español · Valencia" y "Artista en Spotify · 428 mil oyentes al mes", pero el artista solo traía `genres` y `popularity` (`null` en los del CSV). Se pidió decidir si se muestran y, si se quería la ubicación, añadir `location: string | null`. Mientras tanto, el frontend mostraba los géneros, "Artista en Spotify" y el número de lanzamientos y canciones en Junkbox.

#### Decisión

Decisiones tomadas el 2026-12-10:

| Tema | Decisión |
| --- | --- |
| Oyentes mensuales | **No se muestran.** La API de Spotify no los da (ni en Development Mode ni con la cuota ampliada). Sacarlos de la web de Spotify iría contra sus términos |
| Ubicación | **No se muestra.** Spotify no la da. Se valoraron MusicBrainz (por el enlace de Spotify del artista) y Wikidata, pero se descartaron por ahora: dependencia externa, nombres en inglés o en el idioma local y cobertura desconocida en artistas pequeños |
| Lo que se muestra | Lo que el frontend ya mostraba: géneros, "Artista en Spotify" y los contadores de Junkbox |
| Contadores | **Nuevos en la API:** `releases_count` y `tracks_count` en el detalle del artista, contados en la base. Antes el frontend los contaba con listados de tope 50 y salían mal en artistas grandes: tras CAT-01, The Weeknd tiene 61 lanzamientos y 400 canciones |

#### Contrato de la API

Formato completo en el README (endpoint 13). `GET /api/v1/music/artists/{id}` añade:

```json
"releases_count": 61,
"tracks_count": 400
```

- Son los lanzamientos (álbumes y sencillos) y las canciones del artista **en el catálogo de Junkbox**: los mismos conjuntos que `/artists/{id}/albums` y `/tracks`, sin el tope de 50.
- Crecen al sincronizar la discografía (CAT-01). Con `discography.status: "syncing"`, conviene volver a pedir el detalle cuando pase a `done`.
- Solo van en el detalle: la búsqueda y `target.summary` no los traen.

#### Qué tiene que hacer el frontend

1. Mantener la ficha sin ubicación ni oyentes (eliminar "· Valencia" y "428 mil oyentes al mes" del diseño, o dejarlos ocultos).
2. Leer el número de lanzamientos y de canciones de `releases_count` y `tracks_count` del detalle, en lugar de contarlos con los listados.

#### Pendiente / fuera de alcance

- Si Producto quiere la ubicación más adelante: MusicBrainz por el enlace de Spotify, en segundo plano dentro de la sincronización de la discografía (su límite es de 1 petición por segundo) y con un User-Agent con contacto del proyecto. Conviene medir antes su cobertura con una muestra del catálogo.

#### Verificación

- `go test -race ./...`: `TestGetArtistTraeContadoresDelCatalogo`: los contadores en el detalle y en el JSON; sin consulta ni campos en la búsqueda y en el resumen de reseñas; error propagado.
- `make test-db`: `TestContadoresDelArtistaContraPostgres`: 55 lanzamientos y 55 canciones (más que el tope de 50 del listado), sin contar la canción de un artista invitado en un lanzamiento suyo.
- `EXPLAIN ANALYZE` con The Weeknd: usa `idx_albums_artist_id` e `idx_song_metadata_artist_id` y tarda unos 1,7 ms.
- Prueba manual por la API (usuario temporal borrado al terminar):
  - The Weeknd: 61 lanzamientos y 400 canciones (≈ 32 ms);
  - Muse: 57 y 352;
  - Hoke: 15 y 21;
  - la búsqueda no trae los contadores.

---

### LANDING-01 · Portadas públicas para la landing

- **Estado:** No necesaria (cerrada) · **Fecha:** 2026-12-10
- **Responsable:** Backend

#### Qué se pidió

El fondo de la landing muestra unas 40 carátulas, pero quien la ve no tiene sesión y todos los endpoints del catálogo exigen Bearer. Se pidió `GET /api/v1/public/covers?limit=40`, sin autenticación y cacheable, que devolviera álbumes con imagen variados (por popularidad o al azar): `200 { "covers": [ { "title", "artist_name", "image_url" } ] }`, con `400` si `limit` estaba fuera de rango. Mientras tanto, el frontend usaba una lista fija de 40 carátulas de la base, recopiladas el 2026-11-11, en `FrontEnd/src/features/landing/data/landingCovers.ts`.

#### Decisión

No se implementa. Por decisión del propietario (2026-12-10), **la lista de álbumes de la landing es fija siempre**: la lista estática del frontend deja de ser una alternativa provisional y pasa a ser la solución definitiva.

Con eso, además, no hay ningún endpoint del catálogo sin autenticación. Todos siguen exigiendo Bearer.

#### Qué tiene que hacer el frontend

1. Mantener `landingCovers.ts` como fuente de las carátulas y quitar cualquier referencia a la alternativa o a `GET /public/covers`.
2. Si se quiere cambiar alguna carátula, se edita esa lista a mano.

#### Verificación

- Sin cambios de código.

---

### PLAY-01 · Vista previa de 30 s

- **Estado:** Resuelta · **Fecha:** 2026-12-12
- **Responsable:** Backend

#### Qué se pidió

Quien no vincula Spotify o no tiene Premium no podía escuchar nada. El propietario decidió dar 30 s de cada canción, con el aviso "Requieres vincular tu cuenta para escuchar la canción completa". Se pidió `preview_url: string | null` en `TrackSummary` (búsqueda, discografía, pistas de un álbum, `/home` y `target.summary`) y en `TrackDetail`, con la API pública de Deezer por ISRC como fuente (`GET https://api.deezer.com/track/isrc:{isrc}`, campo `preview`). Los enlaces de Deezer caducan.

Revierte HOME-06, que había descartado el campo.

#### Decisión

| Tema | Elegido | Alternativas consideradas |
|---|---|---|
| Qué URL va en `preview_url` | Enlace estable del backend, `/api/v1/music/tracks/{id}/preview`, que redirige (302) al MP3 de Deezer | Enlace directo de Deezer (caduca en ~15 min, y el frontend puede guardar `/home` más tiempo); híbrido |
| Cuándo se consulta Deezer | Solo al reproducir. Los listados devuelven el enlace si la canción tiene ISRC y no está marcada como "no encontrada" (optimista) | Verificar en los listados con el presupuesto de las imágenes; verificar después con un worker |
| Qué se guarda | `deezer_id`, el enlace firmado y su caducidad (leída de la firma) en `song_metadata`; se renueva al caducar | Solo `deezer_id` (una llamada por lectura); caché en memoria |
| "No encontrada" | Definitivo: `preview_status = not_found` y `preview_url: null` desde entonces | Reintentar cada 30 días; tope de intentos |
| Error de red, 5xx o cuota de Deezer | No se guarda nada; responde 503 y el siguiente intento vuelve a consultar | Contar como intento fallido |
| Canciones sin ISRC | Nada nuevo: el enlace con Spotify que ya hacen la búsqueda, el detalle y `/home` guarda el ISRC, y desde ahí sale el enlace | Buscar en Deezer por artista y título (puede elegir otra versión); dejarlas en `null` |
| Autenticación de la ruta | Pública (`<audio src>` no envía `Authorization`), con límite por IP | Token firmado en la URL (volvería a caducar); cookie de sesión |
| Respuestas de error | `404` sin vista previa, `503` con `Retry-After` si Deezer falla, JSON estándar | `404` para todo |
| Identificador y caché HTTP | Id local o de Spotify; el 302 lleva `Cache-Control: no-store` | Caché hasta la caducidad de la firma |
| Límite por IP | 60 por minuto por defecto (`PREVIEW_IP_LIMIT`), en memoria | Solo el limitador global hacia Deezer |
| Configuración | Activo por defecto (`DEEZER_ENABLED`, `DEEZER_API_URL`) y limitador saliente de 40 peticiones cada 5 s (Deezer admite 50) | Desactivado salvo que se defina la URL |

Además:

- **El aviso lo pone el frontend.** El backend no sabe si el usuario reproduce con Spotify; `preview_url` sale igual para todos.
- **Coincidencias simultáneas:** varias reproducciones de la misma canción comparten una sola consulta a Deezer (`singleflight`), que no se cancela si el primero en pedirla se va.
- **Renovación:** un enlace guardado que caduca en menos de 2 minutos se renueva, por `deezer_id` y, si Deezer ya no tiene ese id, por ISRC.

#### Contrato de la API

Todas las canciones (búsqueda, `GET /music/artists/{id}/tracks`, pistas de `GET /music/albums/{id}`, `/home`, `target.summary` y `GET /music/tracks/{id}`) traen el campo nuevo, siempre presente:

```json
{
  "id": 612504,
  "track_name": "Flowers",
  "…": "…",
  "preview_url": "https://junkbox-api.onrender.com/api/v1/music/tracks/612504/preview"
}
```

`GET|HEAD /api/v1/music/tracks/{id}/preview` (sin token; id local o de Spotify):

| Caso | Respuesta |
|---|---|
| Hay vista previa | `302` a `https://cdnt-preview.dzcdn.net/….mp3?hdnea=exp=…`, `Cache-Control: no-store` |
| Sin ISRC o Deezer no la tiene | `404 "esta canción no tiene vista previa"` |
| La canción no existe | `404 "no encontrado"` |
| id inválido | `400` |
| Deezer no responde | `503` con `Retry-After` |
| Más de `PREVIEW_IP_LIMIT` por minuto desde la misma IP | `429` con `Retry-After` |

Formato completo en el README (endpoint 42).

#### Impacto en el frontend

1. Cuando no hay Spotify (sin vincular o sin Premium) y `preview_url` no es `null`, reproducir `preview_url` en un `<audio>` y mostrar "Requieres vincular tu cuenta para escuchar la canción completa".
2. Con `preview_url: null`, ocultar o deshabilitar la reproducción.
3. Si Deezer no tiene la canción, el primer intento recibe `404` y el `<audio>` dispara `error`: mostrar "no disponible". Desde ese momento la canción sale con `preview_url: null`.
4. Para distinguir `404` de `503` antes de reproducir: `fetch(preview_url, { method: "HEAD", redirect: "manual" })`; `opaqueredirect` = hay vista previa.
5. No guardar el destino del 302: caduca en unos 15 minutos. Usar siempre `preview_url`.

#### Pendiente / fuera de alcance

- **Cobertura:** hoy solo 321 de 1 160 440 canciones del catálogo tienen ISRC (las del CSV no lo traen). La cobertura crece a medida que las canciones se enlazan con Spotify al mostrarse. Si hace falta antes, se puede pensar en un relleno por lotes aparte, con cuidado de la cuota de Spotify.
- **Términos de Deezer:** la API pública no pide credenciales; conviene revisar sus condiciones de uso (atribución, uso comercial) antes de producción.
- `preview_url` necesita `PUBLIC_BASE_URL`; sin ella sale `null` (el servidor lo avisa al arrancar).

#### Verificación

- `go test ./...`:
  - **Cliente de Deezer:** enlace y caducidad leídos de la firma, `error.code 800` y `preview: ""` como "no encontrada", cuota (código 4), servicio ocupado (700) y HTTP 5xx como errores temporales con su `Retry-After`.
  - **Servicio:** primera consulta por ISRC, caché vigente sin llamar a Deezer, renovación por `deezer_id`, vuelta al ISRC si el id desapareció, "no encontrada" marcada, error temporal sin guardar nada, sin ISRC o ya marcada sin llamar a Deezer, enlace sin caducidad no queda vigente.
  - **`preview_url`:** en la búsqueda local, el respaldo de Spotify, la canción del CSV recién enlazada (en la misma respuesta), el detalle, `target.summary`, las pistas del álbum y `/home`; `null` sin `PUBLIC_BASE_URL`; `has_preview` no sale en el JSON.
  - **Endpoint:** 302 con `no-store` por GET y HEAD sin token, 404 (dos casos), 503 con `Retry-After`, 400, y límite por IP compartido entre GET y HEAD.
- `make test-db`: `TestTrackPreviewsContraPostgres` comprueba `has_preview` sin consultar, encontrada, no encontrada y sin ISRC, y que marcar "no encontrada" borra la caché. La migración, probada en ambos sentidos.
- Prueba manual con el servidor local y Deezer real: "Flowers" (612504) → `302` en 0,57 s; la segunda vez, desde la caché, en 0,02 s; el MP3 responde `200 audio/mpeg`; la fila quedó con `deezer_id` y unos 15 minutos de vigencia. Una canción sin ISRC → `404`; al pasar el límite por IP → `429` con `Retry-After`. La fila de prueba se dejó como estaba.

---

### REV-03 · Fragmento de la reseña

- **Estado:** Resuelta · **Fecha:** 2026-12-12
- **Responsable:** Backend

#### Qué se pidió

En Figma, Escribir Reseña tiene "Elige tus 30 segundos" (`AudioSnippetPicker`, nodo `14296:6217`) y la tarjeta tiene "Fragmento · 30 s" (`SnippetPlayer`, `14296:7133`). El autor elige el inicio y la duración, de 5 a 30 s. Se pidió `snippet_start_ms` y `snippet_duration_ms` opcionales en `POST /reviews` y `PUT /reviews/{id}`, y en `Review` (también en el feed), con `null` si no hay fragmento. Las reglas: solo con `target_type = song`; duración de 5000 a 30000; inicio ≥ 0; inicio + duración ≤ `duration_ms`; los dos juntos o ninguno; `400` con mensaje en español.

#### Decisión

| Tema | Elegido | Alternativas consideradas |
|---|---|---|
| Qué escucha quien no tiene Premium | El fragmento **solo suena con Premium** (Web Playback SDK). Sin Premium, `SnippetPlayer` muestra que hay que vincular la cuenta (o se oculta) | Sonar la vista previa de Deezer con un aviso; limitar el picker a los 30 s de Deezer |
| Quién puede elegir el fragmento | Cualquier autor; si el picker funciona sin audio para quien no tiene Premium lo decide el frontend | Solo con Spotify vinculado (el backend no sabe si la cuenta es Premium) |
| PUT sin los campos | Reemplaza: omitirlos quita el fragmento, igual que `title` | Omitir = conservar y `null` = quitar |
| Fragmento en álbum o artista | `400` | Ignorarlo sin error |
| Dónde se validan las reglas | En el servicio y, las fijas, también como `CHECK` en `reviews`. La regla contra `duration_ms` solo en el servicio, porque depende de otra tabla | Solo en el servicio |

Además:

- **Por qué no la vista previa:** la de PLAY-01 es un tramo fijo de 30 s que elige Deezer, y Deezer no dice en qué segundo empieza. No se puede recortar al fragmento del autor, y hacerla pasar por él sería engañoso. Por eso la dependencia con PLAY-01 queda solo en lo visual (el mismo aviso de vincular la cuenta).
- **Canción sin duración:** el fragmento se rechaza con `400`. Hoy todas las canciones del catálogo tienen `duration_ms`.
- **Precisión:** se aceptan milisegundos enteros. Un número con decimales es `400 "solicitud inválida"`.

#### Contrato de la API

`POST /api/v1/reviews` y `PUT /api/v1/reviews/{id}`, campos nuevos:

```json
{
  "target_type": "song",
  "target_id": "612504",
  "content": "…",
  "snippet_start_ms": 60000,
  "snippet_duration_ms": 30000
}
```

`Review` (en `POST`, `PUT`, `GET /reviews`, `/reviews/{id}`, `/reviews/my`, `/feed`, `/users/me/saved-reviews` y `/users/{id}/reviews`) trae siempre los dos campos, `null` sin fragmento:

```json
{ "id": "…", "content": "…", "snippet_start_ms": 60000, "snippet_duration_ms": 30000, "…": "…" }
```

| Caso | Respuesta |
|---|---|
| Solo uno de los dos campos | `400 "snippet_start_ms y snippet_duration_ms deben enviarse juntos"` |
| Reseña de álbum o artista | `400 "el fragmento solo se puede agregar a reseñas de canciones"` |
| Duración fuera de 5000–30000 | `400 "el fragmento debe durar entre 5 y 30 segundos"` |
| Inicio negativo | `400 "snippet_start_ms no puede ser negativo"` |
| Inicio + duración > `duration_ms` | `400 "el fragmento termina después del final de la canción"` |
| Canción sin `duration_ms` | `400 "no se conoce la duración de la canción; no se puede agregar un fragmento"` |
| No son enteros | `400 "solicitud inválida"` |

Formato completo en el README (endpoints 18 y 21).

#### Impacto en el frontend

1. `AudioSnippetPicker` envía `snippet_start_ms` y `snippet_duration_ms` en milisegundos; el límite superior del inicio es `target.summary.duration_ms - snippet_duration_ms`.
2. Al editar, volver a enviar el fragmento para conservarlo: un `PUT` sin los campos lo quita.
3. `SnippetPlayer` con Premium: `spotify:track:<spotify_id>`, ir a `snippet_start_ms` y pausar a los `snippet_duration_ms`.
4. Sin Premium: no reproducir `preview_url` como si fuera el fragmento. Mostrar que hay que vincular la cuenta, o ocultar el reproductor.
5. Con los dos campos en `null`, la tarjeta no muestra "Fragmento · 30 s".

#### Pendiente / fuera de alcance

- El backend no comprueba si el autor puede escuchar la canción al elegir el fragmento: lo decide el frontend.

#### Verificación

- `go test ./...`:
  - **Servicio:** fragmento guardado y devuelto; límites exactos (5 s, 30 s, terminar justo al final); cada regla con su mensaje (solo uno, muy corto, muy largo, inicio negativo, se pasa del final); `400` en álbum y artista; canción sin duración; `null` en el JSON sin fragmento.
  - **Edición:** cambiarlo; un PUT inválido no toca nada; omitirlo lo quita; `400` en una reseña de álbum; `403` antes que validar contra la canción.
  - **Handler:** PUT válido y con `null`, mensajes de `400` y un número no entero.
- `make test-db`: `TestReviewSnippetsContraPostgres` comprueba que los `CHECK` rechazan cada caso inválido directo contra la tabla, que las 6 consultas de reseñas devuelven el fragmento, y que `UpdateReview` sin él lo quita. La migración, probada en ambos sentidos.
- Prueba manual contra el servidor local con dos usuarios del seed: reseña de "Flowers" (612504, 200 455 ms) con fragmento de 60 000 + 30 000 → `201`; aparece en Para ti, guardadas, reseñas del usuario, reseñas del objetivo y `/reviews/my`; PUT que se pasa del final → `400`; fragmento en un álbum → `400`; PUT sin fragmento lo quita. La reseña de prueba se borró y se cerraron las sesiones.

---

### DEPLOY-01 · Escuchar en el puerto PORT (despliegue en Heroku)

- **Estado:** Resuelta · **Fecha:** 2026-12-12
- **Responsable:** Backend · Bloqueaba el despliegue en Heroku.

#### Qué se pidió

Heroku asigna el puerto en la variable `PORT`, distinto en cada arranque, y da la app por caída si no escucha en él en 60 s. El backend solo leía `HTTP_ADDR` (por defecto `:8080`), y la imagen `server` es distroless, sin shell, así que no se puede armar `HTTP_ADDR=:$PORT` al arrancar. Se pidió: si `HTTP_ADDR` está definida, usarla; si no y `PORT` sí, `":" + PORT`; si ninguna, `:8080`. `PORT` inválido (fuera de 1–65535) impide arrancar, y el log dice en qué dirección escucha.

#### Decisión

| Tema | Elegido | Alternativas consideradas |
|---|---|---|
| Prioridad | `--addr` > `HTTP_ADDR` > `":" + PORT` > `:8080`. Vacía = no definida | — |
| Validación | Solo `PORT`, en `config.Load`: solo dígitos y de 1 a 65535 (rechaza `0`, `+80`, ` 80`). `HTTP_ADDR` sigue sin validarse | Validar también `HTTP_ADDR` (cambia su comportamiento); no validar nada (fallaría tarde y `0` abriría un puerto aleatorio) |
| Log de arranque | El puerto se abre (`net.Listen`) **antes** del log, que dice de dónde salió la dirección: `servidor HTTP escuchando en :41234 (PORT)` | Dejar el log de antes, que salía aunque el puerto fallara |
| Migraciones en Heroku | Fase release de `heroku.yml`, con un subcomando nuevo `junkbox-backend migrate` (y `migrate status`) que lee `DATABASE_URL` y aplica las migraciones embebidas | `GOOSE_DBSTRING` a mano (deja de funcionar cuando Heroku rota la contraseña); imagen con shell; migrar a mano |
| Imagen de la fase release | Target `release` en el Dockerfile: el mismo binario con `ENTRYPOINT ["/junkbox-backend", "migrate"]`; `heroku.yml` le pasa `up`. El target `migrate` (goose) se conserva | Reusar la imagen `server` (su `ENTRYPOINT` ya incluye `server`) |

Además:

- **Por qué un target `release` y no la imagen `server`:** en una imagen sin shell, Heroku ejecuta el `ENTRYPOINT` y le pasa el `command` como argumentos. Con la imagen `server` quedaría `junkbox-backend server migrate`. La etapa `release` solo copia el binario ya compilado, así que no se compila dos veces.
- **`migrate` solo necesita `DATABASE_URL`**: no exige `JWT_SECRET` ni el resto de la configuración.

#### Contrato de la API

Sin cambios en la API.

| Configuración | Escucha en | Log |
|---|---|---|
| Ninguna | `:8080` | `… escuchando en :8080 (default)` |
| `HTTP_ADDR=:9000` (con o sin `PORT`) | `:9000` | `… (HTTP_ADDR)` |
| Solo `PORT=41234` | `:41234` | `… (PORT)` |
| `--addr :7000` | `:7000` | `… (--addr)` |
| `PORT=abc`, `0`, `65536`, `+80` | No arranca | `config: PORT inválido ("abc"): se espera un número de 1 a 65535` |
| Puerto ocupado | No arranca | `http: escuchar en :41234 (PORT): listen tcp :41234: bind: address already in use` |

#### Despliegue

- **Heroku:** `heroku.yml` (stack `container`, ya configurado en la app `junkbox`). `HTTP_ADDR` no se define. Detalle en el README, sección "Heroku".
- **Render y local:** sin cambios; ahí `PORT` no existe o ya hay `HTTP_ADDR`.

#### Pendiente / fuera de alcance

- La documentación de Heroku no dice explícitamente cómo combina el `command` de `release` con un `ENTRYPOINT` en forma exec. Se asumió la semántica de Docker (se pasa como argumentos), que es la que se probó en local. Hay que confirmarlo en el primer despliegue.
- Mensaje de error con prefijo doble (`config: config: …`): pasa igual con cualquier error de configuración desde antes; no se tocó.

#### Verificación

- `go test ./...`: `TestHTTPAddr` (las combinaciones de variables, límites 1 y 65535, `HTTP_ADDR` sin validar y 10 valores inválidos de `PORT`).
- `migrate` contra una base vacía: aplica las 30 migraciones, un segundo `migrate up` no hace nada, `migrate status` muestra 30 aplicadas y 0 pendientes, y el esquema resultante es idéntico al de la base local migrada con goose (salvo el índice IVFFlat, que crea `ingest_songs.sql`). Sin `DATABASE_URL` o con argumentos de más, termina con error.
- Imágenes construidas en local (19,6 MB cada una): `release` con el argumento `up` migra una base vacía; `server` con solo `PORT=41234` escucha en ese puerto y lo dice en el log; con `PORT=abc` no arranca. Con el binario: una segunda instancia en el mismo puerto falla sin escribir el log de "escuchando".

---

### DEPLOY-02 · IP del cliente detrás del router de Heroku

- **Estado:** Resuelta · **Fecha:** 2026-12-12
- **Responsable:** Backend · Surgió al planear DEPLOY-01.

#### Qué pasa

El límite de intentos de login por IP (AUTH-07) y el de la vista previa (PLAY-01) usan la IP que deja `middleware.ClientIP`. En Heroku, todo el tráfico llega a través de su router, que añade la IP real del cliente al final de `X-Forwarded-For`. Con `TRUSTED_PROXIES` vacía, todas las peticiones tendrían la IP del router: el límite de 20 fallos por IP sería uno solo para todos, y un atacante podría bloquear el login de todos.

`TRUSTED_PROXIES` no sirve en Heroku: confía en las conexiones según su IP de origen, y Heroku no publica las IP de su router, que además cambian. Poner `0.0.0.0/0,::/0` sería peor: el recorrido saltaría todas las entradas y terminaría en la de más a la izquierda, que el cliente puede inventar.

#### Decisión

| Tema | Elegido | Alternativas consideradas |
|---|---|---|
| Cómo obtener la IP | Nueva variable `TRUSTED_PROXY_HOPS`: número de proxies delante; la IP del cliente es esa entrada de `X-Forwarded-For` desde la derecha, sin mirar la IP de la conexión | `TRUSTED_PROXIES=10.0.0.0/8` (supone que el router conecta desde 10.x, y Heroku no lo garantiza); dejarlo pendiente |
| Con `TRUSTED_PROXIES` | Excluyentes: definir las dos es un error al arrancar | Combinarlas |
| Faltan entradas o la entrada está malformada | Se usa la IP de la conexión y se avisa una vez en el log | Usar la entrada de más a la izquierda (falsificable) |

#### Contrato de la API

Sin cambios en la API.

| Configuración | Resultado |
|---|---|
| `TRUSTED_PROXY_HOPS` vacía o `0` | Como hasta ahora (`TRUSTED_PROXIES` o la IP de la conexión) |
| `TRUSTED_PROXY_HOPS=1`, `X-Forwarded-For: 1.1.1.1, 198.51.100.7` | Cliente `198.51.100.7` |
| Negativa o no numérica | El servidor no arranca: `config: TRUSTED_PROXY_HOPS …` |
| Junto con `TRUSTED_PROXIES` | El servidor no arranca: `config: TRUSTED_PROXIES y TRUSTED_PROXY_HOPS son excluyentes: define solo una` |

#### Despliegue

- **Heroku:** `TRUSTED_PROXY_HOPS=1` y `TRUSTED_PROXIES` sin definir.
- **Local y Render:** sin cambios.
- Solo es seguro si todo el tráfico pasa por los proxies: en Heroku, los dynos no reciben conexiones directas. Si se pone otro proxy delante (p. ej. Cloudflare), hay que subir el número.

#### Verificación

- `go test ./...`: `TestClientIPByHops` (un proxy, cliente que falsifica la izquierda, conexión desde IP pública, dos proxies, varias cabeceras, sin cabecera, faltan entradas, entrada malformada o vacía, con puerto, IPv6) y `TestTrustedProxyHops` (default, valor válido, negativo, no numérico, decimal, junto con `TRUSTED_PROXIES`). `TestClientIP` sigue igual.

---

### SPOT-02 · Permiso user-read-email al vincular Spotify

- **Estado:** Resuelta · **Fecha:** 2026-12-12
- **Responsable:** Backend · Bloqueaba la reproducción en el navegador.

#### Qué se pidió

El Web Playback SDK rechazaba el token con `authentication_error: "Invalid token scopes."`. Spotify exige `streaming`, `user-read-email` y `user-read-private`, y el backend no pedía `user-read-email`. Se pidió agregarlo a `UserScopes` (`internal/adapters/secondary/spotify/user_auth.go`). La solicitud mencionaba `GET /users/me/spotify/token`; la ruta real es `GET /api/v1/spotify/token`.

#### Decisión

| Tema | Elegido | Alternativas consideradas |
|---|---|---|
| Vinculaciones hechas sin el permiso | `GET /spotify/token` compara `spotify_links.scopes` con los permisos que se piden. Si falta alguno, borra la vinculación (con la fila bloqueada y volviendo a comprobar) y responde `404`, como cuando el usuario quita el acceso | Que cada usuario desvincule y vuelva a vincular a mano; una migración que borre las filas sin `user-read-email` (solo cubre este permiso) |
| Callback con permisos incompletos | No se guarda la vinculación; redirige con `?spotify=error&reason=failed` y el detalle va al log | Guardarla igual (el reproductor fallaría después sin una causa clara); un `reason=missing_scopes` nuevo (cambio de contrato) |
| Privacidad | El backend **nunca** pide ni guarda el correo de la cuenta de Spotify; el permiso está solo porque el SDK lo exige. `TERMS_VERSION` no cambia | Subir `TERMS_VERSION` |

Además:

- **Comparación:** como conjunto. El orden y los espacios de más no importan, y los permisos de más se aceptan. Un campo de permisos vacío en el callback cuenta como incompleto. En la renovación del token sigue igual: si Spotify no devuelve los permisos, se conservan los guardados.
- **Puerto:** `SpotifyUserAuth` gana `RequiredScopes()`, para que el servicio no dependa del adaptador. Añadir otro permiso en el futuro solo requiere tocar `UserScopes`: las vinculaciones viejas se borran solas al pedir el token.

#### Contrato de la API

Sin cambios de forma. `authorize_url` (`GET /spotify/link`) pide el permiso nuevo:

```text
scope=streaming+user-read-email+user-read-private+user-modify-playback-state+user-read-playback-state
```

| Caso | Respuesta |
|---|---|
| `GET /spotify/token` con una vinculación hecha sin `user-read-email` | `404 "no tienes una cuenta de Spotify vinculada"`; la vinculación se borra |
| Callback en el que Spotify no concede todos los permisos | `302` a `/configuracion?spotify=error&reason=failed`, sin vincular |

#### Impacto en el frontend

Ninguno: el `404` de `/spotify/token` y `reason=failed` ya se manejan. El diálogo de Spotify muestra el permiso nuevo (ver el correo de la cuenta).

#### Despliegue

- Sin migraciones ni variables nuevas.
- Al hacer este cambio no había ninguna vinculación (`spotify_links` vacía en local y en Heroku), así que nadie tiene que volver a vincular. Las que hubiera se borran solas la próxima vez que se pida el token.

#### Verificación

- `go test -race ./...`:
  - **Adaptador:** la URL de autorización pide los cinco permisos; `RequiredScopes` incluye los tres que exige el SDK y devuelve una copia.
  - **Servicio:** el callback vincula con todos los permisos, en otro orden, con espacios de más o con permisos de más, y rechaza sin guardar si falta `user-read-email` o no hay permisos (como fallo genérico); `Token` borra la vinculación vieja y responde `ErrNotFound` sin llamar a Spotify, vigente o por vencer; si un callback la reemplazó entretanto, no la borra y entrega el token nuevo.
  - **HTTP:** callback con permisos incompletos → `reason=failed` sin vincular; `/token` con vinculación vieja → `404` y se borra.

