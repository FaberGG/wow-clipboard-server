-- Consultas de cuentas. sqlc genera el código Go en internal/store/db.

-- name: GetAccountByEmail :one
SELECT * FROM accounts
WHERE lower(email) = lower(sqlc.arg(email));

-- name: GetAccountByID :one
SELECT * FROM accounts
WHERE id = sqlc.arg(id);

-- name: NextSeq :one
-- Reserva el siguiente número de secuencia de la cuenta. Llamar dentro de la
-- misma transacción que escribe el cambio.
UPDATE accounts
SET next_seq = next_seq + 1, updated_at = now()
WHERE id = sqlc.arg(id)
RETURNING next_seq - 1 AS seq;
