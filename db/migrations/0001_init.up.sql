-- Esquema inicial de Wow Clipboard.
-- Regla: ninguna columna guarda contenido de clips en claro. wrapped_ck, payload
-- y las claves envueltas son bytes opacos cifrados en el cliente.
-- Requiere PostgreSQL 18+ (uuidv7()).

CREATE TABLE accounts (
    id                  uuid        PRIMARY KEY DEFAULT uuidv7(),
    email               text        NOT NULL,
    email_verified_at   timestamptz,
    -- HMAC-SHA256(pepper, clave_de_autenticación). La contraseña nunca llega al servidor.
    auth_hash           bytea       NOT NULL,
    -- Parámetros que el cliente necesita para volver a derivar la KEK.
    kdf_salt            bytea       NOT NULL,
    kdf_params          jsonb       NOT NULL,
    -- Clave de cuenta (AK) envuelta con la KEK y, opcionalmente, con el código de recuperación.
    wrapped_ak_kek      bytea       NOT NULL,
    wrapped_ak_recovery bytea,
    ak_version          integer     NOT NULL DEFAULT 1,
    quota_bytes         bigint      NOT NULL DEFAULT 524288000, -- 500 MB
    used_bytes          bigint      NOT NULL DEFAULT 0,
    -- Siguiente número de secuencia de cambios de la cuenta.
    next_seq            bigint      NOT NULL DEFAULT 1,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT accounts_used_bytes_check CHECK (used_bytes >= 0)
);

CREATE UNIQUE INDEX accounts_email_key ON accounts (lower(email));

CREATE TABLE devices (
    id           uuid        PRIMARY KEY DEFAULT uuidv7(),
    account_id   uuid        NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    name         text        NOT NULL,
    platform     text        NOT NULL CHECK (platform IN ('web', 'android')),
    x25519_pub   bytea       NOT NULL,
    ed25519_pub  bytea       NOT NULL,
    fcm_token    text,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz,
    revoked_at   timestamptz
);

CREATE INDEX devices_account_id_idx ON devices (account_id);

CREATE TABLE refresh_tokens (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    device_id  uuid        NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    -- Familia de rotación: reutilizar un token ya usado revoca toda la familia.
    family_id  uuid        NOT NULL,
    token_hash bytea       NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,
    revoked_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX refresh_tokens_device_id_idx ON refresh_tokens (device_id);
CREATE INDEX refresh_tokens_family_id_idx ON refresh_tokens (family_id);

CREATE TABLE email_codes (
    id          uuid        PRIMARY KEY DEFAULT uuidv7(),
    account_id  uuid        NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    purpose     text        NOT NULL CHECK (purpose IN ('verify_email', 'recover_access')),
    code_hash   bytea       NOT NULL,
    attempts    integer     NOT NULL DEFAULT 0,
    expires_at  timestamptz NOT NULL,
    consumed_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX email_codes_account_purpose_idx ON email_codes (account_id, purpose);

CREATE TABLE pairing_sessions (
    id                     uuid        PRIMARY KEY DEFAULT uuidv7(),
    -- Se rellena cuando un dispositivo autorizado escanea el QR.
    account_id             uuid        REFERENCES accounts (id) ON DELETE CASCADE,
    new_device_x25519_pub  bytea       NOT NULL,
    new_device_ed25519_pub bytea       NOT NULL,
    -- AK cifrada para la clave pública del nuevo dispositivo.
    wrapped_ak             bytea,
    approved_by_device_id  uuid        REFERENCES devices (id) ON DELETE SET NULL,
    expires_at             timestamptz NOT NULL,
    created_at             timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE clips (
    account_id       uuid        NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    -- UUIDv7 generado en el cliente: reenviar tras un corte no duplica.
    id               uuid        NOT NULL,
    device_id        uuid        REFERENCES devices (id) ON DELETE SET NULL,
    -- Secuencia del último cambio de este clip (alta, fijado o borrado).
    seq              bigint      NOT NULL,
    envelope_version smallint    NOT NULL,
    size_bucket      integer     NOT NULL,
    wrapped_ck       bytea,      -- NULL tras el borrado
    payload          bytea,      -- NULL tras el borrado
    blob_key         text,
    blob_size        bigint,
    pinned           boolean     NOT NULL DEFAULT false,
    expires_at       timestamptz,
    deleted_at       timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (account_id, id),
    CONSTRAINT clips_account_seq_key UNIQUE (account_id, seq),
    CONSTRAINT clips_tombstone_check CHECK (
        (deleted_at IS NULL AND wrapped_ck IS NOT NULL AND payload IS NOT NULL)
        OR (deleted_at IS NOT NULL AND wrapped_ck IS NULL AND payload IS NULL)
    )
);

-- Purga de caducados.
CREATE INDEX clips_expires_at_idx ON clips (expires_at)
    WHERE deleted_at IS NULL AND expires_at IS NOT NULL;
