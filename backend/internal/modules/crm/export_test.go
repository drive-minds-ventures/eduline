package crm

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// NormSchool is normSchool, for the tests outside the package.
var NormSchool = normSchool

// PutTodo is putTodo, for the tests outside the package.
func PutTodo(ctx context.Context, tx pgx.Tx, deal int64, who []int64, text, source string) error {
	return putTodo(ctx, tx, studentDeal{id: deal, title: "test", who: who}, text, source)
}
