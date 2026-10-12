/**
 * Organizations can bring their own DeepSeek key.
 */
ALTER TABLE llm_org_credentials
    DROP CONSTRAINT llm_org_credentials_provider_check;
ALTER TABLE llm_org_credentials
    ADD CONSTRAINT llm_org_credentials_provider_check
        CHECK ("provider" IN ('openai', 'anthropic', 'gemini', 'deepseek'));
