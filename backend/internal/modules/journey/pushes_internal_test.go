package journey

import (
	"encoding/csv"
	"os"
	"slices"
	"strings"
	"testing"
)

// Every stage of the portal the app can hear about is either told to the student or silent, on purpose. When this
// fails, a stage was added or changed: decide which it is (dealPushes, or quiet() in crm/spa_steps.go) and list it.
func TestWhichStagesPush(t *testing.T) {
	silent := strings.Fields(`
		C3:NEW C3:LOSE
		C5:NEW C5:UC_QRD8L1 C5:UC_ACIQ3T C5:UC_EZBU1X C5:LOSE C5:UC_41CK1S C5:UC_LE4YAI
		C7:NEW C7:UC_CRYD6T C7:UC_5TDJ46 C7:LOSE C7:UC_V03C74 C7:UC_1AJE9D
		C9:NEW C9:UC_GUHVWY C9:UC_2V8BP4 C9:LOSE C9:UC_3PNRTD
		DT1042_19:NEW DT1042_19:PREPARATION DT1042_19:UC_JJ0W19 DT1042_19:UC_IVPHZN DT1042_19:UC_0CK6X6 DT1042_19:FAIL
		DT1042_21:UC_41LF8J DT1042_21:CLIENT DT1042_21:UC_8LXOR3
		DT1042_41:CLIENT DT1042_41:FAIL
		DT1042_43:NEW DT1042_43:UC_B2PLD6 DT1042_43:UC_NO8FO5 DT1042_43:UC_75D61X DT1042_43:UC_F7CJBG
		DT1042_43:UC_HV72R8 DT1042_43:UC_5XGBMF DT1042_43:UC_ZRMNIE DT1042_43:UC_95DQXS DT1042_43:FAIL DT1042_43:UC_11GMBR DT1042_43:SUCCESS
		DT1042_47:NEW DT1042_47:SUCCESS DT1042_47:FAIL
		DT1046_25:NEW DT1046_25:UC_67QD00 DT1046_25:UC_BKCXGD DT1046_25:UC_3V444Z DT1046_25:UC_4RXEOX
		DT1046_37:NEW DT1046_37:SUCCESS DT1046_37:FAIL
		DT1050_27:PREPARATION DT1050_27:UC_OW1CBD DT1050_27:UC_OLUV5K DT1050_27:UC_9RTVKX
		DT1050_33:UC_XU3GY2 DT1050_33:FAIL
		DT1038_15:NEW DT1038_15:PREPARATION DT1038_15:CLIENT DT1038_15:UC_CRC79P DT1038_15:FAIL
		DT1038_29:NEW DT1038_29:PREPARATION DT1038_29:CLIENT DT1038_29:UC_0UIEOA DT1038_29:FAIL
		DT1038_49:NEW DT1038_49:PREPARATION DT1038_49:CLIENT DT1038_49:UC_SXEF2R DT1038_49:FAIL
		DT1038_51:NEW DT1038_51:PREPARATION DT1038_51:CLIENT DT1038_51:UC_29SLL2 DT1038_51:FAIL
		DT1038_53:NEW DT1038_53:PREPARATION DT1038_53:CLIENT DT1038_53:UC_THTGLD DT1038_53:FAIL
		DT1038_55:NEW DT1038_55:PREPARATION DT1038_55:CLIENT DT1038_55:UC_TOD1DX DT1038_55:FAIL`)

	f, err := os.Open("../../../../docs/bitrix-architecture/stages.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]bool{}
	for _, row := range rows[1:] {
		et, cat, id, name := row[0], row[2], row[4], row[5]
		switch et {
		case "2":
			if cat == "0" || cat == "1" { // Bitrix24's default pipeline and the call centre: no app programme
				if _, ok := dealPushes[id]; ok {
					t.Errorf("%s (%s) pushes", id, name)
				}
				continue
			}
		case "1038", "1042", "1046", "1050":
		default:
			continue
		}
		known[id] = true
		_, pushes := dealPushes[id]
		if et != "2" {
			_, _, quiet, shown := spaPush(id)
			pushes = shown && !quiet
		}
		if want := !slices.Contains(silent, id); pushes != want {
			t.Errorf("%s (%s): pushes %v, want %v", id, name, pushes, want)
		}
	}
	for _, id := range silent {
		if !known[id] {
			t.Errorf("%s is not a stage in stages.csv", id)
		}
	}
	for id, p := range dealPushes {
		if p.title == "" || p.body == "" || p.route == "" {
			t.Errorf("dealPushes %s doesn't say what happened or where to go: %+v", id, p)
		}
		if !known[id] {
			t.Errorf("dealPushes has %s, which is not in stages.csv", id)
		}
	}
}
