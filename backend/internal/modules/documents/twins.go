package documents

import (
	"maps"
	"slices"
	"strings"
	"time"
)

// The app's own list (applist.go), the universities' lists (schools.go) and Bitrix24's lists (checklist.go) ask for
// some of the same papers. The box asks for each once: on Bitrix24's line, which staff tick; without one on the
// university's, which says who asks for it and what counts; else on the app's. When several schools' records list
// the same paper, each keeps its line and one upload counts for all.
//
// Files stay under the line they were uploaded to and every line still takes uploads (startUpload reads the list
// before this), so nothing already sent is lost and an app that opened its list earlier still works.

// papers: what a label says the paper is. The first match wins. The student's own papers only: a parent's passport is
// another paper.
var papers = []struct {
	key   string
	words []string
}{
	{"bank-after-admission", []string{"банкны баталгаа"}}, // only after admission, see paperOf
	{"passport", []string{"гадаад паспорт", "гадаад пасспорт"}},
	{"arc", []string{"цэнхэр үнэмлэх"}},
	{"photo", []string{"цээж зураг"}},
	{"language", []string{"topik", "хэлний оноо"}},
	{"plan", []string{"суралцах төлөвлөгөө"}},
	{"portfolio", []string{"бүтээл өгөх"}},
	{"language-school", []string{"재학증명서", "хэлний бэлтгэлийн сургуулиасаа", "хэлний сургуулийн тодорхойлолт"}},
	{"birth", []string{"төрсний бүртгэлийн лавлагаа"}},
}

func paperOf(g Group, l Requirement) string {
	label := strings.ToLower(l.Label)
	// A parent's paper, or one that only looks like the student's.
	if strings.Contains(label, "эцэг") || strings.Contains(label, "эх тус бүрийн") {
		return ""
	}
	for _, p := range papers {
		if !slices.ContainsFunc(p.words, func(w string) bool { return strings.Contains(label, w) }) {
			continue
		}
		if p.key == "bank-after-admission" && !strings.HasSuffix(g.ID, ":after") && !strings.HasSuffix(g.ID, "kr_after_admission") {
			return ""
		}
		return p.key
	}
	return ""
}

// fromBitrix: a line of a Bitrix24 record ("<et>:<item>:<code>").
func fromBitrix(id string) bool {
	return !strings.HasPrefix(id, appGroupID+":") && !strings.HasPrefix(id, "school:")
}

type twin struct {
	*Requirement
	later, past bool
}

// better: the line that asks for the paper, when two do.
func (a twin) better(b twin) bool {
	if a.past != b.past {
		return !a.past
	}
	if fromBitrix(a.ID) != fromBitrix(b.ID) {
		return fromBitrix(a.ID)
	}
	if a.later != b.later {
		return !a.later
	}
	return strings.HasPrefix(a.ID, "school:") && !strings.HasPrefix(b.ID, "school:")
}

// joinTwins leaves one line per paper (one per record, on Bitrix24's lists) and gives it the files and the
// consultant's request of the others. gone: the paper of each line with a file that is no longer on the list (a declined
// university's, say), so its file still counts.
func joinTwins(groups []Group, files map[string][]BoxFile, requested map[string]time.Time, gone map[string]string) []Group {
	lines := map[string][]twin{}
	for g := range groups {
		groups[g].Lines = slices.Clone(groups[g].Lines)
		for l := range groups[g].Lines {
			line := &groups[g].Lines[l]
			if paper := paperOf(groups[g], *line); paper != "" {
				lines[paper] = append(lines[paper], twin{line, groups[g].Later, groups[g].Past})
			}
		}
	}
	drop := map[string]bool{}
	for paper, all := range lines {
		keep := all[0]
		for _, l := range all[1:] {
			if l.better(keep) {
				keep = l
			}
		}
		var sent []BoxFile
		var asked time.Time
		from := slices.Sorted(maps.Keys(gone))
		from = slices.DeleteFunc(from, func(id string) bool { return gone[id] != paper })
		for _, l := range all {
			from = append(from, l.ID)
		}
		seen := map[string]bool{}
		for _, id := range from {
			for _, f := range files[id] {
				if !seen[f.ID] {
					seen[f.ID] = true
					sent = append(sent, f)
				}
			}
			if at, ok := requested[id]; ok && at.After(asked) {
				asked = at
			}
		}
		slices.SortStableFunc(sent, func(a, b BoxFile) int {
			if a.UploadedAt == nil || b.UploadedAt == nil {
				return 0
			}
			return a.UploadedAt.Compare(*b.UploadedAt)
		})
		if !asked.IsZero() {
			requested[keep.ID] = asked
		}
		for _, l := range all {
			if l.ID != keep.ID && (!fromBitrix(l.ID) || !fromBitrix(keep.ID)) {
				drop[l.ID] = true
				for _, school := range l.NeededFor {
					if !slices.Contains(keep.NeededFor, school) {
						keep.NeededFor = append(slices.Clone(keep.NeededFor), school)
					}
				}
				if !l.later && !l.past {
					keep.Optional = keep.Optional && l.Optional
				}
				continue
			}
			if len(sent) > 0 {
				files[l.ID] = sent
			}
		}
	}
	var out []Group
	for _, g := range groups {
		g.Lines = slices.DeleteFunc(g.Lines, func(l Requirement) bool { return drop[l.ID] })
		if len(g.Lines) > 0 {
			out = append(out, g)
		}
	}
	return out
}
