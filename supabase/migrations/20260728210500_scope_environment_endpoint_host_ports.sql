/**
 * Fargate tasks use awsvpc networking, so separate containers in the same
 * environment may publish the same host port on their own task IPs.
 *
 * Keep endpoint identity unique per container while allowing that valid
 * cross-container port reuse.
 */
ALTER TABLE orc_environment_endpoints
    DROP CONSTRAINT orc_environment_endpoints_environment_id_host_port_key;

ALTER TABLE orc_environment_endpoints
    ADD CONSTRAINT orc_environment_endpoints_environment_container_host_port_key
    UNIQUE ("environment_id", "container_name", "host_port");
