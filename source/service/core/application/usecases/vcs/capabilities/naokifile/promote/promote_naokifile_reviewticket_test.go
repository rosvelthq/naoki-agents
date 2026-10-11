package promote

import (
	"context"
	"errors"
	"strings"
	"testing"

	createticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/create"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/ports/output"
)

type fakeTrackers struct {
	trackers []tickettracker.TicketTracker
	err      error
}

func (f *fakeTrackers) Create(context.Context, tickettracker.TicketTracker) (string, error) {
	return "", errors.New("unused")
}
func (f *fakeTrackers) GetByID(context.Context, string) (*tickettracker.TicketTracker, error) {
	return nil, errors.New("unused")
}
func (f *fakeTrackers) ListByProject(context.Context, string, int, int) ([]tickettracker.TicketTracker, int, error) {
	return f.trackers, len(f.trackers), f.err
}
func (f *fakeTrackers) Delete(context.Context, string) error { return errors.New("unused") }

type fakeCreator struct {
	calls int
	id    string
	err   error
	last  createticket.Command
}

func (f *fakeCreator) Execute(_ context.Context, cmd createticket.Command) (createticket.Response, error) {
	f.calls++
	f.last = cmd
	if f.err != nil {
		return createticket.Response{}, f.err
	}
	return createticket.Response{ID: f.id}, nil
}

type fakePromotions struct {
	upserts int
	err     error
	last    output.NaokifilePromotion
}

func (f *fakePromotions) Create(context.Context, output.NaokifilePromotion) (*output.NaokifilePromotion, error) {
	return nil, errors.New("unused")
}
func (f *fakePromotions) Get(context.Context, string, string, string, string) (*output.NaokifilePromotion, error) {
	return nil, errors.New("unused")
}
func (f *fakePromotions) Upsert(_ context.Context, p output.NaokifilePromotion) (*output.NaokifilePromotion, error) {
	f.upserts++
	f.last = p
	if f.err != nil {
		return nil, f.err
	}
	out := p
	return &out, nil
}

func openPromotion() *output.NaokifilePromotion {
	number := int64(42)
	return &output.NaokifilePromotion{
		ID:                "promo-1",
		RevisionID:        "rev-1",
		DocumentHash:      "hash-1",
		BaseBranch:        "main",
		HeadBranch:        "naoki/naokifile-rev-1",
		State:             stateOpen,
		PullRequestURL:    "https://github.com/acme/widgets/pull/42",
		PullRequestNumber: &number,
	}
}

func newSubject(trackers *fakeTrackers, creator *fakeCreator, promotions *fakePromotions) *UseCase {
	return &UseCase{trackers: trackers, reviewTickets: creator, promotions: promotions}
}

func TestEnsureReviewTicket_createsAndLinks(t *testing.T) {
	creator := &fakeCreator{id: "ticket-9"}
	promotions := &fakePromotions{}
	u := newSubject(&fakeTrackers{trackers: []tickettracker.TicketTracker{{ID: "tracker-1"}}}, creator, promotions)

	got := u.ensureReviewTicket(context.Background(), Command{ProjectID: "proj-1", RequestedByAccountID: "acct-1"}, openPromotion())

	if got.Problem != "" {
		t.Fatalf("unexpected soft error: %s", got.Problem)
	}
	if got.TrackerID != "tracker-1" {
		t.Fatalf("tracker id must surface for deep-linking, got %q", got.TrackerID)
	}
	if got.Promotion.ReviewTicketID != "ticket-9" {
		t.Fatalf("review ticket id = %q", got.Promotion.ReviewTicketID)
	}
	if promotions.upserts != 1 || promotions.last.ReviewTicketID != "ticket-9" {
		t.Fatalf("link not persisted: upserts=%d last=%q", promotions.upserts, promotions.last.ReviewTicketID)
	}
	if creator.last.Status == nil || *creator.last.Status != "IN_REVIEW" {
		t.Fatalf("ticket status = %v", creator.last.Status)
	}
	if creator.last.TrackerID != "tracker-1" || creator.last.AccountID != "acct-1" {
		t.Fatalf("tracker/account = %q/%q", creator.last.TrackerID, creator.last.AccountID)
	}
	if !strings.Contains(creator.last.Description, "https://github.com/acme/widgets/pull/42") {
		t.Fatalf("description missing PR url: %q", creator.last.Description)
	}
}

