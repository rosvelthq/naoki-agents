/**
 * Organizations may register one guarded OpenAI-compatible endpoint.
 */
ALTER TABLE llm_org_credentials
    DROP CONSTRAINT llm_org_credentials_provider_check;
ALTER TABLE llm_org_credentials
    ADD CONSTRAINT llm_org_credentials_provider_check
        CHECK ("provider" IN ('openai', 'anthropic', 'gemini', 'deepseek', 'openai_compatible'));
