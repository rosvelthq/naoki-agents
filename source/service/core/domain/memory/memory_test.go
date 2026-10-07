package memory

import (
	"errors"
	"strings"
	"testing"
)

func validOrgNote() OrgNote {
	return OrgNote{
		OrganizationID: "org", Kind: NoteLesson, Status: NoteActive, Origin: OriginAgent,
		Title: "Use pnpm", Body: "The repo uses pnpm.", Tags: []string{"node"},
	}
}

func TestOrgNoteValidate(t *testing.T) {
	tooMany := make([]NoteSource, SourcesMax+1)
	for i := range tooMany {
		tooMany[i] = NoteSource{Kind: SourceJob, RefID: "j"}
	}
	cases := []struct {
		name string
		edit func(*OrgNote)
		ok   bool
	}{
		{"valid", func(*OrgNote) {}, true},
		{"no org", func(n *OrgNote) { n.OrganizationID = " " }, false},
		{"bad kind", func(n *OrgNote) { n.Kind = "X" }, false},
		{"bad status", func(n *OrgNote) { n.Status = "X" }, false},
		{"bad origin", func(n *OrgNote) { n.Origin = "X" }, false},
		{"short title", func(n *OrgNote) { n.Title = "ab" }, false},
		{"long title", func(n *OrgNote) { n.Title = strings.Repeat("t", TitleMax+1) }, false},
		{"empty body", func(n *OrgNote) { n.Body = "  " }, false},
		{"long body", func(n *OrgNote) { n.Body = strings.Repeat("b", BodyMax+1) }, false},
		{"max body", func(n *OrgNote) { n.Body = strings.Repeat("b", BodyMax) }, true},
		{"empty tag", func(n *OrgNote) { n.Tags = []string{""} }, false},
		{"long tag", func(n *OrgNote) { n.Tags = []string{strings.Repeat("t", TagMax+1)} }, false},
		{"proposal active", func(n *OrgNote) { n.Kind = NoteDirectiveProposal }, false},
		{"proposal proposed", func(n *OrgNote) { n.Kind, n.Status = NoteDirectiveProposal, NoteProposed }, true},
		{"proposal rejected", func(n *OrgNote) { n.Kind, n.Status = NoteDirectiveProposal, NoteRejected }, true},
		{"lesson proposed", func(n *OrgNote) { n.Status = NoteProposed }, false},
		{"too many sources", func(n *OrgNote) { n.Sources = tooMany }, false},
		{"bad source kind", func(n *OrgNote) { n.Sources = []NoteSource{{Kind: "X", RefID: "1"}} }, false},
		{"source no ref", func(n *OrgNote) { n.Sources = []NoteSource{{Kind: SourceJob}} }, false},
		{"long excerpt", func(n *OrgNote) {
			n.Sources = []NoteSource{{Kind: SourceJob, RefID: "1", Excerpt: strings.Repeat("e", SourceExcerptMax+1)}}
		}, false},
		{"map with repository", func(n *OrgNote) { n.Kind, n.RepositoryID = NoteMap, "repo" }, true},
		{"map without repository", func(n *OrgNote) { n.Kind = NoteMap }, false},
		{"repo doc origin", func(n *OrgNote) { n.Origin = OriginRepoDoc }, true},
		{"trust above 100", func(n *OrgNote) { n.Trust = 101 }, false},
		{"negative trust", func(n *OrgNote) { n.Trust = -1 }, false},
		{"good source", func(n *OrgNote) { n.Sources = []NoteSource{{Kind: SourceTicket, RefID: "1", Excerpt: "x"}} }, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			n := validOrgNote()
			c.edit(&n)
			err := n.Validate()
			if c.ok != (err == nil) {
				t.Fatalf("err = %v", err)
			}
			if err != nil && !errors.Is(err, ErrInvalid) {
				t.Fatalf("err does not wrap ErrInvalid: %v", err)
			}
		})
	}
}

