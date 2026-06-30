-- Shared polyfills for module DDL defaults. Drop uuidv7() when platform is PG18+ (native).

/**
 * uuidv7
 */
-- RFC 9562 polyfill (PG13–17). Ms-ordered UUIDs improve insert locality on (organization_id, id) PKs.
CREATE OR REPLACE FUNCTION uuidv7() RETURNS uuid
AS $$
    SELECT encode(
        set_bit(
            set_bit(
                overlay(uuid_send(gen_random_uuid())
                        PLACING substring(int8send(floor(extract(epoch FROM clock_timestamp()) * 1000)::bigint) FROM 3)
                        FROM 1 FOR 6),
                52, 1),
            53, 1), 'hex')::uuid;
$$ LANGUAGE sql VOLATILE;
