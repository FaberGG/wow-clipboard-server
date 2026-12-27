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

Codificación: CBOR determinista (RFC 8949 §4.2.1): claves ordenadas, enteros en su
forma más corta, sin longitudes indefinidas ni etiquetas. Los UUID son byte strings
de 16 bytes. Campos:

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

Reglas de forma que valida el servidor (sin descifrar nada):

- `v` = 1; otra versión → `unsupported_version`.
- `clip_id` es un UUIDv7; `device_id` no es nulo.
- `created_at` > 0; `expires_at`, si no es `null`, es posterior a `created_at`.
- `wrapped_ck` mide exactamente 72 bytes (nonce 24 + clave 32 + etiqueta 16).
- `payload` mide entre 41 y 61 440 bytes (60 KiB).

**Contenido grande:** si el `payload` cifrado no cabe en 60 KiB (textos largos o
imágenes), el contenido completo se sube como blob a R2 (`has_blob = true`) y el
`payload` lleva solo los metadatos y una miniatura o un extracto. Así cada sobre cabe
en un frame WebSocket de 64 KiB y el receptor descarga el original solo si lo abre.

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

- Subprotocolo: `wowclip.v1`. Frames **binarios** de como máximo 64 KiB en ambos
  sentidos, cada uno un mapa CBOR determinista `{t: <tipo>, ...}`.
- `id` correlaciona petición y respuesta: lo elige el cliente, es ≥ 1 y único
  mientras la petición esté pendiente.
- Heartbeat: el servidor envía ping cada 30 s; sin pong en 60 s, cierra.
- Implementación de referencia: `internal/protocol` (Go). Vectores:
  `test-vectors/cbor-messages.json` y `test-vectors/envelope-aad.json`.

| `t` | Dirección | Campos | Descripción |
| --- | --- | --- | --- |
| `hello` | C → S | `cursor` | Última `seq` vista por el dispositivo (0 = ninguna) |
| `clip.put` | C → S | `id`, `envelope` | Publica un clip (idempotente por `clip_id`) |
| `clip.delete` | C → S | `id`, `clip_id` | Borra un clip |
| `clip.pin` | C → S | `id`, `clip_id`, `pinned` | Fija o suelta un clip |
| `sync` | S → C | `events[]`, `cursor`, `more` | Cambios posteriores al cursor, como máximo 256 por lote, con `seq` crecientes; `cursor` = `seq` del último evento |
| `ack` | S → C | `id`, `seq` | Confirmación con la secuencia asignada |
| `event` | S → C | campos de un evento | Cambio en tiempo real |
| `error` | S → C | `id?`, `code`, `message` | Error de una petición (`id`) o de la conexión (sin `id`) |

Campos de un evento (en `event` o dentro de `sync.events`):

| `kind` | Campos obligatorios |
| --- | --- |
| `clip.created` | `seq`, `clip_id`, `envelope` (con el mismo `clip_id`) |
| `clip.deleted` | `seq`, `clip_id` |
| `clip.pinned` | `seq`, `clip_id`, `pinned` |
| `device.revoked` | `seq`, `device_id` |

Reglas de decodificación (las mismas en servidor y clientes):

| Situación | Código |
| --- | --- |
| Frame > 64 KiB | `frame_too_large` |
| CBOR no válido, truncado, con datos sobrantes, claves duplicadas, longitud indefinida o etiquetas | `malformed` |
| Falta `t` o su valor es desconocido | `unknown_type` |
| Tipo de servidor recibido de un cliente | `unexpected_type` |
| Campo con tipo, tamaño o valor no válido | `invalid_field` |
| Sobre con `v` desconocido | `unsupported_version` |
| Campo desconocido | Se ignora (compatibilidad hacia delante) |

Códigos de aplicación en `error`: `unauthorized`, `not_found`, `quota_exceeded`,
`rate_limited`, `internal`.

## 6. Límites (RNF-15)

| Límite | Valor |
| --- | --- |
| Texto por clip (descifrado) | 1 MB |
| Imagen por clip (original) | 10 MB |
| Cuota por cuenta | 500 MB |
| Frame WebSocket | 64 KiB |
| `payload` dentro del sobre | 60 KiB (lo que no quepa va como blob) |
| Eventos por mensaje `sync` | 256 |

## 7. Pendiente

- [ ] Fijar tamaños de las cubetas de padding.
- [ ] Formato exacto del QR de emparejamiento y del código de verificación corto.
- [ ] Formato del access token (PASETO v4.public o JWT EdDSA).
