package protocol

import (
	"errors"
	"fmt"
)

// ErrorCode es el código de error del protocolo (campo code del mensaje error).
type ErrorCode string

// Errores de decodificación y validación de frames.
const (
	CodeFrameTooLarge      ErrorCode = "frame_too_large"     // frame > MaxFrameSize
	CodeMalformed          ErrorCode = "malformed"           // CBOR inválido o no determinista: claves duplicadas, longitud indefinida, etiquetas, datos sobrantes
	CodeUnknownType        ErrorCode = "unknown_type"        // campo t ausente o desconocido
	CodeUnexpectedType     ErrorCode = "unexpected_type"     // tipo válido pero no permitido en ese sentido
	CodeInvalidField       ErrorCode = "invalid_field"       // campo con tipo, tamaño o valor no válido
	CodeUnsupportedVersion ErrorCode = "unsupported_version" // versión de sobre desconocida
)

// Errores de aplicación que el servidor envía en mensajes error.
const (
	CodeUnauthorized  ErrorCode = "unauthorized"
	CodeNotFound      ErrorCode = "not_found"
	CodeQuotaExceeded ErrorCode = "quota_exceeded"
	CodeRateLimited   ErrorCode = "rate_limited"
	CodeInternal      ErrorCode = "internal"
)

// DecodeError describe por qué un frame fue rechazado.
type DecodeError struct {
	Code  ErrorCode
	Field string // campo afectado, si aplica
	Err   error  // causa subyacente, si la hay
}

func (e *DecodeError) Error() string {
	msg := string(e.Code)
	if e.Field != "" {
		msg += " (" + e.Field + ")"
	}
	if e.Err != nil {
		msg += ": " + e.Err.Error()
	}
	return msg
}

func (e *DecodeError) Unwrap() error { return e.Err }

// CodeOf devuelve el código de protocolo de un error, o CodeInternal si no es
// un error del protocolo.
func CodeOf(err error) ErrorCode {
	var de *DecodeError
	if errors.As(err, &de) {
		return de.Code
	}
	return CodeInternal
}

func invalid(field, format string, args ...any) *DecodeError {
	return &DecodeError{Code: CodeInvalidField, Field: field, Err: fmt.Errorf(format, args...)}
}
