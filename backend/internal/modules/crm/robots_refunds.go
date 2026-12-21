package crm

// Refunds and cancellations (SPA 1080 Буцаалт, цуцлалт, pipeline 71): to-dos for the manager who approves a refund
// and the accountants who pay it. Replaces Bitrix24 robot templates 733 and 735.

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

// Who approves and pays refunds (Bitrix24 users).
const (
	refundSeoulApprover = "user_47" // approves Seoul service-fee refunds
	refundApprover      = "user_1"  // approves every other refund
)

// refundAccountants pay the refunds that aren't Seoul service fees.
var refundAccountants = []string{"user_13", "user_15"}

func init() { codePipelines = append(codePipelines, refunds) }

var refunds = codePipeline{EntityTypeID: 1080, CategoryID: 71, Name: "Буцаалт", Stages: []codeStage{
	// 3. Менежер батлах: a to-do to approve it, for Seoul's manager or Mongolia's.
	{Stage: "DT1080_71:CLIENT", Template: 733, Run: func(x *robot) error {
		if x.Is(f1080RefundType, refundSeoulFee) {
			return x.TodoFor("approve-seoul", refundSeoulApprover,
				"Буцаалт батлах (Сөүлийн үйлчилгээний хураамж)\n"+refundApproveText, inOneWorkDay)
		}
		return x.TodoFor("approve-mongolia", refundApprover, "Буцаалт батлах (Монгол)\n"+refundApproveText, inOneWorkDay)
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
