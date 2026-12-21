package crm

// D4 language students, "3. СОЛОНГОС ЯВАХ" (SPA 1042 Хэлний бэлтгэл, pipeline 41): the flight, the advice before the
// border, the SIM card and the pick-up in Korea. Replaces Bitrix24 robot templates 515, 531, 533, 535 and 649.

// Their options.
const (
	pickupYes = 1737 // Тосох үйлчилгээнд хамрагдах эсэх: Тийм
	simYes    = 2151 // СИМ КАРТ АВАХ ЭСЭХ: ТИЙМ
)

// Times worked out from the flight (21600: Ulaanbaatar's offset, as Bitrix24 writes it).
const (
	dayBeforeFlight = `=settime(dateadd({=Document:UF_CRM_9_1788082672},"-1d"), 10, 0, 21600)` // 10:00 the day before
	dayAfterFlight  = `=settime(dateadd({=Document:UF_CRM_9_1788082672},"1d"), 9, 0, 21600)`   // 09:00 the day after
)

// d4ArrivalCheck: at 09:00 the day after the flight, a to-do to check the student arrived, once per student (the
// flag stays set). Three stages run it, each on its own line.
func d4ArrivalCheck(x *robot) error {
	if ok, err := x.WaitUntil("arrival-pause", dayAfterFlight); err != nil || !ok {
		return err
	}
	if !firstHolds(x, "arrival-check?", !x.Empty(f1042FlightAt) && notYet(x, f1042ArrivalNoted)) {
		return nil
	}
	if err := x.Todo("arrival-todo", "Ирсэн эсэхийг шалгана уу: [url={=Document:URL}]{=Document:TITLE}[/url] өчигдөр "+
		"({=Document:UF_CRM_9_1788082672}, {=Document:UF_CRM_9_1788082690}) Солонгос руу нисэх байсан. Оюутантай холбогдож, "+
		"ирсэн бол картын \"⭐ Солонгос явсан эсэх\"-г Тийм болгоно уу (Солонгос явсан шат руу шилжинэ). Явахаа больсон бол Үгүй.", 0); err != nil {
		return err
	}
	return x.Set("arrival-todo-sent", map[string]any{f1042ArrivalNoted: "Y"})
}

func init() { codePipelines = append(codePipelines, d4Going) }

var d4Going = codePipeline{EntityTypeID: 1042, CategoryID: 41, Name: "3. СОЛОНГОС ЯВАХ", Stages: []codeStage{
	// Солонгос явсан: the student copied into 4. СОЛОНГОСТ БАЙГАА ОЮУТНУУД at 1-р улирал.
	{Stage: "DT1042_41:SUCCESS", Template: 515, Run: func(x *robot) error {
		return x.Copy("in-korea-copy", "{=Document:TITLE}", 43, "DT1042_43:NEW", nil)
	}},
	// 3.1. НИСЛЭГИЙН ӨДӨР: a to-do when the flight time or ticket is missing, else the "flight confirmed" e-mail; a day
	// before the flight, on to 3.2.1.
	{Stage: "DT1042_41:PREPARATION", Template: 531, Run: func(x *robot) error {
		complete := !x.Empty(f1042FlightAt) && !x.Empty(f1042TicketFile)
		if firstHolds(x, "flight-missing?", !complete) {
			if err := x.Todo("flight-missing-todo", "Нислэгийн мэдээлэл дутуу байна: [url={=Document:URL}]{=Document:TITLE}[/url]. "+
				"\"Нислэгийн өдөр цаг\", \"Нислэгийн дугаар\", \"Онгоцны тийз - File\" талбарыг бөглөөд, имейл болон сануулга "+
				"явуулахын тулд картыг өөр шат руу шилжүүлээд 3.1 руу буцааж оруулна уу.", 0); err != nil {
				return err
			}
		}
		if firstHolds(x, "flight-complete?", complete) {
			if err := x.Email("flight-email", "1042-531-0"); err != nil {
				return err
			}
		}
		if ok, err := x.WaitUntil("day-before-pause", dayBeforeFlight); err != nil || !ok {
			return err
		}
		if firstHolds(x, "has-flight?", !x.Empty(f1042FlightAt)) {
			return x.Move("to-border-advice", "DT1042_41:UC_605N4R")
		}
		return nil
	}},
	// 3.2.2. СИМ КАРТ ХОЛБОХ: the student copied into 5. СОЛОНГОС ДУГААР; the arrival check.
	{Stage: "DT1042_41:CLIENT", Template: 533, Run: func(x *robot) error {
		if err := x.Copy("phone-copy", "{=Document:TITLE}", 47, "DT1042_47:NEW", nil); err != nil {
			return err
		}
		return d4ArrivalCheck(x)
	}},
	// 3.3. ТОСОХ ҮЙЛЧИЛГЭЭНД ХАМРАГДАХ: the arrival check.
	{Stage: "DT1042_41:NEW", Template: 535, Run: d4ArrivalCheck},
	// 3.2.1 ХИЛЭЭР ГАРАХ ЗӨВЛӨГӨӨ: the advice e-mail, with or without the pick-up; on to 3.2.2 when the student takes a
	// SIM card; else the arrival check.
	{Stage: "DT1042_41:UC_605N4R", Template: 649, Run: func(x *robot) error {
		pickup := x.Is(f1042Pickup, pickupYes)
		if firstHolds(x, "pickup?", pickup) {
			if err := x.Email("advice-pickup-email", "1042-649-0"); err != nil {
				return err
			}
		}
		if firstHolds(x, "no-pickup?", !pickup) {
			if err := x.Email("advice-email", "1042-649-1"); err != nil {
				return err
			}
		}
		if firstHolds(x, "sim-card?", x.Is(f1042SimCard, simYes)) {
			if err := x.Move("to-sim-card", "DT1042_41:CLIENT"); err != nil {
				return err
			}
		}
		return d4ArrivalCheck(x)
	}},
}}
