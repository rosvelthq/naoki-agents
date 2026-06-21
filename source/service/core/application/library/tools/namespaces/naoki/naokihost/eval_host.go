package naokihost

import (
	dependencyanalyzer "naokiagents/service/core/application/services/dependencyanalyzer"
)

// EvalHost extends read-only Host with dependencies for evaluation write tools.
type EvalHost interface {
	Host
	DependencyAnalyzer() dependencyanalyzer.Service
}
