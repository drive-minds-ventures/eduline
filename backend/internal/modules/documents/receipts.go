package documents

import (
	"fmt"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
)

// receiptSuffix ends the id of a payment receipt's group.
const receiptSuffix = ":receipt"

// receiptGroups: a line for the payment receipt of each open record at a step where the student pays
// (crm/step_payment.go), and, once that step is over, only what the student sent for it.
// agency says which records carry the student's agency fee now, as "et:id".
func receiptGroups(c config.Config, items []bxItem, agency map[string]bool, files map[string][]BoxFile) []Group {
	var now, past []Group
	for _, it := range items {
		var lines, sent []Requirement
		for _, r := range crm.Receipts(c, it.StageID, agency[fmt.Sprintf("%d:%d", it.EntityTypeID, it.ID)]) {
			l := Requirement{ID: r.ReceiptLine(it.EntityTypeID, it.ID), Label: r.ReceiptLabel, Section: "Төлбөр"}
			if r.Due {
				// The agency fee's transfer reaches our own account, so staff see it without the receipt too.
				l.Optional = r.Ours()
				lines = append(lines, l)
			} else if len(files[l.ID]) > 0 {
				sent = append(sent, l)
			}
		}
		id := fmt.Sprintf("%d:%d", it.EntityTypeID, it.ID)
		if len(lines) > 0 {
			now = append(now, Group{ID: id + receiptSuffix, Title: "Төлбөрийн баримт",
				Hint: "Төлбөрөө төлсний дараа баримтаа энд илгээнэ үү.", Lines: lines})
		}
		if len(sent) > 0 {
			g := Group{ID: id + ":paid" + receiptSuffix, Title: "Өмнөх төлбөрийн баримт", Lines: sent}
			g.at(duePast)
			past = append(past, g)
		}
	}
	return append(now, past...)
}
