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

// The Seoul D2 sheet types identifiers Number. Each is stored as text with the right format, and nothing stays a
// number.
func TestRequirementsFormFormats(t *testing.T) {
	d, err := loadRequirements(requirementsJSON)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"consultation/5":          "phone",
		"consultation/8":          "passport",
		"consultation/10":         "arc",
		"school_application/5":    "passport",
		"school_application/7":    "arc",
		"school_application/11":   "phone",
		"school_application/12":   "phone",
		"school_application/16":   "postal_code",
		"school_application/18":   "postal_code",
		"school_application/22":   "phone",
		"school_application/26":   "phone",
		"school_application/30":   "phone",
		"school_application/33":   "phone",
		"school_placement_test/5": "passport",
		"school_placement_test/6": "arc",
		"school_placement_test/8": "phone",
		"school_placement_test/9": "bank_account",
	}
	seen := map[string]bool{}
	numberTyped := 0
	for _, f := range d.Forms {
		for _, fl := range f.Fields {
			key := f.Key + "/" + fl.Number
			if fl.Type == "number" {
				t.Errorf("%s %q is still a number", key, fl.Label)
			}
			if fl.SheetType == "Number" {
				numberTyped++
			}
			if w, ok := want[key]; ok && fl.Format == w {
				seen[key] = true
			} else if fl.Format != "" {
				// Numbers repeat in the sheet (consultation 8 to 10 twice), so check the label too.
				if !ok || fl.Format != w {
					t.Errorf("%s %q has format %q, want %q", key, fl.Label, fl.Format, w)
				}
			}
		}
	}
	for key := range want {
		if !seen[key] {
			t.Errorf("%s has no format %q", key, want[key])
		}
	}
	// 16 of the 17 Number fields are identifiers; the 17th is the Mongolian home address, plain text.
	if numberTyped != 17 {
		t.Errorf("%d fields are typed Number in the sheet, want 17", numberTyped)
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
