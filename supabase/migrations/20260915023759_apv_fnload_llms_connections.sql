/**
 * W3807 — dynamic LLM connections in apv_fnload_llms.
 *
 * - Discover connections from EXTERNALS:LLMS:{CONNECTION}:ADAPTER
 * - Publish EXTERNALS:LLMS_ENUM (stable UPPER ids, ordered)
 * - Widen connection property allowlist (ADAPTER, DEFAULT_MODEL, PROJECT, LOCATION, …)
 * - Reserve MODELS / ENUM as non-connection segments
 */
CREATE OR REPLACE FUNCTION apv_fnload_llms()
RETURNS TABLE (
    env_key TEXT,
    env_value TEXT,
    override BOOLEAN
)
LANGUAGE sql
STABLE
AS $function$
WITH

/**
 * runtime
 *
 * Use one instant for every effective-date decision in this load.
 */
runtime AS MATERIALIZED (
    SELECT CURRENT_TIMESTAMP AS loaded_at
),

/**
 * active_models
 *
 * Collect every model revision active at the load instant. Lifecycle dates are
 * administrative data; the loader must not choose a winner for overlaps.
 * env_model_key is sanitized {model}_{release}, not {key}.
 */
active_models AS MATERIALIZED (
    SELECT
        model.id,
        model.provider,
        model.model AS name,
        model.release,
        model.max_token_capacity,
        model.soft_capacity_limit_percentage,
        upper(trim(both '_' from regexp_replace(
            regexp_replace(model.model, '[^A-Za-z0-9]+', '_', 'g')
            || '_'
            || regexp_replace(model.release, '[^A-Za-z0-9]+', '_', 'g'),
            '_+', '_', 'g'
        ))) AS env_model_key
    FROM apv_llm_models model
    CROSS JOIN runtime
    WHERE model.published_at <= runtime.loaded_at
      AND (
          model.retired_at IS NULL
          OR model.retired_at > runtime.loaded_at
      )
),

/**
 * active_pricings
 *
 * Collect every active pricing window for each active model. Equivalent
 * overlapping windows remain visible and make publication fail as ambiguous.
 */
active_pricings AS MATERIALIZED (
    SELECT
        pricing.id,
        pricing.model_id,
        pricing.tier,
        pricing.cpm_ich_scaled,
        pricing.cpm_icm_scaled,
        pricing.cpm_out_scaled,
        pricing.scale_factor,
        pricing.currency,
        pricing.utc_active_start,
        pricing.utc_active_end,
        pricing.prompt_tokens_from,
        pricing.prompt_tokens_to,
        pricing.effective_from,
        pricing.effective_to,
        upper(pricing.tier)
            || CASE
                WHEN pricing.utc_active_start IS NULL THEN ''
                ELSE '_' || to_char(pricing.utc_active_start, 'HH24MISS')
                    || '_' || to_char(pricing.utc_active_end, 'HH24MISS')
            END
            || CASE
                WHEN pricing.prompt_tokens_from = 0
                    AND pricing.prompt_tokens_to IS NULL THEN ''
                ELSE '_PT_' || pricing.prompt_tokens_from::TEXT
                    || '_' || COALESCE(pricing.prompt_tokens_to::TEXT, 'MAX')
            END AS env_pricing_key
    FROM apv_llm_model_pricings pricing
    JOIN active_models model
      ON model.id = pricing.model_id
    CROSS JOIN runtime
    WHERE pricing.effective_from <= runtime.loaded_at
      AND (
          pricing.effective_to IS NULL
          OR pricing.effective_to > runtime.loaded_at
      )
),

/**
 * model_enum_entries
 *
 * Publish the list of models available for each provider.
 */
model_enum_entries AS (
    SELECT
        'EXTERNALS:LLMS:'
            || upper(model.provider)
            || ':MODELS:ENUM' AS env_key,
        string_agg(
            model.env_model_key,
            ',' ORDER BY model.env_model_key
        ) AS env_value,
        false AS override
    FROM active_models model
    GROUP BY model.provider
),

/**
 * model_property_entries
 *
 * Publish identity and capacity settings for every active model.
 * Matrix segment is sanitized {model}_{release} so two releases of the
 * same vendor name cannot share a key.
 */
model_property_entries AS (
    SELECT
        'EXTERNALS:LLMS:'
            || upper(model.provider)
            || ':MODELS:'
            || model.env_model_key
            || ':'
            || property.name AS env_key,
        property.value AS env_value,
        false AS override
    FROM active_models model
    CROSS JOIN LATERAL (
        VALUES
            (
                'NAME',
                model.name
            ),
            (
                'RELEASE',
                model.release
            ),
            (
                'MAX_TOKEN_CAPACITY',
                model.max_token_capacity::TEXT
            ),
            (
                'TOKEN_LIMIT_PERCENTAGE',
                model.soft_capacity_limit_percentage::TEXT
            )
    ) AS property(name, value)
),

/**
 * pricing_enum_entries
 *
 * Publish the list of pricing tiers available for every active model.
 */
pricing_enum_entries AS (
    SELECT
        'EXTERNALS:LLMS:'
            || upper(model.provider)
            || ':MODELS:'
            || model.env_model_key
            || ':PRICING:ENUM' AS env_key,
        string_agg(
            pricing.env_pricing_key,
            ',' ORDER BY pricing.env_pricing_key
        ) AS env_value,
        false AS override
    FROM active_models model
    JOIN active_pricings pricing
      ON pricing.model_id = model.id
    GROUP BY
        model.id,
        model.provider,
        model.env_model_key
),

