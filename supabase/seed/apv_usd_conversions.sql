/**
 * Initial USD conversion revision
 */
INSERT INTO apv_usd_conversions (
    currency, conversion_rate_scaled, scale_factor, effective_from, effective_to
) VALUES
    ('USD', 1000000, 1000000,
        to_timestamp('202604270000', 'YYYYMMDDHH24MI'), NULL);
