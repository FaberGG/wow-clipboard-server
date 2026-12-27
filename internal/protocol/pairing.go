package protocol

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/crypto/blake2b"
)

// Emparejamiento por QR (RF-06).
//
// El dispositivo nuevo abre una sesión (POST /v1/pairing) y muestra un QR con
// el identificador de sesión y su clave pública X25519. El dispositivo
// autorizado lo escanea, comprueba que la clave que guarda el servidor es la
// del QR y envía la AK cifrada para ella con crypto_box_seal. Ambos muestran
// un código de 6 dígitos derivado del QR: si no coinciden, el usuario ha
// escaneado otro QR y no debe aprobar.

// PairingFragmentVersion es el prefijo de versión del fragmento del QR.
const PairingFragmentVersion = "1"

// pairingCodeContext separa este hash de cualquier otro uso de BLAKE2b.
const pairingCodeContext = "wowclip-pair-v1"

// PairingQR es el contenido del QR de emparejamiento.
type PairingQR struct {
	SessionID uuid.UUID // UUIDv4 aleatorio asignado por el servidor
	DevicePub [KeySize]byte
}

// Fragment codifica el QR como "1.<base64url(session_id || device_pub)>", sin
// relleno. Va en el fragmento de la URL, que el navegador no envía al servidor.
func (q PairingQR) Fragment() string {
	var raw [16 + KeySize]byte
	copy(raw[:16], q.SessionID[:])
	copy(raw[16:], q.DevicePub[:])
	return PairingFragmentVersion + "." + base64.RawURLEncoding.EncodeToString(raw[:])
}

// URL devuelve la URL completa del QR: origin + "/pair#" + fragmento. Al
// escanearla con la cámara del sistema se abre la app.
func (q PairingQR) URL(origin string) string {
	return strings.TrimSuffix(origin, "/") + "/pair#" + q.Fragment()
}

// ErrPairingQR indica un QR de emparejamiento mal formado.
var ErrPairingQR = errors.New("qr de emparejamiento no válido")

// ParsePairingFragment decodifica el fragmento de un QR de emparejamiento.
func ParsePairingFragment(fragment string) (PairingQR, error) {
	version, data, ok := strings.Cut(fragment, ".")
	if !ok || version != PairingFragmentVersion {
		return PairingQR{}, fmt.Errorf("%w: versión desconocida", ErrPairingQR)
	}
	raw, err := base64.RawURLEncoding.DecodeString(data)
	if err != nil || len(raw) != 16+KeySize {
		return PairingQR{}, fmt.Errorf("%w: se esperaban %d bytes en base64url", ErrPairingQR, 16+KeySize)
	}
	var q PairingQR
	copy(q.SessionID[:], raw[:16])
	copy(q.DevicePub[:], raw[16:])
	if q.SessionID.Version() != 4 {
		return PairingQR{}, fmt.Errorf("%w: session_id debe ser UUIDv4", ErrPairingQR)
	}
	return q, nil
}

// Code devuelve el código de verificación de 6 dígitos:
// BLAKE2b-256(contexto || session_id || device_pub), primeros 4 bytes como
// uint32 big-endian, módulo 10⁶, con ceros a la izquierda.
// Equivale a crypto_generichash de libsodium con salida de 32 bytes y sin clave.
func (q PairingQR) Code() string {
	h, _ := blake2b.New256(nil)
	h.Write([]byte(pairingCodeContext))
	h.Write(q.SessionID[:])
	h.Write(q.DevicePub[:])
	sum := h.Sum(nil)
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(sum[:4])%1_000_000)
}
