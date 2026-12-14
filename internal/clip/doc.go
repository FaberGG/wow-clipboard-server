// Package clip gestiona los clips cifrados: alta, borrado (tombstone), cambios
// desde un cursor, cuotas y caducidad (RF-10 a RF-21, RF-30, RF-31).
//
// El servidor trata wrapped_ck y payload como bytes opacos: nunca los descifra.
package clip
