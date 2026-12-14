# wow-clipboard-server

Backend de Wow Clipboard: portapapeles multidispositivo con cifrado de extremo a
extremo. El servidor autentica, ordena y reenvía sobres cifrados; nunca tiene las
claves ni ve el contenido.

Repositorios hermanos: `wow-clipboard-web` (PWA) y `wow-clipboard-android`.
El contrato compartido vive en [`protocol/`](protocol/protocol.md).

## Requisitos

- Go 1.26+
- Docker con Docker Compose
- Opcional: `make`, [`sqlc`](https://sqlc.dev) (o usar la imagen `sqlc/sqlc`)

## Arranque en local

```sh
cp .env.example .env                                         # ajustar si hace falta
docker compose -f deploy/docker-compose.yml up -d postgres migrate
go run ./cmd/server                                          # lee WOW_* del entorno
curl localhost:8080/healthz
```

El servidor no carga `.env` por sí mismo: exporta las variables en tu shell o usa
la extensión de tu editor. En PowerShell:

```powershell
$env:WOW_DATABASE_URL = "postgres://wow:wow-dev-only@localhost:5432/wow_clipboard?sslmode=disable"
go run ./cmd/server
```

Todo en Docker (BD, migraciones y servidor): `make up` o
`docker compose -f deploy/docker-compose.yml up -d --build`.

## Comandos

| Comando | Qué hace |
| --- | --- |
| `make test` | Tests con detector de carreras |
| `make lint` | `go vet` |
| `make sqlc` | Regenera `internal/store/db` desde `db/queries` |
| `make db-up` | PostgreSQL + migraciones |
| `make migrate-down` | Revierte la última migración |
| `make up` / `make down` | Pila completa en Docker |

## Estructura

```
cmd/server/          arranque del proceso
internal/
  config/            variables de entorno
  httpapi/           router, middlewares, handlers HTTP
  hub/               WebSocket: sala por cuenta y difusión
  protocol/          tipos y codificación de mensajes
  auth/ device/ clip/  lógica de dominio
  blob/ mail/ push/  integraciones (Cloudflare R2, Resend, FCM)
  store/             PostgreSQL (pgx) y código generado por sqlc
  jobs/              tareas periódicas
  ratelimit/
db/migrations/       golang-migrate
db/queries/          SQL de entrada para sqlc
protocol/            contrato público: especificación, OpenAPI, vectores
deploy/              docker-compose y Caddyfile
```

Regla de dependencias: `httpapi` y `hub` → dominio (`auth`, `device`, `clip`) →
infraestructura (`store`, `blob`, `mail`, `push`). El dominio no conoce HTTP.

## Seguridad

- Nunca registrar cuerpos de petición, tokens, IPs ni contenido cifrado.
- Los secretos van en variables de entorno; `.env` está en `.gitignore`.
