/**
 * Base USD-to-credit policy: 1 USD = 0.01 credits.
 * usd_per_credit = 100 USD (scale_factor 1_000_000).
 */
INSERT INTO apv_usd_credits (
    usd_per_credit_scaled, scale_factor, exclusive_to_model_id,
    effective_from, effective_to
) VALUES
    (100000000, 1000000, NULL,
        to_timestamp('202604270000', 'YYYYMMDDHH24MI'), NULL);
