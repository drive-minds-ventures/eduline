package files

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
)

// optField distinguishes omitted, null (clear), and a typed JSON value.
type optField[T any] struct {
	Set   bool
	Value *T
}

func (o *optField[T]) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}

func (m *Module) resolveNodeMeta(ctx context.Context, persona crm.Persona, studentIDRaw *string, contactIDRaw *int64, schoolNameRaw *string, stageIDRaw *string) (studentID *string, contactID *int64, schoolKey *string, schoolName *string, stageID *string, err error) {
	if contactIDRaw != nil && *contactIDRaw <= 0 {
		return nil, nil, nil, nil, nil, httpx.BadRequest("invalid bitrixContactId")
	}
	if studentIDRaw != nil && strings.TrimSpace(*studentIDRaw) != "" {
		sid := strings.TrimSpace(*studentIDRaw)
		if _, parseErr := uuid.Parse(sid); parseErr != nil {
			return nil, nil, nil, nil, nil, httpx.BadRequest("invalid studentId")
		}
		var cid *int64
		var groupID *string
		if qErr := m.d.DB.QueryRow(ctx, `
			select s.bitrix_contact_id, s.group_id
			from app.students s
			join app.accounts a on a.id = s.account_id and a.deleted_at is null
			where s.account_id = $1`, sid).Scan(&cid, &groupID); qErr != nil {
			return nil, nil, nil, nil, nil, httpx.ErrNotFound
		}
		allowed := crm.IsAdmin(persona)
		if !allowed && cid != nil && *cid > 0 {
			ok, cErr := personaCanReadContact(ctx, m.d.DB, persona, *cid)
			if cErr != nil {
				return nil, nil, nil, nil, nil, cErr
			}
			allowed = ok
		}
		if !allowed && groupID != nil && *groupID == "academy" && slices.Contains(persona.Teams, "surgalt") {
			allowed = true
		}
		if !allowed {
			return nil, nil, nil, nil, nil, httpx.ErrNotFound
		}
		studentID = &sid
		contactID = cid
	} else if contactIDRaw != nil {
		ok, cErr := personaCanReadContact(ctx, m.d.DB, persona, *contactIDRaw)
		if cErr != nil {
			return nil, nil, nil, nil, nil, cErr
		}
		if !ok {
			return nil, nil, nil, nil, nil, httpx.ErrNotFound
		}
		c := *contactIDRaw
		contactID = &c
		var linkedID string
		if qErr := m.d.DB.QueryRow(ctx, `
			select s.account_id::text
			from app.students s
			join app.accounts a on a.id = s.account_id and a.deleted_at is null
			where s.bitrix_contact_id = $1`, c).Scan(&linkedID); qErr == nil {
			studentID = &linkedID
		}
	}
	if schoolNameRaw != nil && strings.TrimSpace(*schoolNameRaw) != "" {
		k, nm, sErr := canonicalizeSchool(ctx, m.d.DB, *schoolNameRaw)
		if sErr != nil {
			return nil, nil, nil, nil, nil, sErr
		}
		if k != "" {
			schoolKey = &k
			schoolName = &nm
		}
	}
	if stageIDRaw != nil && strings.TrimSpace(*stageIDRaw) != "" {
		st := strings.TrimSpace(*stageIDRaw)
		if len([]rune(st)) > 80 {
			st = string([]rune(st)[:80])
		}
		stageID = &st
	}
	return studentID, contactID, schoolKey, schoolName, stageID, nil
}

