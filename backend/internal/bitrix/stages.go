package bitrix

import (
	"context"
	"fmt"
)

// Stage of a deal pipeline (crm.status.list). Stage IDs: docs/bitrix-architecture/stages.csv.
type Stage struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Semantics string  `json:"semantics,omitempty"` // process | success | failure
	Color     *string `json:"color,omitempty"`
}

type bxStatus struct {
	StatusID string `json:"STATUS_ID"`
	Name     string `json:"NAME"`
	Color    string `json:"COLOR"`
	Extra    struct {
		Semantics *string `json:"SEMANTICS"`
		Color     string  `json:"COLOR"`
	} `json:"EXTRA"`
}

func (s bxStatus) stage() Stage {
	sem := "process"
	if v := s.Extra.Semantics; v != nil {
		switch *v {
		case "S", "success":
			sem = "success"
		case "F", "failure", "apology":
			sem = "failure"
		}
	}
	color := s.Extra.Color
	if color == "" {
		color = s.Color
	}
	st := Stage{ID: s.StatusID, Name: s.Name, Semantics: sem}
	if color != "" {
		st.Color = &color
	}
	return st
}

// DealStages lists a deal pipeline's stages in order (cached read).
func (c *Client) DealStages(ctx context.Context, category int) ([]Stage, error) {
	return DealStagesFrom(ctx, c, category)
}

// DealStagesFrom is DealStages read through r: the client, or our copy of the CRM (crmsync.Sync).
func DealStagesFrom(ctx context.Context, r Reader, category int) ([]Stage, error) {
	entity := "DEAL_STAGE"
	if category != 0 {
		entity = fmt.Sprintf("DEAL_STAGE_%d", category)
	}
	var list []bxStatus
	if err := r.Read(ctx, "crm.status.list", map[string]any{
		"order": map[string]string{"SORT": "ASC"}, "filter": map[string]string{"ENTITY_ID": entity},
	}, &list); err != nil {
		return nil, err
	}
	out := make([]Stage, len(list))
	for i, s := range list {
		out[i] = s.stage()
	}
	return out, nil
}

// ContractOpen: the deal is at contract, its pipeline's contract stage (platform/stagemap; "" = it has none), or past it
// (in the pipeline's stage order, won included), so the student's contract step is open. Staff sometimes move a deal past 4.1 without stopping there;
// that counts too. A failure stage never does.
func ContractOpen(contract string, stages []Stage, stageID string) bool {
	if contract == "" {
		return false
	}
	at := -1
	for i, s := range stages {
		if s.ID == contract {
			at = i
		}
		if s.ID == stageID {
			return at >= 0 && s.Semantics != "failure"
		}
	}
	return false
}

// BeforeConsultation: the deal is still on the road before consult, its pipeline's consultation stage
// (platform/stagemap; "" = it has none): a new registration, no consultant working on it yet. Failure and success stages are never "before".
func BeforeConsultation(consult string, road []Stage, index int) bool {
	if consult == "" || index < 0 {
		return false
	}
	for i, s := range road {
		if s.ID == consult {
			return index < i && road[index].Semantics == "process"
		}
	}
	return false
}

// Road is the path a student sees: in-progress stages plus the success stage. Failure stages are not a
// step, and side-lane stages (SideStages) only count when the deal is in one. Returns the road and the
// current stage's index on it (-1 when the deal is in a failure stage).
func Road(stages []Stage, currentID string) ([]Stage, int) {
	road := []Stage{}
	index := -1
	for _, s := range stages {
		if s.Semantics == "failure" || (SideStages[s.ID] && s.ID != currentID) {
			continue
		}
		if s.ID == currentID {
			index = len(road)
		}
		road = append(road, s)
	}
	return road, index
}
