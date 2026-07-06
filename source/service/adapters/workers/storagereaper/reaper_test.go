package storagereaper

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/domain/storageobject"
	"naokiagents/service/core/ports/output"
)

// ── minimal port stubs ────────────────────────────────────────────

type stubObjects struct {
	list      []storageobject.Object
	deleteFn  func(id string) error
	deleted   []string
	knownKeys map[string]bool // object_keys with a metadata row (Entry 2)
}

func (s *stubObjects) Create(context.Context, string, storageobject.Object) (storageobject.Object, error) {
	return storageobject.Object{}, nil
}
func (s *stubObjects) GetByID(context.Context, string) (storageobject.Object, error) {
	return storageobject.Object{}, nil
}
func (s *stubObjects) Delete(_ context.Context, id string) error {
	if err := s.deleteFn(id); err != nil {
		return err
	}
	s.deleted = append(s.deleted, id)
	return nil
}
func (s *stubObjects) ListCreatedBefore(context.Context, time.Time, int) ([]storageobject.Object, error) {
	return s.list, nil
}
func (s *stubObjects) ExistsByObjectKey(_ context.Context, objectKey string) (bool, error) {
	return s.knownKeys[objectKey], nil
}

type stubBuckets struct{}

func (stubBuckets) GetByID(_ context.Context, id string) (storageobject.Bucket, error) {
	return storageobject.Bucket{ID: id, StorageName: "org_x"}, nil
}
func (stubBuckets) GetPlatformBySlug(context.Context, string) (storageobject.Bucket, error) {
	return storageobject.Bucket{}, nil
}
func (stubBuckets) GetByOrganization(context.Context, string) (storageobject.Bucket, error) {
	return storageobject.Bucket{}, nil
}
func (stubBuckets) EnsureForOrganization(context.Context, string) (storageobject.Bucket, error) {
	return storageobject.Bucket{}, nil
}

type stubStore struct {
	removed []string
	buckets []string
	// objects maps storageName → the stored objects returned by List (any prefix).
	objects map[string][]output.StoredObject
}

func (stubStore) EnsureBucket(context.Context, string) error { return nil }
func (stubStore) Store(context.Context, string, string, string, io.Reader, int64) error {
	return nil
}
func (stubStore) SignedURL(context.Context, string, string, time.Duration) (string, error) {
	return "", nil
}
func (s *stubStore) Remove(_ context.Context, _, objectKey string) error {
	s.removed = append(s.removed, objectKey)
	return nil
}
func (s *stubStore) ListBuckets(context.Context) ([]string, error) {
	return s.buckets, nil
}
func (s *stubStore) List(_ context.Context, storageName, prefix string) ([]output.StoredObject, error) {
	var out []output.StoredObject
	for _, o := range s.objects[storageName] {
		if strings.HasPrefix(o.Key, prefix) {
			out = append(out, o)
		}
	}
	return out, nil
}

// ── tests ─────────────────────────────────────────────────────────

func TestSweepOnce_ReapsUnreferencedSkipsReferenced(t *testing.T) {
	objects := &stubObjects{
		list: []storageobject.Object{
			{ID: "obj-free", BucketID: "b1", ObjectKey: "logo/obj-free"},
			{ID: "obj-ref", BucketID: "b1", ObjectKey: "logo/obj-ref"},
		},
		deleteFn: func(id string) error {
			if id == "obj-ref" {
				return errors.New(`pq: update or delete violates foreign key constraint (SQLSTATE 23503)`)
			}
			return nil
		},
	}
	store := &stubStore{}
	r := NewReaper(objects, stubBuckets{}, store, Config{}, nil)

	reaped, err := r.SweepOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if reaped != 1 {
		t.Fatalf("reaped = %d, want 1", reaped)
	}
	if len(objects.deleted) != 1 || objects.deleted[0] != "obj-free" {
		t.Fatalf("deleted = %v, want [obj-free]", objects.deleted)
	}
	if len(store.removed) != 1 || store.removed[0] != "logo/obj-free" {
		t.Fatalf("removed = %v, want [logo/obj-free]", store.removed)
	}
}

func TestSweepOnce_Idempotent(t *testing.T) {
	// Second pass over the same referenced-only state reaps nothing.
	objects := &stubObjects{
		list:     []storageobject.Object{{ID: "obj-ref", BucketID: "b1", ObjectKey: "logo/obj-ref"}},
		deleteFn: func(string) error { return errors.New("SQLSTATE 23503") },
	}
	r := NewReaper(objects, stubBuckets{}, &stubStore{}, Config{}, nil)
	for i := 0; i < 2; i++ {
		reaped, err := r.SweepOnce(context.Background())
		if err != nil || reaped != 0 {
			t.Fatalf("pass %d: reaped=%d err=%v", i, reaped, err)
		}
	}
}

func TestSweepOnce_ReapsOrphanBytesEntry2(t *testing.T) {
	old := time.Now().Add(-48 * time.Hour) // outside the grace window
	recent := time.Now()                   // inside the grace window
	objects := &stubObjects{
		deleteFn:  func(string) error { return nil },
		knownKeys: map[string]bool{"avatars/acc/backed": true},
	}
	store := &stubStore{
		buckets: []string{"plt_public", "org_x", "other_bucket"},
		objects: map[string][]output.StoredObject{
			"plt_public": {
				{Key: "avatars/acc/orphan", UpdatedAt: old},   // no row, old → reap
				{Key: "avatars/acc/backed", UpdatedAt: old},   // has row → skip
				{Key: "avatars/acc/fresh", UpdatedAt: recent}, // no row but recent → grace
			},
			"org_x": {
				{Key: "logo/org/orphan", UpdatedAt: old}, // no row, old → reap
			},
			"other_bucket": { // unmanaged prefix → never touched
				{Key: "avatars/acc/nope", UpdatedAt: old},
			},
		},
	}
	r := NewReaper(objects, stubBuckets{}, store, Config{}, nil)

	reaped, err := r.SweepOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if reaped != 2 {
		t.Fatalf("reaped = %d, want 2", reaped)
	}
	got := map[string]bool{}
	for _, k := range store.removed {
		got[k] = true
	}
	want := map[string]bool{"avatars/acc/orphan": true, "logo/org/orphan": true}
	if len(got) != len(want) {
		t.Fatalf("removed = %v, want keys %v", store.removed, want)
	}
	for k := range want {
		if !got[k] {
			t.Fatalf("removed = %v, missing %q", store.removed, k)
		}
	}
}
