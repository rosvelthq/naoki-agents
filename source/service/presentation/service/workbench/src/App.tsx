import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";

import { AppAccountPage } from "@/app/AppAccountPage";
import { AppHomePage } from "@/app/AppHomePage";
import { AppProjectDetailPage } from "@/app/AppProjectDetailPage";
import { AppProjectsPage } from "@/app/AppProjectsPage";
import { AppShell } from "@/app/AppShell";
import { AppTicketDetailPage } from "@/app/AppTicketDetailPage";
import { AppTrackerTicketsPage } from "@/app/AppTrackerTicketsPage";
import { AppWorkspacePage } from "@/app/AppWorkspacePage";
import { Layout } from "@/components/Layout";
import { GitHubInstalledPage } from "@/pages/GitHubInstalledPage";
import { GitHubOAuthCallbackPage } from "@/pages/GitHubOAuthCallbackPage";
import { GitHubOAuthPage } from "@/pages/GitHubOAuthPage";
import { OverviewPage } from "@/pages/OverviewPage";
import { PlaygroundPage } from "@/pages/PlaygroundPage";
import { SettingsPage } from "@/pages/SettingsPage";

export default function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/" element={<Layout />}>
          <Route index element={<OverviewPage />} />
          <Route path="playground" element={<PlaygroundPage />} />
          <Route path="settings" element={<SettingsPage />} />
          <Route path="integrations/github/installed" element={<GitHubInstalledPage />} />
          <Route path="integrations/github/oauth" element={<GitHubOAuthPage />} />
          <Route
            path="integrations/github/oauth/callback"
            element={<GitHubOAuthCallbackPage />}
          />
          <Route path="app" element={<AppShell />}>
            <Route index element={<AppHomePage />} />
            <Route path="account" element={<AppAccountPage />} />
            <Route path="workspace" element={<AppWorkspacePage />} />
            <Route path="projects" element={<AppProjectsPage />} />
            <Route path="projects/:projectId" element={<AppProjectDetailPage />} />
            <Route path="projects/:projectId/trackers/:trackerId" element={<AppTrackerTicketsPage />} />
            <Route
              path="projects/:projectId/trackers/:trackerId/tickets/:ticketId"
              element={<AppTicketDetailPage />}
            />
          </Route>
          <Route path="*" element={<Navigate to="/" replace />} />
        </Route>
      </Routes>
    </BrowserRouter>
  );
}
