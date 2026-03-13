package services_test

import (
	"naokiagents/core/internal/testutil"
)

// Type aliases so existing tests keep using lowercase names.
type mockLLMResponse = testutil.MockLLMResponse
type mockLLMClient = testutil.MockLLMClient
type mockToolProvider = testutil.MockToolProvider
type mockLogger = testutil.MockLogger
type mockJobQueue = testutil.MockJobQueue
type mockIssueTracker = testutil.MockIssueTracker
type mockWorkspaceManager = testutil.MockWorkspaceManager
type toolExecFunc = testutil.ToolExecFunc

var (
	newMockLLM              = testutil.NewMockLLM
	newMockToolProvider     = testutil.NewMockToolProvider
	newMockLogger           = testutil.NewMockLogger
	newMockJobQueue         = testutil.NewMockJobQueue
	newMockIssueTracker     = testutil.NewMockIssueTracker
	newMockWorkspaceManager = testutil.NewMockWorkspaceManager
)
