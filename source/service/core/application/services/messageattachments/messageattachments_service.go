package messageattachments

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/storageobject"
	"naokiagents/service/core/domain/thread"
	"naokiagents/service/core/ports/output"
)

var (
	ErrTooManyAttachments = errors.New("messageattachments: too many attachments")
	ErrInvalidAttachment  = errors.New("messageattachments: invalid attachment")
)

var _ interfaces.MessageAttachmentsService = (*Service)(nil)

type Service struct {
	objects      interfaces.ObjectStorageService
	attachments  output.MessageAttachmentRepository
	capabilities interfaces.LLMCapabilitiesService
	txMgr        output.TxManager
}

func NewService(
	objects interfaces.ObjectStorageService,
	attachments output.MessageAttachmentRepository,
	capabilities interfaces.LLMCapabilitiesService,
	txMgr output.TxManager,
) *Service {
	return &Service{
		objects:      objects,
		attachments:  attachments,
		capabilities: capabilities,
		txMgr:        txMgr,
	}
}

func (s *Service) ValidatePending(ctx context.Context, orgID, threadID, actorID string, objectIDs []string) ([]interfaces.ValidatedAttachment, error) {
	if len(objectIDs) > thread.MaxAttachmentsPerMessage {
		return nil, fmt.Errorf("%w: max %d", ErrTooManyAttachments, thread.MaxAttachmentsPerMessage)
	}
	out := make([]interfaces.ValidatedAttachment, 0, len(objectIDs))
	seen := make(map[string]struct{}, len(objectIDs))
	normalized := make([]string, 0, len(objectIDs))
	for i, id := range objectIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			return nil, fmt.Errorf("%w: empty object id", ErrInvalidAttachment)
		}
		if _, dup := seen[id]; dup {
			return nil, fmt.Errorf("%w: duplicate object id %q", ErrInvalidAttachment, id)
		}
		seen[id] = struct{}{}
		normalized = append(normalized, id)

		obj, err := s.objects.Get(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("%w: object %q: %v", ErrInvalidAttachment, id, err)
		}
		if obj.OrganizationID != orgID {
			return nil, fmt.Errorf("%w: object %q org mismatch", ErrInvalidAttachment, id)
		}
		if obj.UploadedBy != actorID {
			return nil, fmt.Errorf("%w: object %q uploader mismatch", ErrInvalidAttachment, id)
		}
		prefix := fmt.Sprintf("attachments/%s/", threadID)
		if !strings.HasPrefix(obj.ObjectKey, prefix) {
			return nil, fmt.Errorf("%w: object %q not in thread upload prefix", ErrInvalidAttachment, id)
		}
		out = append(out, interfaces.ValidatedAttachment{
			ObjectID:    id,
			ContentType: obj.ContentType,
			Purpose:     thread.AttachmentPurposeContext,
			Position:    i,
		})
	}
	if s.attachments != nil && len(normalized) > 0 {
		linked, err := s.attachments.ListLinkedObjectIDs(ctx, orgID, normalized)
		if err != nil {
			return nil, err
		}
		if len(linked) > 0 {
			return nil, fmt.Errorf("%w: object %q already linked", ErrInvalidAttachment, linked[0])
		}
	}
	return out, nil
}

func (s *Service) LinkAfterMessage(ctx context.Context, orgID, messageID string, validated []interfaces.ValidatedAttachment) error {
	if len(validated) == 0 {
		return nil
	}
	rows := make([]thread.MessageAttachment, len(validated))
	for i, v := range validated {
		rows[i] = thread.MessageAttachment{
			OrganizationID: orgID,
			MessageID:      messageID,
			ObjectID:       v.ObjectID,
			ContentType:    v.ContentType,
			Purpose:        v.Purpose,
			Position:       v.Position,
		}
	}
	return s.attachments.Link(ctx, orgID, messageID, rows)
}

