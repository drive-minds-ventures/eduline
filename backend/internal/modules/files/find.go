package files

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/find"
)

// FoundFile is a file or folder the dashboard's search found (modules/search).
type FoundFile struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Kind        string    `json:"kind"`   // file, folder
	Source      string    `json:"source"` // staff_file, student_doc, contract
	Owner       string    `json:"owner"`  // whose file, or the student who sent it
	ContentType *string   `json:"contentType"`
	SizeBytes   *int64    `json:"sizeBytes"`
	PreviewKind string    `json:"previewKind"`
	ContentURL  string    `json:"contentUrl"`
	UpdatedAt   time.Time `json:"updatedAt"`
	Score       float64   `json:"score"`
}

const (
	filesTried = 5000 // the newest ones, compared letter by letter
	docsTried  = 2000
)

// Find finds files by name: the staff's own that this person has, is shared or may see (the lists of the Files page),
// and what students sent and signed, by the rules of the index there (index.go).
func (m *Module) Find(r *http.Request, q string, limit int) (found []FoundFile, more bool, err error) {
	ctx := r.Context()
	c, err := m.callerOf(r)
	if err != nil {
		return nil, false, err
	}
	fq := find.Parse(q)
	if fq.Empty() {
		return []FoundFile{}, false, nil
	}
	nodes, err := m.reachable(ctx, c)
	if err != nil {
		return nil, false, err
	}
	for _, f := range nodes {
		if f.Score = fq.Score(find.Text(f.Name, 1)); f.Score > 0 {
			found = append(found, f)
		}
	}
	seen := map[string]bool{}
	for _, f := range []indexFilters{{limit: docsTried}, {limit: 50, search: q}} { // the newest however they are spelled, older ones as typed
		var docs []FsIndexedItem
		if canViewSource(c.Persona, "student_doc") {
			if docs, err = m.queryStudentDocs(ctx, c.Persona, f); err != nil {
				return nil, false, err
			}
		}
		if canViewSource(c.Persona, "contract") {
			contracts, err := m.queryContracts(ctx, c.Persona, f)
			if err != nil {
				return nil, false, err
			}
			docs = append(docs, contracts...)
		}
		for _, d := range docs {
			label, student := "", ""
			if d.DocType != nil {
				label = *d.DocType
			}
			if d.StudentName != nil {
				student = *d.StudentName
			}
			// A student's name brings up their files too, after the ones named so
			s := fq.Score(find.Text(label, 0.95), find.Text(d.Name, 0.9), find.Text(student, 0.8))
			if s == 0 || seen[d.Source+d.ID] {
				continue
			}
			seen[d.Source+d.ID] = true
			name := d.Name
			if d.Source == "student_doc" && label != "" {
				name = label + " · " + d.Name
			}
			found = append(found, FoundFile{ID: d.ID, Name: name, Kind: "file", Source: d.Source, Owner: d.OwnerName, ContentType: d.ContentType, SizeBytes: d.SizeBytes,
				PreviewKind: d.PreviewKind, ContentURL: d.ContentUrl, UpdatedAt: d.UpdatedAt, Score: s})
		}
	}
	found, more = find.Best(found, func(f FoundFile) (float64, time.Time) { return f.Score, f.UpdatedAt }, limit)
	return found, more, nil
}

// reachable: the newest files and folders of the staff's this person may open.
func (m *Module) reachable(ctx context.Context, c callerInfo) ([]FoundFile, error) {
	rows, err := m.d.DB.Query(ctx, `with recursive vis(id, depth) as (
			select n.id, 0 from app.fs_nodes n where n.deleted_at is null and ($3 or n.owner_id = $1::uuid
				or exists (select 1 from app.fs_shares s where s.node_id = n.id and `+shareMatchSQL("s", "$1", "$2")+`))
			union all
			select c.id, v.depth + 1 from vis v join app.fs_nodes c on c.parent_id = v.id and c.deleted_at is null where not $3 and v.depth < 32
		) cycle id set is_cycle using path
		select n.id::text, n.name, n.kind, coalesce(nullif(os.display_name, ''), split_part(coalesce(oa.email, ''), '@', 1)), n.content_type, n.size_bytes, n.updated_at
		from app.fs_nodes n join app.accounts oa on oa.id = n.owner_id left join app.staff_members os on os.account_id = n.owner_id
		where n.id in (select id from vis) order by n.updated_at desc limit $4`,
		c.AccountID, slices.Clone(c.Teams), c.isAdmin() && !c.ViewAs, filesTried)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (FoundFile, error) {
		f := FoundFile{Source: "staff_file", PreviewKind: "none"}
		err := row.Scan(&f.ID, &f.Name, &f.Kind, &f.Owner, &f.ContentType, &f.SizeBytes, &f.UpdatedAt)
		if f.Kind == "file" {
			f.ContentURL = "/api/files/nodes/" + f.ID + "/content"
			if f.ContentType != nil {
				f.PreviewKind = previewKindFor(*f.ContentType)
			}
		}
		return f, err
	})
}
