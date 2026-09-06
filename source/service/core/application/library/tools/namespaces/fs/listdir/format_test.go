package listdir_test

import (
	"strings"
	"testing"

	"naokiagents/service/core/application/library/tools/namespaces/fs/listdir"
)

func TestEncodeTOON_BasePathOnly(t *testing.T) {
	t.Parallel()
	got := listdir.EncodeTOONForTest(
		[]listdir.ListedForTest{
			{Path: "package.json"},
			{Path: "src/"},
		},
		[]listdir.OmittedForTest{
			{Path: "TODO.md", Reason: "gitignored"},
			{Path: "node_modules/", Reason: "gitignored"},
		},
		false,
		listdir.ChunkForTest{Offset: 0, Limit: 25, HasMore: false, ChildLimit: 5, ItemsCount: 2},
		listdir.FieldsForTest{},
		listdir.OmittedFieldsForTest{},
	)
	want := strings.TrimSpace(`
listed[2,]{path}:
  package.json
  src/
omitted[2,]{path}:
  TODO.md
  node_modules/
chunk{offset,limit,has_more,child_limit}:
  0,25,false,5
items_count: 2
`)
	if got != want {
		t.Fatalf("got:\n%s\n\nwant:\n%s", got, want)
	}
}

func TestEncodeTOON_FullFields(t *testing.T) {
	t.Parallel()
	got := listdir.EncodeTOONForTest(
		[]listdir.ListedForTest{
			{Path: "package.json", Kind: "file", ChildCount: 0},
			{Path: "src/", Kind: "dir", ChildCount: 3},
		},
		[]listdir.OmittedForTest{
			{Path: "TODO.md", Reason: "gitignored"},
		},
		false,
		listdir.ChunkForTest{Offset: 0, Limit: 2, HasMore: true, ChildLimit: 2, ItemsCount: 5},
		listdir.FieldsForTest{Kind: true, ChildCount: true},
		listdir.OmittedFieldsForTest{Reason: true},
	)
	want := strings.TrimSpace(`
listed[2,]{path,kind,child_count}:
  package.json,file,0
  src/,dir,3
omitted[1,]{path,reason}:
  TODO.md,gitignored
chunk{offset,limit,has_more,child_limit}:
  0,2,true,2
items_count: 5
`)
	if got != want {
		t.Fatalf("got:\n%s\n\nwant:\n%s", got, want)
	}
}

func TestEncodeTOON_EmptyListed(t *testing.T) {
	t.Parallel()
	got := listdir.EncodeTOONForTest(nil, nil, false, listdir.ChunkForTest{Offset: 0, Limit: 50, HasMore: false, ChildLimit: 50, ItemsCount: 0}, listdir.FieldsForTest{}, listdir.OmittedFieldsForTest{})
	if !strings.HasPrefix(got, "listed[0,]{path}:") || !strings.Contains(got, "items_count: 0") {
		t.Fatalf("got %q", got)
	}
}

func TestEncodeTOON_Truncated(t *testing.T) {
	t.Parallel()
	got := listdir.EncodeTOONForTest(
		[]listdir.ListedForTest{{Path: "a"}},
		nil,
		true,
		listdir.ChunkForTest{Offset: 0, Limit: 1, HasMore: true, ChildLimit: 50, ItemsCount: 1},
		listdir.FieldsForTest{},
		listdir.OmittedFieldsForTest{},
	)
	if !strings.HasSuffix(got, "truncated: true") {
		t.Fatalf("got %q", got)
	}
}

func TestEncodeTOON_QuotesCommaInPath(t *testing.T) {
	t.Parallel()
	got := listdir.EncodeTOONForTest(
		[]listdir.ListedForTest{{Path: "a,b.txt"}},
		nil,
		false,
		listdir.ChunkForTest{Offset: 0, Limit: 50, HasMore: false, ChildLimit: 50, ItemsCount: 1},
		listdir.FieldsForTest{},
		listdir.OmittedFieldsForTest{},
	)
	if !strings.Contains(got, `"a,b.txt"`) {
		t.Fatalf("got %q", got)
	}
}
