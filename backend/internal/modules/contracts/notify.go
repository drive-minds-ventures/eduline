package contracts

// Pushes around the parent's co-signature (contract §8). Owner of this file: Murun (Module 2 Guardians).
//
//   - the child (under 18) signs: each active guardian is told their signature is needed, and the push opens the
//     contract in the guardian app;
//   - a guardian co-signs: the child is told the contract is complete.
//
// Both are written in the signing transaction, so a push exists only for a signature that was saved.

import (
	"context"
	"net/url"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Notifier is notifications.Module (an interface, so contracts doesn't import it).
type Notifier interface {
	NotifyTx(ctx context.Context, tx pgx.Tx, accountID, source, title, body string, data map[string]any) error
}

// withClass: a training contract (one per class) opens with its class, else the screen shows the service contract.
func withClass(route string, classID *string) string {
	if classID == nil || *classID == "" {
		return route
	}
	return route + "?classId=" + url.QueryEscape(*classID)
}

// shortName drops the "test " prefix of demo accounts, so a push says "Сарнай", not "test Сарнай".
func shortName(first string) string {
	first = strings.TrimSpace(first)
	if rest, ok := strings.CutPrefix(first, "test "); ok && rest != "" {
		return rest
	}
	if first == "" {
		return "Таны хүүхэд"
	}
	return first
}

// notifyGuardians: the child signed and a guardian's signature is needed.
func (m *Module) notifyGuardians(ctx context.Context, tx pgx.Tx, studentID, firstName string, classID *string) error {
	if m.notify == nil {
		return nil
	}
	rows, err := tx.Query(ctx, `select g.guardian_id::text from app.guardian_links g join app.accounts a on a.id = g.guardian_id
		where g.student_id = $1 and g.status = 'active' and a.deleted_at is null`, studentID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	name := shortName(firstName)
	for _, id := range ids {
		if err := m.notify.NotifyTx(ctx, tx, id, "app", "Таны гарын үсэг хэрэгтэй",
			name+" гэрээндээ гарын үсэг зурлаа. Гэрээг уншаад хамт баталгаажуулна уу.",
			map[string]any{"route": withClass("/guardian/contract/"+studentID, classID), "studentId": studentID}); err != nil {
			return err
		}
	}
	return nil
}

// notifyChild: a guardian co-signed, so every signature is there. The contract itself takes effect with the payment.
func (m *Module) notifyChild(ctx context.Context, tx pgx.Tx, studentID, relation string, classID *string) error {
	if m.notify == nil {
		return nil
	}
	who := map[string]string{"mother": "Ээж тань", "father": "Аав тань"}[relation]
	if who == "" {
		who = "Асран хамгаалагч тань"
	}
	return m.notify.NotifyTx(ctx, tx, studentID, "app", "Гэрээний гарын үсэг бүрдлээ",
		who+" гэрээнд гарын үсэг зурлаа.", map[string]any{"route": withClass("/contract", classID)})
}
