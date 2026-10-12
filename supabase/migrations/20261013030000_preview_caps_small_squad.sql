UPDATE bil_plans
SET limits = limits || CASE code
    WHEN 'small' THEN '{"preview_concurrent_vcpu":2,"preview_concurrent_memory_mib":4096,"preview_vcpu_hours_month":60}'::jsonb
    WHEN 'squad' THEN '{"preview_concurrent_vcpu":4,"preview_concurrent_memory_mib":8192,"preview_vcpu_hours_month":120}'::jsonb
END,
    updated_at = now()
WHERE code IN ('small', 'squad');
