package protocol

import "github.com/google/uuid"

// Versiones.
const (
	// Subprotocol es el valor de Sec-WebSocket-Protocol que negocian cliente y servidor.
	Subprotocol = "wowclip.v1"
	// EnvelopeVersion es la versión actual del formato del sobre (campo v).
	EnvelopeVersion = 1
)

// Tamaños criptográficos (XChaCha20-Poly1305 con el nonce antepuesto).
const (
	KeySize   = 32
	NonceSize = 24
	TagSize   = 16
	// WrappedKeySize es el tamaño de una clave de 32 bytes envuelta: nonce || ciphertext || tag.
	WrappedKeySize = NonceSize + KeySize + TagSize
	// CiphertextOverhead es lo que añade el cifrado a cualquier texto plano.
	CiphertextOverhead = NonceSize + TagSize
)

// Límites (RNF-15).
const (
	// MaxFrameSize es el tamaño máximo de un frame WebSocket, en ambos sentidos.
	MaxFrameSize = 64 * 1024
	// MaxInlinePadded es la mayor cubeta de padding que cabe dentro del sobre
	// (58 KiB). Si el contenido no cabe, el original va como blob (has_blob) y
	// payload lleva solo metadatos y, si procede, la miniatura o un extracto.
	MaxInlinePadded = 59392
	// MaxInlinePayload es el tamaño máximo de payload: la mayor cubeta más el
	// overhead del cifrado. Deja margen para la cabecera dentro de un frame.
	MaxInlinePayload = MaxInlinePadded + CiphertextOverhead
	// MaxTextBytes es el tamaño máximo de un texto descifrado.
	MaxTextBytes = 1 << 20
	// MaxImageBytes es el tamaño máximo de una imagen original.
	MaxImageBytes = 10 << 20
	// AccountQuotaBytes es la cuota por defecto de una cuenta.
	AccountQuotaBytes = 500 << 20
	// MaxSyncEvents es el número máximo de eventos en un mensaje sync.
	MaxSyncEvents = 256
)

// Type identifica el tipo de mensaje (campo t).
type Type string

// Mensajes del cliente al servidor.
const (
	TypeHello      Type = "hello"
	TypeClipPut    Type = "clip.put"
	TypeClipDelete Type = "clip.delete"
	TypeClipPin    Type = "clip.pin"
)

// Mensajes del servidor al cliente.
const (
	TypeSync  Type = "sync"
	TypeAck   Type = "ack"
	TypeEvent Type = "event"
	TypeError Type = "error"
)

// FromClient indica si el tipo es uno que el cliente puede enviar.
func (t Type) FromClient() bool {
	switch t {
	case TypeHello, TypeClipPut, TypeClipDelete, TypeClipPin:
		return true
	}
	return false
}

// EventKind es la clase de un cambio en el registro de la cuenta.
type EventKind string

const (
	KindClipCreated   EventKind = "clip.created"
	KindClipDeleted   EventKind = "clip.deleted"
	KindClipPinned    EventKind = "clip.pinned"
	KindDeviceRevoked EventKind = "device.revoked"
)

// Envelope es el sobre de un clip. Los campos de cabecera son visibles para el
// servidor; WrappedCK y Payload son opacos (cifrados en el cliente).
type Envelope struct {
	V          uint      `cbor:"v"`
	ClipID     uuid.UUID `cbor:"clip_id"`     // UUIDv7 generado en el cliente
	DeviceID   uuid.UUID `cbor:"device_id"`   // dispositivo que creó el clip
	CreatedAt  int64     `cbor:"created_at"`  // milisegundos Unix
	SizeBucket uint32    `cbor:"size_bucket"` // tamaño con padding del contenido (inline o blob)
	HasBlob    bool      `cbor:"has_blob"`
	ExpiresAt  *int64    `cbor:"expires_at"` // milisegundos Unix; nil = nunca (se codifica null)
	WrappedCK  []byte    `cbor:"wrapped_ck"` // XChaCha20-Poly1305(AK, CK)
	Payload    []byte    `cbor:"payload"`    // XChaCha20-Poly1305(CK, contenido)
}