func TestPlatformNoteValidate(t *testing.T) {
	base := PlatformNote{SourceKey: "platform/a.md", Kind: PlatformFAQ, Visibility: VisibilityPrivate, Title: "A title", Body: "Body"}
	cases := []struct {
		name string
		edit func(*PlatformNote)
		ok   bool
	}{
		{"valid", func(*PlatformNote) {}, true},
		{"no key", func(n *PlatformNote) { n.SourceKey = "" }, false},
		{"bad kind", func(n *PlatformNote) { n.Kind = "X" }, false},
		{"bad visibility", func(n *PlatformNote) { n.Visibility = "X" }, false},
		{"public without summary", func(n *PlatformNote) { n.Visibility = VisibilityPublic }, false},
		{"public with summary", func(n *PlatformNote) { n.Visibility, n.PublicSummary = VisibilityPublic, "Short." }, true},
		{"summary too long", func(n *PlatformNote) {
			n.Visibility, n.PublicSummary = VisibilityPublic, strings.Repeat("s", PublicSummaryMax+1)
		}, false},
		{"long body", func(n *PlatformNote) { n.Body = strings.Repeat("b", BodyMax+1) }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			n := base
			c.edit(&n)
			if err := n.Validate(); c.ok != (err == nil) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestPlatformComputeHashTracksEverythingShown(t *testing.T) {
	a := PlatformNote{Kind: PlatformFAQ, Visibility: VisibilityPrivate, Title: "T", Body: "B", Tags: []string{"x"}}
	h := a.ComputeHash()
	for name, mod := range map[string]func(*PlatformNote){
		"kind":     func(n *PlatformNote) { n.Kind = PlatformRule },
		"body":     func(n *PlatformNote) { n.Body = "C" },
		"tags":     func(n *PlatformNote) { n.Tags = []string{"y"} },
		"audience": func(n *PlatformNote) { n.Audience = []string{"assistant"} },
		"summary":  func(n *PlatformNote) { n.PublicSummary = "s" },
	} {
		b := a
		mod(&b)
		if b.ComputeHash() == h {
			t.Errorf("%s change kept the hash", name)
		}
	}
}

func TestUserNoteValidate(t *testing.T) {
	cases := []struct {
		name string
		key  ProfileKey
		body string
		ok   bool
	}{
		{"free note", "", "Call me Sir", true},
		{"free note too long", "", strings.Repeat("n", UserNoteMax+1), false},
		{"free note empty", "", " ", false},
		{"level ok", KeyTechnicalLevel, "NON_TECHNICAL", true},
		{"level unknown value", KeyTechnicalLevel, "UNKNOWN", false},
		{"level lowercase", KeyTechnicalLevel, "mixed", false},
		{"details ok", KeyDetails, "OUTCOME_ONLY", true},
		{"details with details", KeyDetails, "WITH_DETAILS", true},
		{"details wrong enum", KeyDetails, "SHORT", false},
		{"length ok", KeyLength, "SHORT", true},
		{"length wrong", KeyLength, "HUGE", false},
		{"address ok", KeyAddress, "FORMAL", true},
		{"address free text", KeyAddress, "usted", false},
		{"language ok", KeyLanguage, "es", true},
		{"language too long", KeyLanguage, strings.Repeat("l", LanguageMax+1), false},
		{"unknown key", "mood", "happy", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			n := UserNote{AccountID: "acc", Key: c.key, Body: c.body, Origin: UserOriginUser}
			if err := n.Validate(); c.ok != (err == nil) {
				t.Fatalf("err = %v", err)
			}
		})
	}
	if (UserNote{Body: "x", Origin: UserOriginUser}).Validate() == nil {
		t.Error("account is required")
	}
	if (UserNote{AccountID: "a", Body: "x", Origin: "ROBOT"}).Validate() == nil {
		t.Error("origin is checked")
	}
}

func TestProfileFromNotes(t *testing.T) {
	if !ProfileFromNotes(nil).Empty() {
		t.Fatal("no notes should be an empty profile")
	}
	p := ProfileFromNotes([]UserNote{
		{Key: KeyTechnicalLevel, Body: "MIXED"}, {Key: KeyDetails, Body: "WITH_DETAILS"},
		{Key: KeyAddress, Body: "FORMAL"}, {Key: KeyLanguage, Body: "es"}, {Key: KeyLength, Body: "SHORT"},
		{Body: "one"}, {Body: "two"},
	})
	if p.TechnicalLevel != "MIXED" || p.Details != "WITH_DETAILS" || p.Address != "FORMAL" || p.Language != "es" || p.Length != "SHORT" {
		t.Fatalf("profile = %+v", p)
	}
	if len(p.Notes) != 2 || p.Notes[0] != "one" || p.Empty() {
		t.Fatalf("notes = %v", p.Notes)
	}
}

func TestDefaultTrust(t *testing.T) {
	if DefaultTrust(OriginRepoDoc) != 50 {
		t.Fatal("repo docs start at 50")
	}
	for _, o := range []NoteOrigin{OriginAgent, OriginHuman, OriginSystem} {
		if DefaultTrust(o) != 100 {
			t.Fatalf("%s should start at 100", o)
		}
	}
}
