package sessions

const (
	// Session transcript UI — independent of INTERNAL:SESSIONS:MAX_HISTORY_MESSAGES
	// (that caps LLM context prep only).
	sessionChatDefaultLimit = 500
	sessionChatMaxLimit     = 1000
)

// normalizeSessionChatLimit clamps the UI page size. Not used by PrepareHistory.
func normalizeSessionChatLimit(limit int) int {
	if limit <= 0 {
		return sessionChatDefaultLimit
	}
	if limit > sessionChatMaxLimit {
		return sessionChatMaxLimit
	}
	return limit
}

// chatListFetchOffset maps a UI list request onto ListMessages' oldest-first
// pagination. With offset=0 (the normal chat refresh), return the newest
// `limit` rows so the latest assistant turn stays visible after clearStream.
// An explicit offset>0 keeps ASC-from-start pagination.
//
// Context / MaxHistoryMessages does not call this.
func chatListFetchOffset(offset, limit, total int) int {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = sessionChatDefaultLimit
	}
	if offset == 0 && total > limit {
		return total - limit
	}
	return offset
}

// chatListNeedsRefetch reports whether a list result at fetchedAt must be
// re-queried to satisfy the newest-window rule for requestOffset (usually 0).
func chatListNeedsRefetch(requestOffset, limit, total, fetchedAt int) (want int, refetch bool) {
	want = chatListFetchOffset(requestOffset, limit, total)
	return want, want != fetchedAt
}
