package muttsu1

import (
	"regexp"
	"strconv"
	"strings"
)

// TestResult holds the parsed outcome of running a test suite.
type TestResult struct {
	Passed      int      // number of tests that passed
	Failed      int      // number of tests that failed
	Skipped     int      // number of tests skipped
	Total       int      // total tests run
	Failures    []string // specific failure messages
	RawOutput   string   // the original test output
	ExitSuccess bool     // whether the command exited successfully
	NoTests     bool     // true if no tests were found/run
}

// IsSuccess returns true if all tests passed and command succeeded.
func (r TestResult) IsSuccess() bool {
	return r.ExitSuccess && r.Failed == 0 && !r.NoTests
}

// Summary returns a human-readable summary of the test results.
func (r TestResult) Summary() string {
	if r.NoTests {
		return "no tests found or executed"
	}
	if r.Total == 0 {
		return "test output could not be parsed"
	}
	return strconv.Itoa(r.Passed) + " passed, " +
		strconv.Itoa(r.Failed) + " failed, " +
		strconv.Itoa(r.Skipped) + " skipped"
}

// ParseTestOutput parses test output from various test frameworks.
// It tries to detect the framework from the output and parse accordingly.
func ParseTestOutput(output string, exitSuccess bool) TestResult {
	result := TestResult{
		RawOutput:   output,
		ExitSuccess: exitSuccess,
	}

	// Try different parsers in order of specificity
	if parsed := parseGoTestOutput(output); parsed.Total > 0 {
		result.Passed = parsed.Passed
		result.Failed = parsed.Failed
		result.Skipped = parsed.Skipped
		result.Total = parsed.Total
		result.Failures = parsed.Failures
		return result
	}

	if parsed := parseJestOutput(output); parsed.Total > 0 {
		result.Passed = parsed.Passed
		result.Failed = parsed.Failed
		result.Skipped = parsed.Skipped
		result.Total = parsed.Total
		result.Failures = parsed.Failures
		return result
	}

	if parsed := parsePytestOutput(output); parsed.Total > 0 {
		result.Passed = parsed.Passed
		result.Failed = parsed.Failed
		result.Skipped = parsed.Skipped
		result.Total = parsed.Total
		result.Failures = parsed.Failures
		return result
	}

	// Check for "no tests" indicators
	if isNoTestsOutput(output) {
		result.NoTests = true
		return result
	}

	// Fallback: if command succeeded with no parseable output, assume success
	if exitSuccess && len(output) > 0 {
		result.Passed = 1
		result.Total = 1
	}

	return result
}

// parseGoTestOutput parses Go test output.
// Looks for patterns like: "ok  	pkg	0.123s" or "FAIL	pkg	0.123s"
// And summary lines like: "PASS" or "FAIL"
func parseGoTestOutput(output string) TestResult {
	result := TestResult{}

	// Go test verbose output: "--- PASS:" or "--- FAIL:"
	passRe := regexp.MustCompile(`(?m)^--- PASS:`)
	failRe := regexp.MustCompile(`(?m)^--- FAIL:`)
	skipRe := regexp.MustCompile(`(?m)^--- SKIP:`)

	result.Passed = len(passRe.FindAllString(output, -1))
	result.Failed = len(failRe.FindAllString(output, -1))
	result.Skipped = len(skipRe.FindAllString(output, -1))
	result.Total = result.Passed + result.Failed + result.Skipped

	// If no verbose output, look for package-level results
	if result.Total == 0 {
		okRe := regexp.MustCompile(`(?m)^ok\s+`)
		failPkgRe := regexp.MustCompile(`(?m)^FAIL\s+`)

		okCount := len(okRe.FindAllString(output, -1))
		failCount := len(failPkgRe.FindAllString(output, -1))

		if okCount > 0 || failCount > 0 {
			result.Passed = okCount
			result.Failed = failCount
			result.Total = okCount + failCount
		}
	}

	// Extract failure messages
	if result.Failed > 0 {
		failMsgRe := regexp.MustCompile(`(?m)^--- FAIL: (\S+).*\n((?:.*\n)*?)(?:--- |FAIL|PASS|ok\s)`)
		matches := failMsgRe.FindAllStringSubmatch(output, -1)
		for _, m := range matches {
			if len(m) >= 2 {
				result.Failures = append(result.Failures, strings.TrimSpace(m[1]+": "+m[2]))
			}
		}
	}

	return result
}

