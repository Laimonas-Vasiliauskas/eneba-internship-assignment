BEGIN;

ALTER TABLE orders
    ADD COLUMN idempotency_key UUID,
    ADD COLUMN idempotency_request_hash BYTEA,
    ADD CONSTRAINT orders_idempotency_metadata_check CHECK (
        (idempotency_key IS NULL AND idempotency_request_hash IS NULL)
        OR (
            idempotency_key IS NOT NULL
            AND idempotency_request_hash IS NOT NULL
            AND octet_length(idempotency_request_hash) = 32
        )
    ),
    ADD CONSTRAINT orders_user_id_idempotency_key_key UNIQUE (user_id, idempotency_key);

COMMIT;