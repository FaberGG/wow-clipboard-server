package protocol

// Vectores de prueba compartidos con los clientes.
//
//	go test ./internal/protocol             verifica los vectores guardados
//	go test ./internal/protocol -update     los regenera (revisar el diff antes de commitear)
//
// Los vectores positivos se comprueban en dos sentidos: los bytes decodifican
// al mensaje esperado y el mensaje se recodifica en exactamente los mismos bytes.

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/fxamacker/cbor/v2"
	"github.com/google/uuid"
)

var update = flag.Bool("update", false, "regenera los archivos de protocol/test-vectors")

var vectorsDir = filepath.Join("..", "..", "protocol", "test-vectors")

type vectorFile struct {
	Operation       string   `json:"operation"`
	ProtocolVersion int      `json:"protocol_version"`
	Description     string   `json:"description"`
	Vectors         []vector `json:"vectors"`
}

type vector struct {
	Name        string         `json:"name"`
	Input       map[string]any `json:"input"`
	Output      map[string]any `json:"output,omitempty"`
	ExpectError ErrorCode      `json:"expect_error,omitempty"`
}

// --- cbor-messages.json ---

func positiveMessages() []struct {
	name string
	msg  Message
} {
	text, image := envelopeText(), envelopeImage()
	return []struct {
		name string
		msg  Message
	}{
		{"hello sin historial", &Hello{Cursor: 0}},
		{"hello con cursor", &Hello{Cursor: 42}},
		{"clip.put de texto con caducidad", &ClipPut{ID: 1, Envelope: text}},
		{"clip.put de imagen con blob y sin caducidad", &ClipPut{ID: 2, Envelope: image}},
		{"clip.delete", &ClipDelete{ID: 3, ClipID: fxClipID}},
		{"clip.pin", &ClipPin{ID: 4, ClipID: fxClipID, Pinned: true}},
		{"ack", &Ack{ID: 1, Seq: 43}},
		{"event clip.created", &EventMessage{Event: Event{Seq: 43, Kind: KindClipCreated, ClipID: ptr(fxClipID), Envelope: &text}}},
		{"event clip.deleted", &EventMessage{Event: Event{Seq: 44, Kind: KindClipDeleted, ClipID: ptr(fxClipID)}}},
		{"event clip.pinned", &EventMessage{Event: Event{Seq: 45, Kind: KindClipPinned, ClipID: ptr(fxClipID2), Pinned: ptr(false)}}},
		{"event device.revoked", &EventMessage{Event: Event{Seq: 46, Kind: KindDeviceRevoked, DeviceID: ptr(fxDeviceID2)}}},
		{"sync con dos eventos y más lotes", &Sync{Events: []Event{
			{Seq: 43, Kind: KindClipCreated, ClipID: ptr(fxClipID2), Envelope: &image},
			{Seq: 47, Kind: KindClipDeleted, ClipID: ptr(fxClipID)},
		}, Cursor: 47, More: true}},
		{"sync vacío", &Sync{Cursor: 47}},
		{"error de una petición", &Error{ID: 2, Code: CodeQuotaExceeded, Message: "cuota agotada"}},
		{"error de conexión", &Error{Code: CodeUnauthorized, Message: "sesión caducada"}},
	}
}

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	b, err := encMode.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func negativeFrames(t *testing.T) []struct {
	name, from string
	frame      []byte
	want       ErrorCode
} {
	t.Helper()
	text := envelopeText()
	hello := mustMarshal(t, &Hello{T: TypeHello, Cursor: 1})

	future := text
	future.V = 2
	v4 := text
	v4.ClipID = fxV4ID
	shortCK := text
	shortCK.WrappedCK = shortCK.WrappedCK[:WrappedKeySize-1]

	return []struct {
		name, from string
		frame      []byte
		want       ErrorCode
	}{
		{"no es un mapa CBOR", "any", []byte{0x01}, CodeMalformed},
		{"CBOR truncado", "any", hello[:len(hello)-1], CodeMalformed},
		{"datos sobrantes tras el mensaje", "any", append(append([]byte{}, hello...), 0x00), CodeMalformed},
		{"clave duplicada", "any", mustHex(t, "a26174656865"+"6c6c6f6174656568656c6c6f"), CodeMalformed},
		{"longitud indefinida", "any", mustHex(t, "bf617465"+"68656c6c6f"+"ff"), CodeMalformed},
		{"etiqueta CBOR", "any", append([]byte{0xc1}, hello...), CodeMalformed},
		{"sin campo t", "any", mustMarshal(t, map[string]any{"cursor": 1}), CodeUnknownType},
		{"tipo desconocido", "any", mustMarshal(t, map[string]any{"t": "clip.move"}), CodeUnknownType},
		{"tipo de servidor enviado por el cliente", "client", mustMarshal(t, &Ack{T: TypeAck, ID: 1, Seq: 1}), CodeUnexpectedType},
		{"cursor negativo", "any", mustMarshal(t, map[string]any{"t": "hello", "cursor": -1}), CodeInvalidField},
		{"clip_id de 15 bytes", "any", mustMarshal(t, map[string]any{"t": "clip.delete", "id": 1, "clip_id": fxClipID[:15]}), CodeInvalidField},
		{"clip_id no es UUIDv7", "any", mustMarshal(t, &ClipPut{T: TypeClipPut, ID: 1, Envelope: v4}), CodeInvalidField},
		{"wrapped_ck de 71 bytes", "any", mustMarshal(t, &ClipPut{T: TypeClipPut, ID: 1, Envelope: shortCK}), CodeInvalidField},
		{"clip.put sin id", "any", mustMarshal(t, &ClipPut{T: TypeClipPut, Envelope: text}), CodeInvalidField},
		{"versión de sobre no soportada", "any", mustMarshal(t, &ClipPut{T: TypeClipPut, ID: 1, Envelope: future}), CodeUnsupportedVersion},
	}
}

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// genericDecMode decodifica cualquier CBOR en tipos genéricos, sin pasar por
// los structs del paquete: así el lado "mensaje" del vector no depende del
// código que se está probando.
var genericDecMode, _ = cbor.DecOptions{
	DefaultMapType: reflect.TypeOf(map[string]any{}),
}.DecMode()

