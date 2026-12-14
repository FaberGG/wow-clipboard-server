// Package blob genera URLs firmadas para subir y descargar blobs cifrados en
// Cloudflare R2 a través de su API compatible con S3 (aws-sdk-go-v2).
// Los clientes suben y descargan directamente de R2; el servidor nunca ve los bytes.
package blob
