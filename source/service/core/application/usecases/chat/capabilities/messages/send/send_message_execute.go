package send

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/tools/namespaces/mcp"
	"naokiagents/service/core/application/library/tools/namespaces/web/websearch"
	"naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/services/chat/contextanalysis"
	sendlib "naokiagents/service/core/application/usecases/chat/capabilities/messages/send/library"
	convlib "naokiagents/service/core/application/usecases/chat/resources/conversations/library"
	"naokiagents/service/core/domain/chat"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	model, err := sendlib.ResolveModel(cmd.Model, u.defaultModel)
	if err != nil {
		return Response{}, err
	}
	if err := u.llm.PreflightModel(model); err != nil {
		return Response{}, mapLLMRoutingErr(err)
	}
	if strings.TrimSpace(cmd.Content) == "" && len(cmd.AttachmentIDs) == 0 {
		return Response{}, fmt.Errorf("%w: content required", chat.ErrInvalid)
	}
	if err := checkWithinQuota(ctx, u.entitlements); err != nil {
		return Response{}, err
	}
	conv, err := u.chats.GetConversation(ctx, cmd.ConversationID)
	if err != nil {
		return Response{}, err
	}
	if err := convlib.RequireOwner(conv, cmd.AccountID); err != nil {
		return Response{}, err
	}
	if err := convlib.RequireWritable(conv); err != nil {
		return Response{}, err
	}
	leaseID := cmd.LeaseID
	if leaseID == "" {
		leaseID, err = newLeaseID()
		if err != nil {
			return Response{}, err
		}
	}
	acquired, err := u.chats.AcquireSendLease(ctx, cmd.ConversationID, cmd.AccountID, leaseID, u.leaseTimeout)
	if err != nil {
		return Response{}, err
	}
	switch acquired {
	case chat.LeaseAcquired:
	case chat.LeaseBusy:
		return Response{}, chat.ErrBusy
	case chat.LeaseNotFound:
		return Response{}, chat.ErrNotFound
	default:
		return Response{}, fmt.Errorf("%w: unknown lease result %q", chat.ErrInvalid, acquired)
	}

	prepared, err := u.prepareRun(ctx, cmd, model, conv.OrganizationID)
	if err != nil {
		u.releaseLease(cmd.ConversationID, leaseID, false)
		return Response{}, err
	}
	prepared.orgID = conv.OrganizationID

	return Response{Events: u.streamAgentRun(ctx, cmd, leaseID, prepared)}, nil
}

type preparedRun struct {
	model   string
	history agentloop.Conversation
	orgID   string
}

func (u *UseCase) prepareRun(ctx context.Context, cmd Command, model string, orgID string) (preparedRun, error) {
	var validated []interfaces.ValidatedAttachment
	if u.attachments != nil && len(cmd.AttachmentIDs) > 0 {
		var err error
		validated, err = u.attachments.ValidatePending(ctx, orgID, cmd.ConversationID, cmd.AccountID, cmd.AttachmentIDs)
		if err != nil {
			return preparedRun{}, err
		}
	}

	chatAttachments := make([]chat.MessageAttachment, len(validated))
	for i, v := range validated {
		chatAttachments[i] = chat.MessageAttachment{
			ObjectID:    v.ObjectID,
			ContentType: v.ContentType,
			Purpose:     v.Purpose,
		}
	}
	userContent, err := json.Marshal(chat.UserContent{
		Text:        strings.TrimSpace(cmd.Content),
		Attachments: chatAttachments,
	})
	if err != nil {
		return preparedRun{}, err
	}
	accountID := cmd.AccountID
	create := func(c context.Context) (string, error) {
		appended, err := u.chats.AppendMessage(c, chat.Message{
			ConversationID: cmd.ConversationID,
			Role:           chat.RoleUser,
			AccountID:      &accountID,
			Content:        userContent,
		})
		if err != nil {
			return "", err
		}
		return appended.ID, nil
	}
	if u.attachments != nil {
		if _, err := u.attachments.CreateLinked(ctx, orgID, validated, create); err != nil {
			return preparedRun{}, err
		}
	} else if _, err := create(ctx); err != nil {
		return preparedRun{}, err
	}

	rows, err := u.chats.ListMessages(ctx, cmd.ConversationID, 0, u.maxMessages)
	if err != nil {
		return preparedRun{}, err
	}
	history, err := sendlib.MessagesToLLM(ctx, rows, u.attachments, model)
	if err != nil {
		return preparedRun{}, err
	}
	history = sendlib.RepairToolHistory(sendlib.TruncateByTokens(history, u.maxHistoryTokens))

	// Analyze conversation history to build context about already-answered topics
	convContext := contextanalysis.AnalyzeMessages(rows)
	systemPrompt := sendlib.SystemPromptForModeWithContext(
		sendlib.ParseMode(cmd.Mode),
		convertToSendlibContext(convContext),
	)
	history = append([]output.LLMMessage{{Role: output.LLMRoleSystem, Content: systemPrompt}}, history...)

	return preparedRun{
		model:   model,
		history: agentloop.Conversation(history),
	}, nil
}

func (u *UseCase) releaseLease(conversationID, leaseID string, interrupted bool) {
	_ = u.chats.ReleaseSendLease(context.Background(), conversationID, leaseID, interrupted)
}

