package store

// This file is the search of the memory: of the company memory's notes and
// files, of each agent's own memory, and of the office's posts. Swarble
// searches it before a run, for what the task needs, and agents search it
// with the search_memory tool.
//
// The index is a SQLite database of its own, index.db in the data folder,
// with SQLite's full-text search (FTS5) and its trigram tokenizer, which
// finds a word inside another: "fiyat" in "fiyatlarımız". It is a cache:
// Swarble brings it up to date from the files and the database before each
// search, makes it again from nothing when its version changes, and leaves
// it out of backups. Nothing else depends on how it is built, so it may
// change in any later version.
//
// Text is searched without case and without diacritics ("Müşteri" finds
// "musteri"), and each word of a search by its first searchPrefix letters,
// so that a word with a suffix still finds the word without it.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"github.com/swarble/swarble/internal/models"
)

// indexVersion is the version of the index's tables and of what goes in
// them. Changing either changes it: an index of another version is made
// again from nothing.
const indexVersion = 1

// IndexFile is the search index's file in the data folder.
const IndexFile = "index.db"

// searchIndex is the search index, opened when it is first needed.
type searchIndex struct {
	mu   sync.Mutex // one search or update at a time
	path string
	db   *sql.DB
}

// openIndex returns the index's database, opening it, or making it again
// if it is of another version or damaged. Call it with s.search.mu held.
func (s *Store) openIndex(ctx context.Context) (*sql.DB, error) {
	ix := s.search
	if ix.db != nil {
		return ix.db, nil
	}
	db, err := openIndexFile(ctx, ix.path)
	if err != nil {
		// Damaged, or of another version: it is only a cache.
		for _, suffix := range []string{"", "-wal", "-shm"} {
			os.Remove(ix.path + suffix)
		}
		if db, err = openIndexFile(ctx, ix.path); err != nil {
			return nil, err
		}
	}
	ix.db = db
	return db, nil
}

// openIndexFile opens the index at path, making its tables if it is new.
// It fails if the index there is of another version.
func openIndexFile(ctx context.Context, path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		db.Close()
		return nil, err
	}
	switch version {
	case indexVersion:
	case 0:
		if _, err := db.ExecContext(ctx, indexSchema); err != nil {
			db.Close()
			return nil, fmt.Errorf("make the search index: %w", err)
		}
	default:
		db.Close()
		return nil, fmt.Errorf("the search index is of version %d", version)
	}
	// It holds what the agents' own memories say: only Swarble reads it.
	for _, f := range []string{path, path + "-wal", path + "-shm"} {
		os.Chmod(f, 0o600)
	}
	return db, nil
}

// indexSchema makes the index's tables: the documents indexed (a note, a
// file, an agent's memory file, a post), their pieces, and the pieces'
// text as it is searched.
var indexSchema = `
CREATE TABLE docs (
	id    INTEGER PRIMARY KEY,
	ref   TEXT    NOT NULL UNIQUE, -- models.MemoryHit.Ref
	scope TEXT    NOT NULL,
	owner TEXT    NOT NULL DEFAULT '', -- the agent whose own memory it is
	stamp TEXT    NOT NULL            -- what it was when indexed: when it changes, it is indexed again
);
CREATE INDEX docs_by_scope ON docs (scope, owner);
CREATE TABLE chunks (
	id     INTEGER PRIMARY KEY,
	doc_id INTEGER NOT NULL REFERENCES docs(id) ON DELETE CASCADE,
	title  TEXT    NOT NULL,
	text   TEXT    NOT NULL
);
CREATE INDEX chunks_by_doc ON chunks (doc_id);
CREATE VIRTUAL TABLE chunk_text USING fts5(norm, tokenize = 'trigram');
CREATE TABLE meta (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
PRAGMA user_version = ` + strconv.Itoa(indexVersion) + `;
`

// closeIndex closes the index, if it is open.
func (s *Store) closeIndex() error {
	s.search.mu.Lock()
	defer s.search.mu.Unlock()
	if s.search.db == nil {
		return nil
	}
	err := s.search.db.Close()
	s.search.db = nil
	return err
}

// dropIndex deletes the index, which the next search makes again.
func (s *Store) dropIndex() {
	s.closeIndex()
	for _, suffix := range []string{"", "-wal", "-shm"} {
		os.Remove(s.search.path + suffix)
	}
}

