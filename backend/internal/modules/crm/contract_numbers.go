package crm

// The numbers of the contracts Bitrix24 made, kept here (app.contract_bitrix_numbers) so the table shows them beside
// the ones our app made. A contract from Bitrix24 has two, and the teams write down either: the one printed on it, the
// year and the deal's number (2026/12345), and the document's own running number (2026/1305), which is in its title.
// The first run copies every contract there is; later runs only the ones made since.

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

// KindContractNumbers copies the contract numbers Bitrix24 gave since the last run.
const KindContractNumbers = "crm.contract.numbers"

const contractNumbersEvery = 10 * time.Minute

// bitrixContractTemplates: the deal contracts' templates in Bitrix24 (contracts/bitrixdoc.go, and 63 the academy's).
// Another template counts when its document is called a contract: staff made some with older copies.
var bitrixContractTemplates = []string{"25", "53", "55", "61", "63"}

func (m *Module) registerContractNumbers(q *jobs.Queue) {
	if !m.d.Bitrix.Configured() {
		return
	}
	q.Handle(KindContractNumbers, func(ctx context.Context, _ json.RawMessage) error {
		// Never retried: the next run goes on from the last contract kept.
		if n, err := m.importContractNumbers(ctx); err != nil {
			slog.WarnContext(ctx, "crm: contract numbers", "kept", n, "err", err)
		} else if n > 0 {
			slog.InfoContext(ctx, "crm: contract numbers copied from Bitrix24", "count", n)
		}
		m.queueContractNumbers(context.WithoutCancel(ctx), q, time.Now().Add(contractNumbersEvery))
		return nil
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	m.queueContractNumbers(ctx, q, time.Now().Add(30*time.Second))
}

// queueContractNumbers books the next run unless one is waiting already.
func (m *Module) queueContractNumbers(ctx context.Context, q *jobs.Queue, at time.Time) {
	var waiting bool
	if err := m.d.DB.QueryRow(ctx, `select exists (select 1 from app.jobs where kind = $1 and done_at is null and failed_at is null and attempts = 0)`,
		KindContractNumbers).Scan(&waiting); err != nil || waiting {
		return
	}
	if err := q.EnqueueAt(ctx, KindContractNumbers, struct{}{}, at); err != nil {
		slog.WarnContext(ctx, "crm: contract numbers not queued", "err", err)
	}
}

// importContractNumbers reads the deals' documents from the last one kept on, a page at a time, and keeps each page
// before asking for the next, so a run cut short loses nothing. It returns how many contracts it kept.
func (m *Module) importContractNumbers(ctx context.Context) (int, error) {
	var last int64
	if err := m.d.DB.QueryRow(ctx, `select coalesce(max(id), 0) from app.contract_bitrix_numbers`).Scan(&last); err != nil {
		return 0, err
	}
	kept := 0
	defer func() {
		if kept > 0 {
			m.Bump(2)
		}
	}()
	for {
		// Named fields only: a document's "values" would bring the student's passport and register numbers along.
		res, err := m.d.Bitrix.CallFull(ctx, "crm.documentgenerator.document.list", map[string]any{
			"select": []string{"id", "title", "number", "templateId", "entityId", "createTime"},
			"filter": map[string]any{"entityTypeId": 2, ">id": last}, "order": map[string]string{"id": "ASC"},
		})
		if err != nil {
			return kept, err
		}
		docs := decodeItems(res.Result, "documents")
		next := last
		b := &pgx.Batch{}
		for _, d := range docs {
			id := num(d["id"])
			next = max(next, id)
			tpl, title := jsString(d["templateId"]), str(d["title"])
			if !slices.Contains(bitrixContractTemplates, tpl) && !strings.Contains(strings.ToLower(title), "гэрээ") {
				continue
			}
			made, err := time.Parse(time.RFC3339, str(d["createTime"]))
			if err != nil || num(d["entityId"]) == 0 {
				slog.WarnContext(ctx, "crm: contract number skipped", "document", id, "err", err)
				continue
			}
			b.Queue(`insert into app.contract_bitrix_numbers (id, deal_id, template_id, number, made_at) values ($1, $2, $3, $4, $5)
				on conflict (id) do update set number = excluded.number`, id, num(d["entityId"]), tpl, strings.TrimSpace(jsString(d["number"])), made)
		}
		if b.Len() > 0 {
			if err := m.d.DB.SendBatch(ctx, b).Close(); err != nil {
				return kept, err
			}
			kept += b.Len()
		}
		if next == last { // an empty page, or an answer that ignored the filter: nothing newer
			return kept, nil
		}
		last = next
	}
}

// contractCodesSQL: the newest contract of each deal, ours and Bitrix24's. A deal our app made has its own number here;
// Bitrix24 printed the one it gave the deal.
const contractCodesSQL = `select d.id, coalesce(a.code, ''), coalesce(a.made_at, '-infinity') >= coalesce(b.made_at, '-infinity'),
			coalesce(b.deal_id, 0), coalesce(b.number, ''), coalesce(to_char(b.made_at at time zone 'Asia/Ulaanbaatar', 'YYYY'), ''),
			coalesce(to_char(a.made_at at time zone 'Asia/Ulaanbaatar', 'YYYY'), '')
		from unnest($1::bigint[]) d(id)
		left join app.crm_ids i on i.entity_type_id = 2 and i.own_id = d.id
		left join lateral (select code, made_at from app.contract_app_documents
			where deal_id = d.id and code is not null order by id desc limit 1) a on true
		left join lateral (select deal_id, number, made_at from app.contract_bitrix_numbers
			where deal_id = coalesce(i.bitrix_id, d.id) order by id desc limit 1) b on true
		where a.code is not null or b.deal_id is not null`

// attachContractCodes brings each deal's contract number from our database: the newest contract's, whether our app
// made it (contract_doc.go) or Bitrix24 did.
func (m *Module) attachContractCodes(ctx context.Context, rows []*Row) error {
	deals := map[int64]*Row{}
	var ids []int64
	for _, r := range rows {
		if r.EntityTypeID == 2 {
			deals[r.ID] = r
			ids = append(ids, r.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	found, err := m.d.DB.Query(ctx, contractCodesSQL, ids)
	if err != nil {
		return err
	}
	defer found.Close()
	for found.Next() {
		var id, bitrixDeal int64
		var code, number, year, ourYear string
		var oursNewer bool
		if err := found.Scan(&id, &code, &oursNewer, &bitrixDeal, &number, &year, &ourYear); err != nil {
			return err
		}
		r := deals[id]
		if code != "" && oursNewer {
			r.ContractCode = code
			continue
		}
		// {DateCreate} on Bitrix24's contracts is the deal's own date
		if made := str(r.CreatedTime); len(made) >= 4 {
			if _, err := strconv.Atoi(made[:4]); err == nil {
				year = made[:4]
			}
		}
		r.ContractCode = fmt.Sprintf("%s/%d", year, bitrixDeal)
		if number != r.ContractCode {
			r.ContractDocNo = number
		}
	}
	return found.Err()
}

// contractYearMark is where an e-mail prints the contract number's year (data/emails).
const contractYearMark = "{=Eduline:CONTRACT_YEAR}"

// contractYear is the year in the number (2026 / 12345) of the deal's newest contract. Our app's contract counts from
// the day it was made, in Ulaanbaatar, as the contract itself prints it (contractValues). One Bitrix24 made has the
// year of the deal's own date (attachContractCodes). Without either date it is this year.
func (m *Module) contractYear(ctx context.Context, deal item) (string, error) {
	var year string
	err := m.d.DB.QueryRow(ctx, `select to_char(a.made_at at time zone 'Asia/Ulaanbaatar', 'YYYY') from app.contract_app_documents a
		where a.deal_id = $1 and not exists (select 1 from app.contract_bitrix_numbers b where b.made_at > a.made_at
			and b.deal_id = coalesce((select bitrix_id from app.crm_ids where entity_type_id = 2 and own_id = $1), $1))
		order by a.id desc limit 1`, num(deal["id"])).Scan(&year)
	if err == nil {
		return year, nil
	}
	if !db.IsNoRows(err) {
		return "", err
	}
	if made := str(deal["createdTime"]); len(made) >= 4 {
		if _, err := strconv.Atoi(made[:4]); err == nil {
			return made[:4], nil
		}
	}
	return time.Now().In(ulaanbaatar).Format("2006"), nil
}
