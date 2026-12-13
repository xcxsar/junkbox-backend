# syntax=docker/dockerfile:1

# Imágenes del backend (una sola instancia; ver "Imagen Docker" en el README):
#   docker build --target server  -t junkbox-backend:dev .
#   docker build --target migrate -t junkbox-migrate:dev .
#   docker build --target release -t junkbox-release:dev .
# En Heroku las construye heroku.yml (web = server, release = release).

FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/junkbox-backend .
# goose aplica las migraciones desde la imagen migrate.
RUN CGO_ENABLED=0 GOBIN=/out go install github.com/pressly/goose/v3/cmd/goose@v3.29.0

# Migraciones: goose lee la conexión de GOOSE_DBSTRING.
FROM gcr.io/distroless/static-debian12:nonroot AS migrate
COPY --from=build /out/goose /goose
COPY db/migrations /migrations
ENV GOOSE_DRIVER=postgres GOOSE_MIGRATION_DIR=/migrations
ENTRYPOINT ["/goose", "up"]

# API REST: la configuración llega por variables de entorno o con --config.
# EXPOSE solo sirve en local y en Render: Heroku lo ignora y asigna el puerto
# en PORT, que el servidor usa si no hay HTTP_ADDR (DEPLOY-01).
FROM gcr.io/distroless/static-debian12:nonroot AS server
COPY --from=build /out/junkbox-backend /junkbox-backend
EXPOSE 8080
ENTRYPOINT ["/junkbox-backend", "server"]

# Fase release de Heroku: el mismo binario con "migrate", que lee
# DATABASE_URL y aplica las migraciones embebidas. La imagen no tiene shell,
# así que todo va en ENTRYPOINT (forma exec); heroku.yml le pasa "up".
FROM gcr.io/distroless/static-debian12:nonroot AS release
COPY --from=build /out/junkbox-backend /junkbox-backend
ENTRYPOINT ["/junkbox-backend", "migrate"]
