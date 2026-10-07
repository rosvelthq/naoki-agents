package memory

import "testing"

func TestProposalDerivesKindAndWhy(t *testing.T) {
	n := OrgNote{
		Kind: NoteDirectiveProposal,
		Tags: []string{"node", ProposalTagPrefix + "workflow"},
		Sources: []NoteSource{
			{Kind: SourceJob, RefID: "j", Excerpt: "not this"},
			{Kind: SourceThread, RefID: "t", Excerpt: "Asked twice."},
		},
	}
	p, ok := n.Proposal()
	if !ok || p.DirectiveKind != "WORKFLOW" || p.Why != "Asked twice." {
		t.Fatalf("proposal = %+v, %v", p, ok)
	}

	n.Tags = []string{ProposalTagPrefix + "command"} // not a kind agents may propose
	if _, ok := n.Proposal(); ok {
		t.Fatal("COMMAND accepted")
	}
	n.Kind = NoteLesson
	n.Tags = []string{ProposalTagPrefix + "rule"}
	if _, ok := n.Proposal(); ok {
		t.Fatal("a lesson read as a proposal")
	}
}

func TestIsID(t *testing.T) {
	for id, want := range map[string]bool{
		"00000000-0000-4000-8000-000000000001":  true,
		" 00000000-0000-4000-8000-000000000001": false,
		"not-a-uuid":                            false,
		"":                                      false,
	} {
		if got := IsID(id); got != want {
			t.Fatalf("IsID(%q) = %v", id, got)
		}
	}
}

func TestIsProfileKeyAndValues(t *testing.T) {
	if !IsProfileKey(KeyLanguage) || IsProfileKey("mood") {
		t.Fatal("IsProfileKey")
	}
	if v := ProfileValues(KeyAddress); len(v) != 2 || v[0] != "INFORMAL" || v[1] != "FORMAL" {
		t.Fatalf("address values = %v", v)
	}
	if ProfileValues(KeyLanguage) != nil {
		t.Fatal("language is free text")
	}
}
