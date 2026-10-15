package naokifilememory

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/memory"
)

func profileNote(repo, title, key, anchor string, created time.Time) memory.OrgNote {
	return memory.OrgNote{OrganizationID: orgA, RepositoryID: repo, Kind: memory.NoteFact, Title: title,
		Body: "old " + title, Tags: []string{"profile:" + key, "node"}, Anchor: anchor, CreatedAt: created}
}

func profileReq() interfaces.NaokifileRepositoryProfileRequest {
	return interfaces.NaokifileRepositoryProfileRequest{
		Scope: scopeA, JobID: uid(900), Overview: "src/ is the app; see the profile notes", Anchor: "head",
		Tags: []string{"node", "next"},
		Sections: []interfaces.NaokifileProfileSection{
			{Title: "Conventions", Body: "Components in src/components, PascalCase files."},
			{Title: "Run, test, verify", Body: "go test ./... runs the unit tests."},
		},
	}
}

func TestWantProfileWhenAbsentOrStale(t *testing.T) {
	svc, _, _, org := newSvc()
	now := time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return now }
	ctx := context.Background()

	// A lesson, the map and another repository's profile are not this profile.
	org.add(memory.OrgNote{OrganizationID: orgA, RepositoryID: repo1, Kind: memory.NoteLesson, Title: "How this repository runs", Body: "b"})
	org.add(memory.OrgNote{OrganizationID: orgA, RepositoryID: repo1, Kind: memory.NoteMap, Title: "Repository map", Body: "b", Anchor: "head", CreatedAt: now})
	org.add(profileNote(repo2, "Conventions", "conventions", "head", now))
	if want, err := svc.WantProfile(ctx, scopeA, "head"); err != nil || !want {
		t.Fatalf("absent: want=%v err=%v", want, err)
	}

	org.add(profileNote(repo1, "Conventions", "conventions", "old", now.Add(-20*24*time.Hour)))
	if want, _ := svc.WantProfile(ctx, scopeA, "head"); !want {
		t.Fatal("an old profile at another commit must be rewritten")
	}
	if want, _ := svc.WantProfile(ctx, scopeA, ""); !want {
		t.Fatal("an old profile with an unknown head may be stale")
	}
	if want, _ := svc.WantProfile(ctx, scopeA, "old"); want {
		t.Fatal("same commit: nothing to rewrite")
	}

	// The newest section decides.
	org.add(profileNote(repo1, "Run, test, verify", "run_test_verify", "old", now.Add(-2*24*time.Hour)))
	if want, _ := svc.WantProfile(ctx, scopeA, "head"); want {
		t.Fatal("a recent section keeps the profile current")
	}
	if want, _ := svc.WantProfile(ctx, scopeA, ""); want {
		t.Fatal("a recent profile is current even before the head is known")
	}

	if _, err := svc.WantProfile(ctx, interfaces.NaokifileMemoryScope{OrganizationID: orgA}, "x"); err == nil {
		t.Fatal("scope without a repository accepted")
	}
}

func TestRecordRepositoryProfileWritesTaggedSectionsAndTheMap(t *testing.T) {
	svc, _, _, org := newSvc()
	oldConv := org.add(profileNote(repo1, "Conventions", "conventions", "old", time.Time{}))
	oldMap := org.add(memory.OrgNote{OrganizationID: orgA, RepositoryID: repo1, Kind: memory.NoteMap, Title: "Repository map", Body: "old map"})
	otherRepo := org.add(profileNote(repo2, "Conventions", "conventions", "old", time.Time{}))
	lesson := org.add(memory.OrgNote{OrganizationID: orgA, RepositoryID: repo1, Kind: memory.NoteLesson, Title: "Conventions", Body: "a lesson that happens to share the title"})

	res, err := svc.RecordRepositoryProfile(context.Background(), profileReq())
	if err != nil || !res.Map.Written || len(res.Sections) != 2 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	for _, sr := range res.Sections {
		if !sr.Result.Written {
			t.Fatalf("section %q not written: %+v", sr.Title, sr.Result)
		}
		n := org.notes[sr.Result.NoteID]
		if n.Kind != memory.NoteFact || n.Title != sr.Title || n.Origin != memory.OriginAgent || n.Trust != 100 ||
			n.Anchor != "head" || n.RepositoryID != repo1 || n.CreatedByJob != uid(900) {
			t.Fatalf("section note = %+v", n)
		}
		if !slices.Equal(n.Audience, []string{"naokifile", "session"}) {
			t.Fatalf("audience = %v", n.Audience)
		}
		if len(n.Tags) != 3 || n.Tags[1] != "node" || n.Tags[2] != "next" {
			t.Fatalf("tags = %v", n.Tags)
		}
	}
	conv := org.notes[res.Sections[0].Result.NoteID]
	run := org.notes[res.Sections[1].Result.NoteID]
	if conv.Tags[0] != "profile:conventions" || run.Tags[0] != "profile:run_test_verify" || run.Title != "Run, test, verify" {
		t.Fatalf("conv=%+v run=%+v", conv, run)
	}
	if org.notes[oldConv].Status != memory.NoteArchived || org.notes[oldConv].SupersededBy != conv.ID {
		t.Fatalf("old section = %+v", org.notes[oldConv])
	}
	if org.notes[oldMap].Status != memory.NoteArchived || org.notes[res.Map.NoteID].Kind != memory.NoteMap {
		t.Fatalf("map not replaced: old=%+v", org.notes[oldMap])
	}
	if org.notes[otherRepo].Status != memory.NoteActive || org.notes[lesson].Status != memory.NoteActive {
		t.Fatal("a note of another repository or another kind was replaced")
	}
}

