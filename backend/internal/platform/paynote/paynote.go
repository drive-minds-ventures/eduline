// Package paynote is what a student writes in a bank transfer's description: their contract's number and their name,
// "2026/12345 Бат Болд". Accounting finds the transfer by them, so every place that says how to pay uses this one.
package paynote

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

var year = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}`)

// CodesSQL: the newest contract of each deal, ours and Bitrix24's. A deal our app made has its own number here;
// Bitrix24 printed the one it gave the deal.
const CodesSQL = `select d.id, coalesce(a.code, ''), coalesce(a.made_at, '-infinity') >= coalesce(b.made_at, '-infinity'),
			coalesce(b.deal_id, 0), coalesce(b.number, ''), coalesce(to_char(b.made_at at time zone 'Asia/Ulaanbaatar', 'YYYY'), ''),
			coalesce(to_char(a.made_at at time zone 'Asia/Ulaanbaatar', 'YYYY'), '')
		from unnest($1::bigint[]) d(id)
		left join app.crm_ids i on i.entity_type_id = 2 and i.own_id = d.id
		left join lateral (select code, made_at from app.contract_app_documents
			where deal_id = d.id and code is not null order by id desc limit 1) a on true
		left join lateral (select deal_id, number, made_at from app.contract_bitrix_numbers
			where deal_id = coalesce(i.bitrix_id, d.id) order by id desc limit 1) b on true
		where a.code is not null or b.deal_id is not null`

// For is the note of a deal's contract. created is the deal's createdTime. "" when the number isn't known.
func For(ctx context.Context, q *pgxpool.Pool, studentID string, dealID int64, created string) (string, error) {
	rows, err := q.Query(ctx, CodesSQL, []int64{dealID})
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var number string
	for rows.Next() {
		var id, onBitrix int64
		var code, docNo, bitrixYear, madeYear string
		var oursNewer bool
		if err := rows.Scan(&id, &code, &oursNewer, &onBitrix, &docNo, &bitrixYear, &madeYear); err != nil {
			return "", err
		}
		if code != "" && oursNewer {
			number = madeYear + "/" + code
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if number == "" {
		if !year.MatchString(created) {
			return "", nil
		}
		// A deal our app made has another number in Bitrix24, whose contract prints it; none until Bitrix24 has the deal.
		var onBitrix *int64
		if err := q.QueryRow(ctx, `select case when exists (select 1 from app.crm_ids where entity_type_id = 2 and own_id = $1)
			then (select bitrix_id from app.crm_ids where entity_type_id = 2 and own_id = $1) else $1::bigint end`, dealID).Scan(&onBitrix); err != nil {
			return "", err
		}
		if onBitrix == nil {
			return "", nil
		}
		number = fmt.Sprintf("%s/%d", created[:4], *onBitrix)
	}
	return With(ctx, q, studentID, number)
}

// With is the note of a contract whose number the caller knows.
func With(ctx context.Context, q *pgxpool.Pool, studentID, number string) (string, error) {
	name, err := Name(ctx, q, studentID)
	return strings.TrimSpace(number + " " + name), err
}

// Name is the student's name, for a transfer whose contract has no number yet; their e-mail or phone when they have
// not given a name.
func Name(ctx context.Context, q *pgxpool.Pool, studentID string) (string, error) {
	var name string
	err := q.QueryRow(ctx, `select coalesce(nullif(concat_ws(' ', nullif(trim(s.last_name), ''), nullif(trim(s.first_name), '')), ''), a.email, a.phone, '')
		from app.students s join app.accounts a on a.id = s.account_id where s.account_id = $1`, studentID).Scan(&name)
	return name, err
}