func (u *UseCase) streamAgentRun(ctx context.Context, cmd Command, leaseID string, prepared preparedRun) sendlib.Stream {
	return func(yield func(sendlib.StreamEvent) bool) {
		cleanStop := false
		terminal := false
		active := true
		runCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		defer func() {
			if !terminal && active {
				_ = yield(sendlib.UnexpectedEndStreamEvent())
			}
			u.releaseLease(cmd.ConversationID, leaseID, !cleanStop)
		}()

		emit := func(ev sendlib.StreamEvent) bool {
			if !active {
				return false
			}
			if !yield(ev) {
				active = false
				cancel()
				return false
			}
			if ev.Kind == sendlib.EventDone || ev.Kind == sendlib.EventError {
				terminal = true
			}
			return true
		}

		events := &agentloop.RunEvents{
			OnConversationAppend: func(c context.Context, msg output.LLMMessage) error {
				_, err := u.chats.AppendMessage(c, sendlib.LLMToMessage(cmd.ConversationID, msg))
				return err
			},
			OnContentDelta: func(_ context.Context, delta string) {
				if strings.TrimSpace(delta) == "" || !active {
					return
				}
				_ = emit(sendlib.StreamEvent{Kind: sendlib.EventTextDelta, Delta: delta})
			},
			OnToolCall: func(_ context.Context, ev agentloop.ToolCallEvent) {
				if !active {
					return
				}
				_ = emit(sendlib.StreamEvent{
					Kind: sendlib.EventToolCallStarted,
					ToolCallStarted: sendlib.ToolCallStartedPayload{
						CallID: ev.Call.ID,
						Name:   ev.Call.Name,
						Args:   json.RawMessage(ev.Call.Arguments),
					},
				})
			},
			OnToolResult: func(_ context.Context, ev agentloop.ToolResultEvent) {
				if !active {
					return
				}
				status := "ok"
				if ev.Err != nil {
					status = "error"
				}
				_ = emit(sendlib.StreamEvent{
					Kind: sendlib.EventToolCallFinished,
					ToolCallFinished: sendlib.ToolCallFinishedPayload{
						CallID:  ev.Call.ID,
						Status:  status,
						Preview: ev.Output.Content,
					},
				})
			},
		}
		result, err := u.loop.Run(runCtx, agentloop.RunInput{
			Conversation: prepared.history,
			Tools:        u.toolset(cmd.AccountID, prepared.orgID, cmd.ProjectID),
			LLMClient:    u.llm,
			Options:      agentloop.RunOptions{Model: prepared.model},
			Events:       events,
			Usage: llmusage.Attribution{
				OrganizationID: prepared.orgID,
				ProjectID:      cmd.ProjectID,
				AccountID:      cmd.AccountID,
				TurnKind:       llmusage.TurnKindChat,
				PlateKind:      llmusage.PlateThread,
				PlateID:        cmd.ConversationID,
				Model:          prepared.model,
			},
		})
		if err != nil {
			_ = emit(sendlib.ErrorStreamEvent(mapLLMRoutingErr(err)))
			return
		}
		if !active {
			return
		}
		cleanStop = result.StopReason == agentloop.StopDone || result.StopReason == agentloop.StopAwaitingUser
		_ = emit(sendlib.StreamEvent{
			Kind: sendlib.EventDone,
			Done: sendlib.DonePayload{
				StopReason:         string(result.StopReason),
				Tokens:             result.TokensUsed,
				CreditsScaled:      result.CreditsScaled,
				CreditsScaleFactor: result.CreditsScaleFactor,
				PlateTokens:        result.PlateTokensUsed,
				PlateCreditsScaled: result.PlateCreditsScaled,
			},
		})
	}
}

// toolset assembles the assistant's tool surface. It is identical for every
// mode: the mode only changes the flow (via the system prompt), never which
// tools exist. The redundant creation shortcuts (from_template, simple) have
// been removed from the write/plan services, so the only way to create a full
// product is naoki_create_project_from_plan, an empty project is
// naoki_create_project, and an existing repo is naoki_create_project_from_repository.
func (u *UseCase) toolset(accountID, orgID, projectID string) []agentloop.Tool {
	tools := u.assistantReads.Tools()
	if u.webSearch != nil {
		tools = append(tools, websearch.New(u.webSearch))
	}
	if u.assistantPlan != nil {
		tools = append(tools, u.assistantPlan.Tools(accountID)...)
	}
	if u.assistantWrites != nil {
		tools = append(tools, u.assistantWrites.Tools(accountID)...)
	}
	// MCP meta-tools: org scope by default (is_org_scoped servers); a
	// selected project widens to its visible set. Off unless wired.
	if u.mcpServers != nil {
		tools = append(tools, mcp.Tools(u.mcpProvider, u.mcpServers, orgID, projectID)...)
	}
	return tools
}

func newLeaseID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate chat lease id: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}

func checkWithinQuota(ctx context.Context, entitlements interfaces.EntitlementsService) error {
	if entitlements == nil {
		return nil
	}
	orgID := input.OrganizationIDFromContext(ctx)
	if orgID == "" {
		return nil
	}
	return entitlements.CheckWithinQuota(ctx, orgID)
}

// convertToSendlibContext converts domain chat.ConversationContext to sendlib.ConversationContext.
func convertToSendlibContext(domainCtx chat.ConversationContext) sendlib.ConversationContext {
	answeredTopics := make(map[string]sendlib.AnsweredTopic, len(domainCtx.AnsweredTopics))
	for k, v := range domainCtx.AnsweredTopics {
		answeredTopics[k] = sendlib.AnsweredTopic{
			Question: v.Question,
			Answer:   v.Answer,
			Source:   v.Source,
		}
	}
	return sendlib.ConversationContext{
		AnsweredTopics: answeredTopics,
		ProductType:    domainCtx.ProductType,
		DesignStyle:    domainCtx.DesignStyle,
	}
}