func TestRecordRepositoryProfileStacksTagsAfterTheSection(t *testing.T) {
	svc, _, _, org := newSvc()
	req := profileReq()
	req.Overview = ""
	for i := 0; len(req.Tags) < 12; i++ {
		req.Tags = append(req.Tags, fmt.Sprintf("t%d", i))
	}
	res, err := svc.RecordRepositoryProfile(context.Background(), req)
	if err != nil || res.Map.Written || res.Map.Reason != "" {
		t.Fatalf("no overview must leave the map alone: %+v %v", res, err)
	}
	n := org.notes[res.Sections[0].Result.NoteID]
	if len(n.Tags) != 12 || n.Tags[0] != "profile:conventions" {
		t.Fatalf("the section tag must survive the cap: %v", n.Tags)
	}
}

func TestRecordRepositoryProfileGates(t *testing.T) {
	t.Run("not linked", func(t *testing.T) {
		svc, _, _, org := newSvc()
		req := profileReq()
		req.Scope = interfaces.NaokifileMemoryScope{OrganizationID: orgA, RepositoryID: repo2}
		res, err := svc.RecordRepositoryProfile(context.Background(), req)
		if err != nil || res.Map.Reason != ReasonNotLinked || len(org.notes) != 0 {
			t.Fatalf("res=%+v err=%v notes=%d", res, err, len(org.notes))
		}
		for _, sr := range res.Sections {
			if sr.Result.Written || sr.Result.Reason != ReasonNotLinked {
				t.Fatalf("section %+v", sr)
			}
		}
	})
	t.Run("sensitive", func(t *testing.T) {
		svc, _, _, org := newSvc()
		svc.scrubFloor = func(string) bool { return true }
		res, err := svc.RecordRepositoryProfile(context.Background(), profileReq())
		if err != nil || len(org.notes) != 0 || res.Sections[0].Result.Reason != ReasonSensitive {
			t.Fatalf("res=%+v err=%v", res, err)
		}
	})
	t.Run("scrubbed", func(t *testing.T) {
		svc, _, _, org := newSvc()
		req := profileReq()
		req.Sections = []interfaces.NaokifileProfileSection{{Title: "Run, test, verify", Body: "make dev; DB password hunter2hunter2"}}
		req.KnownSecrets = []string{"hunter2hunter2"}
		res, err := svc.RecordRepositoryProfile(context.Background(), req)
		if err != nil || !res.Sections[0].Result.Written {
			t.Fatalf("res=%+v err=%v", res, err)
		}
		if body := org.notes[res.Sections[0].Result.NoteID].Body; body == req.Sections[0].Body {
			t.Fatalf("not scrubbed: %q", body)
		}
	})
	t.Run("duplicate", func(t *testing.T) {
		svc, _, _, org := newSvc()
		org.createErr = memory.ErrDuplicateNote
		req := profileReq()
		req.Overview = ""
		res, err := svc.RecordRepositoryProfile(context.Background(), req)
		if err != nil || res.Sections[0].Result.Reason != ReasonDuplicate {
			t.Fatalf("res=%+v err=%v", res, err)
		}
	})
	t.Run("unknown title and incomplete", func(t *testing.T) {
		svc, _, _, org := newSvc()
		req := profileReq()
		req.Overview = ""
		req.Sections = []interfaces.NaokifileProfileSection{{Title: "Secrets", Body: "x"}, {Title: "Run, test, verify", Body: " "}}
		res, err := svc.RecordRepositoryProfile(context.Background(), req)
		if err != nil || len(org.notes) != 0 || res.Sections[0].Result.Reason != ReasonUnknownSection ||
			res.Sections[1].Result.Reason != ReasonIncomplete {
			t.Fatalf("res=%+v err=%v", res, err)
		}
		req.JobID = ""
		if res, _ := svc.RecordRepositoryProfile(context.Background(), req); res.Map.Reason != ReasonIncomplete {
			t.Fatalf("no job: %+v", res)
		}
	})
}

func TestProfileSectionsNeitherCountTowardNorEvictLessons(t *testing.T) {
	svc, _, _, org := newSvc()
	// The oldest notes are profile sections; then the repository is full of lessons.
	var profile []string
	for _, section := range []struct{ title, key string }{{"Conventions", "conventions"}, {"Run, test, verify", "run_test_verify"}} {
		profile = append(profile, org.add(profileNote(repo1, section.title, section.key, "a", time.Time{})))
	}
	for i := 0; i < MaxActiveNotes-1; i++ {
		org.add(memory.OrgNote{OrganizationID: orgA, RepositoryID: repo1, Kind: memory.NoteLesson, Title: fmt.Sprintf("lesson %d", i), Body: "b"})
	}
	// 41 live notes, 39 of them lessons: below the cap once profile is left out.
	if _, err := svc.RecordLesson(context.Background(), lessonReq()); err != nil {
		t.Fatal(err)
	}
	if len(org.archived) != 0 {
		t.Fatalf("archived %v although the lessons are below the cap", org.archived)
	}
	// Now at the cap: the oldest lesson goes, never a profile section.
	req := lessonReq()
	req.Title = "Another lesson"
	if _, err := svc.RecordLesson(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if len(org.archived) != 1 || slices.Contains(profile, org.archived[0]) {
		t.Fatalf("archived %v (profile %v)", org.archived, profile)
	}
	// Writing the profile at the cap archives nothing but the sections it replaces.
	before := len(org.archived)
	preq := profileReq()
	preq.Overview = ""
	if _, err := svc.RecordRepositoryProfile(context.Background(), preq); err != nil {
		t.Fatal(err)
	}
	for _, id := range org.archived[before:] {
		if n := org.notes[id]; n.Kind != memory.NoteFact || n.SupersededBy == "" {
			t.Fatalf("profile write archived %+v for room", n)
		}
	}
}
