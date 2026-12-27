package protocol

import "math/bits"

// Padding de los clips.
//
// Antes de cifrar, el cliente comprime el contenido (zstd, si reduce tamaño) y
// lo rellena hasta una cubeta con el esquema ISO/IEC 7816-4 (sodium_pad: un
// byte 0x80 y ceros). Así el servidor solo ve el tamaño de la cubeta, no el
// real. Las cubetas siguen Padmé (Nikitin et al., «Reducing Metadata Leakage
// from Encrypted Files and Communication with PURBs», 2019), con un mínimo de
// 256 bytes para que los textos cortos (códigos, contraseñas) sean
// indistinguibles entre sí. El relleno añade como máximo un 12 % sobre 256 B.

// MinPaddedSize es la cubeta más pequeña.
const MinPaddedSize = 256

// MaxBlobPadded es la mayor cubeta de un blob: la de una imagen de 10 MB.
var MaxBlobPadded = PaddedSize(MaxImageBytes)

// padme redondea n al alza a la siguiente longitud Padmé.
func padme(n uint64) uint64 {
	if n < 2 {
		return n
	}
	e := uint(bits.Len64(n) - 1) // ⌊log2 n⌋
	s := uint(bits.Len(e))       // ⌊log2 e⌋ + 1
	mask := uint64(1)<<(e-s) - 1
	return (n + mask) &^ mask
}

// PaddedSize devuelve la cubeta para un contenido de n bytes (ya comprimido).
// Reserva al menos un byte para el marcador 0x80 del relleno.
func PaddedSize(n int) uint64 {
	return max(MinPaddedSize, padme(uint64(n)+1))
}

// IsPaddedSize indica si b es una cubeta válida.
func IsPaddedSize(b uint64) bool {
	return b >= MinPaddedSize && padme(b) == b
}
