package crm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Bitrix24's four Workflow Designer templates that start when a record changes, not when it enters a stage
// (docs/bitrix-architecture, "Workflow Designer templates"): the mediation invoice (713), the interview (715), the
// Korean number (723) and the D4 placement test and dormitory invoice (725). The engine (bizproc.go) runs them with
// the same actions, log and kind of switch as the stage robots: each is off until an admin switches it on in
// Settings → Automation, and is switched off on the portal the same day.
//
// A run belongs to one round of a record: the interview's date, the invoice. Its entry id is worked out from the
// record and the round, so a round never runs twice, however many sweeps see it. Bitrix24's own "sent" flags are read
// and written too, so what its workflow has already done isn't done again here.

// changeFlow is one of these workflows.
type changeFlow struct {
	Key          string // its switch in app.crm_rule_pipelines
	Name         string
	EntityTypeID int
	Template     int
	Parts        []changePart
}

// changePart is one thing a workflow watches for.
type changePart struct {
	Key   string
	Field string // the field that starts it; records without it are not read
	// Round names what is run now ("" = nothing): a new value is a new round.
	Round func(x *robot) string
	// Fresh: Bitrix24's workflow has not done this round, so it may start.
	Fresh func(x *robot) bool
	Run   func(*robot) error
}

const (
	stageInterview    = "DT1046_25:CLIENT"
	stageMediationFee = "DT1046_31:PREPARATION"
	fFeeKind          = "UF_CRM_11_1792015589588" // Зуучлалын төлбөрийн төрөл
	fFeeSent          = "UF_CRM_11_MEDIATION_INV_SENT"
	feeKindNothing    = 2589 // Урамшуулалтай - 0₮
	fInterviewAt      = "UF_CRM_11_INTERVIEW_AT"
	fInterviewNoted   = "UF_CRM_11_INTERVIEW_REMIND"
	fKRNumItem        = "UF_CRM_11_KR_NUM_ITEM"
	stageKRNumNew     = "DT1046_37:NEW"
	fLevelTestAt      = "UF_CRM_9_LEVEL_TEST_AT"
	fLevelTestNoted   = "UF_CRM_9_LEVEL_TEST_NOTIFIED"
	fDormInvoice      = "UF_CRM_9_DORM_INVOICE"
	fDormInvoiceSent  = "UF_CRM_9_DORM_INV_SENT"
	fDormDeadline     = "UF_CRM_9_DORM_DEADLINE"
	fDormReceipt      = "UF_CRM_9_DORM_RECEIPT"
)

func once(*robot) string { return "1" }

func unset(code string) func(*robot) bool {
	return func(x *robot) bool { return x.Empty(code) }
}

// dateRound: the round is the date in a field, while it is still ahead.
func dateRound(code string) func(*robot) string {
	return func(x *robot) string {
		t, ok := bpTime(x.Value(code))
		if !ok {
			return ""
		}
		return t.UTC().Format(time.RFC3339)
	}
}

func ahead(x *robot, code string) bool {
	t, ok := bpTime(x.Value(code))
	return ok && t.After(x.r.now)
}

