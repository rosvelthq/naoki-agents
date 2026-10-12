/**
 * Assistant conversations created without a title read "New chat" in the
 * history forever. New ones take their first message as title on the first
 * send; this names the existing ones the same way: first line of the first
 * user message, hidden directives removed, clipped to 80 characters.
 * updated_at is left alone so the history keeps its order.
 */
WITH first_user AS (
    SELECT DISTINCT ON (m.thread_id) m.thread_id, m.organization_id,
        regexp_replace(
            split_part(btrim(regexp_replace(coalesce(m.payload->'view'->>'text', ''),
                '<naoki-directives[^>]*>.*?</naoki-directives>\s*', '', 'gi')), E'\n', 1),
            '\s+', ' ', 'g') AS line
    FROM thr_messages m
    WHERE m.type = 'user'
    ORDER BY m.thread_id, m.position
)
UPDATE thr_threads t
SET title = CASE WHEN char_length(f.line) > 80 THEN left(f.line, 79) || '…' ELSE f.line END
FROM first_user f
WHERE f.thread_id = t.id
  AND f.organization_id = t.organization_id
  AND t.type = 'ASSISTANT'
  AND coalesce(btrim(t.title), '') = ''
  AND btrim(f.line) <> '';
