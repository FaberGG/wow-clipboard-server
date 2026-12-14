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

Estado: vacío. Se generarán en la Fase 0 junto con la librería de cripto del cliente.
