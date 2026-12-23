package training

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

var ulatZone = time.FixedZone("ULAT", 8*3600)

func validSessionStatus(s string) bool {
	switch s {
	case "scheduled", "in_progress", "completed", "cancelled":
		return true
	default:
		return false
	}
}
func parseClockHM(raw, field string) (int, int, error) {
	t, err := time.Parse("15:04", strings.TrimSpace(raw))
	if err != nil {
		return 0, 0, httpx.BadRequest(field + " must be HH:MM (24h)")
	}
	return t.Hour(), t.Minute(), nil
}
func (m *Module) resolveTeacherForSession(ctx context.Context, tx pgx.Tx, classTeacherID *string, staffAccountID string) (string, error) {
	if classTeacherID != nil && *classTeacherID != "" {
		return *classTeacherID, nil
	}
	var tid string
	err := tx.QueryRow(ctx, `
		select id from app.teachers
		where account_id = $1 and deleted_at is null and status = 'active'`, staffAccountID).Scan(&tid)
	if err == nil {
		return tid, nil
	}
	if db.IsNoRows(err) {
		return "", httpx.BadRequest("teacherId is required when class has no assigned teacher")
	}
	return "", err
}
func (m *Module) resolveExplicitOrClassTeacher(ctx context.Context, tx pgx.Tx, explicitTeacherID, classTeacherID *string, staffAccountID string) (string, error) {
	if explicitTeacherID != nil {
		if err := m.verifyExplicitTeacher(ctx, tx, *explicitTeacherID); err != nil {
			return "", err
		}
		return *explicitTeacherID, nil
	}
	return m.resolveTeacherForSession(ctx, tx, classTeacherID, staffAccountID)
}

/* ───────────── Admin: Class Sessions CRUD & Recurring Generator ───────────── */

func parseSessionBound(raw, field string, endOfDay bool) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if len(raw) == 10 {
		d, err := time.ParseInLocation("2006-01-02", raw, ulatZone)
		if err != nil {
			return nil, httpx.BadRequest(field + " must be RFC3339 or YYYY-MM-DD")
		}
		if endOfDay {
			d = d.Add(24*time.Hour - time.Nanosecond)
		}
		t := d.UTC()
		return &t, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, httpx.BadRequest(field + " must be RFC3339 or YYYY-MM-DD")
	}
	u := t.UTC()
	return &u, nil
}