// SearchQuery is what to search the memory for.
type SearchQuery struct {
	Text    string   // in words, as a person or an agent writes them
	AgentID string   // the agent whose own memory it may search; "" for none
	Scopes  []string // where to search: models.Scope* constants; none for everywhere
	Limit   int      // the most hits; 0 for 8
	// MinTerms is how many of the words of Text a hit must have, at most
	// half of them, rounded up; 0 for 1.
	MinTerms int
}

// Search searches the memory, bringing the index up to date first, and
// returns what it found, the best first: at most two pieces of each note,
// file, memory file or post.
func (s *Store) Search(ctx context.Context, q SearchQuery) ([]models.MemoryHit, error) {
	terms := searchTerms(q.Text)
	if len(terms) == 0 {
		return []models.MemoryHit{}, nil
	}
	scopes := q.Scopes
	if len(scopes) == 0 {
		scopes = []string{models.ScopeCompany, models.ScopeOwn, models.ScopePosts}
	}
	if q.AgentID == "" {
		scopes = slices.DeleteFunc(slices.Clone(scopes), func(sc string) bool { return sc == models.ScopeOwn })
	}
	limit := cmpOr(q.Limit, 8)
	// Of a short search, a hit may have half the words.
	minTerms := min(max(q.MinTerms, 1), (len(terms)+1)/2)

	s.search.mu.Lock()
	defer s.search.mu.Unlock()
	db, err := s.openIndex(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.syncIndex(ctx, db, scopes, q.AgentID); err != nil {
		return nil, err
	}

	quoted := make([]string, len(terms))
	for i, t := range terms {
		quoted[i] = `"` + t + `"`
	}
	args := []any{strings.Join(quoted, " OR "), q.AgentID}
	marks := make([]string, len(scopes))
	for i, sc := range scopes {
		marks[i] = "?"
		args = append(args, sc)
	}
	rows, err := db.QueryContext(ctx, `SELECT c.title, c.text, d.ref, d.scope, bm25(chunk_text)
		FROM chunk_text JOIN chunks c ON c.id = chunk_text.rowid JOIN docs d ON d.id = c.doc_id
		WHERE chunk_text MATCH ? AND (d.scope != 'own' OR d.owner = ?) AND d.scope IN (`+strings.Join(marks, ", ")+`)
		ORDER BY bm25(chunk_text) LIMIT 200`, args...)
	if err != nil {
		return nil, err
	}
	type found struct {
		hit   models.MemoryHit
		terms int
		rank  float64
		order int
	}
	var all []found
	for rows.Next() {
		var f found
		if err := rows.Scan(&f.hit.Title, &f.hit.Text, &f.hit.Ref, &f.hit.Scope, &f.rank); err != nil {
			rows.Close()
			return nil, err
		}
		text := normalize(f.hit.Title + "\n" + f.hit.Text)
		for _, t := range terms {
			if strings.Contains(text, t) {
				f.terms++
			}
		}
		if f.terms >= minTerms {
			f.order = len(all)
			all = append(all, f)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// The pieces with more of the words first; of those, as FTS5 ranks them.
	slices.SortStableFunc(all, func(a, b found) int {
		if a.terms != b.terms {
			return b.terms - a.terms
		}
		return a.order - b.order
	})
	hits := []models.MemoryHit{}
	per := map[string]int{}
	for _, f := range all {
		if per[f.hit.Ref] == 2 {
			continue
		}
		per[f.hit.Ref]++
		hits = append(hits, f.hit)
		if len(hits) == limit {
			break
		}
	}
	return hits, nil
}

// cmpOr returns v, or else def if v is 0.
func cmpOr(v, def int) int {
	if v == 0 {
		return def
	}
	return v
}

// syncIndex brings the index up to date with scopes: the company memory,
// the own memory of agent agentID, and the posts.
func (s *Store) syncIndex(ctx context.Context, db *sql.DB, scopes []string, agentID string) error {
	for _, sc := range scopes {
		var err error
		switch sc {
		case models.ScopeCompany:
			err = s.syncCompany(ctx, db)
		case models.ScopeOwn:
			err = s.syncOwn(ctx, db, agentID)
		case models.ScopePosts:
			err = s.syncPosts(ctx, db)
		}
		if err != nil {
			return fmt.Errorf("update the search index: %w", err)
		}
	}
	return nil
}

// indexDoc is a document to index: its ref, its stamp, and its pieces.
type indexDoc struct {
	ref, scope, owner, stamp string
	chunks                   []chunk
}

// stamps returns the stamps of the documents of scope (and owner, for an
// agent's own memory) that the index has, by ref.
func stamps(ctx context.Context, db *sql.DB, scope, owner string) (map[string]string, error) {
	rows, err := db.QueryContext(ctx, "SELECT ref, stamp FROM docs WHERE scope = ? AND owner = ?", scope, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var ref, stamp string
		if err := rows.Scan(&ref, &stamp); err != nil {
			return nil, err
		}
		out[ref] = stamp
	}
	return out, rows.Err()
}

// putDoc indexes d in place of what the index has of its ref.
func putDoc(ctx context.Context, db *sql.DB, d indexDoc) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := deleteDoc(ctx, tx, d.ref); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, "INSERT INTO docs (ref, scope, owner, stamp) VALUES (?, ?, ?, ?)", d.ref, d.scope, d.owner, d.stamp)
	if err != nil {
		return err
	}
	docID, err := res.LastInsertId()
	if err != nil {
		return err
	}
	for _, c := range d.chunks {
		res, err := tx.ExecContext(ctx, "INSERT INTO chunks (doc_id, title, text) VALUES (?, ?, ?)", docID, c.title, c.text)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO chunk_text (rowid, norm) VALUES (?, ?)", id, normalize(c.title+"\n"+c.text)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// deleteDoc takes the document ref out of the index.
func deleteDoc(ctx context.Context, tx execer, ref string) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM chunk_text WHERE rowid IN (SELECT c.id FROM chunks c JOIN docs d ON d.id = c.doc_id WHERE d.ref = ?)", ref); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "DELETE FROM docs WHERE ref = ?", ref)
	return err
}

// syncDocs brings the documents of scope and owner in the index in line
// with now, the stamps of those there are, by ref: it indexes those new or
// changed, with make, and takes out those gone.
func syncDocs(ctx context.Context, db *sql.DB, scope, owner string, now map[string]string, make func(ref string) (indexDoc, error)) error {
	had, err := stamps(ctx, db, scope, owner)
	if err != nil {
		return err
	}
	for ref, stamp := range now {
		if had[ref] == stamp {
			continue
		}
		d, err := make(ref)
		if errors.Is(err, ErrNotFound) {
			continue // gone since
		}
		if err != nil {
			return err
		}
		d.ref, d.scope, d.owner, d.stamp = ref, scope, owner, stamp
		if err := putDoc(ctx, db, d); err != nil {
			return err
		}
	}
	for ref := range had {
		if _, ok := now[ref]; !ok {
			if err := deleteDoc(ctx, db, ref); err != nil {
				return err
			}
		}
	}
	return nil
}

// syncCompany brings the company memory's notes and files in the index up
// to date.
func (s *Store) syncCompany(ctx context.Context, db *sql.DB) error {
	files, err := s.Memory(ctx)
	if err != nil {
		return err
	}
	byRef := map[string]models.MemoryFile{}
	now := map[string]string{}
	for _, f := range files {
		ref := models.ScopeCompany + ":" + f.Name
		byRef[ref] = f
		now[ref] = fmt.Sprintf("%d:%d:%s", f.Size, f.UpdatedAt, f.Description)
	}
	return syncDocs(ctx, db, models.ScopeCompany, "", now, func(ref string) (indexDoc, error) {
		f := byRef[ref]
		head := f.Name
		if f.Description != "" {
			head += ": " + f.Description
		}
		if f.Note {
			note, err := s.MemoryNote(ctx, f.Name)
			if err != nil {
				return indexDoc{}, err
			}
			return indexDoc{chunks: chunkText(f.Name, head+"\n\n"+note.Content)}, nil
		}
		text := ""
		if textFile(f.Name) {
			text = readText(filepath.Join(s.memory, f.Name), f.Name)
		}
		return indexDoc{chunks: chunkText(f.Name, head+"\n\n"+text)}, nil
	})
}

// syncOwn brings agent agentID's own memory in the index up to date: its
// MEMORY.md and its topic files.
func (s *Store) syncOwn(ctx context.Context, db *sql.DB, agentID string) error {
	if !models.ValidFolderName(agentID) {
		return nil
	}
	root, err := os.OpenRoot(s.workspace(agentID))
	if errors.Is(err, fs.ErrNotExist) {
		return syncDocs(ctx, db, models.ScopeOwn, agentID, nil, nil)
	}
	if err != nil {
		return err
	}
	defer root.Close()
	now := map[string]string{}
	for _, p := range ownMemoryFiles(root) {
		if info, err := root.Stat(p); err == nil && info.Mode().IsRegular() {
			now[models.ScopeOwn+":"+p] = fmt.Sprintf("%d:%d", info.Size(), info.ModTime().UnixNano())
		}
	}
	return syncDocs(ctx, db, models.ScopeOwn, agentID, now, func(ref string) (indexDoc, error) {
		p := strings.TrimPrefix(ref, models.ScopeOwn+":")
		data, err := readRootFile(root, p, maxIndexedFile)
		if err != nil {
			return indexDoc{}, err
		}
		return indexDoc{chunks: chunkText(p, string(data))}, nil
	})
}

// ownMemoryFiles returns the paths of an agent's own memory files in its
// workspace, root: MEMORY.md, and its topic files.
func ownMemoryFiles(root *os.Root) []string {
	paths := []string{models.AgentMemoryFile}
	if d, err := root.Open(models.AgentTopicsFolder); err == nil {
		entries, _ := d.ReadDir(-1)
		d.Close()
		for _, e := range entries {
			if e.Type().IsRegular() && models.ValidNoteName(e.Name()) {
				paths = append(paths, path.Join(models.AgentTopicsFolder, e.Name()))
			}
		}
	}
	return paths
}

// readRootFile reads file p of root, at most max bytes of it.
func readRootFile(root *os.Root, p string, max int64) ([]byte, error) {
	f, err := root.Open(p)
	if err != nil {
		return nil, notExist(err)
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, ErrNotFound
	}
	data, err := io.ReadAll(io.LimitReader(f, max))
	return []byte(strings.ToValidUTF8(string(data), "")), err
}

// syncPosts brings the posts in the index up to date: the conversations
// that have had a run end since the last time, each a document.
func (s *Store) syncPosts(ctx context.Context, db *sql.DB) error {
	var since int64
	var value string
	if err := db.QueryRowContext(ctx, "SELECT value FROM meta WHERE key = 'posts_through'").Scan(&value); err == nil {
		since, _ = strconv.ParseInt(value, 10, 64)
	}
	rows, err := s.db.QueryContext(ctx, "SELECT CASE parent_id WHEN 0 THEN id ELSE parent_id END, MAX(finished_at) FROM runs WHERE finished_at > ? AND status = ? GROUP BY 1",
		since, models.StatusDone)
	if err != nil {
		return err
	}
	through := since
	var roots []int64
	for rows.Next() {
		var root, at int64
		if err := rows.Scan(&root, &at); err != nil {
			rows.Close()
			return err
		}
		roots = append(roots, root)
		through = max(through, at)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, root := range roots {
		ref := models.RefPost + ":" + strconv.FormatInt(root, 10)
		text, title, err := s.postText(ctx, root)
		if errors.Is(err, ErrNotFound) {
			if err := deleteDoc(ctx, db, ref); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if err := putDoc(ctx, db, indexDoc{ref: ref, scope: models.ScopePosts, chunks: chunkText(title, text)}); err != nil {
			return err
		}
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO meta (key, value) VALUES ('posts_through', ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value",
		strconv.FormatInt(through, 10)); err != nil {
		return err
	}
	// The posts deleted since, as with their agent, go from the index too.
	had, err := stamps(ctx, db, models.ScopePosts, "")
	if err != nil || len(had) == 0 {
		return err
	}
	rows, err = s.db.QueryContext(ctx, "SELECT id FROM runs WHERE parent_id = 0")
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		delete(had, models.RefPost+":"+strconv.FormatInt(id, 10))
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for ref := range had {
		if err := deleteDoc(ctx, db, ref); err != nil {
			return err
		}
	}
	return nil
}

// postText returns the conversation of first run root as text, as it is
// indexed and read, and its title: what it was asked, a line of it.
func (s *Store) postText(ctx context.Context, root int64) (text, title string, err error) {
	run, err := s.Conversation(ctx, root)
	if err != nil {
		return "", "", err
	}
	var b strings.Builder
	for i, r := range append([]models.Run{run}, run.Replies...) {
		who := r.UserName
		switch {
		case r.GivenBy != "":
			who = "the agent " + r.GivenBy
		case r.ScheduleID != 0:
			who = "a schedule"
		case who == "":
			who = "someone"
		}
		if i == 0 {
			fmt.Fprintf(&b, "Asked of %s by %s:\n%s\n\n", r.AgentID, who, strings.TrimSpace(r.Prompt))
		} else {
			fmt.Fprintf(&b, "Then %s asked %s:\n%s\n\n", who, r.AgentID, strings.TrimSpace(r.Prompt))
		}
		if r.Result != "" {
			fmt.Fprintf(&b, "%s answered:\n%s\n\n", r.AgentID, strings.TrimSpace(r.Result))
		}
	}
	title = strings.TrimSpace(run.Prompt)
	if run.Skill != "" {
		title = run.Skill + ": " + title
	}
	first, _, _ := strings.Cut(title, "\n")
	return b.String(), "Post " + strconv.FormatInt(root, 10) + ": " + cutText(first, 80), nil
}

// ReadMemory returns what ref names (see models.MemoryHit.Ref), as agent
// agentID reads it: its title and its text, at most max bytes of it. An
// agent reads its own memory only.
func (s *Store) ReadMemory(ctx context.Context, agentID, ref string, max int) (title, text string, err error) {
	scope, name, _ := strings.Cut(ref, ":")
	switch scope {
	case models.ScopeCompany:
		files, err := s.Memory(ctx)
		if err != nil {
			return "", "", err
		}
		i := slices.IndexFunc(files, func(f models.MemoryFile) bool { return f.Name == name })
		if i < 0 {
			return "", "", ErrNotFound
		}
		f := files[i]
		head := ""
		if f.Description != "" {
			head = "(" + f.Description + ")\n\n"
		}
		switch {
		case f.Note:
			note, err := s.MemoryNote(ctx, f.Name)
			if err != nil {
				return "", "", err
			}
			return f.Name, cutText(head+note.Content, max), nil
		case textFile(f.Name):
			return f.Name, cutText(head+readText(filepath.Join(s.memory, f.Name), f.Name), max), nil
		}
		return f.Name, head + fmt.Sprintf("%s is a file of %d KB that Swarble can't read as text: read it as %s/%s with your file tools, if they can read it.",
			f.Name, (f.Size+1023)/1024, models.MemoryFolder, f.Name), nil
	case models.ScopeOwn:
		if !models.ValidFolderName(agentID) || !ownMemoryPath(name) {
			return "", "", ErrNotFound
		}
		root, err := os.OpenRoot(s.workspace(agentID))
		if err != nil {
			return "", "", notExist(err)
		}
		defer root.Close()
		data, err := readRootFile(root, name, maxIndexedFile)
		if err != nil {
			return "", "", err
		}
		return name, cutText(string(data), max), nil
	case models.RefPost:
		id, err := strconv.ParseInt(name, 10, 64)
		if err != nil {
			return "", "", ErrNotFound
		}
		text, title, err := s.postText(ctx, id)
		if err != nil {
			return "", "", err
		}
		return title, cutText(text, max), nil
	}
	return "", "", ErrNotFound
}

// ownMemoryPath reports whether p is the path of an agent's own memory
// file: MEMORY.md, or a topic file.
func ownMemoryPath(p string) bool {
	if p == models.AgentMemoryFile {
		return true
	}
	dir, name, ok := strings.Cut(p, "/")
	return ok && dir == models.AgentTopicsFolder && models.ValidNoteName(name)
}

// maxIndexedFile is how much of a file is indexed and read, in bytes.
const maxIndexedFile = 2 << 20

// textFiles are the extensions of the files Swarble reads as text; and of
// those, the ones in HTML.
var (
	textFiles = []string{".md", ".markdown", ".txt", ".text", ".csv", ".tsv", ".json", ".yaml", ".yml", ".xml", ".html", ".htm", ".log", ".ini", ".toml"}
	htmlFiles = []string{".html", ".htm", ".xml"}
)

// textFile reports whether Swarble reads file name as text.
func textFile(name string) bool {
	return slices.Contains(textFiles, strings.ToLower(path.Ext(name)))
}

// tags finds the tags of HTML or XML, and blank lines.
var (
	tags       = regexp.MustCompile(`(?s)<script.*?</script>|<style.*?</style>|<[^>]*>`)
	blankLines = regexp.MustCompile(`\n\s*\n\s*\n+`)
)

// readText returns the text of the file at path, named name: at most
// maxIndexedFile bytes of it, and without its tags if it is HTML.
func readText(p, name string) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	data, _ := io.ReadAll(io.LimitReader(f, maxIndexedFile))
	text := strings.ToValidUTF8(string(data), "")
	if slices.Contains(htmlFiles, strings.ToLower(path.Ext(name))) {
		text = html.UnescapeString(tags.ReplaceAllString(text, " "))
		text = blankLines.ReplaceAllString(text, "\n\n")
	}
	return strings.TrimSpace(text)
}

// chunk is a piece of a document, as it is indexed: its title, the
// document's and the heading it is under, and its text.
type chunk struct {
	title, text string
}

// chunkSize is about how long a piece is, in bytes.
const chunkSize = 1200

// chunkText cuts text, of document title, into pieces: one for each part
// under a heading, cut at blank lines if it is longer than chunkSize.
func chunkText(title, text string) []chunk {
	var chunks []chunk
	heading := ""
	var b strings.Builder
	flush := func() {
		if t := strings.TrimSpace(b.String()); t != "" {
			name := title
			if heading != "" {
				name += " › " + heading
			}
			chunks = append(chunks, chunk{title: name, text: t})
		}
		b.Reset()
	}
	for _, para := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n\n") {
		if h, ok := headingOf(para); ok {
			flush()
			heading = h
		} else if b.Len() > 0 && b.Len()+len(para) > chunkSize {
			flush()
		}
		for len(para) > 2*chunkSize { // a long paragraph, or a file without any
			cut := chunkSize
			for cut > 0 && !utf8.RuneStart(para[cut]) {
				cut--
			}
			if nl := strings.LastIndexByte(para[:cut], '\n'); nl > chunkSize/2 {
				cut = nl
			}
			b.WriteString(para[:cut])
			flush()
			para = para[cut:]
		}
		b.WriteString(para + "\n\n")
	}
	flush()
	if len(chunks) == 0 {
		chunks = append(chunks, chunk{title: title, text: title})
	}
	return chunks
}

// headingOf returns the heading a paragraph starts with, if it starts with
// a Markdown heading.
func headingOf(para string) (string, bool) {
	line, _, _ := strings.Cut(strings.TrimSpace(para), "\n")
	if !strings.HasPrefix(line, "#") {
		return "", false
	}
	h := strings.TrimSpace(strings.TrimLeft(line, "#"))
	return h, h != "" && strings.HasPrefix(strings.TrimLeft(line, "#"), " ")
}

// cutText shortens s to at most n bytes, where a character ends, and says
// so; n of 0 or less keeps it whole.
func cutText(s string, n int) string {
	if n <= 0 || len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "\n\n(cut here: it goes on)"
}

// searchPrefix is how many letters of each word of a search are searched
// for, at most.
const searchPrefix = 5

// maxTerms is the most words of a search that are searched for.
const maxTerms = 16

// stopWords are words that say nothing of what is searched for, in English
// and Turkish, written as normalize writes them: greetings among them, so
// that "hello" finds nothing.
var stopWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`
		the and for with that this these those from you your yours are was were what which who whom how why when where can could would should will
		about into onto our ours their there here have has had not but all any some please write make tell give show find need want use get let
		also just than then them they its it's out over more most very much many such only same other each every both one two
		hello hey hiya thanks thank cheers dear okay yes good morning evening
		bir ve ile icin bu su sunu bunu onu da de mi mu ne nasil neden niye nedir gibi daha cok her hangi kadar olan olarak ama
		veya ya yani ben sen biz siz bana sana bize size beni seni bizi sizi benim senin bizim sizin lutfen yaz yap ver goster bul
		merhaba selam selamlar tesekkurler tesekkur sagol sagolun gunaydin iyi gunler aksamlar evet hayir tamam olur peki simdi
		nasilsin nasilsiniz naber napiyorsun kolay gelsin hosca kal gorusuruz
		icin uzere diye kendi tum hepsi bazi baska sonra once`) {
		stopWords[w] = true
	}
}

// searchTerms returns the words of a search, as they are searched for:
// normalized, without stop words or words of fewer than 3 letters, each by
// its first searchPrefix letters, without repeats.
func searchTerms(text string) []string {
	var terms []string
	for _, w := range strings.FieldsFunc(normalize(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if utf8.RuneCountInString(w) < 3 || stopWords[w] {
			continue
		}
		if r := []rune(w); len(r) > searchPrefix {
			w = string(r[:searchPrefix])
		}
		if !slices.Contains(terms, w) {
			terms = append(terms, w)
		}
		if len(terms) == maxTerms {
			break
		}
	}
	return terms
}

// normalize writes text as it is searched: in lowercase, without
// diacritics, with the Turkish dotless ı as i.
func normalize(text string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, text)
	if err != nil {
		out = text
	}
	return strings.ReplaceAll(strings.ToLower(out), "ı", "i")
}
