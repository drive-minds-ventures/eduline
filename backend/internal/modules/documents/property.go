package documents

import (
	"fmt"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
)

// The papers for the property pledge contract (үл хөдлөх хөрөнгийн барьцааны гэрээ): D4 at 1.6.1 or 2.2, Soongsil's
// students at 1.6.1. Bitrix24 has no list for them. Staff type the owner, the address and the certificate number off
// them for the contract. They are kept here and never go to Bitrix24.

const propertyTitle = "Үл хөдлөх хөрөнгийн барьцаа"

// propertyNeeds is what the company's own e-mail asks of the property (data/emails/1042-477-0.html).
const propertyNeeds = `Хотод: орон сууц, граш бол талбай хамаарахгүй. Хашаа байшин бол 54 м² байшин, 500 м² газар.
Орон нутагт: орон сууц бол талбай хамаарахгүй. Хашаа байшин бол 65 м² байшин, 700 м² газар.
Өмчлөгч нь гэр бүлийн хүн байх албагүй. Солонгост суралцах оюутан өөрөө өмчлөгч байж болохгүй.`

// propertyLines: one set per student, whichever record asks for them.
func propertyLines() []Requirement {
	return []Requirement{
		{ID: appGroupID + ":propertyCertificate", Label: "Үл хөдлөх хөрөнгийн гэрчилгээ", Section: propertyTitle, Detail: propertyNeeds},
		{ID: appGroupID + ":propertyOwnerId", Label: "Өмчлөгчийн иргэний үнэмлэх", Section: propertyTitle,
			Detail: "Гэрчилгээнд бичигдсэн өмчлөгчийнх. Хоёр талыг нь илгээнэ үү."},
	}
}

// propertyGroups: the papers, while one of the student's records waits for them.
func propertyGroups(items []bxItem) []Group {
	for _, it := range items {
		if crm.AtPropertyStage(it.StageID) {
			return []Group{{ID: fmt.Sprintf("%d:%d", it.EntityTypeID, it.ID), Title: propertyTitle,
				Hint: "Гэрээг оффис дээр байгуулна. Өдрөө зөвлөхтэйгөө тохироорой.", Lines: propertyLines()}}
		}
	}
	return nil
}
