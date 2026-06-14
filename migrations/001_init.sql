-- migrations/001_init.sql
-- Initial schema for bank service REST API

CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- ========================
-- Table: users
-- ========================
CREATE TABLE IF NOT EXISTS users (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username        VARCHAR(50)  NOT NULL UNIQUE,
    email           VARCHAR(255) NOT NULL UNIQUE,
    password_hash   VARCHAR(255) NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ========================
-- Table: accounts
-- ========================
CREATE TABLE IF NOT EXISTS accounts (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    currency        VARCHAR(3) NOT NULL DEFAULT 'RUB' CHECK (currency = 'RUB'),
    balance         NUMERIC(18,2) NOT NULL DEFAULT 0 CHECK (balance >= 0),
    account_number  VARCHAR(34) NOT NULL UNIQUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_accounts_user_id ON accounts(user_id);

-- ========================
-- Table: cards
-- ========================
-- Card number and expiry are stored PGP-encrypted (bytea).
-- CVV is stored as a bcrypt hash (cannot be decrypted, only verified).
-- card_number_hmac is used for integrity verification / lookup.
CREATE TABLE IF NOT EXISTS cards (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id          UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    card_number_enc     BYTEA NOT NULL,
    card_number_hmac    VARCHAR(64) NOT NULL,
    expiry_enc          BYTEA NOT NULL,
    cvv_hash            VARCHAR(255) NOT NULL,
    cardholder_name     VARCHAR(100) NOT NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_cards_account_id ON cards(account_id);
CREATE INDEX IF NOT EXISTS idx_cards_hmac ON cards(card_number_hmac);

-- ========================
-- Table: transactions
-- ========================
CREATE TABLE IF NOT EXISTS transactions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id      UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    related_account_id UUID REFERENCES accounts(id) ON DELETE SET NULL,
    type            VARCHAR(20) NOT NULL CHECK (type IN ('deposit','withdrawal','transfer_in','transfer_out','credit_payment','penalty')),
    amount          NUMERIC(18,2) NOT NULL CHECK (amount > 0),
    description     TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_transactions_account_id ON transactions(account_id);
CREATE INDEX IF NOT EXISTS idx_transactions_created_at ON transactions(created_at);

-- ========================
-- Table: credits
-- ========================
CREATE TABLE IF NOT EXISTS credits (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id      UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    principal       NUMERIC(18,2) NOT NULL CHECK (principal > 0),
    interest_rate   NUMERIC(7,4) NOT NULL, -- annual percentage rate, e.g. 21.0000
    term_months     INTEGER NOT NULL CHECK (term_months > 0),
    monthly_payment NUMERIC(18,2) NOT NULL,
    status          VARCHAR(20) NOT NULL DEFAULT 'active' CHECK (status IN ('active','closed','defaulted')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_credits_account_id ON credits(account_id);

-- ========================
-- Table: payment_schedules
-- ========================
CREATE TABLE IF NOT EXISTS payment_schedules (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    credit_id       UUID NOT NULL REFERENCES credits(id) ON DELETE CASCADE,
    payment_number  INTEGER NOT NULL,
    due_date        DATE NOT NULL,
    amount_due      NUMERIC(18,2) NOT NULL,
    principal_part  NUMERIC(18,2) NOT NULL,
    interest_part   NUMERIC(18,2) NOT NULL,
    penalty         NUMERIC(18,2) NOT NULL DEFAULT 0,
    status          VARCHAR(20) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','paid','overdue')),
    paid_at         TIMESTAMPTZ,
    UNIQUE(credit_id, payment_number)
);

CREATE INDEX IF NOT EXISTS idx_payment_schedules_credit_id ON payment_schedules(credit_id);
CREATE INDEX IF NOT EXISTS idx_payment_schedules_due_date ON payment_schedules(due_date);
CREATE INDEX IF NOT EXISTS idx_payment_schedules_status ON payment_schedules(status);