func (m *Module) createFolder(w http.ResponseWriter, r *http.Request) error {
	caller := callerFrom(r.Context())
	var in struct {
		ParentID        *string `json:"parentId"`
		Name            string  `json:"name"`
		StudentID       *string `json:"studentId"`
		BitrixContactID *int64  `json:"bitrixContactId"`
		SchoolName      *string `json:"schoolName"`
		StageID         *string `json:"stageId"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	name, err := normalizeName(in.Name)
	if err != nil {
		return httpx.BadRequest(err.Error())
	}

	ctx := r.Context()
	studentID, contactID, schoolKey, schoolName, stageID, err := m.resolveNodeMeta(ctx, caller.Persona, in.StudentID, in.BitrixContactID, in.SchoolName, in.StageID)
	if err != nil {
		return err
	}
	ownerID := caller.AccountID
	var parentID *string
	if in.ParentID != nil && *in.ParentID != "" {
		parent, pAcc, _, err := resolveNode(ctx, m.d.DB, caller, *in.ParentID)
		if err != nil {
			return err
		}
		if parent.Kind != "folder" {
			return httpx.BadRequest("parentId must refer to a folder")
		}
		if pAcc < AccessEdit {
			return httpx.ErrForbidden
		}
		ownerID = parent.OwnerID
		parentID = &parent.ID
	}

	var out FsNode
	if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if err := lockOwnerTree(ctx, tx, ownerID); err != nil {
			return err
		}
		if parentID != nil {
			parent, pAcc, _, err := resolveNode(ctx, tx, caller, *parentID)
			if err != nil {
				return err
			}
			if parent.Kind != "folder" {
				return httpx.BadRequest("parentId must refer to a folder")
			}
			if pAcc < AccessEdit {
				return httpx.ErrForbidden
			}
			depth, err := folderDepth(ctx, tx, *parentID)
			if err != nil {
				return err
			}
			if depth >= MaxFolderDepth {
				return httpx.BadRequest("maximum folder depth reached")
			}
		}
		var id string
		if err := tx.QueryRow(ctx, `
			insert into app.fs_nodes (parent_id, kind, owner_id, created_by, name, student_id, bitrix_contact_id, school_key, school_name, stage_id)
			values ($1, 'folder', $2, $3, $4, $5, $6, $7, $8, $9)
			returning id::text`, parentID, ownerID, caller.AccountID, name, studentID, contactID, schoolKey, schoolName, stageID).Scan(&id); err != nil {
			return err
		}
		if err := audit.Log(ctx, tx, caller.AccountID, "fs.folder.create", "fs:"+id, map[string]any{"name": name, "parentId": parentID}); err != nil {
			return err
		}
		row, err := scanNodeRow(tx.QueryRow(ctx, `select `+nodeSelectCols+nodeSelectJoins+` where n.id = $1`, id))
		if err != nil {
			return err
		}
		acc := AccessOwner
		if ownerID != caller.AccountID {
			acc = AccessEdit
		}
		out = toFsNode(row, caller.effective(acc))
		return nil
	}); err != nil {
		if isUniqueViolation(err) {
			return httpx.NewError(http.StatusConflict, "name_conflict", "An item with this name already exists here.")
		}
		return err
	}
	return httpx.JSON(w, http.StatusCreated, out)
}

func (m *Module) upload(w http.ResponseWriter, r *http.Request) error {
	caller := callerFrom(r.Context())
	r.Body = http.MaxBytesReader(w, r.Body, MaxFileBytes+(256<<10))
	if err := r.ParseMultipartForm(4 << 20); err != nil { //nolint:gosec // G120: body capped by MaxBytesReader above
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return httpx.NewError(http.StatusRequestEntityTooLarge, "file_too_large", "max 50 MB")
		}
		return httpx.BadRequest("expected a multipart upload")
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()

	if len(r.MultipartForm.File["file"]) != 1 || len(r.MultipartForm.File) != 1 {
		return httpx.BadRequest("attach one file")
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return httpx.BadRequest("file is required")
	}
	defer file.Close()
	if header.Size > MaxFileBytes {
		return httpx.NewError(http.StatusRequestEntityTooLarge, "file_too_large", "max 50 MB")
	}

	rawName := path.Base(strings.ReplaceAll(header.Filename, `\`, "/"))
	name, err := normalizeName(rawName)
	if err != nil {
		return httpx.BadRequest(err.Error())
	}

	ctx := r.Context()
	var studentIDArg, schoolNameArg, stageIDArg *string
	var contactIDArg *int64
	if v := strings.TrimSpace(r.FormValue("studentId")); v != "" {
		studentIDArg = &v
	}
	if v := strings.TrimSpace(r.FormValue("bitrixContactId")); v != "" {
		cid, err := strconv.ParseInt(v, 10, 64)
		if err != nil || cid <= 0 {
			return httpx.BadRequest("invalid bitrixContactId")
		}
		contactIDArg = &cid
	}
	if v := strings.TrimSpace(r.FormValue("schoolName")); v != "" {
		schoolNameArg = &v
	}
	if v := strings.TrimSpace(r.FormValue("stageId")); v != "" {
		stageIDArg = &v
	}
	studentID, contactID, schoolKey, schoolName, stageID, err := m.resolveNodeMeta(ctx, caller.Persona, studentIDArg, contactIDArg, schoolNameArg, stageIDArg)
	if err != nil {
		return err
	}
	// requirement: the checklist line a consultant adds the file for (the student card's Materials pop-up).
	var requirement *string
	if v := strings.TrimSpace(r.FormValue("requirement")); v != "" {
		if !requirementRe.MatchString(v) {
			return httpx.BadRequest("requirement must be <entityTypeId>:<recordId>:<field>")
		}
		if contactID == nil {
			return httpx.BadRequest("a file for a checklist line needs the student (bitrixContactId)")
		}
		requirement = &v
	}

	ownerID := caller.AccountID
	var parentID *string
	if fid := strings.TrimSpace(r.FormValue("folderId")); fid != "" {
		parent, pAcc, _, err := resolveNode(ctx, m.d.DB, caller, fid)
		if err != nil {
			return err
		}
		if parent.Kind != "folder" {
			return httpx.BadRequest("folderId must refer to a folder")
		}
		if pAcc < AccessEdit {
			return httpx.ErrForbidden
		}
		ownerID = parent.OwnerID
		parentID = &parent.ID
	}

	var prefix [512]byte
	n, readErr := io.ReadFull(file, prefix[:])
	if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
		return httpx.BadRequest("file is unreadable")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	sniffed := "application/octet-stream"
	if n > 0 {
		sniffed = http.DetectContentType(prefix[:n])
	}
	storedMIME, _ := resolveContentType(sniffed, name)

	nodeID := uuid.NewString()
	key := storage.Key("files", ownerID, name)
	if err := m.d.Storage.PutWithMeta(ctx, key, file, header.Size, storedMIME, map[string]string{
		"owner-id": ownerID,
		"node-id":  nodeID,
	}); err != nil {
		slog.WarnContext(ctx, "files: storage put failed", "err", err)
		return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "")
	}

	var out FsNode
	dbErr := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if err := lockOwnerTree(ctx, tx, ownerID); err != nil {
			return err
		}
		if parentID != nil {
			parent, pAcc, _, err := resolveNode(ctx, tx, caller, *parentID)
			if err != nil {
				return err
			}
			if parent.Kind != "folder" {
				return httpx.BadRequest("folderId must refer to a folder")
			}
			if pAcc < AccessEdit {
				return httpx.ErrForbidden
			}
		}
		if requirement != nil {
			// The same file name sent for several lines or students: "passport (2).pdf".
			free, err := freeName(ctx, tx, ownerID, parentID, name)
			if err != nil {
				return err
			}
			name = free
		}
		if _, err := tx.Exec(ctx, `
			insert into app.fs_nodes (id, parent_id, kind, owner_id, created_by, name, object_key, content_type, size_bytes, student_id, bitrix_contact_id, school_key, school_name, stage_id, requirement)
			values ($1, $2, 'file', $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
			nodeID, parentID, ownerID, caller.AccountID, name, key, storedMIME, header.Size, studentID, contactID, schoolKey, schoolName, stageID, requirement); err != nil {
			return err
		}
		// A file for a checklist line is the team's, not one person's: the uploader's teams can open it (from the card,
		// and in Files → Student files), as they could the student's own upload on that line.
		if requirement != nil {
			for _, team := range caller.Teams {
				if _, err := tx.Exec(ctx, `insert into app.fs_shares (node_id, target_kind, target_id, access, granted_by)
					values ($1, 'team', $2, 'view', $3) on conflict do nothing`, nodeID, team, caller.AccountID); err != nil {
					return err
				}
			}
		}
		if err := audit.Log(ctx, tx, caller.AccountID, "fs.file.upload", "fs:"+nodeID, map[string]any{
			"name": name, "parentId": parentID, "contentType": storedMIME, "sizeBytes": header.Size, "requirement": requirement,
		}); err != nil {
			return err
		}
		row, err := scanNodeRow(tx.QueryRow(ctx, `select `+nodeSelectCols+nodeSelectJoins+` where n.id = $1`, nodeID))
		if err != nil {
			return err
		}
		acc := AccessOwner
		if ownerID != caller.AccountID {
			acc = AccessEdit
		}
		out = toFsNode(row, caller.effective(acc))
		return nil
	})
	if dbErr != nil {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		var referenced bool
		checkErr := m.d.DB.QueryRow(cleanup, `select exists(select 1 from app.fs_nodes where object_key = $1)`, key).Scan(&referenced)
		if checkErr == nil && !referenced {
			checkErr = m.d.Storage.Delete(cleanup, key)
		}
		if checkErr != nil {
			slog.WarnContext(cleanup, "files: cleanup orphan object failed", "key", key, "err", checkErr)
		}
		if isUniqueViolation(dbErr) {
			return httpx.NewError(http.StatusConflict, "name_conflict", "An item with this name already exists here.")
		}
		return dbErr
	}
	return httpx.JSON(w, http.StatusCreated, out)
}

