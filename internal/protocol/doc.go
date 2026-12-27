// Package protocol define los mensajes del protocolo WebSocket v1 de Wow Clipboard,
// el sobre cifrado de un clip y su codificación binaria (CBOR determinista,
// RFC 8949 §4.2.1).
//
// La especificación vive en /protocol/protocol.md. Este paquete es su
// implementación de referencia en Go: los vectores de /protocol/test-vectors se
// generan y verifican desde aquí (go test ./internal/protocol -update) y los
// clientes web y Android deben reproducirlos byte a byte.
//
// El servidor nunca interpreta wrapped_ck ni payload: solo valida su forma
// (tamaños, versión) para rechazar basura antes de guardarla.
package protocol