func (s *Service) CreateLinked(
	ctx context.Context,
	orgID string,
	validated []interfaces.ValidatedAttachment,
	create func(context.Context) (string, error),
) (string, error) {
	run := func(c context.Context) (string, error) {
		id, err := create(c)
		if err != nil {
			return "", err
		}
		if err := s.LinkAfterMessage(c, orgID, id, validated); err != nil {
			return "", err
		}
		return id, nil
	}
	if len(validated) == 0 || s.txMgr == nil {
		return run(ctx)
	}
	txCtx, tx, err := s.txMgr.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("begin attachment tx: %w", err)
	}
	defer tx.Rollback()
	id, err := run(txCtx)
	if err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit attachment tx: %w", err)
	}
	return id, nil
}

func (s *Service) ReplaceLinked(ctx context.Context, orgID, threadID, actorID, messageID string, objectIDs []string) error {
	if s.attachments == nil {
		return nil
	}
	if err := s.attachments.DeleteByMessageID(ctx, orgID, messageID); err != nil {
		return err
	}
	if len(objectIDs) == 0 {
		return nil
	}
	validated, err := s.ValidatePending(ctx, orgID, threadID, actorID, objectIDs)
	if err != nil {
		return err
	}
	return s.LinkAfterMessage(ctx, orgID, messageID, validated)
}

func (s *Service) ListForMessages(ctx context.Context, messageIDs []string) (map[string][]thread.MessageAttachment, error) {
	m, err := s.attachments.ListByMessageIDs(ctx, messageIDs)
	if err != nil {
		return nil, err
	}
	for msgID, items := range m {
		for i := range items {
			obj, err := s.objects.Get(ctx, items[i].ObjectID)
			if err == nil {
				items[i].ContentType = obj.ContentType
			}
			url, err := s.objects.SignedURL(ctx, items[i].ObjectID)
			if err == nil {
				items[i].SignedURL = url
			}
		}
		m[msgID] = items
	}
	return m, nil
}

func (s *Service) ApplyToUserMessage(ctx context.Context, msg *output.LLMMessage, attachments []thread.MessageAttachment, model string) error {
	if msg == nil || len(attachments) == 0 {
		return nil
	}
	text := strings.TrimSpace(msg.Content)
	if s.capabilities != nil && s.capabilities.SupportsVision(model, time.Now().UTC()) {
		parts := make([]output.LLMContentPart, 0, len(attachments)+1)
		if text != "" {
			parts = append(parts, output.LLMContentPart{Type: "text", Text: text})
		}
		for _, att := range attachments {
			url, err := s.objects.SignedURL(ctx, att.ObjectID)
			if err != nil {
				return fmt.Errorf("signed url for attachment %q: %w", att.ObjectID, err)
			}
			b64, err := fetchImageBase64(ctx, url)
			if err != nil {
				return fmt.Errorf("read attachment %q: %w", att.ObjectID, err)
			}
			parts = append(parts, output.LLMContentPart{
				Type:      "image",
				ImageURL:  url,
				ImageB64:  b64,
				MediaType: att.ContentType,
			})
		}
		msg.ContentParts = parts
		msg.Content = text
		return nil
	}
	var b strings.Builder
	for _, att := range attachments {
		fmt.Fprintf(&b, "[Attached image (objectId=%s). Model %s does not support vision; visual content cannot be analyzed.]\n", att.ObjectID, model)
	}
	if text != "" {
		b.WriteString(text)
	}
	msg.Content = strings.TrimSpace(b.String())
	msg.ContentParts = nil
	return nil
}

func fetchImageBase64(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("fetch image: status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, storageobject.MaxImageSizeBytes+1))
	if err != nil {
		return "", err
	}
	if int64(len(data)) > storageobject.MaxImageSizeBytes {
		return "", storageobject.ErrTooLarge
	}
	return base64.StdEncoding.EncodeToString(data), nil
}
