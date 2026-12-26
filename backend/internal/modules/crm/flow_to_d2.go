package crm

// "Их сургууль руу шилжих": a D4 student in Korea goes on to a degree after any term, when they decide (Cyberio, row 51). It
// makes the deal in ҮНДСЭН АНГИ (kr) at 1.2. ЭДҮЛАЙН ХЭЛНИЙ БЭЛТГЭЛИЙН ОЮУТНУУД that Bitrix24's robot 539 made for
// everyone who reached term 2, so the D2 Korea team takes over. The D4 card stays where it is.

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

const (
	degreeDealOwner  = 47 // Bitrix24 user 47 gets every such deal
	degreeDealSource = "UF_CRM_1792221807"
	extraToD2        = "toD2"
)

// degreeDealFields: the deal robot 539 made, value for value.
func (m *Module) degreeDealFields(ctx context.Context, p *Portal, it item, student string) map[string]any {
	print := func(code string) string { return m.printableIn(ctx, p, spD4, code, it[code]) }
	return map[string]any{
		"title": student + " - Эдүлайн оюутан", "assignedById": degreeDealOwner, "categoryId": krCat(), "stageId": krDealStage("LANG_SCHOOL"),
		"comments":          "Оюутны одоогийн статус : " + print(f1042StudentStatus) + "\n\nХэлний бэлтгэлийн түвшин : " + print("UF_CRM_9_1790892350930"),
		"contactIds":        []int64{num(it["contactId"])},
		"companyId":         it["companyId"],
		degreeDealSource:    it[f1042School],    // Эдүлайн - Хэлний бэлтгэлийн сургууль
		"UF_CRM_1779886499": 101,                // Мэдээллийн эх сурвалж: Зуучлал зөвлөх (D2, D4)
		"UF_CRM_1782214266": 791,                // Хаанаас бүртгүүлж байгаагаа сонгох: Солонгос-оос
		"UF_CRM_1785635263": 1503,               // Бүртгүүлж байсан эсэх: Бүртгэлтэй
		"UF_CRM_1785635679": print(f1042School), // Сурч буй сургуулийн нэр (text)
		"UF_CRM_1785138229": 1037,               // Хаанаас бүртгүүлж байгаа вэ?: Солонгос-оос
		"UF_CRM_1779951164": 1833,               // Анх ирэхдээ зуучлуулсан компани: Эдүлайн
	}
}

// degreeDeal is the student's open or won D2 Korea deal, 0 when there is none: robot 539 made one for many already.
func (m *Module) degreeDeal(ctx context.Context, contact int64) (int64, error) {
	if contact == 0 {
		return 0, nil
	}
	deals, err := m.listItems(ctx, 2, map[string]any{"contactId": contact, "categoryId": krCat()}, []string{"id", "stageId", "categoryId"}, map[string]string{"id": "DESC"}, 20)
	if err != nil {
		return 0, bitrixUnavailable(err)
	}
	for _, d := range deals {
		if str(d["stageId"]) != krDealStage("FAILED") {
			return num(d["id"]), nil
		}
	}
	return 0, nil
}

// POST /admin/v1/crm/flow/d4/{id}/to-d2: make the degree deal. A student who has one already gets that one's id.
func (m *Module) toD2(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	it, ref, err := m.ownItem(ctx, spD4, id)
	if err != nil {
		return err
	}
	if !CanEdit(personaFrom(ctx), ref) {
		return errCantEdit
	}
	contact := num(it["contactId"])
	if ref.CategoryID != d4KoreaCategory || contact == 0 {
		return httpx.NewError(http.StatusBadRequest, "bad_stage", "Солонгост сурч байгаа сурагчийг л их сургууль руу шилжүүлнэ.")
	}
	if !m.d.Bitrix.WriteEnabled() {
		return errWritesOff
	}
	unlock, err := m.lockDeal(ctx, "to-d2", contact)
	if err != nil {
		return err
	}
	defer unlock()
	if ex, err := m.readExtras(ctx, spD4, id); err != nil {
		return err
	} else if deal := num(ex[extraToD2]["dealId"]); deal != 0 {
		// One that was closed since is not given back: the student decided again, and gets a new deal below.
		made, _, err := m.ownItem(ctx, 2, deal)
		if err != nil && !errors.Is(err, httpx.ErrNotFound) {
			return err
		}
		if err == nil && str(made["stageId"]) != krDealStage("FAILED") {
			return httpx.OK(w, map[string]any{"ok": true, "dealId": deal, "existing": true})
		}
	}
	deal, err := m.degreeDeal(ctx, contact)
	if err != nil {
		return err
	}
	existing := deal != 0
	if !existing {
		names, err := m.contactNames(ctx, []int64{contact})
		if err != nil {
			return err
		}
		student := names[contact]
		if student == "" {
			student = strings.TrimSpace(str(it["title"]))
		}
		portal := m.portalNow(ctx, false).Portal
		fields := m.degreeDealFields(ctx, portal, it, student)
		for code, v := range fields {
			if (strings.HasPrefix(code, "UF_") && portal.Fields["2"][code] == nil) || bxEmpty(v) {
				delete(fields, code)
			}
		}
		token, via := m.via(ctx, actualFrom(ctx))
		var out struct {
			Item item `json:"item"`
		}
		if err := m.copy.CallAs(ctx, token, "crm.item.add", map[string]any{"entityTypeId": 2, "fields": fields, "useOriginalUfNames": "Y"}, &out); err != nil {
			return bitrixErr(err)
		}
		deal = num(out.Item["id"])
		m.logAction(ctx, "to.d2", spD4, id, LogData{Title: str(it["title"]), Via: via, Changes: []Change{{Code: "DEAL", Label: "Их сургууль руу шилжих", After: deal}}})
		m.Bump(2)
	}
	if err := m.putExtra(ctx, spD4, id, extraToD2, map[string]any{"dealId": deal, "at": today()}); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"ok": true, "dealId": deal, "existing": existing})
}
