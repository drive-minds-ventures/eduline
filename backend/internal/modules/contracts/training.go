package contracts

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"regexp"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// The company's contract for a class (template 63), filled in for a real student: the class and its monthly fee from
// the training tables, the register number and a parent's phone from what the student or staff gave (crm.TrainingDetails).

// registerPlace is template 63's place for the register number.
const registerPlace = "ContactUfCrm1779882720"

// notGiven stands where a detail is still missing while the student reads the contract. It can't be signed like that.
const notGiven = "………………"

type trainingDetailsOut struct {
	RegistrationNo string `json:"registrationNo"`
	ParentPhone    string `json:"parentPhone"`
	complete       bool
}

// missingDetails: a class contract that can't be signed yet.
func (c *contractOut) missingDetails() bool { return c.details != nil && !c.details.complete }

// trainingContract is the class's contract. nil when details are missing and the student's app can't ask for them.
func (m *Module) trainingContract(ctx context.Context, s student, party Party) (*contractOut, error) {
	var got crm.TrainingDetails
	if m.staff != nil {
		var err error
		if got, err = m.staff.TrainingDetails(ctx, s.id); err != nil {
			return nil, err
		}
	}
	if !got.Complete() && !s.asksDetails {
		return nil, nil
	}
	today := m.now().In(ulaanbaatar)
	terms := *party.Training
	if terms.StartsOn == nil { // clause 2.1 says from when the contract is valid
		terms.StartsOn = &today
	}
	party.Training = &terms
	or := func(v string) string {
		if v == "" {
			return notGiven
		}
		return v
	}
	party.Known = map[string]string{
		"Id":                  fmt.Sprintf("СТ-%d", terms.Number),
		registerPlace:         or(got.RegistrationNo),
		"CompanyPhone":        or(got.ParentPhone),
		"ContactPhone":        got.Phone,
		"ContactPhoneAnother": got.Phone2,
	}
	doc, fill, err := renderReal(party, today)
	if err != nil {
		return nil, err
	}
	return &contractOut{Version: TrainingTemplateVersion, Hash: doc.Hash(), Title: doc.Title, Sections: doc.Sections, PartyName: party.knownName(), fill: fill,
		details: &trainingDetailsOut{RegistrationNo: got.RegistrationNo, ParentPhone: got.ParentPhone, complete: got.Complete()}, fee: &terms.MonthlyFee}, nil
}

// PUT /v1/contract/training-details?classId= {registrationNo, parentPhone}: the two details the class contract needs,
// before it is signed. They also reach the consultant, as the student's "Гэрээний мэдээлэл" form.
func (m *Module) putTrainingDetails(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	id := auth.MustFrom(ctx).AccountID
	var in struct {
		RegistrationNo string `json:"registrationNo"`
		ParentPhone    string `json:"parentPhone"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	s, err := m.student(ctx, id)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	classID, _, _, err := m.resolveScope(ctx, s, r.URL.Query().Get("classId"), "training")
	if err != nil {
		return err
	}
	if classID == nil {
		return httpx.NewError(http.StatusUnprocessableEntity, "not_ready", "Your contract isn't ready yet.")
	}
	if done, err := m.live(ctx, id, classID); err != nil {
		return err
	} else if done != nil {
		return httpx.NewError(http.StatusConflict, "already_signed", "You have already signed this contract.")
	}
	if err := m.staff.SaveTrainingDetails(ctx, id, in.RegistrationNo, in.ParentPhone); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

var registerNo = regexp.MustCompile(`[А-ЯЁӨҮ]{2}[0-9]{8}`)

// queued is the fill as the job queue keeps it: without the register number, which signed() takes back from the text
// that was signed.
func (f *wordFill) queued() *wordFill {
	if f == nil || !registerNo.MatchString(f.Values[registerPlace]) {
		return f
	}
	out := &wordFill{Template: f.Template, Values: maps.Clone(f.Values)}
	delete(out.Values, registerPlace)
	return out
}

func (f *wordFill) signed(body []byte) *wordFill {
	if f == nil || f.Template != "63" || f.Values[registerPlace] != "" {
		return f
	}
	out := &wordFill{Template: f.Template, Values: maps.Clone(f.Values)}
	out.Values[registerPlace] = string(registerNo.Find(body))
	return out
}
