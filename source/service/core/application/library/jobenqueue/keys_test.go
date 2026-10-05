package jobenqueue_test

import (
	"slices"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobenqueue"
	"naokiagents/service/core/application/library/jobenqueue/billingseatsync"
	"naokiagents/service/core/application/library/jobenqueue/codereview"
	"naokiagents/service/core/application/library/jobenqueue/decomposition"
	"naokiagents/service/core/application/library/jobenqueue/environmentboot"
	"naokiagents/service/core/application/library/jobenqueue/environmentteardown"
	"naokiagents/service/core/application/library/jobenqueue/gitsyncbase"
	"naokiagents/service/core/application/library/jobenqueue/naokifileevaluation"
	"naokiagents/service/core/application/library/jobenqueue/outboundcheck"
	"naokiagents/service/core/application/library/jobenqueue/repositoryinitialization"
	"naokiagents/service/core/application/library/jobenqueue/sendemail"
	"naokiagents/service/core/application/library/jobenqueue/supabasebranchprovision"
	"naokiagents/service/core/application/library/jobenqueue/ticketactionrun"
	"naokiagents/service/core/application/library/jobenqueue/ticketsevaluation"
	"naokiagents/service/core/application/library/jobenqueue/ticketsexecution"
	"naokiagents/service/core/domain/outbound"
)

func TestKeys_SkipsEmptyIDsAndRepeats(t *testing.T) {
	got := jobenqueue.Keys([]string{"t-1", "", " t-2 ", "t-1"}, "p-1", "")
	if want := []string{"ticket:t-1", "ticket:t-2", "project:p-1"}; !slices.Equal(got, want) {
		t.Fatalf("keys = %v, want %v", got, want)
	}
	if got := jobenqueue.Keys(nil, "", ""); len(got) != 0 {
		t.Fatalf("keys of nothing = %v, want none", got)
	}
}

// Every kind declares every ticket, project and repository its request or
// payload carries, because that is all the queue can find a job by. A kind
// that carries none does not implement the interface.
func TestEveryRequestDeclaresAllItsIDs(t *testing.T) {
	tests := []struct {
		name string
		req  interfaces.JobEnqueueRequest
		want []string // nil: the request must not implement JobEnqueueKeys
	}{
		{"codereview", codereview.JobRequest{TicketID: "t-1"}, []string{"ticket:t-1"}},
		{"codereview without ticket", codereview.JobRequest{}, []string{}},
		{"decomposition", decomposition.JobRequest{TicketID: "t-1"}, []string{"ticket:t-1"}},
		{"environmentboot", environmentboot.JobRequest{TicketID: "t-1", ProjectID: "p-1"}, []string{"ticket:t-1", "project:p-1"}},
		{"environmentboot without ticket", environmentboot.JobRequest{ProjectID: "p-1"}, []string{"project:p-1"}},
		{"environmentteardown", environmentteardown.JobRequest{TicketID: "t-1"}, []string{"ticket:t-1"}},
		{"gitsyncbase", gitsyncbase.JobRequest{TicketID: "t-1", ProjectID: "p-1"}, []string{"ticket:t-1", "project:p-1"}},
		{"naokifileevaluation", naokifileevaluation.JobRequest{RepositoryID: "r-1"}, []string{"repo:r-1"}},
		{"outboundcheck ticket scope", outboundcheck.JobRequest{Scope: outbound.Scope{Kind: outbound.ScopeTicket, Value: "t-1"}}, []string{"ticket:t-1"}},
		{"outboundcheck other scope", outboundcheck.JobRequest{Scope: outbound.Scope{Kind: "OTHER", Value: "x"}}, []string{}},
		{"repositoryinitialization", repositoryinitialization.JobRequest{ProjectID: "p-1"}, []string{"project:p-1"}},
		{"ticketactionrun", ticketactionrun.JobRequest{TicketID: "t-1"}, []string{"ticket:t-1"}},
		{"ticketsevaluation", ticketsevaluation.JobRequest{Tickets: []string{"t-1", "t-2"}, ProjectID: "p-1"}, []string{"ticket:t-1", "ticket:t-2", "project:p-1"}},
		{"ticketsexecution", ticketsexecution.JobRequest{TicketID: "t-1"}, []string{"ticket:t-1"}},
		{"billingseatsync", billingseatsync.JobRequest{}, nil},
		{"sendemail", sendemail.JobRequest{}, nil},
		{"supabasebranchprovision", supabasebranchprovision.JobRequest{AssignmentID: "a-1"}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			k, ok := tc.req.(interfaces.JobEnqueueKeys)
			if tc.want == nil {
				if ok {
					t.Fatalf("%T carries no ticket, project or repository and must not implement JobEnqueueKeys", tc.req)
				}
				return
			}
			if !ok {
				t.Fatalf("%T does not implement JobEnqueueKeys", tc.req)
			}
			if got := k.Keys(); !slices.Equal(got, tc.want) && !(len(got) == 0 && len(tc.want) == 0) {
				t.Fatalf("keys = %v, want %v", got, tc.want)
			}
		})
	}
}
