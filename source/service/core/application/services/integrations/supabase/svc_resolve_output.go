package supabase

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/integrationrefs"
	"naokiagents/service/core/domain/integration"
	"naokiagents/service/core/domain/supabaseintegration"
)

func (s *service) ResolveOutput(ctx context.Context, organizationID, projectID, ticketID string, ref integration.Reference) (interfaces.SupabaseResolvedOutput, error) {
	descriptor, ok := integrationrefs.Descriptor(ref.Provider, ref.OutputKey)
	if !ok {
		return interfaces.SupabaseResolvedOutput{}, fmt.Errorf("unsupported Supabase output %q", ref.OutputKey)
	}
	result := interfaces.SupabaseResolvedOutput{Sensitive: descriptor.Sensitive}
	if descriptor.RequiresTicket && ticketID == "" {
		result.Warning = "ticket_scope_missing"
		return result, nil
	}
	assignment, err := s.repository.GetTicketAssignment(ctx, organizationID, ref.ResourceID, ticketID)
	if err != nil {
		return result, err
	}
	if assignment == nil || assignment.Status != "ready" {
		result.Warning = "assignment_not_ready"
		return result, nil
	}
	link, err := s.repository.GetProjectLink(ctx, organizationID, projectID, ref.ResourceID)
	if err != nil || link == nil {
		result.Warning = "link_missing"
		return result, err
	}
	token, err := s.accessToken(ctx, organizationID, link.ConnectionID)
	if err != nil {
		result.Warning = "needs_reconnect"
		return result, nil
	}
	switch ref.OutputKey {
	case "url":
		result.Value = "https://" + assignment.EnvironmentID + ".supabase.co"
	case "jwks-url":
		result.Value = "https://" + assignment.EnvironmentID + ".supabase.co/auth/v1/.well-known/jwks.json"
	case "publishable-key", "secret-key":
		keys, err := s.client.ListAPIKeys(ctx, token, assignment.EnvironmentID)
		if err != nil {
			return result, fmt.Errorf("list Supabase API keys: %w", err)
		}
		result.Value = selectAPIKey(keys, ref.OutputKey)
		if result.Value == "" {
			result.Warning = "output_unavailable"
		}
	case "database-url":
		config, err := s.client.GetBranchConfig(ctx, token, assignment.EnvironmentID)
		if err != nil || config.DBHost == "" || config.DBUser == "" || config.DBPass == "" {
			result.Warning = "database_password_missing"
			return result, nil
		}
		port := config.DBPort
		if port == 0 {
			port = 5432
		}
		databaseURL := url.URL{Scheme: "postgresql", User: url.UserPassword(config.DBUser, config.DBPass), Host: net.JoinHostPort(config.DBHost, strconv.Itoa(port)), Path: "/postgres"}
		result.Value = databaseURL.String()
	}
	return result, nil
}

func selectAPIKey(keys []supabaseintegration.APIKey, outputKey string) string {
	for _, key := range keys {
		name := strings.ToLower(key.Name)
		typeName := strings.ToLower(key.Type)
		if outputKey == "publishable-key" && (typeName == "publishable" || strings.Contains(name, "publishable")) {
			return key.APIKey
		}
		if outputKey == "secret-key" && (typeName == "secret" || strings.Contains(name, "secret")) {
			return key.APIKey
		}
	}
	return ""
}
