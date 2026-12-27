package protocol

import "github.com/google/uuid"

// aadFields son los campos del sobre que se autentican junto al payload. Si el
// servidor altera cualquiera (o mueve el clip a otra cuenta), el descifrado falla.
type aadFields struct {
	V         uint      `cbor:"v"`
	ClipID    uuid.UUID `cbor:"clip_id"`
	DeviceID  uuid.UUID `cbor:"device_id"`
	AccountID uuid.UUID `cbor:"account_id"`
	HasBlob   bool      `cbor:"has_blob"`
}

// EnvelopeAAD devuelve los datos asociados (AAD) con los que el cliente cifra
// el payload: la codificación CBOR determinista de
// {v, clip_id, device_id, account_id, has_blob}.
//
// El servidor no cifra ni descifra; la función existe para generar los
// vectores de prueba que web y Android deben reproducir.
func EnvelopeAAD(e *Envelope, accountID uuid.UUID) ([]byte, error) {
	return encMode.Marshal(aadFields{
		V:         e.V,
		ClipID:    e.ClipID,
		DeviceID:  e.DeviceID,
		AccountID: accountID,
		HasBlob:   e.HasBlob,
	})
}