// adminListSessions lists sessions across classes for the Attendance hub, Today home, and Calendar.
func (m *Module) adminListSessions(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	q := r.URL.Query()
	fromT, err := parseSessionBound(q.Get("from"), "from", false)
	if err != nil {
		return err
	}
	toT, err := parseSessionBound(q.Get("to"), "to", true)
	if err != nil {
		return err
	}
	parseOptUUID := func(name string) (string, error) {
		v := strings.TrimSpace(q.Get(name))
		if v == "" {
			return "", nil
		}
		if _, err := uuid.Parse(v); err != nil {
			return "", httpx.BadRequest("invalid " + name)
		}
		return v, nil
	}
	courseID, err := parseOptUUID("courseId")
	if err != nil {
		return err
	}
	teacherID, err := parseOptUUID("teacherId")
	if err != nil {
		return err
	}
	classID, err := parseOptUUID("classId")
	if err != nil {
		return err
	}
	mineRaw := strings.TrimSpace(q.Get("mine"))
	mineOnly := mineRaw == "1" || strings.EqualFold(mineRaw, "true")
	unmarkedRaw := strings.TrimSpace(q.Get("unmarked"))
	unmarkedOnly := unmarkedRaw == "1" || strings.EqualFold(unmarkedRaw, "true")
	limit := 150
	if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
		n, err := strconv.Atoi(rawLimit)
		if err != nil || n < 1 || n > 300 {
			return httpx.BadRequest("limit must be between 1 and 300")
		}
		limit = n
	}
	var curStarts *time.Time
	var curID *string
	if rawCursor := strings.TrimSpace(q.Get("cursor")); rawCursor != "" {
		cur, err := decodeAttendanceCursor(rawCursor)
		if err != nil {
			return httpx.BadRequest("invalid cursor")
		}
		curStarts = &cur.StartsAt
		curID = &cur.ID
	}

	orderSQL := `order by cs.starts_at asc, cs.id asc`
	cursorSQL := `and ($10::timestamptz is null or (cs.starts_at > $10::timestamptz or (cs.starts_at = $10::timestamptz and cs.id > $11::uuid)))`
	if unmarkedOnly {
		orderSQL = `order by cs.starts_at desc, cs.id asc`
		cursorSQL = `and ($10::timestamptz is null or (cs.starts_at < $10::timestamptz or (cs.starts_at = $10::timestamptz and cs.id > $11::uuid)))`
	}

	rows, err := m.d.DB.Query(r.Context(), `
		select cs.id, cs.class_id, cs.teacher_id, t.full_name, cs.title,
		       cs.starts_at, cs.ends_at, cs.location_or_link, cs.status,
		       (select count(*) from app.attendance_records ar where ar.session_id = cs.id) as att_count,
		       (select count(*) from app.attendance_records ar where ar.session_id = cs.id and ar.status in ('present', 'late')) as present_count,
		       (select count(*) from app.enrollments e where e.class_id = cc.id and e.status = 'active') as active_students_count,
		       cc.name, cc.course_id, c.title, c.level_code, cc.status, cc.teacher_id,
		       coalesce((ct.account_id = $1::uuid and ct.status = 'active') or (t.account_id = $1::uuid and t.status = 'active' and t.deleted_at is null), false) as is_mine,
		       coalesce((ct.account_id = $1::uuid and ct.deleted_at is null) or (t.account_id = $1::uuid and t.deleted_at is null), false) as owns_session
		from app.class_sessions cs
		join app.course_classes cc on cc.id = cs.class_id and cc.deleted_at is null
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		join app.teachers t on t.id = cs.teacher_id
		left join app.teachers ct on ct.id = cc.teacher_id and ct.deleted_at is null
		where ($2::timestamptz is null or cs.ends_at >= $2::timestamptz)
		  and ($3::timestamptz is null or cs.starts_at <= $3::timestamptz)
		  and ($4 = '' or cc.course_id = nullif($4, '')::uuid)
		  and ($5 = '' or cs.teacher_id = nullif($5, '')::uuid or cc.teacher_id = nullif($5, '')::uuid)
		  and ($6 = '' or cs.class_id = nullif($6, '')::uuid)
		  and (not $7 or coalesce((ct.account_id = $1::uuid and ct.status = 'active') or (t.account_id = $1::uuid and t.status = 'active' and t.deleted_at is null), false))
		  and (not $8 or (cc.status in ('in_progress', 'completed') and cs.status <> 'cancelled' and cs.ends_at < now() and `+classHasMarkableStudentsSQL+` and not exists (select 1 from app.attendance_records ar where ar.session_id = cs.id)))
		  `+cursorSQL+`
		`+orderSQL+`
		limit $9`,
		p.AccountID, fromT, toT, courseID, teacherID, classID, mineOnly, unmarkedOnly, limit+1, curStarts, curID)
	if err != nil {
		return err
	}
	defer rows.Close()

	items := []AdminTrainingSession{}
	for rows.Next() {
		var it AdminTrainingSession
		var classTeacherID *string
		var ownsClass bool
		if err := rows.Scan(
			&it.ID, &it.ClassID, &it.TeacherID, &it.TeacherName, &it.Title,
			&it.StartsAt, &it.EndsAt, &it.LocationOrLink, &it.Status,
			&it.AttendanceCount, &it.PresentCount, &it.ActiveStudentsCount,
			&it.ClassName, &it.CourseID, &it.CourseTitle, &it.LevelCode, &it.ClassStatus,
			&classTeacherID, &it.IsMine, &ownsClass,
		); err != nil {
			return err
		}
		it.CanOperate = callerCanOperateClass(r.Context(), p, classTeacherID, ownsClass)
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var nextCursor *string
	if len(items) > limit {
		items = items[:limit]
		last := items[len(items)-1]
		tok := encodeAttendanceCursor(last.StartsAt, last.ID)
		nextCursor = &tok
	}
	return httpx.OK(w, map[string]any{"items": items, "nextCursor": nextCursor})
}

