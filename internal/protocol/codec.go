package protocol

import (
	"fmt"

	"github.com/fxamacker/cbor/v2"
)

var (
	// encMode produce CBOR determinista (RFC 8949 §4.2.1): claves ordenadas,
	// enteros en su forma más corta y sin longitudes indefinidas. Dos
	// implementaciones correctas generan los mismos bytes para el mismo mensaje.
	encMode cbor.EncMode
	// decMode es estricto con la forma y tolerante con la evolución: rechaza
	// claves duplicadas, longitudes indefinidas y etiquetas, pero ignora campos
	// desconocidos para que versiones futuras puedan añadir campos.
	decMode cbor.DecMode
)

func init() {
	var err error
	encMode, err = cbor.CoreDetEncOptions().EncMode()
	if err != nil {
		panic(err)
	}
	decMode, err = cbor.DecOptions{
		DupMapKey:         cbor.DupMapKeyEnforcedAPF,
		IndefLength:       cbor.IndefLengthForbidden,
		TagsMd:            cbor.TagsForbidden,
		MaxNestedLevels:   8,
		MaxArrayElements:  MaxSyncEvents,
		MaxMapPairs:       32,
		FieldNameMatching: cbor.FieldNameMatchingCaseSensitive,
	}.DecMode()
	if err != nil {
		panic(err)
	}
}

// Encode codifica un mensaje en un frame binario. Fija el campo t según el tipo
// del mensaje y falla si el frame resultante supera MaxFrameSize.
func Encode(m Message) ([]byte, error) {
	m.stamp()
	b, err := encMode.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("codificar %s: %w", m.Type(), err)
	}
	if len(b) > MaxFrameSize {
		return nil, &DecodeError{Code: CodeFrameTooLarge, Err: fmt.Errorf("%d bytes", len(b))}
	}
	return b, nil
}

// Decode decodifica y valida un frame de cualquier sentido. Los errores son
// *DecodeError; su código se puede devolver tal cual al cliente.
func Decode(frame []byte) (Message, error) {
	if len(frame) > MaxFrameSize {
		return nil, &DecodeError{Code: CodeFrameTooLarge, Err: fmt.Errorf("%d bytes", len(frame))}
	}

	// Primera pasada: comprueba que el frame es CBOR válido y lee solo t.
	var head struct {
		T Type `cbor:"t"`
	}
	if err := decMode.Unmarshal(frame, &head); err != nil {
		return nil, &DecodeError{Code: CodeMalformed, Err: err}
	}

	m := newMessage(head.T)
	if m == nil {
		return nil, &DecodeError{Code: CodeUnknownType, Field: "t", Err: fmt.Errorf("%q", head.T)}
	}

	// Segunda pasada: decodifica en el tipo concreto.
	if err := decMode.Unmarshal(frame, m); err != nil {
		return nil, &DecodeError{Code: CodeInvalidField, Err: err}
	}
	if err := m.validate(); err != nil {
		return nil, err
	}
	return m, nil
}

// DecodeFromClient decodifica un frame recibido de un cliente y rechaza los
// tipos que solo puede enviar el servidor.
func DecodeFromClient(frame []byte) (Message, error) {
	m, err := Decode(frame)
	if err != nil {
		return nil, err
	}
	if !m.Type().FromClient() {
		return nil, &DecodeError{Code: CodeUnexpectedType, Field: "t", Err: fmt.Errorf("%q no se acepta del cliente", m.Type())}
	}
	return m, nil
}