// parseJestOutput parses Jest/npm test output.
// Looks for patterns like: "Tests: 5 passed, 2 failed, 7 total"
func parseJestOutput(output string) TestResult {
	result := TestResult{}

	// Jest summary line: "Tests:       2 failed, 3 passed, 5 total"
	summaryRe := regexp.MustCompile(`Tests:\s+(?:(\d+)\s+failed,?\s*)?(?:(\d+)\s+skipped,?\s*)?(?:(\d+)\s+passed,?\s*)?(\d+)\s+total`)
	if m := summaryRe.FindStringSubmatch(output); m != nil {
		if m[1] != "" {
			result.Failed, _ = strconv.Atoi(m[1])
		}
		if m[2] != "" {
			result.Skipped, _ = strconv.Atoi(m[2])
		}
		if m[3] != "" {
			result.Passed, _ = strconv.Atoi(m[3])
		}
		if m[4] != "" {
			result.Total, _ = strconv.Atoi(m[4])
		}
		return result
	}

	// Alternative format: "X passing", "X failing"
	passingRe := regexp.MustCompile(`(\d+)\s+passing`)
	failingRe := regexp.MustCompile(`(\d+)\s+failing`)

	if m := passingRe.FindStringSubmatch(output); m != nil {
		result.Passed, _ = strconv.Atoi(m[1])
	}
	if m := failingRe.FindStringSubmatch(output); m != nil {
		result.Failed, _ = strconv.Atoi(m[1])
	}

	result.Total = result.Passed + result.Failed + result.Skipped

	return result
}

// parsePytestOutput parses pytest output.
// Looks for patterns like: "5 passed, 2 failed, 1 skipped"
func parsePytestOutput(output string) TestResult {
	result := TestResult{}

	// Pytest summary: "===== 3 passed, 1 failed, 2 skipped in 1.23s ====="
	summaryRe := regexp.MustCompile(`=+\s*((?:\d+\s+\w+(?:,\s*)?)+)\s+in\s+[\d.]+s\s*=+`)
	if m := summaryRe.FindStringSubmatch(output); m != nil {
		summary := m[1]

		passedRe := regexp.MustCompile(`(\d+)\s+passed`)
		failedRe := regexp.MustCompile(`(\d+)\s+failed`)
		skippedRe := regexp.MustCompile(`(\d+)\s+skipped`)
		errorRe := regexp.MustCompile(`(\d+)\s+error`)

		if pm := passedRe.FindStringSubmatch(summary); pm != nil {
			result.Passed, _ = strconv.Atoi(pm[1])
		}
		if fm := failedRe.FindStringSubmatch(summary); fm != nil {
			result.Failed, _ = strconv.Atoi(fm[1])
		}
		if sm := skippedRe.FindStringSubmatch(summary); sm != nil {
			result.Skipped, _ = strconv.Atoi(sm[1])
		}
		if em := errorRe.FindStringSubmatch(summary); em != nil {
			errCount, _ := strconv.Atoi(em[1])
			result.Failed += errCount
		}

		result.Total = result.Passed + result.Failed + result.Skipped
	}

	return result
}

// isNoTestsOutput checks if the output indicates no tests were found.
func isNoTestsOutput(output string) bool {
	noTestPatterns := []string{
		"no tests to run",
		"no test files",
		"no tests found",
		"0 tests",
		"collected 0 items",
		"[no test files]",
		"testing: warning: no tests to run",
	}

	lower := strings.ToLower(output)
	for _, pattern := range noTestPatterns {
		if strings.Contains(lower, pattern) {
			return true
		}
	}
	return false
}
