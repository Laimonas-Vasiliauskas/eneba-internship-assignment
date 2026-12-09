BEGIN;

ALTER TABLE order_items
    ADD CONSTRAINT order_items_id_offer_id_key UNIQUE (id, offer_id);

ALTER TABLE digital_keys
    ADD CONSTRAINT digital_keys_order_item_offer_fkey
        FOREIGN KEY (order_item_id, offer_id)
        REFERENCES order_items (id, offer_id)
        ON DELETE RESTRICT;

COMMIT;