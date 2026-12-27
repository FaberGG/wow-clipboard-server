package protocol

import (
	"fmt"

	"github.com/google/uuid"
)

// Validate comprueba la forma del sobre. No puede comprobar su contenido, que
// está cifrado: solo versión, identificadores, tiempos y tamaños.
func (e *Envelope) Validate() error {
	if e.V != EnvelopeVersion {
		return &DecodeError{Code: CodeUnsupportedVersion, Field: "envelope.v", Err: fmt.Errorf("versión %d", e.V)}
	}
	if e.ClipID.Version() != 7 {
		return invalid("envelope.clip_id", "debe ser un UUIDv7")
	}
	if e.DeviceID == uuid.Nil {
		return invalid("envelope.device_id", "vacío")
	}
	if e.CreatedAt <= 0 {
		return invalid("envelope.created_at", "debe ser positivo")
	}
	if e.ExpiresAt != nil && *e.ExpiresAt <= e.CreatedAt {
		return invalid("envelope.expires_at", "debe ser posterior a created_at")
	}
	if len(e.WrappedCK) != WrappedKeySize {
		return invalid("envelope.wrapped_ck", "%d bytes, se esperaban %d", len(e.WrappedCK), WrappedKeySize)
	}
	if len(e.Payload) > MaxInlinePayload {
		return invalid("envelope.payload", "%d bytes, máximo %d: el contenido debe ir como blob", len(e.Payload), MaxInlinePayload)
	}
	padded := uint64(max(0, len(e.Payload)-CiphertextOverhead))
	if !IsPaddedSize(padded) {
		return invalid("envelope.payload", "%d bytes: el contenido cifrado debe medir una cubeta de padding", padded)
	}
	sb := uint64(e.SizeBucket)
	switch {
	case !e.HasBlob && sb != padded:
		return invalid("envelope.size_bucket", "%d, debe ser %d (tamaño del payload sin cifrado)", sb, padded)
	case e.HasBlob && (!IsPaddedSize(sb) || sb > MaxBlobPadded):
		return invalid("envelope.size_bucket", "%d no es una cubeta de blob válida", sb)
	}
	return nil
}

// Validate comprueba que el evento tiene los campos que exige su clase.
func (e *Event) Validate() error {
	if e.Seq == 0 {
		return invalid("seq", "debe ser ≥ 1")
	}
	switch e.Kind {
	case KindClipCreated:
		if e.ClipID == nil || e.Envelope == nil {
			return invalid("envelope", "clip.created requiere clip_id y envelope")
		}
		if *e.ClipID != e.Envelope.ClipID {
			return invalid("clip_id", "no coincide con envelope.clip_id")
		}
		return e.Envelope.Validate()
	case KindClipDeleted:
		if e.ClipID == nil {
			return invalid("clip_id", "clip.deleted requiere clip_id")
		}
	case KindClipPinned:
		if e.ClipID == nil || e.Pinned == nil {
			return invalid("pinned", "clip.pinned requiere clip_id y pinned")
		}
	case KindDeviceRevoked:
		if e.DeviceID == nil {
			return invalid("device_id", "device.revoked requiere device_id")
		}
	default:
		return invalid("kind", "%q desconocido", e.Kind)
	}
	return nil
}

func validRequestID(id uint64) error {
	if id == 0 {
		return invalid("id", "debe ser ≥ 1")
	}
	return nil
}

func (m *Hello) validate() error { return nil }

func (m *ClipPut) validate() error {
	if err := validRequestID(m.ID); err != nil {
		return err
	}
	return m.Envelope.Validate()
}

func (m *ClipDelete) validate() error {
	if err := validRequestID(m.ID); err != nil {
		return err
	}
	if m.ClipID == uuid.Nil {
		return invalid("clip_id", "vacío")
	}
	return nil
}

func (m *ClipPin) validate() error {
	if err := validRequestID(m.ID); err != nil {
		return err
	}
	if m.ClipID == uuid.Nil {
		return invalid("clip_id", "vacío")
	}
	return nil
}

func (m *Sync) validate() error {
	var prev uint64
	for i := range m.Events {
		if err := m.Events[i].Validate(); err != nil {
			return err
		}
		if m.Events[i].Seq <= prev {
			return invalid("events", "las secuencias deben ser crecientes")
		}
		prev = m.Events[i].Seq
	}
	if len(m.Events) > 0 && m.Cursor != prev {
		return invalid("cursor", "debe ser la secuencia del último evento")
	}
	return nil
}

func (m *Ack) validate() error {
	if err := validRequestID(m.ID); err != nil {
		return err
	}
	if m.Seq == 0 {
		return invalid("seq", "debe ser ≥ 1")
	}
	return nil
}

func (m *EventMessage) validate() error { return m.Event.Validate() }

func (m *Error) validate() error {
	if m.Code == "" {
		return invalid("code", "vacío")
	}
	return nil
}
