-- +goose Up
-- The raw BVN/NIN is needed to provision the reserved collection account when
-- an async provider webhook approves a verification. Store it AES-256-GCM
-- encrypted (same key derivation as destination account numbers); never store
-- the plaintext identifier.
ALTER TABLE kyc_records ADD COLUMN IF NOT EXISTS id_number_encrypted TEXT;

-- +goose Down
ALTER TABLE kyc_records DROP COLUMN IF EXISTS id_number_encrypted;