// toJSONValue convierte un valor CBOR genérico a JSON: los byte strings se
// escriben en hexadecimal.
func toJSONValue(v any) any {
	switch x := v.(type) {
	case []byte:
		return hex.EncodeToString(x)
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = toJSONValue(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = toJSONValue(val)
		}
		return out
	}
	return v
}

func messageJSON(t *testing.T, frame []byte) map[string]any {
	t.Helper()
	var generic map[string]any
	if err := genericDecMode.Unmarshal(frame, &generic); err != nil {
		t.Fatal(err)
	}
	return toJSONValue(generic).(map[string]any)
}

// canonicalJSON permite comparar mapas venidos de JSON (números como
// json.Number) con mapas construidos en Go (números enteros).
func canonicalJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var norm any
	if err := dec.Decode(&norm); err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(norm)
	return string(out)
}

func buildMessageVectors(t *testing.T) vectorFile {
	t.Helper()
	f := vectorFile{
		Operation:       "cbor-messages",
		ProtocolVersion: 1,
		Description: "Mensajes WebSocket del protocolo v1 en CBOR determinista (RFC 8949 §4.2.1). " +
			"Positivos: decode(cbor_hex) == message y encode(message) == cbor_hex. " +
			"Negativos: decodificar cbor_hex debe fallar con expect_error; from=client indica que lo recibe el servidor desde un cliente. " +
			"Campos binarios (UUID, wrapped_ck, payload) en hexadecimal; created_at y expires_at en ms Unix.",
	}
	for _, p := range positiveMessages() {
		frame, err := Encode(p.msg)
		if err != nil {
			t.Fatalf("%s: %v", p.name, err)
		}
		f.Vectors = append(f.Vectors, vector{
			Name:   p.name,
			Input:  map[string]any{"message": messageJSON(t, frame)},
			Output: map[string]any{"cbor_hex": hex.EncodeToString(frame)},
		})
	}
	for _, n := range negativeFrames(t) {
		f.Vectors = append(f.Vectors, vector{
			Name:        n.name,
			Input:       map[string]any{"cbor_hex": hex.EncodeToString(n.frame), "from": n.from},
			ExpectError: n.want,
		})
	}
	return f
}