var changeFlows = []changeFlow{
	{Key: "1046-wf713", Name: "Үндсэн анги mn: зуучлалын төлбөрийн нэхэмжлэл", EntityTypeID: spD2MN, Template: 713, Parts: []changePart{{
		Key: "fee", Field: fFeeKind,
		Round: func(x *robot) string {
			if x.Text("STAGE_ID") != stageMediationFee {
				return ""
			}
			return "1"
		},
		Fresh: func(x *robot) bool { return x.Text(fFeeSent) != "Y" },
		Run: func(x *robot) error {
			if !x.Is(fFeeKind, feeKindNothing) { // nothing to pay: no invoice
				if err := x.Email("fee-email", "1046-713-0"); err != nil {
					return err
				}
			}
			return x.Set("fee-sent", map[string]any{fFeeSent: "Y"})
		},
	}}},
	{Key: "1046-wf715", Name: "Үндсэн анги mn: ярилцлагын сануулга", EntityTypeID: spD2MN, Template: 715, Parts: []changePart{{
		Key: "interview", Field: fInterviewAt,
		Round: dateRound(fInterviewAt),
		Fresh: func(x *robot) bool {
			if !ahead(x, fInterviewAt) {
				return false
			}
			if x.Empty(fInterviewNoted) {
				return true
			}
			// Noted for another date: the interview was moved. A note we can't read as a date is Bitrix24's.
			was, ok := bpTime(x.Value(fInterviewNoted))
			at, _ := bpTime(x.Value(fInterviewAt))
			return ok && !was.Equal(at)
		},
		Run: func(x *robot) error {
			if err := x.Set("interview-noted", map[string]any{fInterviewNoted: "{=Document:" + fInterviewAt + "}"}); err != nil {
				return err
			}
			if ok, err := x.WaitUntil("day-before", `=dateadd({=Document:`+fInterviewAt+`},"-1d")`); err != nil || !ok {
				return err
			}
			if x.Text("STAGE_ID") == stageInterview {
				if err := x.Email("interview-email", "1046-715-0"); err != nil {
					return err
				}
			}
			if ok, err := x.WaitUntil("day-after", `=dateadd({=Document:`+fInterviewAt+`},"1d")`); err != nil || !ok {
				return err
			}
			if x.Text("STAGE_ID") != stageInterview {
				return nil
			}
			return x.Todo("ask-result", "Ярилцлага өчигдөр болсон: {=Document:TITLE}\nОюутнаас ярилцлага хэрхэн болсныг асууж, "+
				"сургуулийн хариуг карт дээр тэмдэглэнэ үү.\n\n{=Document:URL}", 1)
		},
	}}},
	{Key: "1046-wf723", Name: "Үндсэн анги mn: Солонгос дугаар", EntityTypeID: spD2MN, Template: 723, Parts: []changePart{{
		Key: "kr-number", Field: ktWantField,
		Round: func(x *robot) string {
			if v := x.Text(ktWantField); (v != "Y" && v != "1" && v != "true") || num(x.Value("CATEGORY_ID")) == ktD2KTCategory {
				return ""
			}
			return "1"
		},
		Fresh: unset(fKRNumItem),
		Run: func(x *robot) error {
			if err := x.Set("kr-number-noted", map[string]any{fKRNumItem: "Y"}); err != nil {
				return err
			}
			return x.Copy("kr-number-item", "{=Document:TITLE}", ktD2KTCategory, stageKRNumNew, nil)
		},
	}}},
	{Key: "1042-wf725", Name: "Хэлний бэлтгэл D4: шалгалтын өдөр, дотуур байрны нэхэмжлэл", EntityTypeID: spD4, Template: 725, Parts: []changePart{{
		Key: "level-test", Field: fLevelTestAt,
		Round: once, // as Bitrix24: told once, also when the date is changed later
		Fresh: func(x *robot) bool { return x.Empty(fLevelTestNoted) && ahead(x, fLevelTestAt) },
		Run: func(x *robot) error {
			if err := x.Set("level-test-noted", map[string]any{fLevelTestNoted: "{=Document:" + fLevelTestAt + "}"}); err != nil {
				return err
			}
			return x.Email("level-test-email", "1042-725-0")
		},
	}, {
		Key: "dorm", Field: fDormInvoice,
		Round: once,
		Fresh: unset(fDormInvoiceSent),
		Run: func(x *robot) error {
			if err := x.Set("dorm-invoice-sent", map[string]any{fDormInvoiceSent: "Y"}); err != nil {
				return err
			}
			return x.Email("dorm-invoice-email", "1042-725-1")
		},
	}, {
		// Its own part (in Bitrix24 it is the end of the one above): the deadline is often typed after the invoice.
		Key: "dorm-deadline", Field: fDormDeadline,
		Round: dateRound(fDormDeadline),
		Fresh: func(x *robot) bool {
			t, ok := bpTime(x.Value(fDormDeadline))
			return ok && t.AddDate(0, 0, 1).After(x.r.now) && !x.Empty(fDormInvoiceSent) && x.Empty(fDormReceipt)
		},
		Run: func(x *robot) error {
			if ok, err := x.WaitUntil("day-after-deadline", `=dateadd({=Document:`+fDormDeadline+`},"1d")`); err != nil || !ok {
				return err
			}
			if !x.Empty(fDormReceipt) {
				return nil
			}
			return x.Todo("dorm-unpaid", "Дотуур байрны төлбөрийн хугацаа ({=Document:"+fDormDeadline+"_PRINTABLE}) өнгөрсөн, баримт ирээгүй: "+
				"{=Document:TITLE}\nСургууль: {=Document:UF_CRM_9_1787655637_PRINTABLE}\nОюутантай холбогдож төлсөн эсэхийг лавлана уу.\n\n{=Document:URL}", 1)
		},
	}}},
}

func changeFlowOf(key string) *changeFlow {
	for i := range changeFlows {
		if changeFlows[i].Key == key {
			return &changeFlows[i]
		}
	}
	return nil
}

