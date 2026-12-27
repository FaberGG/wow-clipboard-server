# Vectores de prueba

Archivos JSON con entradas fijas y salidas esperadas de cada operación criptográfica
y de codificación. El servidor, la web y Android ejecutan los mismos vectores en su CI:
si un cliente produce una salida distinta, es incompatible.

## Formato

Un archivo por operación (`argon2id.json`, `wrap-key.json`, `clip-envelope.json`,
`secretstream.json`, `cbor-messages.json`…):

```json
{
  "operation": "wrap-key",
  "protocol_version": 1,
  "vectors": [
    {
      "name": "AK envuelta con KEK",
      "input":  { "key_hex": "…", "plaintext_hex": "…", "nonce_hex": "…", "aad_hex": "" },
      "output": { "ciphertext_hex": "…" }
    }
  ]
}
```

Reglas:

- Bytes siempre en hexadecimal (`*_hex`); nunca base64 en los vectores.
- Los nonces van fijados en el vector para que la salida sea determinista.
- Incluir también vectores negativos (`"expect_error": "…"`): AAD alterada, etiqueta
  corrupta, versión desconocida.

## Estado

| Archivo | Contenido | Generado por |
| --- | --- | --- |
| `cbor-messages.json` | 15 mensajes WebSocket válidos y 15 frames que deben rechazarse | `internal/protocol` (Go) |
| `envelope-aad.json` | AAD del payload para un clip de texto y uno de imagen | `internal/protocol` (Go) |
| `padding.json` | Cubetas de padding por tamaño, un relleno de ejemplo y cubetas válidas y no válidas | `internal/protocol` (Go) |
| `pairing.json` | Fragmento y URL del QR de emparejamiento, código de verificación y fragmentos no válidos | `internal/protocol` (Go) |
| `argon2id.json`, `wrap-key.json`, `clip-envelope.json`, `secretstream.json` | Operaciones criptográficas | Pendiente: librería de cripto de la web |

Los vectores de CBOR se han contrastado con una implementación independiente
(`cbor2` de Python, modo canónico): decodifica cada frame al mismo mensaje y lo
recodifica en los mismos bytes. Los de padding y emparejamiento se han contrastado con
una reimplementación en Python (`hashlib.blake2b` para el código de verificación).

Para regenerarlos tras un cambio del protocolo (revisar el diff antes del commit):

```sh
go test ./internal/protocol -run TestVectors -update
```

Los vectores negativos con `"from": "client"` simulan un frame recibido por el
servidor desde un cliente. El límite de 64 KiB por frame no tiene vector (ocuparía
128 KiB de hex): cada implementación debe probarlo aparte.