func checkMessageVectors(t *testing.T, f vectorFile) {
	t.Helper()
	if len(f.Vectors) == 0 {
		t.Fatal("el archivo no tiene vectores")
	}
	for _, v := range f.Vectors {
		t.Run(v.Name, func(t *testing.T) {
			if v.ExpectError != "" {
				frame := mustHex(t, v.Input["cbor_hex"].(string))
				decode := Decode
				if v.Input["from"] == "client" {
					decode = DecodeFromClient
				}
				_, err := decode(frame)
				if got := CodeOf(err); got != v.ExpectError {
					t.Fatalf("error = %v (%s), quiero %s", err, got, v.ExpectError)
				}
				return
			}

			frame := mustHex(t, v.Output["cbor_hex"].(string))
			m, err := Decode(frame)
			if err != nil {
				t.Fatalf("Decode: %v", err)
			}
			if got, want := canonicalJSON(t, messageJSON(t, frame)), canonicalJSON(t, v.Input["message"]); got != want {
				t.Fatalf("mensaje distinto:\n got  %s\n want %s", got, want)
			}
			again, err := Encode(m)
			if err != nil {
				t.Fatalf("Encode: %v", err)
			}
			if !bytes.Equal(again, frame) {
				t.Fatalf("recodificación distinta:\n got  %x\n want %x", again, frame)
			}
		})
	}
}

// --- envelope-aad.json ---

func buildAADVectors(t *testing.T) vectorFile {
	t.Helper()
	f := vectorFile{
		Operation:       "envelope-aad",
		ProtocolVersion: 1,
		Description: "Datos asociados (AAD) con los que se cifra el payload de un clip: " +
			"CBOR determinista de {v, clip_id, device_id, account_id, has_blob}. UUIDs en hexadecimal.",
	}
	for _, c := range []struct {
		name string
		env  Envelope
	}{
		{"clip de texto sin blob", envelopeText()},
		{"clip de imagen con blob", envelopeImage()},
	} {
		aad, err := EnvelopeAAD(&c.env, fxAccountID)
		if err != nil {
			t.Fatal(err)
		}
		f.Vectors = append(f.Vectors, vector{
			Name: c.name,
			Input: map[string]any{
				"v":          c.env.V,
				"clip_id":    hex.EncodeToString(c.env.ClipID[:]),
				"device_id":  hex.EncodeToString(c.env.DeviceID[:]),
				"account_id": hex.EncodeToString(fxAccountID[:]),
				"has_blob":   c.env.HasBlob,
			},
			Output: map[string]any{"aad_hex": hex.EncodeToString(aad)},
		})
	}
	return f
}

func checkAADVectors(t *testing.T, f vectorFile) {
	t.Helper()
	if len(f.Vectors) == 0 {
		t.Fatal("el archivo no tiene vectores")
	}
	id := func(t *testing.T, key string, in map[string]any) uuid.UUID {
		u, err := uuid.FromBytes(mustHex(t, in[key].(string)))
		if err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		return u
	}
	for _, v := range f.Vectors {
		t.Run(v.Name, func(t *testing.T) {
			env := Envelope{
				V:        uint(v.Input["v"].(float64)),
				ClipID:   id(t, "clip_id", v.Input),
				DeviceID: id(t, "device_id", v.Input),
				HasBlob:  v.Input["has_blob"].(bool),
			}
			aad, err := EnvelopeAAD(&env, id(t, "account_id", v.Input))
			if err != nil {
				t.Fatal(err)
			}
			if got, want := hex.EncodeToString(aad), v.Output["aad_hex"].(string); got != want {
				t.Fatalf("aad = %s, quiero %s", got, want)
			}
		})
	}
}

