package protocol

import (
	"errors"
	"regexp"
	"testing"
)

func fxPairingQR() PairingQR {
	q := PairingQR{SessionID: fxV4ID}
	copy(q.DevicePub[:], pattern(KeySize, 0x70))
	return q
}

func TestPairingIdaYVuelta(t *testing.T) {
	q := fxPairingQR()
	got, err := ParsePairingFragment(q.Fragment())
	if err != nil {
		t.Fatal(err)
	}
	if got != q {
		t.Fatalf("got %+v, quiero %+v", got, q)
	}
	if url := q.URL("https://wowclip.example/"); url != "https://wowclip.example/pair#"+q.Fragment() {
		t.Fatalf("url = %s", url)
	}
}

func TestCodigoDeEmparejamiento(t *testing.T) {
	q := fxPairingQR()
	code := q.Code()
	if !regexp.MustCompile(`^\d{6}$`).MatchString(code) {
		t.Fatalf("código %q no tiene 6 dígitos", code)
	}
	other := q
	other.DevicePub[0] ^= 1
	if other.Code() == code {
		t.Fatal("cambiar la clave pública debería cambiar el código")
	}
}

func TestFragmentosNoValidos(t *testing.T) {
	v7 := fxPairingQR()
	v7.SessionID = fxClipID
	for name, f := range map[string]string{
		"sin versión":        "abc",
		"versión 2":          "2." + fxPairingQR().Fragment()[2:],
		"base64 no válido":   "1.***",
		"longitud corta":     fxPairingQR().Fragment()[:40],
		"session_id no v4":   v7.Fragment(),
		"base64 con relleno": fxPairingQR().Fragment() + "==",
	} {
		if _, err := ParsePairingFragment(f); !errors.Is(err, ErrPairingQR) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
