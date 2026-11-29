ALTER TABLE transactions
    DROP CHECK chk_transactions_ai_confidence,
    DROP COLUMN ai_confidence;