func (m *Module) adminListClassSessions(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	classID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	var exists bool
	if err := m.d.DB.QueryRow(r.Context(), `
		select exists (
			select 1 from app.course_classes cc
			join app.courses c on c.id = cc.course_id and c.deleted_at is null
			where cc.id = $1 and cc.deleted_at is null
		)`, classID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return httpx.ErrNotFound
	}

	rows, err := m.d.DB.Query(r.Context(), `
		select cs.id, cs.class_id, cs.teacher_id, t.full_name, cs.title,
		       cs.starts_at, cs.ends_at, cs.location_or_link, cs.status,
		       (select count(*) from app.attendance_records ar where ar.session_id = cs.id) as att_count,
		       cc.teacher_id,
		       coalesce((ct.account_id = $2::uuid and ct.deleted_at is null) or (t.account_id = $2::uuid and t.deleted_at is null), false) as owns_session
		from app.class_sessions cs
		join app.course_classes cc on cc.id = cs.class_id and cc.deleted_at is null
		join app.teachers t on t.id = cs.teacher_id
		left join app.teachers ct on ct.id = cc.teacher_id and ct.deleted_at is null
		where cs.class_id = $1
		order by cs.starts_at asc, cs.id asc
		limit 200`, classID, p.AccountID)
	if err != nil {
		return err
	}
	defer rows.Close()

	items := []ClassSessionItem{}
	for rows.Next() {
		var s ClassSessionItem
		var classTeacherID *string
		var ownsSession bool
		if err := rows.Scan(&s.ID, &s.ClassID, &s.TeacherID, &s.TeacherName, &s.Title,
			&s.StartsAt, &s.EndsAt, &s.LocationOrLink, &s.Status, &s.AttendanceCount,
			&classTeacherID, &ownsSession); err != nil {
			return err
		}
		s.CanOperate = callerCanOperateClass(r.Context(), p, classTeacherID, ownsSession)
		items = append(items, s)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": items})
}

func (m *Module) verifyExplicitTeacher(ctx context.Context, tx pgx.Tx, teacherID string) error {
	var ok bool
	if err := tx.QueryRow(ctx, `
		select exists (select 1 from app.teachers where id = $1 and deleted_at is null and status = 'active')`, teacherID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return httpx.BadRequest("teacherId does not exist or is inactive")
	}
	return nil
}

func (m *Module) querySessionByID(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}, sessionID string) (ClassSessionItem, error) {
	p := auth.MustFrom(ctx)
	var s ClassSessionItem
	var classTeacherID *string
	var ownsSession bool
	err := q.QueryRow(ctx, `
		select cs.id, cs.class_id, cs.teacher_id, t.full_name, cs.title,
		       cs.starts_at, cs.ends_at, cs.location_or_link, cs.status,
		       (select count(*) from app.attendance_records ar where ar.session_id = cs.id) as att_count,
		       cc.teacher_id,
		       coalesce((ct.account_id = $2::uuid and ct.deleted_at is null) or (t.account_id = $2::uuid and t.deleted_at is null), false) as owns_session
		from app.class_sessions cs
		join app.course_classes cc on cc.id = cs.class_id and cc.deleted_at is null
		join app.teachers t on t.id = cs.teacher_id
		left join app.teachers ct on ct.id = cc.teacher_id and ct.deleted_at is null
		where cs.id = $1`, sessionID, p.AccountID).
		Scan(&s.ID, &s.ClassID, &s.TeacherID, &s.TeacherName, &s.Title,
			&s.StartsAt, &s.EndsAt, &s.LocationOrLink, &s.Status, &s.AttendanceCount,
			&classTeacherID, &ownsSession)
	if err == nil {
		s.CanOperate = callerCanOperateClass(ctx, p, classTeacherID, ownsSession)
	}
	return s, err
}