func (m *Module) updateNode(w http.ResponseWriter, r *http.Request) error {
	caller := callerFrom(r.Context())
	var in struct {
		Name            *string          `json:"name"`
		ParentID        optField[string] `json:"parentId"`
		StudentID       optField[string] `json:"studentId"`
		BitrixContactID optField[int64]  `json:"bitrixContactId"`
		SchoolName      optField[string] `json:"schoolName"`
		StageID         optField[string] `json:"stageId"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Name == nil && !in.ParentID.Set && !in.StudentID.Set && !in.BitrixContactID.Set && !in.SchoolName.Set && !in.StageID.Set {
		return httpx.BadRequest("nothing to update")
	}
	var newName *string
	if in.Name != nil {
		n, err := normalizeName(*in.Name)
		if err != nil {
			return httpx.BadRequest(err.Error())
		}
		newName = &n
	}

	ctx := r.Context()
	node, acc, parentAcc, err := resolveNode(ctx, m.d.DB, caller, chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	if !canMutateNode(acc, parentAcc, node.ParentID != nil) {
		return httpx.ErrForbidden
	}

	var metaStudentID *string
	var metaContactID *int64
	var metaSchoolKey, metaSchoolName, metaStageID *string
	if in.StudentID.Set || in.BitrixContactID.Set || in.SchoolName.Set || in.StageID.Set {
		var sArg, scArg, stArg *string
		var cArg *int64
		if in.StudentID.Set {
			sArg = in.StudentID.Value
		}
		if in.BitrixContactID.Set {
			cArg = in.BitrixContactID.Value
		}
		if in.SchoolName.Set {
			scArg = in.SchoolName.Value
		}
		if in.StageID.Set {
			stArg = in.StageID.Value
		}
		metaStudentID, metaContactID, metaSchoolKey, metaSchoolName, metaStageID, err = m.resolveNodeMeta(ctx, caller.Persona, sArg, cArg, scArg, stArg)
		if err != nil {
			return err
		}
	}

	var out FsNode
	if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if err := lockOwnerTree(ctx, tx, node.OwnerID); err != nil {
			return err
		}
		cur, curAcc, curParentAcc, err := resolveNode(ctx, tx, caller, node.ID)
		if err != nil {
			return err
		}
		if !canMutateNode(curAcc, curParentAcc, cur.ParentID != nil) {
			return httpx.ErrForbidden
		}

		targetParent := cur.ParentID
		if in.ParentID.Set {
			if in.ParentID.Value == nil || *in.ParentID.Value == "" {
				if curAcc != AccessOwner {
					return httpx.ErrForbidden
				}
				targetParent = nil
			} else {
				dest, destAcc, _, err := resolveNode(ctx, tx, caller, *in.ParentID.Value)
				if err != nil {
					return err
				}
				if dest.Kind != "folder" {
					return httpx.BadRequest("parentId must refer to a folder")
				}
				if dest.OwnerID != cur.OwnerID {
					return httpx.BadRequest("cannot move across different owners")
				}
				if destAcc < AccessEdit {
					return httpx.ErrForbidden
				}
				if dest.ID == cur.ID {
					return httpx.BadRequest("cannot move a folder into itself")
				}
				if cur.Kind == "folder" {
					var isCycle bool
					if err := tx.QueryRow(ctx, `
						with recursive anc(id, parent_id, depth) as (
							select id, parent_id, 0 from app.fs_nodes where id = $1 and deleted_at is null
							union all
							select p.id, p.parent_id, a.depth + 1 from anc a
							join app.fs_nodes p on p.id = a.parent_id and p.deleted_at is null
							where a.depth < 32
						) cycle id set is_cycle using path
						select exists(select 1 from anc where id = $2 and not is_cycle)`, dest.ID, cur.ID).Scan(&isCycle); err != nil {
						return err
					}
					if isCycle {
						return httpx.BadRequest("cannot move a folder into its own descendant")
					}
					dDepth, err := folderDepth(ctx, tx, dest.ID)
					if err != nil {
						return err
					}
					height, err := folderHeight(ctx, tx, cur.ID)
					if err != nil {
						return err
					}
					if dDepth+height > MaxFolderDepth {
						return httpx.BadRequest("maximum folder depth reached")
					}
				}
				targetParent = &dest.ID
			}
		}

		finalName := cur.Name
		if newName != nil {
			finalName = *newName
		}
		finalStudent, finalContact := cur.StudentID, cur.BitrixContactID
		if in.StudentID.Set || in.BitrixContactID.Set {
			finalStudent, finalContact = metaStudentID, metaContactID
		}
		finalSchoolKey, finalSchoolName := cur.SchoolKey, cur.SchoolName
		if in.SchoolName.Set {
			finalSchoolKey, finalSchoolName = metaSchoolKey, metaSchoolName
		}
		finalStage := cur.StageID
		if in.StageID.Set {
			finalStage = metaStageID
		}
		if _, err := tx.Exec(ctx, `
			update app.fs_nodes
			set name = $2, parent_id = $3, student_id = $4, bitrix_contact_id = $5, school_key = $6, school_name = $7, stage_id = $8
			where id = $1`, cur.ID, finalName, targetParent, finalStudent, finalContact, finalSchoolKey, finalSchoolName, finalStage); err != nil {
			return err
		}
		if err := audit.Log(ctx, tx, caller.AccountID, "fs.node.update", "fs:"+cur.ID, map[string]any{
			"name": finalName, "parentId": targetParent, "studentId": finalStudent, "schoolKey": finalSchoolKey, "stageId": finalStage,
		}); err != nil {
			return err
		}
		updated, newAcc, _, err := resolveNode(ctx, tx, caller, cur.ID)
		if err != nil {
			return err
		}
		out = toFsNode(updated, newAcc)
		return nil
	}); err != nil {
		if isUniqueViolation(err) {
			return httpx.NewError(http.StatusConflict, "name_conflict", "An item with this name already exists here.")
		}
		return err
	}
	return httpx.OK(w, out)
}

func (m *Module) deleteNode(w http.ResponseWriter, r *http.Request) error {
	caller := callerFrom(r.Context())
	ctx := r.Context()
	node, acc, parentAcc, err := resolveNode(ctx, m.d.DB, caller, chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	if !canMutateNode(acc, parentAcc, node.ParentID != nil) {
		return httpx.ErrForbidden
	}

	if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if err := lockOwnerTree(ctx, tx, node.OwnerID); err != nil {
			return err
		}
		cur, curAcc, curParentAcc, err := resolveNode(ctx, tx, caller, node.ID)
		if err != nil {
			return err
		}
		if !canMutateNode(curAcc, curParentAcc, cur.ParentID != nil) {
			return httpx.ErrForbidden
		}
		var deletedCount int
		if err := tx.QueryRow(ctx, `
			with recursive sub(id, depth) as (
				select id, 0 from app.fs_nodes where id = $1 and deleted_at is null
				union all
				select c.id, s.depth + 1 from sub s
				join app.fs_nodes c on c.parent_id = s.id and c.deleted_at is null
				where s.depth < 32
			) cycle id set is_cycle using path,
			gone as (
				update app.fs_nodes
				set deleted_at = now()
				where id in (select id from sub where not is_cycle)
				returning id, object_key
			),
			enq as (
				insert into app.jobs (kind, payload)
				select $2, jsonb_build_object('key', object_key)
				from gone
				where object_key is not null
			)
			select count(*) from gone`, cur.ID, jobs.KindFilesObjectDelete).Scan(&deletedCount); err != nil {
			return err
		}
		return audit.Log(ctx, tx, caller.AccountID, "fs.node.delete", "fs:"+cur.ID, map[string]any{
			"kind": cur.Kind, "name": cur.Name, "count": deletedCount,
		})
	}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func folderDepth(ctx context.Context, tx pgx.Tx, folderID string) (int, error) {
	var depth int
	err := tx.QueryRow(ctx, `
		with recursive anc(id, parent_id, depth) as (
			select id, parent_id, 1 from app.fs_nodes where id = $1 and deleted_at is null
			union all
			select p.id, p.parent_id, a.depth + 1 from anc a
			join app.fs_nodes p on p.id = a.parent_id and p.deleted_at is null
			where a.depth < 32
		) cycle id set is_cycle using path
		select coalesce(max(depth), 0) from anc where not is_cycle`, folderID).Scan(&depth)
	return depth, err
}

func folderHeight(ctx context.Context, tx pgx.Tx, folderID string) (int, error) {
	var height int
	err := tx.QueryRow(ctx, `
		with recursive sub(id, depth) as (
			select id, 1 from app.fs_nodes where id = $1 and kind = 'folder' and deleted_at is null
			union all
			select c.id, s.depth + 1 from sub s
			join app.fs_nodes c on c.parent_id = s.id and c.kind = 'folder' and c.deleted_at is null
			where s.depth < 32
		) cycle id set is_cycle using path
		select coalesce(max(depth), 1) from sub where not is_cycle`, folderID).Scan(&height)
	return height, err
}

// requirementRe: a checklist line, "<entityTypeId>:<recordId>:<field>" (documents/checklist.go).
var requirementRe = regexp.MustCompile(`^[0-9]{1,6}:[0-9]{1,12}:[A-Za-z0-9_]{1,64}$`)

// freeName: name, or "name (2).ext", "name (3).ext"… when the folder (or the owner's top level) has it already.
func freeName(ctx context.Context, tx pgx.Tx, ownerID string, parentID *string, name string) (string, error) {
	ext := path.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 1; i <= 100; i++ {
		try := name
		if i > 1 {
			try = base + " (" + strconv.Itoa(i) + ")" + ext
		}
		var taken bool
		if err := tx.QueryRow(ctx, `select exists(select 1 from app.fs_nodes where deleted_at is null and lower(name) = lower($1)
			and (($2::uuid is null and parent_id is null and owner_id = $3::uuid) or parent_id = $2::uuid))`, try, parentID, ownerID).Scan(&taken); err != nil {
			return "", err
		}
		if !taken {
			return try, nil
		}
	}
	return name, nil
}