func TestEnsureReviewTicket_isIdempotentOnceLinked(t *testing.T) {
	creator := &fakeCreator{id: "ticket-9"}
	promotions := &fakePromotions{}
	u := newSubject(&fakeTrackers{trackers: []tickettracker.TicketTracker{{ID: "tracker-1"}}}, creator, promotions)

	promotion := openPromotion()
	promotion.ReviewTicketID = "ticket-existing"

	got := u.ensureReviewTicket(context.Background(), Command{ProjectID: "proj-1"}, promotion)

	if got.Problem != "" {
		t.Fatalf("unexpected soft error: %s", got.Problem)
	}
	if creator.calls != 0 {
		t.Fatalf("expected no ticket creation, got %d calls", creator.calls)
	}
	if promotions.upserts != 0 {
		t.Fatalf("expected no upsert, got %d", promotions.upserts)
	}
	if got.Promotion.ReviewTicketID != "ticket-existing" {
		t.Fatalf("review ticket id = %q", got.Promotion.ReviewTicketID)
	}
	// The tracker still comes back: without it the UI knows a ticket exists but
	// has no route to open it, which is what "(already existed)" used to mean.
	if got.TrackerID != "tracker-1" {
		t.Fatalf("idempotent path must still resolve the tracker so the ticket is linkable, got %q", got.TrackerID)
	}
}

func TestEnsureReviewTicket_softFailsWithoutTracker(t *testing.T) {
	creator := &fakeCreator{id: "ticket-9"}
	u := newSubject(&fakeTrackers{}, creator, &fakePromotions{})

	got := u.ensureReviewTicket(context.Background(), Command{ProjectID: "proj-1"}, openPromotion())

	if !strings.Contains(got.Problem, "no ticket tracker") {
		t.Fatalf("soft error = %q", got.Problem)
	}
	if creator.calls != 0 {
		t.Fatalf("expected no ticket creation, got %d", creator.calls)
	}
	if got.Promotion.ReviewTicketID != "" {
		t.Fatalf("promotion must stay unlinked, got %q", got.Promotion.ReviewTicketID)
	}
}

func TestEnsureReviewTicket_reportsTicketIDWhenLinkFails(t *testing.T) {
	creator := &fakeCreator{id: "ticket-9"}
	promotions := &fakePromotions{err: errors.New("db down")}
	u := newSubject(&fakeTrackers{trackers: []tickettracker.TicketTracker{{ID: "tracker-1"}}}, creator, promotions)

	got := u.ensureReviewTicket(context.Background(), Command{ProjectID: "proj-1"}, openPromotion())

	// The ticket exists but is unlinked: the id must surface or it is orphaned.
	if !strings.Contains(got.Problem, "ticket-9") {
		t.Fatalf("soft error must name the orphaned ticket, got %q", got.Problem)
	}
	if got.Promotion.ReviewTicketID != "" {
		t.Fatalf("promotion must not claim a link that did not persist, got %q", got.Promotion.ReviewTicketID)
	}
}

func TestEnsureReviewTicket_noopWhenUnwired(t *testing.T) {
	u := &UseCase{promotions: &fakePromotions{}}

	got := u.ensureReviewTicket(context.Background(), Command{ProjectID: "proj-1"}, openPromotion())

	if got.Problem != "" || got.Promotion.ReviewTicketID != "" {
		t.Fatalf("unwired promote must stay silent: err=%q id=%q", got.Problem, got.Promotion.ReviewTicketID)
	}
}

func TestEnsureReviewTicket_skipsPromotionWithoutPR(t *testing.T) {
	creator := &fakeCreator{id: "ticket-9"}
	u := newSubject(&fakeTrackers{trackers: []tickettracker.TicketTracker{{ID: "tracker-1"}}}, creator, &fakePromotions{})

	promotion := openPromotion()
	promotion.PullRequestURL = ""

	got := u.ensureReviewTicket(context.Background(), Command{ProjectID: "proj-1"}, promotion)

	if got.Problem != "" || creator.calls != 0 {
		t.Fatalf("no PR means nothing to review: err=%q calls=%d", got.Problem, creator.calls)
	}
}
