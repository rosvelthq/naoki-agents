DO $$ BEGIN
    CREATE TYPE apv_contract_row AS (
        env_key   text,
        env_value text,
        override  boolean
    );
EXCEPTION
    WHEN duplicate_object THEN NULL;
END $$;

CREATE OR REPLACE FUNCTION apv_fn_contract_to_yaml(
    p_rows apv_contract_row[],
    p_separator text DEFAULT ':'
)
RETURNS text
LANGUAGE sql
AS $$
WITH source AS (
    SELECT
        string_to_array(env_key, p_separator) AS path,
        env_value AS value,
        override
    FROM unnest(p_rows)
    WHERE env_key IS NOT NULL
),

branches AS (
    SELECT DISTINCT
        s.path[1:g.depth] AS sort_path,
        g.depth,
        0 AS node_type,

        repeat('    ', g.depth - 1)
        || s.path[g.depth]
        || ':' AS yaml_line

    FROM source s

    CROSS JOIN LATERAL generate_series(
        1,
        cardinality(s.path) - 1
    ) AS g(depth)

    WHERE cardinality(s.path) > 1
),

leaves AS (
    SELECT
        path AS sort_path,
        cardinality(path) AS depth,
        1 AS node_type,

        repeat('    ', cardinality(path) - 1)
        || path[cardinality(path)]
        || ': '
        ||
        CASE
            WHEN value IS NULL
              OR lower(value) = 'null'
            THEN 'null'

            WHEN lower(value) IN ('true', 'false')
            THEN lower(value)

            WHEN value ~ '^-?[0-9]+([.][0-9]+)?$'
            THEN value

            ELSE to_json(value)::text
        END

        || ' # override: '
        || lower(COALESCE(override, false)::text)

        AS yaml_line

    FROM source
),

nodes AS (
    SELECT sort_path, depth, node_type, yaml_line
    FROM branches

    UNION ALL

    SELECT sort_path, depth, node_type, yaml_line
    FROM leaves
)

SELECT string_agg(
    yaml_line,
    E'\n'
    ORDER BY sort_path, node_type
)
FROM nodes;
$$;


/* 
SELECT apv_fn_contract_to_yaml(
    ARRAY(
        SELECT ROW(env_key, env_value, override)::apv_contract_row
        FROM (
            SELECT * FROM apv_fnload_entries()
            UNION ALL
            SELECT * FROM apv_fnload_llms()
            UNION ALL
            SELECT * FROM apv_fnload_usdconv()
            UNION ALL
            SELECT * FROM apv_fnload_usdcred()
        ) src
    )
);
 */