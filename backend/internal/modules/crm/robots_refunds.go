package crm

// Refunds and cancellations (SPA 1080 Буцаалт, цуцлалт, pipeline 71): to-dos for the manager who approves a refund
// and the accountants who pay it. Replaces Bitrix24 robot templates 733 and 735.

import (
	"strconv"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/approvers"
)

// SPA 1080 fields.
const (
	f1080RefundType = "UF_CRM_23_REFUND_TYPE" // Буцаалтын төрөл
	refundSeoulFee  = 2913                    // Сөүл - үйлчилгээний хураамж
)

const (
	refundApproveText = "Буцаалтын хүсэлтийг шалгаж батална уу: дүн, суутгал, данс. Баталбал \"Баталсан\", " +
		"\"Батласан огноо\" талбарыг бөглөөд \"4. Нягтлан буцаах\" руу шилжүүлнэ. Татгалзвал \"Татгалзсан\" эсвэл " +
		"\"Буцаах боломжгүй\"."
	refundPayText = "Буцаалт шилжүүлэх\nБатлагдсан буцаалтыг шилжүүлнэ үү. \"Буцаах дүн\", \"Данс\" талбарыг шалгаж, " +
		"шилжүүлсний дараа баримтаа \"Баримт\"-д хавсаргаж, \"Буцаасан огноо\"-г бөглөөд \"Буцаасан\" руу шилжүүлнэ."
	inOneWorkDay = `=workdateadd({=System:Now}, "1d")`
)

// refundAccountants pay the refunds that aren't Seoul service fees.
var refundAccountants = []string{"user_13", "user_15"}

// approvers: who approves this side's refunds now, as the robots name people.
func (x *robot) approvers(branch string) ([]any, error) {
	now := approvers.Now{People: approvers.Default}
	if x.r.check == nil {
		var err error
		if now, err = approvers.Load(x.r.ctx, x.r.m.d.DB); err != nil {
			return nil, err
		}
	}
	out := []any{}
	for _, id := range now.For(branch) {
		out = append(out, "user_"+strconv.FormatInt(id, 10))
	}
	return out, nil
}

func init() { codePipelines = append(codePipelines, refunds) }

var refunds = codePipeline{EntityTypeID: 1080, CategoryID: 71, Name: "Буцаалт", Stages: []codeStage{
	// 3. Менежер батлах: a to-do to approve it, for Seoul's manager or Mongolia's.
	{Stage: "DT1080_71:CLIENT", Template: 733, Run: func(x *robot) error {
		// Who that is comes from Settings → Rules → Refunds (platform/approvers); while Seoul's approver is away,
		// Mongolia's gets the to-do as well.
		name, branch, text := "approve-mongolia", "mn", "Буцаалт батлах (Монгол)\n"
		if x.Is(f1080RefundType, refundSeoulFee) {
			name, branch, text = "approve-seoul", "kr", "Буцаалт батлах (Сөүлийн үйлчилгээний хураамж)\n"
		}
		who, err := x.approvers(branch)
		if err != nil {
			return err
		}
		return x.TodoFor(name, who, text+refundApproveText, inOneWorkDay)
	}},
	// 4. Нягтлан буцаах: a to-do for each accountant to pay it (Seoul service fees: none).
	{Stage: "DT1080_71:UC_ACCOUNT", Template: 735, Run: func(x *robot) error {
		if x.Is(f1080RefundType, refundSeoulFee) {
			return nil
		}
		for _, who := range refundAccountants {
			if err := x.TodoFor("pay-"+who, who, refundPayText, inOneWorkDay); err != nil {
				return err
			}
		}
		return nil
	}},
}}
