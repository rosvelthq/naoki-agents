/**
 * MCP OAuth: server-side PKCE verifier.
 *
 * The PKCE code_verifier is stored server-side for the duration of the
 * in-flight authorization handshake (never in the browser `state`, which is
 * signed but not encrypted). It is single-use: `complete` reads and clears
 * it. Short-lived, so plain text is acceptable (unlike the access/refresh
 * tokens, which are pgcrypto ciphertext).
 */
ALTER TABLE wsp_mcp_server_connections
    ADD COLUMN "code_verifier" TEXT NULL;
