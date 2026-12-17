package documents

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
)

// What the universities the student chose ask for, from the requirement lists staff keep (app.school_requirements,
// crm/requirements.go). Shown from the moment a university is chosen (declined ones left out), until Bitrix24's
// own checklists take over after the contract.
//
// The box groups them by where and when they are gathered, not by university: the same document has the same
// code in every university's list (the lists come from one workbook), so it is one line, uploaded once, with the
// universities that ask for it. Line ids are "school:<code>".

// schoolSection is one part of the lists as the student sees it.
type schoolSection struct {
	key, title, hint string
	optional, later  bool
}

// schoolSections: in order, by where the student applies from. Applying from Mongolia, the papers are gathered
// there; from Korea, there. After the interview or admission come later for both.
var schoolSections = map[string][]schoolSection{
	"mn": {
		{key: "mn", title: "Монголоос бүрдүүлэх", hint: "Сонгосон сургуулиудын өргөдөлд"},
		{key: "mn_plus", title: "Тусгай тохиолдолд", hint: "Танд хамаарах бол", optional: true},
		{key: "kr_after_interview", title: "Ярилцлагын дараа", hint: "Ярилцлагад тэнцсэний дараа", later: true},
		{key: "kr_after_admission", title: "Тэнцсэний дараа", hint: "Элсэлтэд тэнцсэний дараа", later: true},
	},
	"kr": {
		{key: "kr", title: "Солонгост бүрдүүлэх", hint: "Сонгосон сургуулиудын өргөдөлд"},
		{key: "kr_extra", title: "Нэмэлт материал", hint: "Сургуулиас хамаарна"},
		{key: "kr_after_interview", title: "Ярилцлагын дараа", hint: "Ярилцлагад тэнцсэний дараа", later: true},
		{key: "kr_after_admission", title: "Тэнцсэний дараа", hint: "Элсэлтэд тэнцсэний дараа", later: true},
	},
}

// schoolGroups reads the lists of the universities the student chose (not declined) for their degree, one group
// per section that has documents. degree is the student's (ba, ma, phd); a choice made from a graduate page
// reads the master's list, from any other page the bachelor's.
func (m *Module) schoolGroups(ctx context.Context, studentID, applyFrom, degree string) ([]Group, error) {
	sections := schoolSections[applyFrom]
	if sections == nil {
		sections = schoolSections["mn"]
	}
	rows, err := m.d.DB.Query(ctx, `
		select s.name, r.section, r.code, r.title, r.conditional, r.parts
		from app.student_school_choices c
		join app.schools s on s.id = c.school_id
		left join app.school_pages p on p.id = c.page_id
		join app.school_requirements r on r.school_id = c.school_id and r.kind = 'document' and r.degree =
		  case when p.level = 'grad' then 'ma' when p.level is not null then 'ba'
		       when $2 in ('ma', 'phd') then 'ma' else 'ba' end
		where c.student_id = $1 and c.status <> 'declined'
		order by c.rank, r.position`, studentID, degree)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type line struct {
		req   Requirement
		order int
	}
	bySection := map[string][]*line{}
	byCode := map[string]*line{}
	n := 0
	for rows.Next() {
		var school, section, code, title string
		var conditional bool
		var partsJSON []byte
		if err := rows.Scan(&school, &section, &code, &title, &conditional, &partsJSON); err != nil {
			return nil, err
		}
		if l := byCode[code]; l != nil {
			if !slices.Contains(l.req.NeededFor, school) {
				l.req.NeededFor = append(l.req.NeededFor, school)
			}
			continue
		}
		label, detail, _ := strings.Cut(strings.TrimSpace(title), "\n")
		if parts := partTitles(partsJSON); len(parts) > 0 {
			detail = strings.TrimSpace(strings.Join(append([]string{detail}, parts...), "\n"))
		}
		n++
		l := &line{order: n, req: Requirement{ID: "school:" + code, Label: strings.TrimSpace(label), Section: section,
			Detail: strings.TrimSpace(detail), NeededFor: []string{school}, Optional: conditional}}
		byCode[code] = l
		bySection[section] = append(bySection[section], l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []Group
	for _, sec := range sections {
		lines := bySection[sec.key]
		if len(lines) == 0 {
			continue
		}
		g := Group{ID: "school:" + sec.key, Title: sec.title, Hint: sec.hint, Later: sec.later}
		for _, l := range lines {
			l.req.Optional = l.req.Optional || sec.optional
			g.Lines = append(g.Lines, l.req)
		}
		out = append(out, g)
	}
	return out, nil
}

// partTitles: the parts of a document that has several ("Аавын", "Ээжийн"…), as stored in r.parts.
func partTitles(raw []byte) []string {
	var parts []struct {
		Title string `json:"title"`
	}
	if json.Unmarshal(raw, &parts) != nil {
		return nil
	}
	var out []string
	for _, p := range parts {
		if t := strings.TrimSpace(p.Title); t != "" {
			out = append(out, t)
		}
	}
	return out
}
