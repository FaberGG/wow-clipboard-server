# Protocolo de Wow Clipboard — v1 (BORRADOR)

Contrato entre `wow-clipboard-server`, `wow-clipboard-web` y `wow-clipboard-android`.
Se versiona con tags de este repositorio (`protocol-v1.0.0`, …). Cada cliente fija
un tag y su CI descarga `protocol/test-vectors/` de ese tag.

> Estado: borrador. Nada aquí es estable hasta el tag `protocol-v1.0.0`.

## 1. Principios

- El servidor **nunca** recibe contenido en claro ni claves de descifrado.
- Todo campo marcado como *opaco* es un array de bytes que el servidor guarda y
  reenvía sin interpretar.
- Cada sobre cifrado lleva un campo `v` (versión del formato) para poder migrar
  algoritmos sin romper clientes antiguos.

## 2. Criptografía (resumen; detalle en el documento de diseño)

| Elemento | Algoritmo | Dónde vive |
| --- | --- | --- |
| Derivación desde contraseña | Argon2id (≥ 64 MiB, ≥ 3 iteraciones) → 64 bytes, partidos en KEK (32) y clave de autenticación (32) | Solo cliente |
| Verificador en servidor | `HMAC-SHA256(pepper, clave_de_autenticación)` | Servidor |
| Clave de cuenta (AK) | 32 bytes aleatorios | Cliente; el servidor guarda `wrap(AK, KEK)` |
| Clave por clip (CK) | 32 bytes aleatorios | Cliente; viaja como `wrapped_ck` |
| Cifrado simétrico | XChaCha20-Poly1305 | Cliente |
| Blobs de imagen | `secretstream` XChaCha20-Poly1305, trozos de 64 KiB | Cliente |
| Claves de dispositivo | X25519 (intercambio) + Ed25519 (firma) | Cliente (Keystore / CryptoKey no exportable) |

## 3. Sobre de un clip

Codificación: CBOR (RFC 8949). Campos:

| Campo | Tipo | Visible al servidor | Descripción |
| --- | --- | --- | --- |
| `v` | uint | sí | Versión del formato del sobre. Actual: `1` |
| `clip_id` | bytes(16) | sí | UUIDv7 generado por el cliente |
| `device_id` | bytes(16) | sí | Dispositivo que creó el clip |
| `created_at` | int (ms Unix) | sí | Hora de creación según el cliente |
| `size_bucket` | uint | sí | Tamaño redondeado al alza (padding) |
| `has_blob` | bool | sí | Hay una imagen original en almacenamiento de objetos |
| `expires_at` | int (ms Unix) \| null | sí | Caducidad; `null` = nunca |
| `wrapped_ck` | bytes | **opaco** | `XChaCha20-Poly1305(AK, CK)`, nonce incluido |
| `payload` | bytes | **opaco** | `XChaCha20-Poly1305(CK, contenido)`, nonce incluido |

Datos asociados (AAD) del cifrado de `payload`: la codificación CBOR canónica de
`{v, clip_id, device_id, account_id, has_blob}`. Si el servidor altera cualquiera
de esos campos, el descifrado falla.

Contenido descifrado de `payload` (CBOR): `{type: "text"|"image", mime, name?,
width?, height?, thumb?: bytes, text?: string}`, comprimido con zstd si reduce tamaño.

## 4. API HTTP

Base: `/v1`. Cuerpos en JSON salvo indicación; los campos binarios en base64url.
Autenticación: `Authorization: Bearer <access_token>` (vida ≤ 15 min).

| Método y ruta | Auth | Descripción | RF |
| --- | --- | --- | --- |
| `POST /v1/auth/register` | — | Crea cuenta: email, auth_key, kdf_salt, kdf_params, wrapped_ak_kek, wrapped_ak_recovery?, dispositivo inicial | RF-01 |
| `POST /v1/auth/verify-email` | — | Confirma el código de 6 dígitos | RF-02 |
| `POST /v1/auth/prelogin` | — | Devuelve kdf_salt y kdf_params para un email | RF-03 |
| `POST /v1/auth/login` | — | email + auth_key → tokens + wrapped_ak_kek | RF-03 |
| `POST /v1/auth/refresh` | refresh | Rota el refresh token | RF-03 |
| `POST /v1/auth/logout` | sí | Revoca la sesión del dispositivo | RF-03 |
| `POST /v1/auth/recover/start` | — | Envía código de recuperación por correo | RF-04 |
| `POST /v1/auth/recover/finish` | — | Código + nueva auth_key + nuevos wraps | RF-04 |
| `GET /v1/devices` | sí | Lista dispositivos | RF-07 |
| `DELETE /v1/devices/{id}` | sí | Revoca un dispositivo | RF-07 |
| `POST /v1/pairing` | — | El dispositivo nuevo abre una sesión de emparejamiento | RF-06 |
| `POST /v1/pairing/{id}/approve` | sí | El dispositivo autorizado entrega la AK cifrada | RF-06 |
| `GET /v1/pairing/{id}` | — | El dispositivo nuevo recoge la AK cifrada | RF-06 |
| `POST /v1/blobs/upload-url` | sí | URL firmada de Cloudflare R2 para subir un blob cifrado (PUT directo del cliente) | RF-11 |
| `GET /v1/blobs/{clip_id}/download-url` | sí | URL firmada para descargar | RF-34 |
| `GET /v1/ws` | sí | Upgrade a WebSocket | RF-30 |
| `GET /healthz`, `GET /readyz` | — | Salud del proceso y de la BD | — |

Errores: `{"error": {"code": "<snake_case>", "message": "<texto>"}}` con el estado HTTP
adecuado. El login fallido devuelve siempre `invalid_credentials`, exista o no el email.

## 5. WebSocket

- Subprotocolo: `wowclip.v1`. Frames **binarios**, cada uno un mapa CBOR
  `{t: <tipo>, id?: <uint>, ...}`. `id` correlaciona petición y respuesta.
- Heartbeat: el servidor envía ping cada 30 s; sin pong en 60 s, cierra.

| `t` | Dirección | Campos | Descripción |
| --- | --- | --- | --- |
| `hello` | C → S | `cursor` | Última `seq` vista por el dispositivo |
| `sync` | S → C | `events[]`, `cursor`, `more` | Cambios posteriores al cursor, en lotes |
| `clip.put` | C → S | `id`, `envelope` | Publica un clip (idempotente por `clip_id`) |
| `clip.delete` | C → S | `id`, `clip_id` | Borra un clip |
| `clip.pin` | C → S | `id`, `clip_id`, `pinned` | Fija o suelta un clip |
| `ack` | S → C | `id`, `seq` | Confirmación con la secuencia asignada |
| `event` | S → C | `seq`, `kind`, `clip_id`, `envelope?` | Cambio en tiempo real: `clip.created`, `clip.deleted`, `clip.pinned`, `device.revoked` |
| `error` | S → C | `id?`, `code`, `message` | Error de una petición o de la conexión |

## 6. Límites (RNF-15)

| Límite | Valor |
| --- | --- |
| Texto por clip (descifrado) | 1 MB |
| Imagen por clip (original) | 10 MB |
| Cuota por cuenta | 500 MB |
| Sobre por frame WebSocket | 64 KiB (la imagen original va como blob) |

## 7. Pendiente

- [ ] Fijar tamaños de las cubetas de padding.
- [ ] Formato exacto del QR de emparejamiento y del código de verificación corto.
- [ ] Formato del access token (PASETO v4.public o JWT EdDSA).
