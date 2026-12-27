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
| `size_bucket` | uint | sí | Tamaño del contenido con padding (§3.1): el del `payload` sin cifrado o, si `has_blob`, el del blob |
| `has_blob` | bool | sí | Hay una imagen original en almacenamiento de objetos |
| `expires_at` | int (ms Unix) \| null | sí | Caducidad; `null` = nunca |
| `wrapped_ck` | bytes | **opaco** | `XChaCha20-Poly1305(AK, CK)`, nonce incluido |
| `payload` | bytes | **opaco** | `XChaCha20-Poly1305(CK, contenido)`, nonce incluido |

Datos asociados (AAD) del cifrado de `payload`: la codificación CBOR canónica de
`{v, clip_id, device_id, account_id, has_blob}`. Si el servidor altera cualquiera
de esos campos, el descifrado falla.

Contenido descifrado de `payload` (CBOR): `{type: "text"|"image", mime, name?,
width?, height?, thumb?: bytes, text?: string}`. Orden al cifrar: CBOR → zstd (si
reduce tamaño) → padding (§3.1) → XChaCha20-Poly1305.

Reglas de forma que valida el servidor (sin descifrar nada):

- `v` = 1; otra versión → `unsupported_version`.
- `clip_id` es un UUIDv7; `device_id` no es nulo.
- `created_at` > 0; `expires_at`, si no es `null`, es posterior a `created_at`.
- `wrapped_ck` mide exactamente 72 bytes (nonce 24 + clave 32 + etiqueta 16).
- `len(payload) − 40` es una cubeta válida (§3.1) y `len(payload)` ≤ 59 432 bytes.
- Sin blob, `size_bucket` = `len(payload) − 40`. Con blob, `size_bucket` es una cubeta
  válida ≤ 10 747 904 (la de una imagen de 10 MB).

**Contenido grande:** si el contenido con padding supera 59 392 bytes (58 KiB), se
sube completo como blob a R2 (`has_blob = true`) y el `payload` lleva solo los
metadatos y una miniatura o un extracto. Así cada sobre cabe en un frame WebSocket de
64 KiB y el receptor descarga el original solo si lo abre.

### 3.1 Padding

Para que el servidor no conozca el tamaño real de un clip, el cliente rellena el
contenido (ya comprimido) hasta una **cubeta** antes de cifrarlo. Lo mismo vale para
los blobs, antes de partirlos en trozos de `secretstream`.

- Cubeta para un contenido de `n` bytes: `max(256, padme(n + 1))`. El `+1` reserva
  el byte del marcador.
- `padme(L)` (Nikitin et al., *PURBs*, 2019): con `E = ⌊log2 L⌋` y
  `S = ⌊log2 E⌋ + 1`, redondea `L` al alza a un múltiplo de `2^(E − S)`.
- Relleno ISO/IEC 7816-4: un byte `0x80` y ceros hasta la cubeta. Es `sodium_pad` /
  `sodium_unpad` de libsodium con tamaño de bloque igual a la cubeta.
- Una cubeta `b` es válida si `b ≥ 256` y `padme(b) = b`.

Por qué así: los textos cortos (códigos, contraseñas) caen todos en la cubeta de
256 bytes y son indistinguibles. Por encima, el relleno añade como máximo un 12 %
(≈ 2,5 % en una imagen de 10 MB), mientras que con potencias de 2 podría duplicar el
tráfico. Vectores: `test-vectors/padding.json`.

## 4. API HTTP

Base: `/v1`. Cuerpos en JSON salvo indicación; los campos binarios en base64url.
Autenticación: `Authorization: Bearer <access_token>` (§4.1).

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
| `POST /v1/pairing` | — | El dispositivo nuevo abre una sesión de emparejamiento (§4.2) | RF-06 |
| `GET /v1/pairing/{id}/request` | sí | El dispositivo autorizado ve nombre, plataforma y claves públicas del nuevo | RF-06 |
| `POST /v1/pairing/{id}/approve` | sí | El dispositivo autorizado entrega la AK sellada | RF-06 |
| `GET /v1/pairing/{id}` | poll_token | El dispositivo nuevo consulta el estado y recoge la AK sellada y sus tokens | RF-06 |
| `POST /v1/blobs/upload-url` | sí | URL firmada de Cloudflare R2 para subir un blob cifrado (PUT directo del cliente) | RF-11 |
| `GET /v1/blobs/{clip_id}/download-url` | sí | URL firmada para descargar | RF-34 |
| `POST /v1/ws/ticket` | sí | Ticket de un solo uso para abrir el WebSocket (§4.1) | RF-30 |
| `GET /v1/ws?ticket=…` | ticket | Upgrade a WebSocket | RF-30 |
| `GET /healthz`, `GET /readyz` | — | Salud del proceso y de la BD | — |