// --- padding.json ---

// isoPad rellena con ISO/IEC 7816-4 (sodium_pad): 0x80 y ceros hasta size.
func isoPad(content []byte, size uint64) []byte {
	out := make([]byte, size)
	copy(out, content)
	out[len(content)] = 0x80
	return out
}

var paddingLengths = []int{0, 1, 5, 255, 256, 257, 1000, 4096, 59391, 59392, 1 << 20, MaxImageBytes}

func buildPaddingVectors(t *testing.T) vectorFile {
	t.Helper()
	f := vectorFile{
		Operation:       "padding",
		ProtocolVersion: 1,
		Description: "Cubetas de padding: padded_size = max(256, padme(content_len + 1)). " +
			"fits_inline indica si cabe en el sobre (padded_size <= 59392); si no, va como blob. " +
			"El relleno es ISO/IEC 7816-4 (sodium_pad): 0x80 y ceros. " +
			"Vectores con padded_size solo en input comprueban si una cubeta es válida.",
	}
	for _, n := range paddingLengths {
		b := PaddedSize(n)
		f.Vectors = append(f.Vectors, vector{
			Name:   fmt.Sprintf("contenido de %d bytes", n),
			Input:  map[string]any{"content_len": n},
			Output: map[string]any{"padded_size": b, "fits_inline": b <= MaxInlinePadded},
		})
	}
	content := []byte("hola")
	f.Vectors = append(f.Vectors, vector{
		Name:   "relleno de \"hola\"",
		Input:  map[string]any{"content_hex": hex.EncodeToString(content)},
		Output: map[string]any{"padded_hex": hex.EncodeToString(isoPad(content, PaddedSize(len(content))))},
	})
	for _, b := range []uint64{256, 272, 1024, 59392, 10747904, 255, 300, 1008, 16 << 20} {
		valid := IsPaddedSize(b)
		f.Vectors = append(f.Vectors, vector{
			Name:   fmt.Sprintf("cubeta %d", b),
			Input:  map[string]any{"padded_size": b},
			Output: map[string]any{"valid": valid},
		})
	}
	return f
}

func checkPaddingVectors(t *testing.T, f vectorFile) {
	t.Helper()
	for _, v := range f.Vectors {
		t.Run(v.Name, func(t *testing.T) {
			switch {
			case v.Input["content_len"] != nil:
				n := int(v.Input["content_len"].(float64))
				b := PaddedSize(n)
				if want := uint64(v.Output["padded_size"].(float64)); b != want {
					t.Fatalf("padded_size = %d, quiero %d", b, want)
				}
				if want := v.Output["fits_inline"].(bool); (b <= MaxInlinePadded) != want {
					t.Fatalf("fits_inline distinto")
				}
			case v.Input["content_hex"] != nil:
				content := mustHex(t, v.Input["content_hex"].(string))
				got := hex.EncodeToString(isoPad(content, PaddedSize(len(content))))
				if got != v.Output["padded_hex"].(string) {
					t.Fatalf("padded_hex distinto")
				}
			default:
				b := uint64(v.Input["padded_size"].(float64))
				if IsPaddedSize(b) != v.Output["valid"].(bool) {
					t.Fatalf("IsPaddedSize(%d) distinto", b)
				}
			}
		})
	}
}

// --- pairing.json ---

const pairingOrigin = "https://wowclip.example"

