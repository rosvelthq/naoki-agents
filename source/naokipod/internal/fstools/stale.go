package fstools

import (
	"container/list"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	staleSnapshotLimit  = 256 * 1024
	staleCacheLimit     = 32 * 1024 * 1024
	staleCacheTTL       = 2 * time.Hour
	staleRecordOverhead = 256
)

type staleKey struct {
	reader string
	path   string
}

type fileState struct {
	hash        string
	snapshot    []byte
	hasSnapshot bool
}

type staleRecord struct {
	key   staleKey
	state fileState
	at    time.Time
	cost  int
}

type staleStore struct {
	mu      sync.Mutex
	entries map[staleKey]*list.Element
	lru     *list.List
	used    int
	now     func() time.Time
}

func newStaleStore() *staleStore {
	return &staleStore{
		entries: make(map[staleKey]*list.Element),
		lru:     list.New(),
		now:     time.Now,
	}
}

var staleReads = newStaleStore()

func (s *staleStore) get(reader, path string) (fileState, bool) {
	if reader == "" {
		return fileState{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.evictExpiredLocked()
	elem, ok := s.entries[staleKey{reader: reader, path: path}]
	if !ok {
		return fileState{}, false
	}
	record := elem.Value.(*staleRecord)
	s.lru.MoveToFront(elem)
	return copyFileState(record.state), true
}

func (s *staleStore) put(reader, path string, state fileState) {
	if reader == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.evictExpiredLocked()
	key := staleKey{reader: reader, path: path}
	if elem, ok := s.entries[key]; ok {
		record := elem.Value.(*staleRecord)
		s.used -= record.cost
		record.state = copyFileState(state)
		record.at = s.now()
		record.cost = staleRecordCost(record.state)
		s.used += record.cost
		s.lru.MoveToFront(elem)
	} else {
		record := &staleRecord{key: key, state: copyFileState(state), at: s.now()}
		record.cost = staleRecordCost(record.state)
		s.entries[key] = s.lru.PushFront(record)
		s.used += record.cost
	}
	for s.used > staleCacheLimit && s.lru.Len() > 0 {
		s.removeLocked(s.lru.Back())
	}
}

func (s *staleStore) evictExpiredLocked() {
	cutoff := s.now().Add(-staleCacheTTL)
	for elem := s.lru.Back(); elem != nil; {
		previous := elem.Prev()
		if elem.Value.(*staleRecord).at.Before(cutoff) {
			s.removeLocked(elem)
		}
		elem = previous
	}
}

func (s *staleStore) removeLocked(elem *list.Element) {
	record := elem.Value.(*staleRecord)
	delete(s.entries, record.key)
	s.used -= record.cost
	s.lru.Remove(elem)
}

func staleRecordCost(state fileState) int { return staleRecordOverhead + len(state.snapshot) }

func copyFileState(state fileState) fileState {
	state.snapshot = append([]byte(nil), state.snapshot...)
	return state
}

func stateForFile(path string) (fileState, error) {
	f, err := os.Open(path)
	if err != nil {
		return fileState{}, err
	}
	defer f.Close()
	hash := sha256.New()
	var snapshot []byte
	buf := make([]byte, 32*1024)
	for {
		n, readErr := f.Read(buf)
		if n > 0 {
			if _, err := hash.Write(buf[:n]); err != nil {
				return fileState{}, err
			}
			if len(snapshot) <= staleSnapshotLimit {
				remaining := staleSnapshotLimit + 1 - len(snapshot)
				if remaining > 0 {
					take := min(n, remaining)
					snapshot = append(snapshot, buf[:take]...)
				}
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return fileState{}, readErr
		}
	}
	state := fileState{hash: hex.EncodeToString(hash.Sum(nil)), snapshot: snapshot, hasSnapshot: true}
	if len(snapshot) > staleSnapshotLimit {
		state.snapshot = nil
		state.hasSnapshot = false
	}
	return state, nil
}

func stateForContent(content []byte) fileState {
	sum := sha256.Sum256(content)
	state := fileState{hash: hex.EncodeToString(sum[:]), hasSnapshot: true}
	if len(content) <= staleSnapshotLimit {
		state.snapshot = append([]byte(nil), content...)
	} else {
		state.hasSnapshot = false
	}
	return state
}

func recordRead(reader, path string) error {
	if reader == "" {
		return nil
	}
	state, err := stateForFile(path)
	if err != nil {
		return err
	}
	staleReads.put(reader, path, state)
	return nil
}

func checkStaleWrite(reader, path, rel string, current fileState, requireRead bool) error {
	if reader == "" {
		return nil
	}
	previous, ok := staleReads.get(reader, path)
	if !ok {
		if requireRead {
			return fmt.Errorf("%s exists and you have not read it in this run; read_file it first (or use edit_file)", rel)
		}
		return nil
	}
	if previous.hash == current.hash {
		return nil
	}
	// Advancing the reader's record lets it retry directly against the current
	// version after seeing this diagnostic.
	staleReads.put(reader, path, current)
	return staleChangeError(rel, previous, current)
}

func staleChangeError(rel string, previous, current fileState) error {
	if !previous.hasSnapshot || !current.hasSnapshot {
		return fmt.Errorf("%s changed since you read it; content snapshot was not retained for this large file. Re-read it before applying the edit.", rel)
	}
	changes := lineDiff(string(previous.snapshot), string(current.snapshot))
	start, end := changedLineRange(changes)
	var b strings.Builder
	fmt.Fprintf(&b, "%s changed since you read it (lines %d", rel, start)
	if end > start {
		fmt.Fprintf(&b, "-%d", end)
	}
	b.WriteString(").\ndiff since your read:\n")
	b.WriteString(renderChangedLines(changes, 80))
	b.WriteString("\nre-apply your edit on the current content (no need to re-read: the diff above is the change)")
	return fmt.Errorf("%s", b.String())
}

type diffLine struct {
	kind byte
	text string
}

func lineDiff(before, after string) []diffLine {
	a, b := diffLines(before), diffLines(after)
	if len(a)*len(b) > 2_000_000 {
		return coarseLineDiff(a, b)
	}
	width := len(b) + 1
	table := make([]uint32, (len(a)+1)*width)
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			at := i*width + j
			if a[i] == b[j] {
				table[at] = table[(i+1)*width+j+1] + 1
			} else if table[(i+1)*width+j] >= table[i*width+j+1] {
				table[at] = table[(i+1)*width+j]
			} else {
				table[at] = table[i*width+j+1]
			}
		}
	}
	var out []diffLine
	for i, j := 0, 0; i < len(a) || j < len(b); {
		switch {
		case i == len(a):
			out = append(out, diffLine{kind: '+', text: b[j]})
			j++
		case j == len(b):
			out = append(out, diffLine{kind: '-', text: a[i]})
			i++
		case a[i] == b[j]:
			out = append(out, diffLine{kind: ' ', text: a[i]})
			i++
			j++
		case table[(i+1)*width+j] >= table[i*width+j+1]:
			out = append(out, diffLine{kind: '-', text: a[i]})
			i++
		default:
			out = append(out, diffLine{kind: '+', text: b[j]})
			j++
		}
	}
	return out
}

func diffLines(content string) []string {
	lines := strings.Split(content, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		return lines[:len(lines)-1]
	}
	return lines
}

func coarseLineDiff(before, after []string) []diffLine {
	prefix := 0
	for prefix < len(before) && prefix < len(after) && before[prefix] == after[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(before)-prefix && suffix < len(after)-prefix && before[len(before)-1-suffix] == after[len(after)-1-suffix] {
		suffix++
	}
	var out []diffLine
	for _, line := range before[:prefix] {
		out = append(out, diffLine{kind: ' ', text: line})
	}
	for _, line := range before[prefix : len(before)-suffix] {
		out = append(out, diffLine{kind: '-', text: line})
	}
	for _, line := range after[prefix : len(after)-suffix] {
		out = append(out, diffLine{kind: '+', text: line})
	}
	for _, line := range before[len(before)-suffix:] {
		out = append(out, diffLine{kind: ' ', text: line})
	}
	return out
}

func changedLineRange(changes []diffLine) (int, int) {
	line, start, end := 1, 0, 0
	for _, change := range changes {
		switch change.kind {
		case ' ':
			line++
		case '-':
			if start == 0 {
				start = line
			}
			end = max(end, line)
		case '+':
			if start == 0 {
				start = line
			}
			end = max(end, line)
			line++
		}
	}
	if start == 0 {
		return 1, 1
	}
	return start, max(start, end)
}

func renderChangedLines(changes []diffLine, limit int) string {
	var b strings.Builder
	count := 0
	for _, change := range changes {
		if change.kind == ' ' {
			continue
		}
		count++
		if count <= limit {
			fmt.Fprintf(&b, "%c  %s\n", change.kind, truncateRunes(change.text, 2000))
		}
	}
	if count > limit {
		fmt.Fprintf(&b, "… %d more changed lines\n", count-limit)
	}
	return strings.TrimRight(b.String(), "\n")
}

type pathLocks struct {
	mu    sync.Mutex
	locks map[string]*pathLock
}

type pathLock struct {
	mu   sync.Mutex
	refs int
}

var staleWriteLocks = pathLocks{locks: make(map[string]*pathLock)}

func lockPath(path string) func() {
	staleWriteLocks.mu.Lock()
	entry := staleWriteLocks.locks[path]
	if entry == nil {
		entry = &pathLock{}
		staleWriteLocks.locks[path] = entry
	}
	entry.refs++
	staleWriteLocks.mu.Unlock()
	entry.mu.Lock()
	return func() {
		entry.mu.Unlock()
		staleWriteLocks.mu.Lock()
		entry.refs--
		if entry.refs == 0 {
			delete(staleWriteLocks.locks, path)
		}
		staleWriteLocks.mu.Unlock()
	}
}
