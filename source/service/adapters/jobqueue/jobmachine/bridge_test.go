package jobmachinebridge

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/jobmachine"
	"naokiagents/services/jobmachine/memory"
)

// fill sets every field of the struct v points to a distinct non-zero value,
// so a field the bridge does not translate comes back zero and fails the
// round trip.
func fill(t *testing.T, v reflect.Value, n *int) {
	t.Helper()
	*n++
	switch v.Kind() {
	case reflect.String:
		v.SetString(fmt.Sprintf("s%d", *n))
	case reflect.Uint8:
		v.SetUint(uint64(*n%250 + 1))
	case reflect.Int, reflect.Int64:
		v.SetInt(int64(*n))
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fill(t, v.Elem(), n)
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 2, 2))
		for i := 0; i < 2; i++ {
			fill(t, v.Index(i), n)
		}
	case reflect.Struct:
		if v.Type() == reflect.TypeOf(time.Time{}) {
			v.Set(reflect.ValueOf(time.Date(2026, 10, 5, 12, 0, *n, 0, time.UTC)))
			return
		}
		for i := 0; i < v.NumField(); i++ {
			fill(t, v.Field(i), n)
		}
	default:
		t.Fatalf("fill: unsupported kind %s (%s)", v.Kind(), v.Type())
	}
}

func filled[T any](t *testing.T) T {
	t.Helper()
	var x T
	n := 0
	fill(t, reflect.ValueOf(&x).Elem(), &n)
	return x
}

// Every field of the Naoki job and log survives the trip through the
// service's types, in both directions. A field added to either side and not
// translated shows up as a zero on the way back.
func TestRoundTripKeepsEveryField(t *testing.T) {
	j := filled[job.Job](t)
	if got := fromJob(toJob(j)); !reflect.DeepEqual(got, j) {
		t.Fatalf("job round trip:\n got %+v\nwant %+v", got, j)
	}
	sj := filled[jobmachine.Job](t)
	if got := toJob(fromJob(sj)); !reflect.DeepEqual(got, sj) {
		t.Fatalf("service job round trip:\n got %+v\nwant %+v", got, sj)
	}
	l := filled[job.JobLog](t)
	if got := fromLog(toLog(l)); !reflect.DeepEqual(got, l) {
		t.Fatalf("log round trip:\n got %+v\nwant %+v", got, l)
	}
	sl := filled[jobmachine.JobLog](t)
	if got := toLog(fromLog(sl)); !reflect.DeepEqual(got, sl) {
		t.Fatalf("service log round trip:\n got %+v\nwant %+v", got, sl)
	}
}

// The service's sentinels reach callers as the port's, bare or wrapped, with
// the context text intact.
func TestTranslateMapsTheSentinels(t *testing.T) {
	if got := translate(jobmachine.ErrNoJob); got != output.ErrNoJob {
		t.Fatalf("bare ErrNoJob = %v, want the port's", got)
	}
	wrapped := translate(fmt.Errorf("complete job j-1: %w", jobmachine.ErrLeaseLost))
	if !errors.Is(wrapped, output.ErrLeaseLost) || !errors.Is(wrapped, jobmachine.ErrLeaseLost) {
		t.Fatalf("wrapped = %v, want it to match both sentinels", wrapped)
	}
	if want := "complete job j-1: " + output.ErrLeaseLost.Error(); wrapped.Error() != want {
		t.Fatalf("wrapped text = %q, want %q", wrapped.Error(), want)
	}
	other := errors.New("boom")
	if translate(other) != other || translate(nil) != nil {
		t.Fatal("other errors and nil pass through")
	}
}

// The whole port, over the in-memory driver: the bridge is a faithful
// output.JobQueue.
func TestBridgeOverMemory(t *testing.T) {
	ctx := context.Background()
	b := New(memory.New())

	if _, _, err := b.Claim(ctx, "w", nil); !errors.Is(err, output.ErrNoJob) {
		t.Fatalf("claim on empty: err = %v, want the port's ErrNoJob", err)
	}
	enq, err := b.Enqueue(ctx, job.Job{
		Kind: job.KindExecution, OrganizationID: "org-1", Idempotency: "k", Keys: []string{job.TicketKey("t-1")},
		Payload: []byte(`{}`), ClaimableAt: time.Now().Add(-time.Second),
	})
	if err != nil || enq.Kind != job.KindExecution || enq.Status != job.StatusQueued {
		t.Fatalf("enqueue = %+v, %v", enq, err)
	}
	got, log, err := b.ClaimCapped(ctx, "w-1", job.KindExecution, job.Caps{Total: 1, PerOrganization: 1})
	if err != nil || got.ID != enq.ID || log.Lease() != (job.Lease{JobID: enq.ID, ID: got.LeaseID}) {
		t.Fatalf("claim = %+v, %+v, %v", got, log, err)
	}
	active, err := b.ListByKeys(ctx, []string{job.TicketKey("t-1")}, true)
	if err != nil || len(active) != 1 || active[0].Status != job.StatusRunning {
		t.Fatalf("list = %+v, %v", active, err)
	}
	if err := b.Complete(ctx, log.Lease(), job.LogStatusSucceeded, "", nil); err != nil {
		t.Fatal(err)
	}
	if err := b.Complete(ctx, log.Lease(), job.LogStatusSucceeded, "", nil); !errors.Is(err, output.ErrLeaseLost) {
		t.Fatalf("second complete: err = %v, want the port's ErrLeaseLost", err)
	}
	if m, err := b.GetByIDs(ctx, []string{enq.ID}); err != nil || m[enq.ID] == nil || m[enq.ID].Status != job.StatusFinished {
		t.Fatalf("get by ids = %+v, %v", m, err)
	}
	if missing, err := b.GetByID(ctx, "nope"); err != nil || missing != nil {
		t.Fatalf("get missing = %v, %v", missing, err)
	}

	// The startup sweep goes through the bridge too.
	if _, err := b.Enqueue(ctx, job.Job{Kind: job.KindExecution, Idempotency: "k2", ClaimableAt: time.Now().Add(-time.Second)}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.Claim(ctx, "w-2", []job.Kind{job.KindExecution}); err != nil {
		t.Fatal(err)
	}
	reclaimed, err := b.ReclaimStaleRunning(ctx, time.Now().Add(time.Minute), "stale")
	if err != nil || len(reclaimed) != 1 || reclaimed[0].Idempotency != "k2" || reclaimed[0].Kind != job.KindExecution {
		t.Fatalf("reclaimed = %+v, %v", reclaimed, err)
	}
}
