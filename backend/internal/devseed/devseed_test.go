package devseed_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/devseed"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// The seeds write raw SQL against tables other code owns: a migration that breaks them fails here, not on someone's
// `make seed`. They must also be safe to re-run (serve runs Demo on every start with SEED_DEMO=true).
func TestSeedsRunTwiceAndSignIn(t *testing.T) {
	env := testutil.Open(t)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if err := devseed.Demo(ctx, env.Deps); err != nil {
			t.Fatalf("Demo run %d: %v", i+1, err)
		}
		if err := devseed.TestStudents(ctx, env.Deps); err != nil {
			t.Fatalf("TestStudents run %d: %v", i+1, err)
		}
	}
	// The student app's demo picker (apps/student/src/data/mock/users.ts) signs in with these.
	for _, email := range []string{"test.academy@example.com", "test.language@example.com", "test.higher@example.com", "test.academy.3@example.com"} {
		rec := env.Do(t, "POST", "/v1/auth/login", "", map[string]string{"email": email, "password": "demo1234"})
		if rec.Code != http.StatusOK {
			t.Fatalf("login %s: %d %s", email, rec.Code, rec.Body.String())
		}
	}
	// Higher-education step accounts have chosen a university from step 3 on, once (the seed ran twice).
	for email, want := range map[string]int{"test.university-mn.2@example.com": 0, "test.university-mn.3@example.com": 2, "test.university-kr.5@example.com": 2} {
		var n int
		if err := env.Deps.DB.QueryRow(ctx, `select count(*) from app.student_school_choices c
			join app.accounts a on a.id = c.student_id where a.email = $1`, email).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != want {
			t.Errorf("%s: %d school choices, want %d", email, n, want)
		}
	}
}
