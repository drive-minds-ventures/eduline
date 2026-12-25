// Package stagemap says which Bitrix24 deal stage means what in the app: where the consultation starts and where
// the contract opens. The defaults are in bitrix/mapping.go; an admin's choice in the
// dashboard (Settings → Stages, crm/stage_maps.go) is a row of app.stage_maps and wins.
package stagemap

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
)

// Map is one deal pipeline's stages by STATUS_ID. "" = the pipeline has no such stage.
type Map struct {
	Consult  string
	Contract string
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Default is the pipeline's map as the code has it.
func Default(category int) Map {
	return Map{Consult: bitrix.DefaultConsultStage[category], Contract: bitrix.DefaultContractStage[category]}
}

// Chosen is the pipeline's map as an admin saved it, else the default. Its stages may be gone from Bitrix24.
func Chosen(ctx context.Context, q querier, category int) (Map, error) {
	var m Map
	err := q.QueryRow(ctx, `select consult_stage, contract_stage from app.stage_maps where category_id = $1`, category).
		Scan(&m.Consult, &m.Contract)
	if db.IsNoRows(err) {
		return Default(category), nil
	}
	return m, err
}

// For is the map to go by: Chosen, with a stage that is no longer in the pipeline replaced by the default one, and by
// none when that is gone too: then no contract opens.
func For(ctx context.Context, q querier, category int, exists func(stageID string) bool) (Map, error) {
	m, err := Chosen(ctx, q, category)
	if err != nil {
		return Map{}, err
	}
	return m.Existing(category, exists), nil
}

// Existing is m without the stages that don't exist (see For).
func (m Map) Existing(category int, exists func(stageID string) bool) Map {
	def := Default(category)
	pick := func(chosen, fallback string) string {
		for _, id := range []string{chosen, fallback} {
			if id != "" && exists(id) {
				return id
			}
		}
		return ""
	}
	return Map{Consult: pick(m.Consult, def.Consult), Contract: pick(m.Contract, def.Contract)}
}

// In is the exists test for a pipeline's stages.
func In(stages []bitrix.Stage) func(string) bool {
	return func(id string) bool {
		return slices.ContainsFunc(stages, func(s bitrix.Stage) bool { return s.ID == id })
	}
}

// StandsFor is the default stage that stageID took the place of, or stageID itself. Code that lists what happens at the
// consultation or contract stage by its ID (journey's pushes) finds a replaced one by it. The academy's "consultation"
// is its invoice stage, so a stage picked there stands for nothing.
func StandsFor(ctx context.Context, q querier, stageID string) (string, error) {
	category, ok := categoryOf(stageID)
	if !ok || category == bitrix.PipelineCourse {
		return stageID, nil
	}
	m, err := Chosen(ctx, q, category)
	if err != nil {
		return "", err
	}
	switch stageID {
	case m.Consult:
		return bitrix.DefaultConsultStage[category], nil
	case m.Contract:
		return bitrix.DefaultContractStage[category], nil
	}
	return stageID, nil
}

// IsContract reports whether stageID is its pipeline's contract stage.
func IsContract(ctx context.Context, q querier, stageID string) (bool, error) {
	category, ok := categoryOf(stageID)
	if !ok {
		return false, nil
	}
	m, err := Chosen(ctx, q, category)
	return err == nil && m.Contract == stageID, err
}

// categoryOf: "C7:PREPARATION" is a stage of deal pipeline 7. Smart-process stages ("DT1046_25:…") are none.
func categoryOf(stageID string) (int, bool) {
	prefix, _, ok := strings.Cut(stageID, ":")
	if !ok || !strings.HasPrefix(prefix, "C") {
		return 0, false
	}
	n, err := strconv.Atoi(prefix[1:])
	return n, err == nil
}
