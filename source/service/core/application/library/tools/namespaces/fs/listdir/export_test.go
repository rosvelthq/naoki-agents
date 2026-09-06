package listdir

type OmittedForTest struct {
	Path   string
	Reason string
}

type ListedForTest struct {
	Path       string
	Kind       string
	ChildCount int
}

type ChunkForTest struct {
	Offset     int
	Limit      int
	HasMore    bool
	ChildLimit int
	ItemsCount int
}

type FieldsForTest struct {
	Kind       bool
	ChildCount bool
}

type OmittedFieldsForTest struct {
	Reason bool
}

func EncodeTOONForTest(listed []ListedForTest, omitted []OmittedForTest, truncated bool, chunk ChunkForTest, fields FieldsForTest, omittedFields OmittedFieldsForTest) string {
	entries := make([]listedEntry, 0, len(listed))
	for _, e := range listed {
		entries = append(entries, listedEntry{path: e.Path, kind: e.Kind, childCount: e.ChildCount})
	}
	omit := make([]omittedEntry, 0, len(omitted))
	for _, o := range omitted {
		omit = append(omit, omittedEntry{path: o.Path, reason: o.Reason})
	}
	return encodeTOON(entries, omit, truncated, chunkMeta{
		Offset:     chunk.Offset,
		Limit:      chunk.Limit,
		HasMore:    chunk.HasMore,
		ChildLimit: chunk.ChildLimit,
		ItemsCount: chunk.ItemsCount,
	}, fieldSet{kind: fields.Kind, childCount: fields.ChildCount}, omittedFieldSet{reason: omittedFields.Reason})
}
