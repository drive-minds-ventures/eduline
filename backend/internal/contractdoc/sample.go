package contractdoc

import (
	"maps"
	"time"
)

// sample: made-up values for the contracts' placeholders, for demo and test students, whose records hold only a name
// and a phone. A test contract then reads like a signed one, with nothing blank, and says ТЕСТ where a real one would
// have an identity number.
var sample = map[string]string{
	"AssignedName": "test Зөвлөх",

	"ContactLastName": "Тест", "ContactName": "Сурагч", "ContactPhone": "+976 99000001", "ContactPhoneAnother": "+976 99000002",
	"ContactEmail": "test@example.com", "Contactlmol": "facebook.com/test.eduline", "ContactAddress": "Улаанбаатар хот, тест хаяг",
	"ContactUfCrm1779882720": "ТЕСТ00000000", // Регистрийн дугаар
	"ContactUfCrm1779882735": "TEST0000000",  // Гадаад паспортын дугаар
	"CompanyPhone":           "+976 99000003", "CompanyPhoneAnother": "+976 99000004", "Companylmol": "facebook.com/test.parent",

	"UfCrm1795359989":     "Gachon University болон Inha University", // Гэрээний сургуулиуд (53, 61)
	"UfCrm1787655271":     "Gachon University",                       // Сонгосон сургууль (55)
	"UfCrm1785654583":     "2027",
	"UfCrm1785654620":     "Хавар",
	"UfCrm1789377157591":  "385,000₮", // Бүртгэлийн хураамжийн төрөл (61)
	"UfCrm1787840057199":  "330,000₮", // Бүртгэлийн хураамжийн төрөл (55)
	"UfCrm1790518341559":  "Шинэ гэрээ",
	"UfCrm1779887855":     "Үгүй",
	"UfCrm1779949846":     "Үгүй",
	"UfCrm1792212830688":  "Үгүй",
	"UfCrm1779950008":     "Гадаад хэл – Академи",
	"UfCrm1782110589":     "12-р анги",       // the student's school year (63)
	"UfCrm1791775656":     "Үндсэн хөтөлбөр", // Элсэж буй ангийн төрөл
	"UfCrm1781515601":     "1-A",
	"UfCrm1791776987":     "Да, Лх, Ба 10:00–12:00",
	"UfCrm1791776373":     "Төв салбар",
	"UfCrm1782108767Name": "test Багш",
}

// sampleFee: the fee a test contract names, by template: 53 is in won, the others in tögrög.
var sampleFee = map[string][2]string{"53": {"300000", "300,000"}, "55": {"330000", "330,000"}, "61": {"385000", "385,000"}, "63": {"330000", "330,000"}}

// Sample is the made-up values for one template's contract of that date, with what is known about the student (known,
// empty values aside) in their place.
func Sample(template string, at time.Time, known map[string]string) map[string]string {
	v := maps.Clone(sample)
	fee := sampleFee[template]
	v["TotalRaw"], v["OpportunityAccount"] = fee[0], fee[1]
	v["DateCreate"], v["DateCreate~Y"], v["Id"] = at.Format("2006.01.02"), at.Format("2006"), "ТЕСТ-000001"
	v["UfCrm1782108610"] = at.Format("2006.01.02") // Гэрээ эхлэх хугацаа
	for k, s := range known {
		if s != "" {
			v[k] = s
		}
	}
	return v
}

// Blank is what a real contract prints where nothing is known, and for a line that doesn't apply.
const Blank = "-"

// Real is the values for one template's contract of a real student, of that date: what is known, and Blank for the
// rest. Never made-up ones.
func Real(paras []Para, at time.Time, known map[string]string) map[string]string {
	v := map[string]string{}
	for _, name := range Placeholders(paras) {
		v[name] = Blank
	}
	v["DateCreate"], v["DateCreate~Y"] = at.Format("2006.01.02"), at.Format("2006")
	for k, s := range known {
		if s != "" {
			v[k] = s
		}
	}
	return v
}
