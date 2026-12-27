package protocol

import "github.com/google/uuid"

// Valores fijos para tests y vectores: deterministas para que los vectores no
// cambien entre ejecuciones.
var (
	fxClipID    = uuid.MustParse("01936b2e-7c00-7a3c-8d4e-5f6a7b8c9d01")
	fxClipID2   = uuid.MustParse("01936b2e-8a10-7b2d-9e3f-4a5b6c7d8e02")
	fxDeviceID  = uuid.MustParse("01936b2d-1111-7222-8333-444455556666")
	fxDeviceID2 = uuid.MustParse("01936b2d-aaaa-7bbb-8ccc-ddddeeeeffff")
	fxAccountID = uuid.MustParse("01936b2c-0000-7000-8000-00000000a001")
	fxV4ID      = uuid.MustParse("4f1c2e3d-5a6b-4c7d-8e9f-0a1b2c3d4e5f")

	fxCreatedAt int64 = 1765000000000                  // 2025-12-06T05:46:40Z
	fxExpiresAt       = fxCreatedAt + 30*24*60*60*1000 // +30 días
)

// pattern devuelve n bytes deterministas (seed, seed+1, …) que imitan ciphertext.
func pattern(n int, seed byte) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = seed + byte(i)
	}
	return b
}

func ptr[T any](v T) *T { return &v }

// envelopeText es un clip de texto pequeño, sin blob, que caduca a los 30 días.
func envelopeText() Envelope {
	return Envelope{
		V:          EnvelopeVersion,
		ClipID:     fxClipID,
		DeviceID:   fxDeviceID,
		CreatedAt:  fxCreatedAt,
		SizeBucket: MinPaddedSize,
		HasBlob:    false,
		ExpiresAt:  ptr(fxExpiresAt),
		WrappedCK:  pattern(WrappedKeySize, 0x10),
		Payload:    pattern(MinPaddedSize+CiphertextOverhead, 0xa0),
	}
}

// envelopeImage es un clip de imagen con el original en blob y sin caducidad.
func envelopeImage() Envelope {
	return Envelope{
		V:          EnvelopeVersion,
		ClipID:     fxClipID2,
		DeviceID:   fxDeviceID2,
		CreatedAt:  fxCreatedAt + 1500,
		SizeBucket: 2 << 20, // original de 2 MiB en R2
		HasBlob:    true,
		ExpiresAt:  nil,
		WrappedCK:  pattern(WrappedKeySize, 0x40),
		Payload:    pattern(1024+CiphertextOverhead, 0x20), // metadatos y miniatura
	}
}
