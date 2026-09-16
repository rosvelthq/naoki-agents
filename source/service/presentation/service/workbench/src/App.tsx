import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";

import { AppAcceptInvitePage } from "@/app/AppAcceptInvitePage";
import { AppBillingPage } from "@/app/AppBillingPage";
import { AppChatConversationPage } from "@/app/AppChatConversationPage";
import { AppChatPage } from "@/app/AppChatPage";
import { AppAccountPage } from "@/app/AppAccountPage";
import { AppAgentDetailPage } from "@/app/AppAgentDetailPage";
import { AppAgentsPage } from "@/app/AppAgentsPage";
import { AppDirectiveDetailPage } from "@/app/AppDirectiveDetailPage";
import { AppDirectivesPage } from "@/app/AppDirectivesPage";
import { AppSkillDetailPage } from "@/app/AppSkillDetailPage";
import { AppSkillsPage } from "@/app/AppSkillsPage";
import { AppHomePage } from "@/app/AppHomePage";
import { AppOrganizationDetailPage } from "@/app/AppOrganizationDetailPage";
import { AppOrganizationMembersPage } from "@/app/AppOrganizationMembersPage";
import { AppOrganizationsPage } from "@/app/AppOrganizationsPage";
import { AppOrgRolesPage } from "@/app/AppOrgRolesPage";
import { AppMcpServersPage } from "@/app/AppMcpServersPage";
import { AppProjectDetailPage } from "@/app/AppProjectDetailPage";
import { AppProjectAutomationsPage } from "@/app/AppProjectAutomationsPage";
import { AppProjectMembersPage } from "@/app/AppProjectMembersPage";
import { AppProjectRolesPage } from "@/app/AppProjectRolesPage";
import { AppProjectsPage } from "@/app/AppProjectsPage";
import { AppTemplatesPage } from "@/app/AppTemplatesPage";
import { AppShell } from "@/app/AppShell";
import { AppTicketDetailPage } from "@/app/AppTicketDetailPage";
import { AppTrackerTicketsPage } from "@/app/AppTrackerTicketsPage";
import { AppSessionPage } from "@/app/AppSessionPage";
import { Layout } from "@/components/Layout";
import { GitHubInstalledPage } from "@/pages/GitHubInstalledPage";
import { GitHubOAuthCallbackPage } from "@/pages/GitHubOAuthCallbackPage";
import { GitHubOAuthPage } from "@/pages/GitHubOAuthPage";
import { McpOAuthCallbackPage } from "@/pages/McpOAuthCallbackPage";
import { ActionsPage } from "@/pages/ActionsPage";
import { ApiReferencePage } from "@/pages/ApiReferencePage";
import { OverviewPage } from "@/pages/OverviewPage";
import { PlaygroundPage } from "@/pages/PlaygroundPage";

export default function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/" element={<Layout />}>
          <Route index element={<OverviewPage />} />
          <Route path="api" element={<ApiReferencePage />} />
          <Route path="playground" element={<PlaygroundPage />} />
          <Route path="integrations/github/installed" element={<GitHubInstalledPage />} />
          <Route path="integrations/github/oauth" element={<GitHubOAuthPage />} />
          <Route
            path="integrations/github/oauth/callback"
            element={<GitHubOAuthCallbackPage />}
          />
          <Route path="integrations/actions" element={<ActionsPage />} />
          <Route path="mcp/oauth/callback" element={<McpOAuthCallbackPage />} />
          <Route path="invites" element={<AppAcceptInvitePage />} />
          <Route path="billing" element={<Navigate to="/app/billing" replace />} />
          <Route path="billing/success" element={<Navigate to="/app/billing?checkout=success" replace />} />
          <Route path="billing/cancel" element={<Navigate to="/app/billing?checkout=cancel" replace />} />
          <Route path="app" element={<AppShell />}>
            <Route index element={<AppHomePage />} />
            <Route path="account" element={<AppAccountPage />} />
            <Route path="organizations" element={<AppOrganizationsPage />} />
            <Route path="organizations/:orgId" element={<AppOrganizationDetailPage />} />
            <Route path="organizations/:orgId/members" element={<AppOrganizationMembersPage />} />
            <Route path="billing" element={<AppBillingPage />} />
            <Route path="projects" element={<AppProjectsPage />} />
            <Route path="projects/:projectId" element={<AppProjectDetailPage />} />
            <Route path="projects/:projectId/automations" element={<AppProjectAutomationsPage />} />
            <Route path="agents" element={<AppAgentsPage />} />
            <Route path="agents/:agentId" element={<AppAgentDetailPage />} />
            <Route path="chat" element={<AppChatPage />} />
            <Route path="chat/:conversationId" element={<AppChatConversationPage />} />
            <Route path="skills" element={<AppSkillsPage />} />
            <Route path="skills/:skillId" element={<AppSkillDetailPage />} />
            <Route path="directives" element={<AppDirectivesPage />} />
            <Route path="directives/:directiveId" element={<AppDirectiveDetailPage />} />
            <Route path="projects/:projectId/members" element={<AppProjectMembersPage />} />
            <Route path="mcp-servers" element={<AppMcpServersPage />} />
            <Route path="projects/:projectId/trackers/:trackerId" element={<AppTrackerTicketsPage />} />
            <Route
              path="projects/:projectId/trackers/:trackerId/sessions/:ticketId"
              element={<AppSessionPage />}
            />
            <Route
              path="projects/:projectId/trackers/:trackerId/tickets/:ticketId"
              element={<AppTicketDetailPage />}
            />
            <Route path="templates" element={<AppTemplatesPage />} />
            <Route path="roles/org" element={<AppOrgRolesPage />} />
            <Route path="roles/project" element={<AppProjectRolesPage />} />
          </Route>
          <Route path="*" element={<Navigate to="/" replace />} />
        </Route>
      </Routes>
    </BrowserRouter>
  );
}
