package protocol

import (
	"bytes"
	"errors"
	"reflect"
	"testing"

	"github.com/google/uuid"
)

func TestRoundTrip(t *testing.T) {
	text, image := envelopeText(), envelopeImage()
	msgs := []Message{
		&Hello{Cursor: 42},
		&ClipPut{ID: 1, Envelope: text},
		&ClipPut{ID: 2, Envelope: image},
		&ClipDelete{ID: 3, ClipID: fxClipID},
		&ClipPin{ID: 4, ClipID: fxClipID, Pinned: true},
		&Ack{ID: 1, Seq: 7},
		&EventMessage{Event: Event{Seq: 7, Kind: KindClipCreated, ClipID: ptr(fxClipID), Envelope: &text}},
		&EventMessage{Event: Event{Seq: 8, Kind: KindDeviceRevoked, DeviceID: ptr(fxDeviceID2)}},
		&Sync{Events: []Event{
			{Seq: 7, Kind: KindClipCreated, ClipID: ptr(fxClipID), Envelope: &text},
			{Seq: 9, Kind: KindClipPinned, ClipID: ptr(fxClipID), Pinned: ptr(false)},
		}, Cursor: 9, More: true},
		&Error{ID: 2, Code: CodeQuotaExceeded, Message: "cuota agotada"},
	}
	for _, m := range msgs {
		t.Run(string(m.Type()), func(t *testing.T) {
			frame, err := Encode(m)
			if err != nil {
				t.Fatalf("Encode: %v", err)
			}
			got, err := Decode(frame)
			if err != nil {
				t.Fatalf("Decode: %v", err)
			}
			if !reflect.DeepEqual(got, m) {
				t.Fatalf("ida y vuelta distinta:\n got  %#v\n want %#v", got, m)
			}
			again, _ := Encode(got)
			if !bytes.Equal(again, frame) {
				t.Fatal("la recodificación no es idéntica: la codificación no es determinista")
			}
		})
	}
}

func TestEncodeFijaElTipo(t *testing.T) {
	frame, err := Encode(&Hello{T: "otro", Cursor: 1})
	if err != nil {
		t.Fatal(err)
	}
	m, err := Decode(frame)
	if err != nil {
		t.Fatal(err)
	}
	if m.Type() != TypeHello {
		t.Fatalf("tipo = %s", m.Type())
	}
}

func TestUUIDComoByteString(t *testing.T) {
	frame, err := Encode(&ClipDelete{ID: 1, ClipID: fxClipID})
	if err != nil {
		t.Fatal(err)
	}
	// 0x50 = byte string de 16 bytes en CBOR.
	want := append([]byte{0x50}, fxClipID[:]...)
	if !bytes.Contains(frame, want) {
		t.Fatalf("el UUID no se codificó como byte string de 16 bytes: %x", frame)
	}
}

func TestExpiresAtNuloSeCodificaComoNull(t *testing.T) {
	env := envelopeImage()
	frame, err := Encode(&ClipPut{ID: 1, Envelope: env})
	if err != nil {
		t.Fatal(err)
	}
	// "expires_at" (0x6a + 10 bytes) seguido de null (0xf6).
	want := append([]byte{0x6a}, append([]byte("expires_at"), 0xf6)...)
	if !bytes.Contains(frame, want) {
		t.Fatalf("expires_at nulo no aparece como null: %x", frame)
	}
}

func TestSyncSinEventosSeCodificaComoArrayVacio(t *testing.T) {
	frame, err := Encode(&Sync{Cursor: 0})
	if err != nil {
		t.Fatal(err)
	}
	// "events" (0x66 + 6 bytes) seguido de array vacío (0x80).
	want := append([]byte{0x66}, append([]byte("events"), 0x80)...)
	if !bytes.Contains(frame, want) {
		t.Fatalf("events vacío no aparece como []: %x", frame)
	}
}

func TestCamposDesconocidosSeIgnoran(t *testing.T) {
	frame, err := encMode.Marshal(map[string]any{"t": "hello", "cursor": 5, "futuro": "x"})
	if err != nil {
		t.Fatal(err)
	}
	m, err := Decode(frame)
	if err != nil {
		t.Fatalf("un campo desconocido no debería romper la decodificación: %v", err)
	}
	if m.(*Hello).Cursor != 5 {
		t.Fatalf("cursor = %d", m.(*Hello).Cursor)
	}
}

func TestFrameDemasiadoGrande(t *testing.T) {
	_, err := Decode(make([]byte, MaxFrameSize+1))
	if CodeOf(err) != CodeFrameTooLarge {
		t.Fatalf("código = %s, quiero %s", CodeOf(err), CodeFrameTooLarge)
	}

	// Un sync con muchos sobres supera el frame: Encode debe negarse.
	env := envelopeText()
	env.Payload = pattern(MaxInlinePayload, 0)
	env.SizeBucket = MaxInlinePadded
	events := make([]Event, 2)
	for i := range events {
		events[i] = Event{Seq: uint64(i + 1), Kind: KindClipCreated, ClipID: ptr(env.ClipID), Envelope: &env}
	}
	_, err = Encode(&Sync{Events: events, Cursor: 2})
	if CodeOf(err) != CodeFrameTooLarge {
		t.Fatalf("Encode de un sync enorme: código = %s, quiero %s", CodeOf(err), CodeFrameTooLarge)
	}
}