func (m *Module) adminCreateClassSession(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	classID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Title          string    `json:"title"`
		StartsAt       time.Time `json:"startsAt"`
		EndsAt         time.Time `json:"endsAt"`
		LocationOrLink string    `json:"locationOrLink"`
		TeacherID      *string   `json:"teacherId"`
		Status         string    `json:"status"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.StartsAt.IsZero() || in.EndsAt.IsZero() {
		return httpx.BadRequest("startsAt and endsAt are required")
	}
	if !in.EndsAt.After(in.StartsAt) {
		return httpx.BadRequest("endsAt must be after startsAt")
	}
	if in.Status == "" {
		in.Status = "scheduled"
	}
	if !validSessionStatus(in.Status) {
		return httpx.BadRequest("invalid session status")
	}
	explicitTeacherID, err := parseOptionalUUID(in.TeacherID, "teacherId")
	if err != nil {
		return err
	}

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	var (
		className      string
		classTeacherID *string
	)
	err = tx.QueryRow(r.Context(), `
		select cc.name, cc.teacher_id
		from app.course_classes cc
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		where cc.id = $1 and cc.deleted_at is null
		for update of cc`, classID).Scan(&className, &classTeacherID)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := ensureClassOperatorAccess(r.Context(), tx, p.AccountID, classTeacherID); err != nil {
		return err
	}

	resolvedTeacherID, err := m.resolveExplicitOrClassTeacher(r.Context(), tx, explicitTeacherID, classTeacherID, p.AccountID)
	if err != nil {
		return err
	}

	title := clipText(in.Title, 200)
	if title == "" {
		title = className
	}
	loc := clipText(in.LocationOrLink, 500)

	var sessionID string
	if err := tx.QueryRow(r.Context(), `
		insert into app.class_sessions (class_id, teacher_id, title, starts_at, ends_at, location_or_link, status)
		values ($1, $2, $3, $4, $5, $6, $7)
		returning id`,
		classID, resolvedTeacherID, title, in.StartsAt.UTC(), in.EndsAt.UTC(), loc, in.Status).Scan(&sessionID); err != nil {
		return err
	}
	out, err := m.querySessionByID(r.Context(), tx, sessionID)
	if err != nil {
		return err
	}
	if err := audit.Log(r.Context(), tx, p.AccountID, "training.session.create", "training:session:"+sessionID, map[string]any{
		"classId":  classID,
		"title":    title,
		"startsAt": out.StartsAt,
		"endsAt":   out.EndsAt,
		"status":   out.Status,
	}); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, out)
}

func (m *Module) adminGenerateClassSessions(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	classID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		StartDate      string  `json:"startDate"`
		Weekdays       []int   `json:"weekdays"` // ISO 1=Mon .. 7=Sun
		StartTime      string  `json:"startTime"`
		EndTime        string  `json:"endTime"`
		Count          int     `json:"count"`
		LocationOrLink string  `json:"locationOrLink"`
		TitlePrefix    string  `json:"titlePrefix"`
		TeacherID      *string `json:"teacherId"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	startDay, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(in.StartDate), ulatZone)
	if err != nil {
		return httpx.BadRequest("startDate must be YYYY-MM-DD")
	}
	if len(in.Weekdays) == 0 {
		return httpx.BadRequest("weekdays must contain at least one day (1=Mon..7=Sun)")
	}
	daySet := make(map[time.Weekday]bool, 7)
	for _, wd := range in.Weekdays {
		if wd < 1 || wd > 7 {
			return httpx.BadRequest("weekdays values must be 1 (Mon) through 7 (Sun)")
		}
		// Map ISO 7 -> time.Sunday (0); 1..6 match time.Monday..time.Saturday.
		daySet[time.Weekday(wd%7)] = true
	}
	sh, sm, err := parseClockHM(in.StartTime, "startTime")
	if err != nil {
		return err
	}
	eh, em, err := parseClockHM(in.EndTime, "endTime")
	if err != nil {
		return err
	}
	if eh*60+em <= sh*60+sm {
		return httpx.BadRequest("endTime must be after startTime")
	}
	if in.Count < 1 || in.Count > 60 {
		return httpx.BadRequest("count must be between 1 and 60")
	}
	explicitTeacherID, err := parseOptionalUUID(in.TeacherID, "teacherId")
	if err != nil {
		return err
	}

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	var (
		className      string
		classTeacherID *string
		classSchedule  map[string]any
	)
	err = tx.QueryRow(r.Context(), `
		select cc.name, cc.teacher_id, cc.schedule
		from app.course_classes cc
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		where cc.id = $1 and cc.deleted_at is null
		for update of cc`, classID).Scan(&className, &classTeacherID, &classSchedule)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := ensureClassOperatorAccess(r.Context(), tx, p.AccountID, classTeacherID); err != nil {
		return err
	}

	resolvedTeacherID, err := m.resolveExplicitOrClassTeacher(r.Context(), tx, explicitTeacherID, classTeacherID, p.AccountID)
	if err != nil {
		return err
	}
	var resolvedTeacherName string
	if err := tx.QueryRow(r.Context(), `select full_name from app.teachers where id = $1`, resolvedTeacherID).Scan(&resolvedTeacherName); err != nil {
		return err
	}

	loc := clipText(in.LocationOrLink, 500)
	if loc == "" && classSchedule != nil {
		if v, ok := classSchedule["location"].(string); ok {
			loc = clipText(v, 500)
		}
	}
	prefix := clipText(in.TitlePrefix, 150)

	// Collect existing non-cancelled starts_at to keep re-runs idempotent.
	existingRows, err := tx.Query(r.Context(), `
		select starts_at from app.class_sessions
		where class_id = $1 and status <> 'cancelled'`, classID)
	if err != nil {
		return err
	}
	existingStarts := make(map[int64]bool)
	for existingRows.Next() {
		var t time.Time
		if err := existingRows.Scan(&t); err != nil {
			existingRows.Close()
			return err
		}
		existingStarts[t.UTC().Truncate(time.Minute).Unix()] = true
	}
	existingRows.Close()
	if err := existingRows.Err(); err != nil {
		return err
	}

	created := []ClassSessionItem{}
	skipped := 0
	seen := 0
	// Scan up to in.Count*7 calendar days so even a 1-day/week schedule with count=60 finds every occurrence.
	for dayOffset := 0; seen < in.Count && dayOffset < in.Count*7; dayOffset++ {
		d := startDay.AddDate(0, 0, dayOffset)
		if !daySet[d.Weekday()] {
			continue
		}
		seen++
		startsAt := time.Date(d.Year(), d.Month(), d.Day(), sh, sm, 0, 0, ulatZone).UTC()
		endsAt := time.Date(d.Year(), d.Month(), d.Day(), eh, em, 0, 0, ulatZone).UTC()
		key := startsAt.Truncate(time.Minute).Unix()
		if existingStarts[key] {
			skipped++
			continue
		}
		title := fmt.Sprintf("%d-р хичээл", seen)
		if prefix != "" {
			title = fmt.Sprintf("%s · %d", prefix, seen)
		}
		var sid string
		if err := tx.QueryRow(r.Context(), `
			insert into app.class_sessions (class_id, teacher_id, title, starts_at, ends_at, location_or_link, status)
			values ($1, $2, $3, $4, $5, $6, 'scheduled')
			returning id`,
			classID, resolvedTeacherID, title, startsAt, endsAt, loc).Scan(&sid); err != nil {
			return err
		}
		existingStarts[key] = true
		created = append(created, ClassSessionItem{
			ID:              sid,
			ClassID:         classID,
			TeacherID:       resolvedTeacherID,
			TeacherName:     resolvedTeacherName,
			Title:           title,
			StartsAt:        startsAt,
			EndsAt:          endsAt,
			LocationOrLink:  loc,
			Status:          "scheduled",
			AttendanceCount: 0,
			CanOperate:      true,
		})
	}

	if err := audit.Log(r.Context(), tx, p.AccountID, "training.session.generate", "training:class:"+classID, map[string]any{
		"startDate": in.StartDate,
		"weekdays":  in.Weekdays,
		"startTime": in.StartTime,
		"endTime":   in.EndTime,
		"requested": in.Count,
		"created":   len(created),
		"skipped":   skipped,
	}); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, map[string]any{
		"items":   created,
		"created": len(created),
		"skipped": skipped,
	})
}

