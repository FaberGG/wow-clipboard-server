// Package hub mantiene las conexiones WebSocket: una sala en memoria por cuenta,
// difusión de cambios a los dispositivos conectados y entrega desde el cursor.
//
// Escala a un solo nodo; para varios nodos se añadirá NATS como bus entre hubs.
package hub