Errores: `{"error": {"code": "<snake_case>", "message": "<texto>"}}` con el estado HTTP
adecuado. El login fallido devuelve siempre `invalid_credentials`, exista o no el email.

### 4.1 Tokens y sesiones

| Token | Formato | Vida | Guardado en servidor |
| --- | --- | --- | --- |
| Access token | PASETO `v4.public` (Ed25519) | 15 min | No (se verifica la firma) |
| Refresh token | `wcr_` + 32 bytes aleatorios en base64url | 60 días sin uso; rota en cada uso | `SHA-256` del token, por familia |
| Ticket de WebSocket | 32 bytes aleatorios en base64url | 30 s, un solo uso | `SHA-256`, en memoria |

- Claims del access token: `sub` (account_id), `did` (device_id), `iat`, `exp`, `jti`.
  Pie: `{"kid": "<id de clave>"}` para rotar la clave de firma. Los clientes lo tratan
  como opaco y no lo decodifican.
- PASETO en lugar de JWT: un solo algoritmo por versión, sin cabecera `alg` que
  negociar, así que no hay ataques de confusión de algoritmo.
- Reutilizar un refresh token ya rotado revoca toda su familia (todas las sesiones de
  ese dispositivo) y obliga a volver a iniciar sesión.
- El navegador no puede enviar `Authorization` al abrir un WebSocket. Por eso el
  cliente pide un ticket con su access token y lo pasa en la URL. Al ser de un solo
  uso y durar 30 s, que quede en un log no sirve de nada; aun así, Caddy no registra
  la query string.

### 4.2 Emparejamiento por QR

1. El dispositivo nuevo genera sus claves X25519/Ed25519 y llama a `POST /v1/pairing`
   con `{name, platform, x25519_pub, ed25519_pub}`. Recibe `{session_id, poll_token,
   expires_at}`: `session_id` es un UUIDv4 aleatorio y la sesión caduca a los 5 min.
2. Muestra un QR con la URL `<origen>/pair#1.<base64url(session_id ‖ x25519_pub)>`
   (48 bytes; base64url sin relleno). El fragmento (`#…`) no se envía al servidor, y al
   escanearlo con la cámara del sistema se abre la app. Debajo muestra el código de
   verificación.
3. El dispositivo autorizado escanea el QR, llama a `GET /v1/pairing/{id}/request` y
   comprueba que la `x25519_pub` que guarda el servidor es la del QR (si no, aborta).
   Muestra el nombre del dispositivo y el mismo código de verificación.
4. Si los códigos coinciden, el usuario aprueba: `POST /v1/pairing/{id}/approve` con
   `sealed_ak = crypto_box_seal(AK, x25519_pub)`.
5. El dispositivo nuevo, que consulta `GET /v1/pairing/{id}` con
   `Authorization: Pairing <poll_token>`, recibe `sealed_ak` y sus tokens. La sesión se
   consume en esa lectura.

Código de verificación: `BLAKE2b-256("wowclip-pair-v1" ‖ session_id ‖ x25519_pub)`
(`crypto_generichash` de 32 bytes, sin clave); los 4 primeros bytes como entero
big-endian, módulo 1 000 000, con 6 dígitos. Protege frente a escanear un QR que no
es el de tu dispositivo. El `poll_token` no va en el QR, así que fotografiar la
pantalla no basta para llevarse la AK. Vectores: `test-vectors/pairing.json`.

## 5. WebSocket

- Subprotocolo: `wowclip.v1`. Frames **binarios** de como máximo 64 KiB en ambos
  sentidos, cada uno un mapa CBOR determinista `{t: <tipo>, ...}`.
- `id` correlaciona petición y respuesta: lo elige el cliente, es ≥ 1 y único
  mientras la petición esté pendiente.
- Heartbeat: el servidor envía ping cada 30 s; sin pong en 60 s, cierra.
- Implementación de referencia: `internal/protocol` (Go). Vectores:
  `test-vectors/cbor-messages.json`, `envelope-aad.json`, `padding.json` y
  `pairing.json`.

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
| Contenido con padding dentro del sobre | 59 392 bytes (58 KiB); lo que no quepa va como blob |
| Blob con padding | 10 747 904 bytes |
| Eventos por mensaje `sync` | 256 |

## 7. Pendiente

- [x] Cubetas de padding (§3.1).
- [x] QR de emparejamiento y código de verificación (§4.2).
- [x] Formato de los tokens (§4.1).
- [ ] Vectores criptográficos (Argon2id, wraps, sobre completo, `secretstream`), que
  genera la librería de cripto de la web.