func TestDecodeFromClient(t *testing.T) {
	ack, _ := Encode(&Ack{ID: 1, Seq: 1})
	if _, err := DecodeFromClient(ack); CodeOf(err) != CodeUnexpectedType {
		t.Fatalf("ack desde el cliente: código = %s, quiero %s", CodeOf(err), CodeUnexpectedType)
	}
	hello, _ := Encode(&Hello{})
	if _, err := DecodeFromClient(hello); err != nil {
		t.Fatalf("hello desde el cliente: %v", err)
	}
}

func TestValidacionDelSobre(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Envelope)
		want   ErrorCode
	}{
		{"versión futura", func(e *Envelope) { e.V = 2 }, CodeUnsupportedVersion},
		{"clip_id v4", func(e *Envelope) { e.ClipID = fxV4ID }, CodeInvalidField},
		{"device_id vacío", func(e *Envelope) { e.DeviceID = uuid.Nil }, CodeInvalidField},
		{"created_at cero", func(e *Envelope) { e.CreatedAt = 0 }, CodeInvalidField},
		{"size_bucket distinto del payload", func(e *Envelope) { e.SizeBucket = 512 }, CodeInvalidField},
		{"payload fuera de cubeta", func(e *Envelope) { e.Payload = pattern(300+CiphertextOverhead, 0) }, CodeInvalidField},
		{"blob con cubeta no válida", func(e *Envelope) { e.HasBlob, e.SizeBucket = true, 300 }, CodeInvalidField},
		{"blob mayor que el máximo", func(e *Envelope) { e.HasBlob, e.SizeBucket = true, 16<<20 }, CodeInvalidField},
		{"caduca antes de crearse", func(e *Envelope) { e.ExpiresAt = ptr(e.CreatedAt) }, CodeInvalidField},
		{"wrapped_ck corta", func(e *Envelope) { e.WrappedCK = e.WrappedCK[:WrappedKeySize-1] }, CodeInvalidField},
		{"payload solo overhead", func(e *Envelope) { e.Payload = pattern(CiphertextOverhead, 0) }, CodeInvalidField},
		{"payload demasiado grande", func(e *Envelope) { e.Payload = pattern(MaxInlinePayload+1, 0) }, CodeInvalidField},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := envelopeText()
			tt.mutate(&env)
			if got := CodeOf(env.Validate()); got != tt.want {
				t.Fatalf("código = %s, quiero %s", got, tt.want)
			}
		})
	}

	for _, env := range []Envelope{envelopeText(), envelopeImage()} {
		if err := env.Validate(); err != nil {
			t.Fatalf("el sobre de referencia debería ser válido: %v", err)
		}
	}
}

func TestValidacionDeMensajes(t *testing.T) {
	text := envelopeText()
	tests := []struct {
		name string
		msg  Message
	}{
		{"clip.put sin id", &ClipPut{Envelope: text}},
		{"clip.delete sin clip_id", &ClipDelete{ID: 1}},
		{"clip.pin sin id", &ClipPin{ClipID: fxClipID}},
		{"ack sin seq", &Ack{ID: 1}},
		{"error sin código", &Error{Message: "x"}},
		{"evento con seq 0", &EventMessage{Event: Event{Kind: KindClipDeleted, ClipID: ptr(fxClipID)}}},
		{"evento de clase desconocida", &EventMessage{Event: Event{Seq: 1, Kind: "clip.moved", ClipID: ptr(fxClipID)}}},
		{"clip.created sin sobre", &EventMessage{Event: Event{Seq: 1, Kind: KindClipCreated, ClipID: ptr(fxClipID)}}},
		{"clip.created con clip_id distinto", &EventMessage{Event: Event{Seq: 1, Kind: KindClipCreated, ClipID: ptr(fxClipID2), Envelope: &text}}},
		{"clip.pinned sin pinned", &EventMessage{Event: Event{Seq: 1, Kind: KindClipPinned, ClipID: ptr(fxClipID)}}},
		{"device.revoked sin device_id", &EventMessage{Event: Event{Seq: 1, Kind: KindDeviceRevoked}}},
		{"sync con secuencias no crecientes", &Sync{Events: []Event{
			{Seq: 5, Kind: KindClipDeleted, ClipID: ptr(fxClipID)},
			{Seq: 5, Kind: KindClipDeleted, ClipID: ptr(fxClipID2)},
		}, Cursor: 5}},
		{"sync con cursor incoherente", &Sync{Events: []Event{
			{Seq: 5, Kind: KindClipDeleted, ClipID: ptr(fxClipID)},
		}, Cursor: 9}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			frame, err := Encode(tt.msg)
			if err != nil {
				t.Fatalf("Encode: %v", err)
			}
			_, err = Decode(frame)
			var de *DecodeError
			if !errors.As(err, &de) || de.Code != CodeInvalidField {
				t.Fatalf("error = %v, quiero %s", err, CodeInvalidField)
			}
		})
	}
}