// Event es un cambio en el registro de la cuenta. Se envía solo (mensaje event)
// o en lote (mensaje sync).
type Event struct {
	Seq      uint64     `cbor:"seq"`
	Kind     EventKind  `cbor:"kind"`
	ClipID   *uuid.UUID `cbor:"clip_id,omitempty"`   // eventos clip.*
	DeviceID *uuid.UUID `cbor:"device_id,omitempty"` // device.revoked
	Pinned   *bool      `cbor:"pinned,omitempty"`    // clip.pinned
	Envelope *Envelope  `cbor:"envelope,omitempty"`  // clip.created
}

// Message es cualquier mensaje del protocolo.
type Message interface {
	// Type devuelve el tipo del mensaje.
	Type() Type
	// stamp fija el campo t antes de codificar.
	stamp()
	// validate comprueba las reglas de forma del mensaje.
	validate() error
}

// Hello abre la sesión: el cliente indica la última secuencia que vio.
type Hello struct {
	T      Type   `cbor:"t"`
	Cursor uint64 `cbor:"cursor"`
}

// ClipPut publica un clip. Es idempotente por Envelope.ClipID.
type ClipPut struct {
	T        Type     `cbor:"t"`
	ID       uint64   `cbor:"id"` // correlación petición/respuesta, ≥ 1
	Envelope Envelope `cbor:"envelope"`
}

// ClipDelete borra un clip (deja un tombstone).
type ClipDelete struct {
	T      Type      `cbor:"t"`
	ID     uint64    `cbor:"id"`
	ClipID uuid.UUID `cbor:"clip_id"`
}

// ClipPin fija o suelta un clip.
type ClipPin struct {
	T      Type      `cbor:"t"`
	ID     uint64    `cbor:"id"`
	ClipID uuid.UUID `cbor:"clip_id"`
	Pinned bool      `cbor:"pinned"`
}

// Sync entrega en lote los cambios posteriores al cursor del cliente.
type Sync struct {
	T      Type    `cbor:"t"`
	Events []Event `cbor:"events"`
	Cursor uint64  `cbor:"cursor"` // última secuencia incluida
	More   bool    `cbor:"more"`   // quedan más lotes
}

// Ack confirma una petición del cliente con la secuencia asignada.
type Ack struct {
	T   Type   `cbor:"t"`
	ID  uint64 `cbor:"id"`
	Seq uint64 `cbor:"seq"`
}

// EventMessage difunde un cambio en tiempo real.
type EventMessage struct {
	T Type `cbor:"t"`
	Event
}

// Error informa de un fallo de una petición (ID ≥ 1) o de la conexión (ID = 0).
type Error struct {
	T       Type      `cbor:"t"`
	ID      uint64    `cbor:"id,omitempty"`
	Code    ErrorCode `cbor:"code"`
	Message string    `cbor:"message"`
}

func (*Hello) Type() Type        { return TypeHello }
func (*ClipPut) Type() Type      { return TypeClipPut }
func (*ClipDelete) Type() Type   { return TypeClipDelete }
func (*ClipPin) Type() Type      { return TypeClipPin }
func (*Sync) Type() Type         { return TypeSync }
func (*Ack) Type() Type          { return TypeAck }
func (*EventMessage) Type() Type { return TypeEvent }
func (*Error) Type() Type        { return TypeError }

func (m *Hello) stamp()      { m.T = TypeHello }
func (m *ClipPut) stamp()    { m.T = TypeClipPut }
func (m *ClipDelete) stamp() { m.T = TypeClipDelete }
func (m *ClipPin) stamp()    { m.T = TypeClipPin }
func (m *Sync) stamp() {
	m.T = TypeSync
	if m.Events == nil {
		m.Events = []Event{} // se codifica [] y no null
	}
}
func (m *Ack) stamp()          { m.T = TypeAck }
func (m *EventMessage) stamp() { m.T = TypeEvent }
func (m *Error) stamp()        { m.T = TypeError }

// newMessage devuelve un mensaje vacío del tipo indicado, o nil si no existe.
func newMessage(t Type) Message {
	switch t {
	case TypeHello:
		return &Hello{}
	case TypeClipPut:
		return &ClipPut{}
	case TypeClipDelete:
		return &ClipDelete{}
	case TypeClipPin:
		return &ClipPin{}
	case TypeSync:
		return &Sync{}
	case TypeAck:
		return &Ack{}
	case TypeEvent:
		return &EventMessage{}
	case TypeError:
		return &Error{}
	}
	return nil
}
