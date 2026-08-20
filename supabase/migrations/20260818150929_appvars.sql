/**
 * apv_entries
 *
 * Scalar dotenv-compatible runtime values. Secret references are filtered by
 * the runtime registry and never published as usable values.
 */
CREATE TABLE apv_entries (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    env_key TEXT NOT NULL,
    env_value TEXT,
    override BOOLEAN NOT NULL DEFAULT false,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX apv_entries_env_key_idx ON apv_entries (env_key);
ALTER TABLE apv_entries ENABLE ROW LEVEL SECURITY;

/**
 * apv_loaders
 *
 * Registry of SQL functions that publish environment-matrix rows.
 */
CREATE TABLE apv_loaders (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    function_name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX apv_loaders_function_name_idx ON apv_loaders (function_name);
ALTER TABLE apv_loaders ENABLE ROW LEVEL SECURITY;

/**
 * apv_llm_models
 *
 * Mutable model catalog and its runtime capacity policy.
 */
CREATE TABLE apv_llm_models (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    provider TEXT NOT NULL,
    key TEXT NOT NULL,
    model TEXT NOT NULL,
    release TEXT NOT NULL,
    max_token_capacity INTEGER NOT NULL,
    soft_capacity_limit_percentage INTEGER NOT NULL,
    supports_vision BOOLEAN NOT NULL DEFAULT false,
    published_at TIMESTAMPTZ NOT NULL,
    retired_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX apv_llm_models_provider_key_release_idx
    ON apv_llm_models (provider, key, release);
CREATE UNIQUE INDEX apv_llm_models_provider_model_release_idx
    ON apv_llm_models (provider, model, release);
CREATE INDEX apv_llm_models_active_idx
    ON apv_llm_models (provider, published_at DESC, retired_at);
ALTER TABLE apv_llm_models ENABLE ROW LEVEL SECURITY;

/**
 * apv_llm_model_pricings
 *
 * Effective-dated CPM values, including optional recurring UTC windows and
 * exclusive prompt-token ranges. Crossing a vendor long-context threshold
 * selects one row for the whole request (cliff), not a blended split.
 */
CREATE TABLE apv_llm_model_pricings (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    model_id UUID NOT NULL REFERENCES apv_llm_models (id) ON DELETE RESTRICT,
    tier TEXT NOT NULL,
    cpm_ich_scaled BIGINT NOT NULL,
    cpm_icm_scaled BIGINT NOT NULL,
    cpm_out_scaled BIGINT NOT NULL,
    currency TEXT NOT NULL,
    scale_factor BIGINT NOT NULL,
    utc_active_start TIME,
    utc_active_end TIME,
    prompt_tokens_from INTEGER NOT NULL DEFAULT 0,
    prompt_tokens_to INTEGER,
    effective_from TIMESTAMPTZ NOT NULL,
    effective_to TIMESTAMPTZ,
    CONSTRAINT apv_llm_model_pricings_prompt_tokens_chk
        CHECK (
            prompt_tokens_from >= 0
            AND (
                prompt_tokens_to IS NULL
                OR prompt_tokens_to > prompt_tokens_from
            )
        )
);

CREATE INDEX apv_llm_model_pricings_active_idx
    ON apv_llm_model_pricings (model_id, effective_from DESC, effective_to);
ALTER TABLE apv_llm_model_pricings ENABLE ROW LEVEL SECURITY;

/**
 * apv_usd_conversions
 *
 * Effective-dated conversion from a pricing currency into USD.
 */
CREATE TABLE apv_usd_conversions (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    currency TEXT NOT NULL,
    conversion_rate_scaled BIGINT NOT NULL,
    scale_factor BIGINT NOT NULL,
    effective_from TIMESTAMPTZ NOT NULL,
    effective_to TIMESTAMPTZ
);

CREATE INDEX apv_usd_conversions_active_idx
    ON apv_usd_conversions (currency, effective_from DESC, effective_to);
ALTER TABLE apv_usd_conversions ENABLE ROW LEVEL SECURITY;

/**
 * apv_usd_credits
 *
 * USD-to-credit provenance for the base policy and model-specific overrides.
 */
CREATE TABLE apv_usd_credits (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    usd_per_credit_scaled BIGINT NOT NULL,
    scale_factor BIGINT NOT NULL,
    exclusive_to_model_id UUID REFERENCES apv_llm_models (id) ON DELETE RESTRICT,
    effective_from TIMESTAMPTZ NOT NULL,
    effective_to TIMESTAMPTZ
);

CREATE INDEX apv_usd_credits_active_idx
    ON apv_usd_credits (exclusive_to_model_id, effective_from DESC, effective_to);
ALTER TABLE apv_usd_credits ENABLE ROW LEVEL SECURITY;

/**
 * apv_fnload_entries
 *
 * Publish general scalar entries while leaving the LLM namespace to its typed
 * matrix loader.
 */
CREATE OR REPLACE FUNCTION apv_fnload_entries()
RETURNS TABLE (
    env_key TEXT,
    env_value TEXT,
    override BOOLEAN
)
LANGUAGE sql
STABLE
AS $function$
    SELECT
        entry.env_key,
        entry.env_value,
        entry.override
    FROM apv_entries entry
    WHERE upper(replace(entry.env_key, '__', ':'))
        NOT LIKE 'EXTERNALS:LLMS:%';
$function$;

/**
 * apv_fnload_llms
 *
 * Publish active model capacities, every active pricing window, and LLM
 * connection entries as one dotenv-compatible matrix.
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
 * connection_entries
 *
 * Keep connection values in the generic table; they may contain secrets.
 */
connection_entries AS (
    SELECT
        entry.env_key,
        entry.env_value,
        entry.override
    FROM apv_entries entry
    WHERE upper(replace(entry.env_key, '__', ':'))
        ~ '^EXTERNALS:LLMS:[A-Z0-9_-]+:(API_KEY|BASE_URL|MODEL):?$'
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

/**
 * apv_fnload_usdconv
 *
 * Publish the active conversion for every currency.
 */
CREATE OR REPLACE FUNCTION apv_fnload_usdconv()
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
 * active_conversions
 *
 * Collect every active conversion. Overlaps intentionally produce duplicate
 * matrix keys so publication reports the ambiguous administrative data.
 */
active_conversions AS MATERIALIZED (
    SELECT
        conversion.currency,
        conversion.conversion_rate_scaled,
        conversion.scale_factor,
        conversion.effective_from,
        conversion.effective_to
    FROM apv_usd_conversions conversion
    CROSS JOIN runtime
    WHERE conversion.effective_from <= runtime.loaded_at
      AND (
          conversion.effective_to IS NULL
          OR conversion.effective_to > runtime.loaded_at
      )
),

/**
 * conversion_enum_entries
 *
 * Publish the list of currencies with an active conversion.
 */
conversion_enum_entries AS (
    SELECT
        'INTERNALS:USD_CONVERSIONS:ENUM' AS env_key,
        string_agg(
            conversion.currency,
            ',' ORDER BY conversion.currency
        ) AS env_value,
        false AS override
    FROM active_conversions conversion
),

/**
 * conversion_property_entries
 *
 * Publish the value and effective dates for every active conversion.
 */
conversion_property_entries AS (
    SELECT
        'INTERNALS:USD_CONVERSIONS:'
            || conversion.currency
            || ':'
            || property.name AS env_key,
        property.value AS env_value,
        false AS override
    FROM active_conversions conversion
    CROSS JOIN LATERAL (
        VALUES
            (
                'CONVERSION_RATE_SCALED',
                conversion.conversion_rate_scaled::TEXT
            ),
            (
                'SCALE_FACTOR',
                conversion.scale_factor::TEXT
            ),
            (
                'EFFECTIVE_FROM',
                extract(
                    epoch FROM conversion.effective_from
                )::BIGINT::TEXT
            ),
            (
                'EFFECTIVE_TO',
                CASE
                    WHEN conversion.effective_to IS NULL THEN NULL
                    ELSE extract(
                        epoch FROM conversion.effective_to
                    )::BIGINT::TEXT
                END
            )
    ) AS property(name, value)
),

/**
 * matrix
 *
 * Assemble the complete conversion environment matrix.
 */
matrix AS (
    SELECT * FROM conversion_enum_entries

    UNION ALL

    SELECT * FROM conversion_property_entries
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

/**
 * apv_fnload_usdcred
 *
 * Publish the active base and model-specific USD credit conversions.
 */
CREATE OR REPLACE FUNCTION apv_fnload_usdcred()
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
 * active_credits
 *
 * Collect every active base and model-specific credit conversion. The loader
 * does not resolve overlaps on behalf of catalog administration.
 */
active_credits AS MATERIALIZED (
    SELECT
        credit.id,
        credit.usd_per_credit_scaled,
        credit.scale_factor,
        credit.exclusive_to_model_id,
        credit.effective_from,
        credit.effective_to
    FROM apv_usd_credits credit
    CROSS JOIN runtime
    WHERE credit.effective_from <= runtime.loaded_at
      AND (
          credit.effective_to IS NULL
          OR credit.effective_to > runtime.loaded_at
      )
),

/**
 * credit_enum_entries
 *
 * Publish stable credit UUIDs without deriving identity from related models.
 */
credit_enum_entries AS (
    SELECT
        'INTERNALS:LLM_CREDITS:ENUM' AS env_key,
        string_agg(
            credit.id::TEXT,
            ',' ORDER BY credit.id
        ) AS env_value,
        false AS override
    FROM active_credits credit
),

/**
 * credit_property_entries
 *
 * Publish the value and effective dates for every credit conversion.
 */
credit_property_entries AS (
    SELECT
        'INTERNALS:LLM_CREDITS:'
            || credit.id::TEXT
            || ':'
            || property.name AS env_key,
        property.value AS env_value,
        false AS override
    FROM active_credits credit
    CROSS JOIN LATERAL (
        VALUES
            (
                'USD_PER_CREDIT_SCALED',
                credit.usd_per_credit_scaled::TEXT
            ),
            (
                'SCALE_FACTOR',
                credit.scale_factor::TEXT
            ),
            (
                'EXCLUSIVE_TO_MODEL_ID',
                credit.exclusive_to_model_id::TEXT
            ),
            (
                'EFFECTIVE_FROM',
                extract(epoch FROM credit.effective_from)::BIGINT::TEXT
            ),
            (
                'EFFECTIVE_TO',
                CASE
                    WHEN credit.effective_to IS NULL THEN NULL
                    ELSE extract(
                        epoch FROM credit.effective_to
                    )::BIGINT::TEXT
                END
            )
    ) AS property(name, value)
),

/**
 * matrix
 *
 * Assemble the complete credit environment matrix.
 */
matrix AS (
    SELECT * FROM credit_enum_entries

    UNION ALL

    SELECT * FROM credit_property_entries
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

/**
 * Loader registration
 *
 * Functions are registered only after every referenced function exists.
 */
INSERT INTO apv_loaders (function_name) VALUES
    ('apv_fnload_entries'),
    ('apv_fnload_llms'),
    ('apv_fnload_usdconv'),
    ('apv_fnload_usdcred');