func (m *Module) adminPatchSession(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	sessionID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Title          *string    `json:"title"`
		StartsAt       *time.Time `json:"startsAt"`
		EndsAt         *time.Time `json:"endsAt"`
		LocationOrLink *string    `json:"locationOrLink"`
		TeacherID      *string    `json:"teacherId"`
		Status         *string    `json:"status"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Status != nil && !validSessionStatus(*in.Status) {
		return httpx.BadRequest("invalid session status")
	}
	explicitTeacherID, err := parseOptionalUUID(in.TeacherID, "teacherId")
	if err != nil {
		return err
	}
	if in.TeacherID != nil && explicitTeacherID == nil {
		return httpx.BadRequest("teacherId cannot be empty")
	}

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	var (
		classID        string
		className      string
		classTeacherID *string
		teacherID      string
		title          string
		startsAt       time.Time
		endsAt         time.Time
		loc            string
		status         string
	)
	err = tx.QueryRow(r.Context(), `
		select cs.class_id, cc.name, cc.teacher_id, cs.teacher_id, cs.title, cs.starts_at, cs.ends_at, cs.location_or_link, cs.status
		from app.class_sessions cs
		join app.course_classes cc on cc.id = cs.class_id and cc.deleted_at is null
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		where cs.id = $1
		for update of cs`, sessionID).
		Scan(&classID, &className, &classTeacherID, &teacherID, &title, &startsAt, &endsAt, &loc, &status)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := ensureClassOperatorAccess(r.Context(), tx, p.AccountID, classTeacherID); err != nil {
		return err
	}
	beforeStatus := status

	if in.Title != nil {
		t := clipText(*in.Title, 200)
		if t == "" {
			t = className
		}
		title = t
	}
	if in.StartsAt != nil {
		if in.StartsAt.IsZero() {
			return httpx.BadRequest("startsAt must be a valid timestamp")
		}
		startsAt = in.StartsAt.UTC()
	}
	if in.EndsAt != nil {
		if in.EndsAt.IsZero() {
			return httpx.BadRequest("endsAt must be a valid timestamp")
		}
		endsAt = in.EndsAt.UTC()
	}
	if !endsAt.After(startsAt) {
		return httpx.BadRequest("endsAt must be after startsAt")
	}
	if in.LocationOrLink != nil {
		loc = clipText(*in.LocationOrLink, 500)
	}
	if explicitTeacherID != nil {
		if err := m.verifyExplicitTeacher(r.Context(), tx, *explicitTeacherID); err != nil {
			return err
		}
		teacherID = *explicitTeacherID
	}
	if in.Status != nil {
		status = *in.Status
	}

	if _, err := tx.Exec(r.Context(), `
		update app.class_sessions
		set teacher_id = $2, title = $3, starts_at = $4, ends_at = $5, location_or_link = $6, status = $7
		where id = $1`, sessionID, teacherID, title, startsAt, endsAt, loc, status); err != nil {
		return err
	}
	out, err := m.querySessionByID(r.Context(), tx, sessionID)
	if err != nil {
		return err
	}
	if err := audit.Log(r.Context(), tx, p.AccountID, "training.session.update", "training:session:"+sessionID, map[string]any{
		"classId":      classID,
		"beforeStatus": beforeStatus,
		"status":       out.Status,
		"startsAt":     out.StartsAt,
		"endsAt":       out.EndsAt,
	}); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return httpx.OK(w, out)
}

func (m *Module) adminDeleteSession(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	sessionID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	var (
		classID        string
		classTeacherID *string
		title          string
		startsAt       time.Time
	)
	err = tx.QueryRow(r.Context(), `
		select cs.class_id, cc.teacher_id, cs.title, cs.starts_at
		from app.class_sessions cs
		join app.course_classes cc on cc.id = cs.class_id and cc.deleted_at is null
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		where cs.id = $1
		for update of cs`, sessionID).Scan(&classID, &classTeacherID, &title, &startsAt)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := ensureClassOperatorAccess(r.Context(), tx, p.AccountID, classTeacherID); err != nil {
		return err
	}

	var attCount int
	if err := tx.QueryRow(r.Context(), `
		select count(*) from app.attendance_records where session_id = $1`, sessionID).Scan(&attCount); err != nil {
		return err
	}
	if attCount > 0 {
		return httpx.NewError(http.StatusConflict, "session_has_attendance", "sessions with attendance records cannot be deleted; mark as cancelled instead")
	}

	if _, err := tx.Exec(r.Context(), `delete from app.class_sessions where id = $1`, sessionID); err != nil {
		if isPGCode(err, "23503") {
			return httpx.NewError(http.StatusConflict, "session_has_attendance", "sessions with attendance records cannot be deleted; mark as cancelled instead")
		}
		return err
	}
	if err := audit.Log(r.Context(), tx, p.AccountID, "training.session.delete", "training:session:"+sessionID, map[string]any{
		"classId":  classID,
		"title":    title,
		"startsAt": startsAt,
	}); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusNoContent, nil)
}

func (m *Module) querySessionAttendance(ctx context.Context, sessionID string) (SessionAttendance, error) {
	var (
		classID  string
		startsAt time.Time
	)
	err := m.d.DB.QueryRow(ctx, `
		select cs.class_id, cs.starts_at
		from app.class_sessions cs
		join app.course_classes cc on cc.id = cs.class_id and cc.deleted_at is null
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		where cs.id = $1`, sessionID).Scan(&classID, &startsAt)
	if err != nil {
		return SessionAttendance{}, err
	}

	rows, err := m.d.DB.Query(ctx, `
		with rates as (
			select ar.student_id,
			       count(*) filter (where ar.status in ('present', 'late'))::double precision / nullif(count(*), 0) as rate
			from app.attendance_records ar
			join app.class_sessions cs on cs.id = ar.session_id and cs.status <> 'cancelled'
			where cs.class_id = $1
			group by ar.student_id
		)
		select s.account_id,
		       trim(s.first_name || ' ' || s.last_name) as full_name,
		       ar.status,
		       nullif(ar.note, ''),
		       r.rate
		from app.enrollments e
		join app.students s on s.account_id = e.student_id
		left join app.attendance_records ar on ar.session_id = $2 and ar.student_id = s.account_id
		left join rates r on r.student_id = s.account_id
		where e.class_id = $1
		  and (e.status = 'active' or ar.id is not null)
		order by full_name asc`, classID, sessionID)
	if err != nil {
		return SessionAttendance{}, err
	}
	defer rows.Close()

	items := []AttendanceDayItem{}
	for rows.Next() {
		var it AttendanceDayItem
		if err := rows.Scan(&it.AccountID, &it.FullName, &it.Mark, &it.Reason, &it.Rate); err != nil {
			return SessionAttendance{}, err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return SessionAttendance{}, err
	}
	return SessionAttendance{
		SessionID: sessionID,
		ClassID:   classID,
		Date:      startsAt.In(ulatZone).Format("2006-01-02"),
		Items:     items,
	}, nil
}

func (m *Module) adminGetSessionAttendance(w http.ResponseWriter, r *http.Request) error {
	sessionID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	out, err := m.querySessionAttendance(r.Context(), sessionID)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}

// adminGetClassAttendanceMatrix returns the last 12 non-cancelled sessions (chronological)
// against enrolled students, with per-cell marks and trailing consecutive absence counts.
func (m *Module) adminGetClassAttendanceMatrix(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	classID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	var classTeacherID *string
	err = m.d.DB.QueryRow(r.Context(), `
		select cc.teacher_id
		from app.course_classes cc
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		where cc.id = $1 and cc.deleted_at is null`, classID).Scan(&classTeacherID)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}

	nowUlat := time.Now().In(ulatZone)
	endOfToday := time.Date(nowUlat.Year(), nowUlat.Month(), nowUlat.Day()+1, 0, 0, 0, 0, ulatZone).UTC()

	// Prefer the most recent 12 sessions up through today (or with recorded attendance),
	// then backfill any remaining slots with the earliest upcoming sessions.
	sRows, err := m.d.DB.Query(r.Context(), `
		select cs.id, cs.title, cs.starts_at, cs.status,
		       coalesce((ct.account_id = $3::uuid and ct.deleted_at is null) or (t.account_id = $3::uuid and t.deleted_at is null), false) as owns_session
		from app.class_sessions cs
		join app.course_classes cc on cc.id = cs.class_id and cc.deleted_at is null
		join app.teachers t on t.id = cs.teacher_id
		left join app.teachers ct on ct.id = cc.teacher_id and ct.deleted_at is null
		where cs.class_id = $1
		  and cs.status <> 'cancelled'
		  and (cs.starts_at < $2 or exists (select 1 from app.attendance_records ar where ar.session_id = cs.id))
		order by cs.starts_at desc, cs.id desc
		limit 12`, classID, endOfToday, p.AccountID)
	if err != nil {
		return err
	}
	defer sRows.Close()

	sessions := []AttendanceMatrixSession{}
	for sRows.Next() {
		var s AttendanceMatrixSession
		var ownsSession bool
		if err := sRows.Scan(&s.ID, &s.Title, &s.StartsAt, &s.Status, &ownsSession); err != nil {
			return err
		}
		s.CanOperate = callerCanOperateClass(r.Context(), p, classTeacherID, ownsSession)
		sessions = append(sessions, s)
	}
	if err := sRows.Err(); err != nil {
		return err
	}
	sRows.Close()

	if remaining := 12 - len(sessions); remaining > 0 {
		uRows, err := m.d.DB.Query(r.Context(), `
			select cs.id, cs.title, cs.starts_at, cs.status,
			       coalesce((ct.account_id = $4::uuid and ct.deleted_at is null) or (t.account_id = $4::uuid and t.deleted_at is null), false) as owns_session
			from app.class_sessions cs
			join app.course_classes cc on cc.id = cs.class_id and cc.deleted_at is null
			join app.teachers t on t.id = cs.teacher_id
			left join app.teachers ct on ct.id = cc.teacher_id and ct.deleted_at is null
			where cs.class_id = $1
			  and cs.status <> 'cancelled'
			  and cs.starts_at >= $2
			  and not exists (select 1 from app.attendance_records ar where ar.session_id = cs.id)
			order by cs.starts_at asc, cs.id asc
			limit $3`, classID, endOfToday, remaining, p.AccountID)
		if err != nil {
			return err
		}
		defer uRows.Close()
		for uRows.Next() {
			var s AttendanceMatrixSession
			var ownsSession bool
			if err := uRows.Scan(&s.ID, &s.Title, &s.StartsAt, &s.Status, &ownsSession); err != nil {
				return err
			}
			s.CanOperate = callerCanOperateClass(r.Context(), p, classTeacherID, ownsSession)
			sessions = append(sessions, s)
		}
		if err := uRows.Err(); err != nil {
			return err
		}
	}
	sort.Slice(sessions, func(i, j int) bool {
		if !sessions[i].StartsAt.Equal(sessions[j].StartsAt) {
			return sessions[i].StartsAt.Before(sessions[j].StartsAt)
		}
		return sessions[i].ID < sessions[j].ID
	})

	stuRows, err := m.d.DB.Query(r.Context(), `
		select s.account_id,
		       trim(s.first_name || ' ' || s.last_name) as full_name,
		       e.status,
		       `+enrollmentAttendanceRateSQL+` as rate
		from app.enrollments e
		join app.students s on s.account_id = e.student_id and s.deleted_at is null
		where e.class_id = $1 and e.status in ('active', 'paused', 'completed', 'failed')
		order by full_name asc, s.account_id asc`, classID)
	if err != nil {
		return err
	}
	defer stuRows.Close()

	students := []AttendanceMatrixStudent{}
	byID := make(map[string]int)
	for stuRows.Next() {
		var st AttendanceMatrixStudent
		if err := stuRows.Scan(&st.AccountID, &st.FullName, &st.Status, &st.Rate); err != nil {
			return err
		}
		st.Marks = map[string]string{}
		byID[st.AccountID] = len(students)
		students = append(students, st)
	}
	if err := stuRows.Err(); err != nil {
		return err
	}

	if len(sessions) > 0 && len(students) > 0 {
		sessionIDs := make([]string, len(sessions))
		for i, s := range sessions {
			sessionIDs[i] = s.ID
		}
		mRows, err := m.d.DB.Query(r.Context(), `
			select session_id, student_id, status
			from app.attendance_records
			where session_id = any($1::uuid[])`, sessionIDs)
		if err != nil {
			return err
		}
		defer mRows.Close()
		for mRows.Next() {
			var sid, stid, status string
			if err := mRows.Scan(&sid, &stid, &status); err != nil {
				return err
			}
			if idx, ok := byID[stid]; ok {
				students[idx].Marks[sid] = status
			}
		}
		if err := mRows.Err(); err != nil {
			return err
		}
		for i := range students {
			streak := 0
			for j := len(sessions) - 1; j >= 0; j-- {
				mark, ok := students[i].Marks[sessions[j].ID]
				if !ok {
					continue
				}
				if mark == "absent" {
					streak++
				} else {
					break
				}
			}
			students[i].ConsecutiveAbsences = streak
		}
	}

	return httpx.OK(w, ClassAttendanceMatrix{
		ClassID:  classID,
		Sessions: sessions,
		Students: students,
	})
}

type optionalReason struct {
	Set   bool
	Value *string
}

func (o *optionalReason) UnmarshalJSON(data []byte) error {
	o.Set = true
	if strings.TrimSpace(string(data)) == "null" {
		o.Value = nil
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	o.Value = &s
	return nil
}

func (m *Module) adminPutSessionAttendance(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	sessionID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Marks []struct {
			AccountID string         `json:"accountId"`
			Mark      *string        `json:"mark"`
			Reason    optionalReason `json:"reason"`
		} `json:"marks"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if len(in.Marks) > 200 {
		return httpx.BadRequest("at most 200 attendance marks per request")
	}
	seenIDs := make(map[string]bool, len(in.Marks))
	for i := range in.Marks {
		id, err := uuid.Parse(strings.TrimSpace(in.Marks[i].AccountID))
		if err != nil {
			return httpx.BadRequest("invalid accountId in marks")
		}
		canon := id.String()
		if seenIDs[canon] {
			return httpx.BadRequest("duplicate accountId in marks")
		}
		seenIDs[canon] = true
		in.Marks[i].AccountID = canon
		if in.Marks[i].Mark != nil && !validAttendanceStatus(*in.Marks[i].Mark) {
			return httpx.BadRequest("mark must be present, absent, late, excused, or null")
		}
	}

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	var (
		classID          string
		classTeacherID   *string
		sessionTeacherID *string
		startsAt         time.Time
		status           string
	)
	err = tx.QueryRow(r.Context(), `
		select cs.class_id, cc.teacher_id, cs.teacher_id, cs.starts_at, cs.status
		from app.class_sessions cs
		join app.course_classes cc on cc.id = cs.class_id and cc.deleted_at is null
		join app.courses c on c.id = cc.course_id and c.deleted_at is null
		where cs.id = $1
		for update of cs`, sessionID).Scan(&classID, &classTeacherID, &sessionTeacherID, &startsAt, &status)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := ensureSessionOperatorAccess(r.Context(), tx, p.AccountID, classTeacherID, sessionTeacherID); err != nil {
		return err
	}
	if status == "cancelled" {
		return httpx.NewError(http.StatusConflict, "session_cancelled", "cannot record attendance for a cancelled session")
	}

	if len(in.Marks) > 0 {
		rosterRows, err := tx.Query(r.Context(), `
			select student_id from app.enrollments
			where class_id = $1 and status in ('active', 'completed', 'failed', 'paused')`, classID)
		if err != nil {
			return err
		}
		enrolledSet := make(map[string]bool)
		for rosterRows.Next() {
			var sid string
			if err := rosterRows.Scan(&sid); err != nil {
				rosterRows.Close()
				return err
			}
			enrolledSet[sid] = true
		}
		rosterRows.Close()
		if err := rosterRows.Err(); err != nil {
			return err
		}

		var (
			reasonIDs, reasonStatuses, reasonNotes []string
			keepIDs, keepStatuses                  []string
			deleteIDs                              []string
			auditMarks                             []map[string]string
		)
		for _, mk := range in.Marks {
			if mk.Mark == nil {
				deleteIDs = append(deleteIDs, mk.AccountID)
				auditMarks = append(auditMarks, map[string]string{"accountId": mk.AccountID, "mark": "cleared"})
				continue
			}
			if !enrolledSet[mk.AccountID] {
				return httpx.BadRequest("student " + mk.AccountID + " is not enrolled in this class")
			}
			mark := *mk.Mark
			if mk.Reason.Set {
				note := ""
				if mk.Reason.Value != nil && mark != "present" {
					note = clipText(*mk.Reason.Value, 500)
				}
				reasonIDs = append(reasonIDs, mk.AccountID)
				reasonStatuses = append(reasonStatuses, mark)
				reasonNotes = append(reasonNotes, note)
			} else {
				keepIDs = append(keepIDs, mk.AccountID)
				keepStatuses = append(keepStatuses, mark)
			}
			auditMarks = append(auditMarks, map[string]string{"accountId": mk.AccountID, "mark": mark})
		}
		if len(reasonIDs) > 0 {
			if _, err := tx.Exec(r.Context(), `
				insert into app.attendance_records (session_id, student_id, status, note, recorded_by)
				select $1, u.sid, u.st, u.nt, $5
				from unnest($2::uuid[], $3::text[], $4::text[]) as u(sid, st, nt)
				on conflict (session_id, student_id) do update
				  set status = excluded.status,
				      note = excluded.note,
				      recorded_by = excluded.recorded_by,
				      updated_at = now()`,
				sessionID, reasonIDs, reasonStatuses, reasonNotes, p.AccountID); err != nil {
				return err
			}
		}
		if len(keepIDs) > 0 {
			if _, err := tx.Exec(r.Context(), `
				insert into app.attendance_records (session_id, student_id, status, note, recorded_by)
				select $1, u.sid, u.st, '', $4
				from unnest($2::uuid[], $3::text[]) as u(sid, st)
				on conflict (session_id, student_id) do update
				  set status = excluded.status,
				      recorded_by = excluded.recorded_by,
				      updated_at = now()`,
				sessionID, keepIDs, keepStatuses, p.AccountID); err != nil {
				return err
			}
		}
		if len(deleteIDs) > 0 {
			if _, err := tx.Exec(r.Context(), `
				delete from app.attendance_records
				where session_id = $1 and student_id = any($2::uuid[])`,
				sessionID, deleteIDs); err != nil {
				return err
			}
		}
		if err := audit.Log(r.Context(), tx, p.AccountID, "training.attendance.save", "training:attendance:"+sessionID, map[string]any{
			"classId":   classID,
			"date":      startsAt.In(ulatZone).Format("2006-01-02"),
			"sessionId": sessionID,
			"count":     len(auditMarks),
			"marks":     auditMarks,
		}); err != nil {
			return err
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	out, err := m.querySessionAttendance(r.Context(), sessionID)
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}
