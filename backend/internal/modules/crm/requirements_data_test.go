package crm

import (
	"testing"
)

func TestRequirementsData(t *testing.T) {
	d, err := loadRequirements(requirementsJSON)
	if err != nil {
		t.Fatal(err)
	}
	// The workbooks: 41 universities for bachelor's, 26 for master's, each with an MN, MN+ and KR tab.
	if len(d.Lists["ba"]) != 41 || len(d.Lists["ma"]) != 26 {
		t.Fatalf("%d bachelor and %d master lists", len(d.Lists["ba"]), len(d.Lists["ma"]))
	}
	for deg, lists := range d.Lists {
		for slug, l := range lists {
			if len(l.Tabs) != 3 {
				t.Errorf("%s %s: tabs %v", deg, slug, l.Tabs)
			}
			docs := map[string]int{}
			for _, e := range l.Entries {
				if e.Kind == "item" {
					docs[e.Section]++
					if e.Title == "" {
						t.Errorf("%s %s %s: no title", deg, slug, e.Code)
					}
				}
			}
			if docs["mn"] == 0 || docs["mn_plus"] == 0 || docs["kr"] == 0 {
				t.Errorf("%s %s: documents per section %v", deg, slug, docs)
			}
		}
	}
	owner := map[string]string{}
	for _, s := range d.Schools {
		for _, k := range schoolMatchNames(s) {
			if o, ok := owner[k]; ok {
				t.Errorf("%q is both %s and %s", k, o, s.Slug)
			}
			owner[k] = s.Slug
		}
	}
	// How the schools are written in Bitrix24 (robot names in docs/bitrix-architecture) and elsewhere.
	for name, want := range map[string]string{
		"KYUNGHEE (SEOUL) UNIVERSITY":                      "kyung-hee-university",
		"Kyung Hee University":                             "kyung-hee-university",
		"CHUNG-ANG UNIVERSITY":                             "chung-ang-university",
		"Chung-Ang university":                             "chung-ang-university",
		"CHUNGANG UNIVERSITY":                              "chung-ang-university",
		"SKKU /seoul campus/":                              "sungkyunkwan-university",
		"SUNKYUNGWAN UNIVERSITY":                           "sungkyunkwan-university",
		"SUNGKYUNKWAN UNIVERSITY":                          "sungkyunkwan-university",
		"HANYANG SEOUL UNIVERSITY":                         "hanyang-university",
		"Hanyang university /Seoul campus/":                "hanyang-university",
		"Hanyang University":                               "hanyang-university",
		"HANYANG ERICA UNIVERSITY":                         "hanyang-university-erica",
		"HANYANG UNIVERSITY /ERICA/":                       "hanyang-university-erica",
		"INDUK  UNIVERSITY":                                "induk-university",
		"SEOUL TECH UNIVERSITY":                            "seoul-national-university-of-science-and-technology",
		"SEOUL NAT'L UNIVERSITY OF SCIENCE AND TECHNOLOGY": "seoul-national-university-of-science-and-technology",
		"SOOKMYUNG WOMEN'S UNIVERSITY":                     "sookmyung-women-s-university",
		"SUNGSHIN WOMEN'S UNIVERSITY":                      "sungshin-women-s-university",
		"Sungshin women`s university":                      "sungshin-women-s-university",
		"SEOUL WOMEN'S UNIVERSITY":                         "seoul-women-s-university",
		"University of Seoul":                              "university-of-seoul",
		"CATHOLIC UNIVERSITY":                              "the-catholic-university-of-korea",
		"SUNMOON UNIVERSITY":                               "sun-moon-university",
		"Pusan National University":                        "pusan-national-university",
		"KOREA AEROSPACE UNIVERSITY":                       "korea-aerospace-university",
		"Korea university":                                 "korea-university",
		"고려대학교":                                            "korea-university",
		"Gachon University":                                "gachon-university",
		"Hankuk University of Foreign Studies":             "hankuk-university-of-foreign-studies",
		"YEWON ARTS UNIVERSITY":                            "yewon-arts-university",
		// Not in the workbooks.
		"DONGKUK UNIVERSITY":           "",
		"KEIMYUNG UNIVERSITY":          "",
		"Seoul Theological university": "",
		"Seoul National University":    "",
		"Hongik University":            "",
		"University":                   "",
	} {
		if got := owner[normSchool(name)]; got != want {
			t.Errorf("%q → %q, want %q", name, got, want)
		}
	}
}

func TestDegreeOf(t *testing.T) {
	for in, want := range map[string]string{"Бакалавр": "ba", "Баклавр": "ba", "Bachelor": "ba", "Магистр": "ma", "Master's": "ma",
		"Доктор": "", "Коллеж": "", "": "", "Сонголт 1": ""} {
		if got := degreeOf(in); got != want {
			t.Errorf("degreeOf(%q) = %q, want %q", in, got, want)
		}
	}
}
