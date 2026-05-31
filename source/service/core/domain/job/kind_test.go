package job

import "testing"

func TestKind_EnqueuePackageName(t *testing.T) {
	cases := []struct {
		k    Kind
		want string
	}{
		{KindEvaluation, "ticketsevaluation"},
		{KindExecution, "ticketsexecution"},
		{KindDecomposition, "decomposition"},
		{KindCodeReview, "codereview"},
		{KindNaokifileEvaluation, "naokifileevaluation"},
		{KindRepositoryInitialization, "repositoryinitialization"},
		{KindSendEmail, "sendemail"},
		{KindOutboundCheck, "outboundcheck"},
	}
	for _, tc := range cases {
		if got := tc.k.EnqueuePackageName(); got != tc.want {
			t.Errorf("%s.EnqueuePackageName() = %q, want %q", tc.k, got, tc.want)
		}
	}
}
