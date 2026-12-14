// Package auth gestiona registro, login, tokens de sesión, verificación de correo
// y recuperación de acceso por correo (RF-01 a RF-05).
//
// El servidor nunca recibe la contraseña maestra: el cliente envía una clave de
// autenticación derivada con Argon2id y aquí solo se guarda HMAC-SHA256(pepper, clave).
package auth