// logPipeline: the switch a logged step belongs to.
func logPipeline(et, template int, stage string) string {
	for _, f := range changeFlows {
		if f.Template == template {
			return f.Key
		}
	}
	return pipelineKey(et, stage)
}

// changeEntryID: the entry of one round. A preview's is its own, so a round only previewed is not taken for done.
func changeEntryID(f changeFlow, part string, id int64, round string, preview bool) string {
	h := sha256.Sum256(fmt.Appendf(nil, "crm-change-%d-%s-%d-%s-%t", f.Template, part, id, round, preview))
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

// runChangeFlows runs the switched-on workflows on the records that hold what they watch for.
func (m *Module) runChangeFlows(ctx context.Context, switches map[string]pipelineSwitch, now time.Time) error {
	var errs []error
	for _, f := range changeFlows {
		s := switches[f.Key]
		if (s.Mode != "preview" && s.Mode != "on") || !m.copy.Holds(ctx, f.EntityTypeID) {
			continue
		}
		preview := s.Mode != "on" || m.d.Config.CRMRules != "all"
		for _, p := range f.Parts {
			if err := m.runChangePart(ctx, f, p, s.Since, preview, now); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

type changedRecord struct {
	id      int64
	changed time.Time
	item    item
}

func (m *Module) changedRecords(ctx context.Context, et int, field string) ([]changedRecord, error) {
	rows, err := m.d.DB.Query(ctx, `select r.id, r.updated_at, r.fields from app.crm_records r
		where r.entity_type_id = $1 and r.deleted_at is null
			and (coalesce(r.fields->>$2, '') not in ('', '0', 'N', '[]', 'false')
				or exists (select 1 from app.crm_files f where f.entity_type_id = r.entity_type_id and f.item_id = r.id and f.field = $2))
		order by r.id`, et, field)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (changedRecord, error) {
		var c changedRecord
		var raw []byte
		if err := row.Scan(&c.id, &c.changed, &raw); err != nil {
			return c, err
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		return c, dec.Decode(&c.item)
	})
}

func (m *Module) runChangePart(ctx context.Context, f changeFlow, p changePart, since time.Time, preview bool, now time.Time) error {
	records, err := m.changedRecords(ctx, f.EntityTypeID, p.Field)
	if err != nil {
		return err
	}
	// The rounds begun: when, and whether anything is left (an unfinished first run, a pause).
	type state struct {
		begun time.Time
		left  bool
	}
	begun := map[string]state{}
	rows, err := m.d.DB.Query(ctx, `select entry_id::text, min(at),
			bool_or(status = 'waiting') or not bool_or(status = 'entered')
		from app.crm_bizproc_steps where template_id = $1 group by entry_id`, f.Template)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id string
		var s state
		if err := rows.Scan(&id, &s.begun, &s.left); err != nil {
			rows.Close()
			return err
		}
		begun[id] = s
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var errs []error
	for _, c := range records {
		t := &bpTemplate{ID: f.Template, code: &codeStage{Template: f.Template, Run: p.Run}}
		e := ruleEntry{ET: f.EntityTypeID, ID: c.id, Item: c.item, Preview: preview, Anywhere: true, Entered: c.changed}
		x := &robot{r: &bpRun{m: m, ctx: ctx, e: e, t: t, now: now}}
		round := p.Round(x)
		if round == "" {
			continue
		}
		e.EntryID = changeEntryID(f, p.Key, c.id, round, preview)
		st, ok := begun[e.EntryID]
		switch {
		case ok && (!st.left || st.begun.Before(since)):
			continue // done, or begun under an earlier setting
		case !ok && (!enteredAfter(c.changed, since) || !p.Fresh(x)):
			continue // not touched since the switch, or Bitrix24's workflow has done it
		}
		if err := m.runTemplate(ctx, e, t, now); err != nil {
			slog.WarnContext(ctx, "crm: workflow not run", "template", f.Template, "et", e.ET, "id", e.ID, "err", err)
			errs = append(errs, fmt.Errorf("workflow %d, record %d: %w", f.Template, c.id, err))
		}
	}
	return errors.Join(errs...)
}

// changePipelines: the workflows as rows of Settings → Automation.
func changePipelines(find func(key string) automationPipeline) []automationPipeline {
	out := []automationPipeline{}
	for _, f := range changeFlows {
		ap := find(f.Key)
		ap.Pipeline, ap.Name, ap.EntityTypeID = f.Key, f.Name, f.EntityTypeID
		_, name, _ := strings.Cut(f.Name, ": ")
		ap.Stages = []automationStage{{TemplateID: f.Template, StageName: name, RunsHere: true, Stays: []string{}}}
		out = append(out, ap)
	}
	return out
}