func buildPairingVectors(t *testing.T) vectorFile {
	t.Helper()
	f := vectorFile{
		Operation:       "pairing-qr",
		ProtocolVersion: 1,
		Description: "QR de emparejamiento: url = origin + \"/pair#\" + fragment, con fragment = \"1.\" + base64url sin relleno de (session_id || device_pub). " +
			"code = BLAKE2b-256(\"wowclip-pair-v1\" || session_id || device_pub), primeros 4 bytes big-endian mod 1 000 000, 6 dígitos. " +
			"Negativos: parsear fragment debe fallar.",
	}
	second := PairingQR{SessionID: uuid.MustParse("9b2f6d1e-3c4a-4e8b-a1c2-d3e4f5a6b7c8")}
	copy(second.DevicePub[:], pattern(KeySize, 0xe0))
	for _, c := range []struct {
		name string
		q    PairingQR
	}{
		{"QR con clave de patrón 0x70", fxPairingQR()},
		{"QR con clave de patrón 0xe0", second},
	} {
		f.Vectors = append(f.Vectors, vector{
			Name: c.name,
			Input: map[string]any{
				"origin":         pairingOrigin,
				"session_id":     hex.EncodeToString(c.q.SessionID[:]),
				"device_pub_hex": hex.EncodeToString(c.q.DevicePub[:]),
			},
			Output: map[string]any{"fragment": c.q.Fragment(), "url": c.q.URL(pairingOrigin), "code": c.q.Code()},
		})
	}
	v7 := fxPairingQR()
	v7.SessionID = fxClipID
	good := fxPairingQR().Fragment()
	for _, n := range []struct{ name, fragment string }{
		{"versión desconocida", "2" + good[1:]},
		{"longitud incorrecta", good[:40]},
		{"base64 con relleno", good + "=="},
		{"session_id no es UUIDv4", v7.Fragment()},
	} {
		f.Vectors = append(f.Vectors, vector{
			Name:        n.name,
			Input:       map[string]any{"fragment": n.fragment},
			ExpectError: "invalid_qr",
		})
	}
	return f
}

func checkPairingVectors(t *testing.T, f vectorFile) {
	t.Helper()
	for _, v := range f.Vectors {
		t.Run(v.Name, func(t *testing.T) {
			if v.ExpectError != "" {
				if _, err := ParsePairingFragment(v.Input["fragment"].(string)); !errors.Is(err, ErrPairingQR) {
					t.Fatalf("err = %v", err)
				}
				return
			}
			q, err := ParsePairingFragment(v.Output["fragment"].(string))
			if err != nil {
				t.Fatal(err)
			}
			if got := hex.EncodeToString(q.SessionID[:]); got != v.Input["session_id"] {
				t.Fatalf("session_id = %s", got)
			}
			if got := hex.EncodeToString(q.DevicePub[:]); got != v.Input["device_pub_hex"] {
				t.Fatalf("device_pub = %s", got)
			}
			if got := q.URL(v.Input["origin"].(string)); got != v.Output["url"] {
				t.Fatalf("url = %s", got)
			}
			if got := q.Code(); got != v.Output["code"] {
				t.Fatalf("code = %s, quiero %s", got, v.Output["code"])
			}
		})
	}
}

// --- lectura y escritura ---

func TestVectors(t *testing.T) {
	files := []struct {
		name  string
		build func(*testing.T) vectorFile
		check func(*testing.T, vectorFile)
	}{
		{"cbor-messages.json", buildMessageVectors, checkMessageVectors},
		{"envelope-aad.json", buildAADVectors, checkAADVectors},
		{"padding.json", buildPaddingVectors, checkPaddingVectors},
		{"pairing.json", buildPairingVectors, checkPairingVectors},
	}
	for _, file := range files {
		t.Run(file.name, func(t *testing.T) {
			path := filepath.Join(vectorsDir, file.name)
			if *update {
				writeVectors(t, path, file.build(t))
			}
			file.check(t, readVectors(t, path))
		})
	}
}

func writeVectors(t *testing.T, path string, f vectorFile) {
	t.Helper()
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(b, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("escrito %s (%d vectores)", path, len(f.Vectors))
}

func readVectors(t *testing.T, path string) vectorFile {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (¿falta generar con -update?)", err)
	}
	var f vectorFile
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	if f.ProtocolVersion != 1 {
		t.Fatalf("%s: protocol_version = %d", path, f.ProtocolVersion)
	}
	return f
}
