package bitrix

import "testing"

// The C7 road as the portal has it (docs/bitrix-architecture/stages.csv), failure stages included.
var c7 = []Stage{
	{ID: "C7:NEW", Semantics: "process"},
	{ID: "C7:UC_CRYD6T", Semantics: "process"}, // side lane
	{ID: "C7:PREPARATION", Semantics: "process"},
	{ID: "C7:UC_5TDJ46", Semantics: "process"},
	{ID: "C7:PREPAYMENT_INVOICE", Semantics: "process"},
	{ID: "C7:EXECUTING", Semantics: "process"},
	{ID: "C7:WON", Semantics: "success"},
	{ID: "C7:LOSE", Semantics: "failure"},
}

func TestBeforeConsultation(t *testing.T) {
	cases := []struct {
		stage string
		want  bool
	}{
		{"C7:NEW", true},          // new registration: nobody has picked it up
		{"C7:UC_CRYD6T", true},    // side lane, still before consultation
		{"C7:PREPARATION", false}, // 2. Зөвлөгөө: the consultant is working on it
		{"C7:UC_5TDJ46", false},
		{"C7:EXECUTING", false},
		{"C7:WON", false},
		{"C7:LOSE", false}, // failure stages are never "before"
	}
	for _, c := range cases {
		road, index := Road(c7, c.stage)
		if got := BeforeConsultation(DefaultConsultStage[PipelineDegreeMN], road, index); got != c.want {
			t.Errorf("%s: BeforeConsultation = %v, want %v", c.stage, got, c.want)
		}
	}
	// A pipeline without a consultation stage never shows the "contact a consultant" card.
	road, index := Road(c7, "C7:NEW")
	if BeforeConsultation(DefaultConsultStage[PipelineCustomerCenter], road, index) {
		t.Error("pipeline without a consultation stage: want false")
	}
}

func TestWebhookUserID(t *testing.T) {
	cases := map[string]string{
		"https://eduline.bitrix24.com/rest/23637/abc123/": "23637",
		"https://eduline.bitrix24.com/rest/1/xyz":         "1",
		"":                                    "",
		"https://eduline.bitrix24.com/oauth/": "",
	}
	for url, want := range cases {
		if got := New(Options{WebhookURL: url}).WebhookUserID(); got != want {
			t.Errorf("%q: WebhookUserID = %q, want %q", url, got, want)
		}
	}
}

// The contract opens at 4.1 and every stage after it, won included, also when the deal skipped 4.1; never before
// it, in a failure stage, or in a pipeline without a contract stage.
func TestContractOpen(t *testing.T) {
	for stage, want := range map[string]bool{
		"C7:NEW": false, "C7:UC_5TDJ46": false, "C7:PREPAYMENT_INVOICE": true, "C7:EXECUTING": true, "C7:WON": true,
		"C7:LOSE": false, "C7:UNKNOWN": false,
	} {
		if got := ContractOpen(DefaultContractStage[PipelineDegreeMN], c7, stage); got != want {
			t.Errorf("%s: want %v, got %v", stage, want, got)
		}
	}
	if ContractOpen(DefaultContractStage[PipelineCourse], []Stage{{ID: "C3:WON", Semantics: "success"}}, "C3:WON") {
		t.Error("academy has no contract stage")
	}
}