/**
 * pricing_property_entries
 *
 * Publish the monetary and effective-date fields for every pricing tier.
 */
pricing_property_entries AS (
    SELECT
        'EXTERNALS:LLMS:'
            || upper(model.provider)
            || ':MODELS:'
            || model.env_model_key
            || ':PRICING:'
            || pricing.env_pricing_key
            || ':'
            || property.name AS env_key,
        property.value AS env_value,
        false AS override
    FROM active_models model
    JOIN active_pricings pricing
      ON pricing.model_id = model.id
    CROSS JOIN LATERAL (
        VALUES
            (
                'TIER',
                pricing.tier
            ),
            (
                'CPM_ICH_SCALED',
                pricing.cpm_ich_scaled::TEXT
            ),
            (
                'CPM_ICM_SCALED',
                pricing.cpm_icm_scaled::TEXT
            ),
            (
                'CPM_OUT_SCALED',
                pricing.cpm_out_scaled::TEXT
            ),
            (
                'SCALE_FACTOR',
                pricing.scale_factor::TEXT
            ),
            (
                'PUBLISHED_AT',
                extract(epoch FROM pricing.effective_from)::BIGINT::TEXT
            ),
            (
                'RETIRED_AT',
                CASE
                    WHEN pricing.effective_to IS NULL THEN NULL
                    ELSE extract(
                        epoch FROM pricing.effective_to
                    )::BIGINT::TEXT
                END
            ),
            (
                'CURRENCY',
                pricing.currency
            ),
            (
                'UTC_ACTIVE_START',
                CASE
                    WHEN pricing.utc_active_start IS NULL THEN NULL
                    ELSE to_char(pricing.utc_active_start, 'HH24:MI:SS')
                END
            ),
            (
                'UTC_ACTIVE_END',
                CASE
                    WHEN pricing.utc_active_end IS NULL THEN NULL
                    ELSE to_char(pricing.utc_active_end, 'HH24:MI:SS')
                END
            ),
            (
                'PROMPT_TOKENS_FROM',
                pricing.prompt_tokens_from::TEXT
            ),
            (
                'PROMPT_TOKENS_TO',
                CASE
                    WHEN pricing.prompt_tokens_to IS NULL THEN NULL
                    ELSE pricing.prompt_tokens_to::TEXT
                END
            )
    ) AS property(name, value)
),

/**
 * normalized_llm_entries
 *
 * Flatten apv_entries keys to colon form and split connection / property.
 */
normalized_llm_entries AS (
    SELECT
        upper(replace(entry.env_key, '__', ':')) AS canon_key,
        entry.env_value,
        entry.override,
        upper((regexp_match(
            upper(replace(entry.env_key, '__', ':')),
            '^EXTERNALS:LLMS:([A-Z0-9_-]+):([A-Z0-9_]+)$'
        ))[1]) AS connection_id,
        upper((regexp_match(
            upper(replace(entry.env_key, '__', ':')),
            '^EXTERNALS:LLMS:([A-Z0-9_-]+):([A-Z0-9_]+)$'
        ))[2]) AS property_name
    FROM apv_entries entry
),

/**
 * declared_connections
 *
 * A connection is declared when ADAPTER is present and the id is not reserved.
 */
declared_connections AS (
    SELECT DISTINCT
        upper(replace(entry.connection_id, '-', '_')) AS connection_id
    FROM normalized_llm_entries entry
    WHERE entry.connection_id IS NOT NULL
      AND entry.property_name = 'ADAPTER'
      AND upper(replace(entry.connection_id, '-', '_')) NOT IN ('MODELS', 'ENUM')
),

/**
 * llms_enum_entries
 *
 * Top-level connection list (mirror of MODELS:ENUM, different key).
 */
llms_enum_entries AS (
    SELECT
        'EXTERNALS:LLMS_ENUM' AS env_key,
        string_agg(
            connection.connection_id,
            ',' ORDER BY connection.connection_id
        ) AS env_value,
        false AS override
    FROM declared_connections connection
    HAVING count(*) > 0
),

/**
 * connection_entries
 *
 * Keep connection values in the generic table; they may contain secrets.
 * Allowlist: ADAPTER | BASE_URL | DEFAULT_MODEL | MODEL (legacy) | API_KEY |
 * PROJECT | LOCATION.
 */
connection_entries AS (
    SELECT
        entry.canon_key AS env_key,
        entry.env_value,
        entry.override
    FROM normalized_llm_entries entry
    WHERE entry.connection_id IS NOT NULL
      AND entry.connection_id NOT IN ('MODELS', 'ENUM')
      AND entry.property_name IN (
          'ADAPTER',
          'BASE_URL',
          'DEFAULT_MODEL',
          'MODEL',
          'API_KEY',
          'PROJECT',
          'LOCATION',
          'ACCESS_TOKEN'
      )
),

/**
 * matrix
 *
 * Assemble the complete LLM environment matrix.
 */
matrix AS (
    SELECT * FROM model_enum_entries

    UNION ALL

    SELECT * FROM model_property_entries

    UNION ALL

    SELECT * FROM pricing_enum_entries

    UNION ALL

    SELECT * FROM pricing_property_entries

    UNION ALL

    SELECT * FROM llms_enum_entries

    UNION ALL

    SELECT * FROM connection_entries
)

/**
 * result
 */
SELECT
    matrix.env_key,
    matrix.env_value,
    matrix.override
FROM matrix;
$function$;
