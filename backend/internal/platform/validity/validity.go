// Package validity holds how long an issued document counts, where the company sets it.
package validity

import "github.com/drive-minds-ventures/eduline/backend/internal/platform/orgset"

// BankStatementDays is how long a bank statement counts from the day it was issued. The dashboard's calendar reads it
// too (apps/admin/web/screens/Calendar.tsx).
var BankStatementDays = orgset.Number(orgset.Def{Key: "times.bank_statement_days", Group: "times", Unit: "days", Min: 1, Max: 180,
	Label: orgset.Text{MN: "Банкны хуулга хүчинтэй хоног", EN: "Days a bank statement is valid", KO: "은행 잔고증명 유효 일수"},
	Hint: orgset.Text{MN: "Олгосон өдрөөс тоолно. Хуваарь болон бичиг баримтын шалгалтад хэрэглэнэ. Бүх сургуульд ижил.",
		EN: "Counted from the day it was issued. Used by the calendar and the document check, the same for every school.",
		KO: "발급일부터 계산합니다. 일정과 서류 검사에 쓰이며 모든 학교에 같습니다."}}, 20)
