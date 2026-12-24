package documents

import (
	"slices"
	"time"
)

// The app's own list (applist.go) and a Korean university's list (schools.go) ask for some of the same papers. The box
// shows such a paper once, on the university's line, which says who asks for it and what counts; without one, on the
// app's. Files stay under the line they were uploaded to and both lines still take uploads (startUpload reads the list
// before this), so nothing already sent is lost and an app that opened its list earlier still works.
var twins = map[string][]string{ // the app's line → the universities' codes for the same paper
	"app:passport": {"school:kr.гадаад-пасспорт-өөрийн"},
	"app:topik": {"school:kr.хэлний-оноо-topik-эсвэл-ielts-эсвэл-топикт-бүртг",
		"school:kr.хэлний-оноо-topik-ielts-эсвэл-kiip-эсвэл-топикт"},
}

// joinTwins leaves one line per paper and gives it the files and the consultant's request of the others.
func joinTwins(groups []Group, files map[string][]BoxFile, requested map[string]time.Time) []Group {
	lines := map[string]*Requirement{}
	later := map[string]bool{}
	for g := range groups {
		groups[g].Lines = slices.Clone(groups[g].Lines)
		for l := range groups[g].Lines {
			line := &groups[g].Lines[l]
			lines[line.ID], later[line.ID] = line, groups[g].Later
		}
	}
	drop := map[string]bool{}
	for app, codes := range twins {
		all := append([]string{app}, codes...)
		var keep *Requirement
		for _, id := range append(slices.Clone(codes), app) {
			if l := lines[id]; l != nil && (keep == nil || later[keep.ID] && !later[id]) {
				keep = l
			}
		}
		if keep == nil {
			continue
		}
		var sent []BoxFile
		for _, id := range all {
			sent = append(sent, files[id]...)
			if at, ok := requested[id]; ok && at.After(requested[keep.ID]) {
				requested[keep.ID] = at
			}
			l := lines[id]
			if l == nil || id == keep.ID {
				continue
			}
			drop[id] = true
			for _, school := range l.NeededFor {
				if !slices.Contains(keep.NeededFor, school) {
					keep.NeededFor = append(slices.Clone(keep.NeededFor), school)
				}
			}
			if !later[id] {
				keep.Optional = keep.Optional && l.Optional
			}
		}
		slices.SortStableFunc(sent, func(a, b BoxFile) int {
			if a.UploadedAt == nil || b.UploadedAt == nil {
				return 0
			}
			return a.UploadedAt.Compare(*b.UploadedAt)
		})
		if len(sent) > 0 {
			files[keep.ID] = sent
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
