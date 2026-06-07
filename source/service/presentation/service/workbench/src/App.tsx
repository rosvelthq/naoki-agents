import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";

import { AppAcceptInvitePage } from "@/app/AppAcceptInvitePage";
import { AppAccountPage } from "@/app/AppAccountPage";
import { AppHomePage } from "@/app/AppHomePage";
import { AppOrganizationDetailPage } from "@/app/AppOrganizationDetailPage";
import { AppOrganizationMembersPage } from "@/app/AppOrganizationMembersPage";
import { AppOrganizationsPage } from "@/app/AppOrganizationsPage";
import { AppOrgRolesPage } from "@/app/AppOrgRolesPage";
import { AppProjectDetailPage } from "@/app/AppProjectDetailPage";
import { AppProjectMembersPage } from "@/app/AppProjectMembersPage";
import { AppProjectRolesPage } from "@/app/AppProjectRolesPage";
import { AppProjectsPage } from "@/app/AppProjectsPage";
import { AppTemplatesPage } from "@/app/AppTemplatesPage";
import { AppShell } from "@/app/AppShell";
import { AppTicketDetailPage } from "@/app/AppTicketDetailPage";
import { AppTrackerTicketsPage } from "@/app/AppTrackerTicketsPage";
import { Layout } from "@/components/Layout";
import { GitHubInstalledPage } from "@/pages/GitHubInstalledPage";
import { GitHubOAuthCallbackPage } from "@/pages/GitHubOAuthCallbackPage";
import { GitHubOAuthPage } from "@/pages/GitHubOAuthPage";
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
          <Route path="invites" element={<AppAcceptInvitePage />} />
          <Route path="app" element={<AppShell />}>
            <Route index element={<AppHomePage />} />
            <Route path="account" element={<AppAccountPage />} />
            <Route path="organizations" element={<AppOrganizationsPage />} />
            <Route path="organizations/:orgId" element={<AppOrganizationDetailPage />} />
            <Route path="organizations/:orgId/members" element={<AppOrganizationMembersPage />} />
            <Route path="projects" element={<AppProjectsPage />} />
            <Route path="projects/:projectId" element={<AppProjectDetailPage />} />
            <Route path="projects/:projectId/members" element={<AppProjectMembersPage />} />
            <Route path="projects/:projectId/trackers/:trackerId" element={<AppTrackerTicketsPage />} />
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
