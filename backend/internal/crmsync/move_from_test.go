package crmsync_test

import (
	"slices"
	"strings"
	"sync"
	"testing"
)

// Two people move the same student from the same screen at once: one move is made, the other person is told.
func TestOnlyOneMoveFromTheSameStage(t *testing.T) {
	s := openSaver(t, "all")
	const people = 8
	codes := make(chan int, people)
	var wg sync.WaitGroup
	for range people {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := s.Do(t, "POST", s.path()+"/stage", s.tok, map[string]any{"stageId": "C7:LOSE", "fromStageId": "C7:NEW"})
			if w.Code == 409 && !strings.Contains(w.Body.String(), "stage_changed") {
				t.Errorf("409 %s", w.Body)
			}
			codes <- w.Code
		}()
	}
	wg.Wait()
	close(codes)
	var got []int
	for c := range codes {
		got = append(got, c)
	}
	slices.Sort(got)
	if got[0] != 200 || got[1] != 409 || got[people-1] != 409 {
		t.Fatalf("answers %v, want one 200 and the rest 409", got)
	}
	if n := get[int](t, s.env, `select count(*) from app.crm_unsent where item_id = $1 and fields ? 'stageId'`, s.id); n != 1 {
		t.Fatalf("%d moves saved", n)
	}
}
