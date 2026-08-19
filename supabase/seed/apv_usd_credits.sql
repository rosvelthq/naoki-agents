/**
 * Base USD-to-credit policy: 1 credit = $0.10 USD.
 * usd_per_credit_scaled = 100_000 at scale_factor 1_000_000 → 0.10 major USD.
 * Equivalently: 1 USD = 10 credits.
 */
INSERT INTO apv_usd_credits (
    usd_per_credit_scaled, scale_factor, exclusive_to_model_id,
    effective_from, effective_to
) VALUES
    (100000, 1000000, NULL,
        to_timestamp('202604270000', 'YYYYMMDDHH24MI'), NULL);
