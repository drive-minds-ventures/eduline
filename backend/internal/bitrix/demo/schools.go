package demo

import "strconv"

// realSchools are the other schools of Bitrix24's five school lists, with their real element in each: the prices of
// migration 00042 go by these. A running demo server has them (NewClientWith), tests don't. The demo's own few schools (portal.json.gz) keep their made-up elements.
var realSchools = []struct {
	name string
	ids  [5]int
}{
	{"Ajou Motor College", [5]int{1295, 1297, 1299, 1301, 1303}},
	{"Ajou University", [5]int{163, 237, 295, 353, 411}},
	{"Ansan University", [5]int{1337, 1361, 1385, 1409, 1433}},
	{"Busan University of Foreign Studies", [5]int{181, 255, 313, 371, 429}},
	{"Calvin University", [5]int{1235, 1237, 1239, 1241, 1243}},
	{"Chung-Ang University", [5]int{153, 227, 285, 343, 401}},
	{"Chungbuk Health & Science University", [5]int{1285, 1287, 1289, 1291, 1293}},
	{"Chungbuk National University", [5]int{187, 261, 319, 377, 435}},
	{"Chungcheong University", [5]int{1255, 1257, 1259, 1261, 1263}},
	{"Chungwoon University", [5]int{541, 543, 573, 575, 605}},
	{"Daegu University", [5]int{1327, 1349, 1373, 1397, 1421}},
	{"Dongguk University", [5]int{167, 241, 299, 357, 415}},
	{"Ewha Women's University", [5]int{531, 553, 563, 585, 595}},
	{"George Mason University Korea", [5]int{1323, 1345, 1369, 1393, 1417}},
	{"Ghent University Global Campus", [5]int{1325, 1347, 1371, 1395, 1419}},
	{"Hankuk University of Foreign Studies", [5]int{1329, 1351, 1375, 1399, 1423}},
	{"Hanseo University", [5]int{199, 273, 331, 389, 447}},
	{"Hansung University", [5]int{1335, 1359, 1383, 1407, 1431}},
	{"Hanyang University / ERICA campus", [5]int{149, 269, 327, 385, 443}},
	{"Hanyang University / Seoul campus", [5]int{147, 221, 279, 337, 395}},
	{"Hosan University", [5]int{1341, 1365, 1389, 1413, 1437}},
	{"Induk University", [5]int{211, 519, 521, 523, 525}},
	{"Jangan University", [5]int{209, 1227, 1229, 1231, 1233}},
	{"KAIST", [5]int{1305, 1307, 1309, 1311, 1313}},
	{"Keimyung University", [5]int{183, 257, 315, 373, 431}},
	{"Konkuk University", [5]int{159, 233, 291, 349, 407}},
	{"Kookmin University", [5]int{533, 551, 565, 583, 597}},
	{"Korea Aerospace University", [5]int{205, 511, 513, 515, 517}},
	{"Kunjang University", [5]int{1275, 1277, 1279, 1281, 1283}},
	{"Kwangwoon University", [5]int{539, 545, 571, 577, 603}},
	{"Kyonggi University", [5]int{1339, 1363, 1387, 1411, 1435}},
	{"Kyung Hee University", [5]int{169, 243, 301, 359, 417}},
	{"Kyung In Women's University", [5]int{215, 1353, 1377, 1401, 1425}},
	{"Sejong University", [5]int{535, 549, 567, 581, 599}},
	{"Seojeong University", [5]int{1245, 1247, 1249, 1251, 1253}},
	{"Seoul National University", [5]int{191, 265, 323, 381, 439}},
	{"Seoul National University of Science and Technology", [5]int{195, 1315, 497, 499, 501}},
	{"Seoul Theological University", [5]int{173, 247, 305, 363, 421}},
	{"Seoul Women's University", [5]int{177, 251, 309, 367, 425}},
	{"Seoyeong University", [5]int{1343, 1367, 1391, 1415, 1439}},
	{"Shinansan University", [5]int{207, 1219, 1221, 1223, 1225}},
	{"Shinhan University", [5]int{201, 275, 333, 391, 449}},
	{"Silla University", [5]int{185, 259, 317, 375, 433}},
	{"Sookmyung Women's University", [5]int{179, 253, 311, 369, 427}},
	{"Soongsil University", [5]int{537, 547, 569, 579, 601}},
	{"Sungkyunkwan University", [5]int{529, 555, 561, 587, 593}}, // no price in the table
	{"Sungkyunkwan University / Seoul campus", [5]int{155, 229, 287, 345, 403}},
	{"Sungkyunkwan University / Suwon campus", [5]int{157, 231, 289, 347, 405}},
	{"Sungshin Women's University", [5]int{203, 223, 281, 339, 397}},
	{"Suwon Science College", [5]int{1333, 1357, 1381, 1405, 1429}},
	{"The Catholic University of Korea", [5]int{197, 271, 329, 387, 445}},
	{"University of Seoul", [5]int{171, 245, 303, 361, 419}},
	{"University of Suwon", [5]int{1331, 1355, 1379, 1403, 1427}},
	{"Yeungnam University", [5]int{189, 263, 321, 379, 437}},
	{"Yewon Arts University", [5]int{213, 503, 505, 507, 509}},
	{"Yonsei University", [5]int{527, 557, 559, 589, 591}},
}

// choiceLists are the lists of the five choices, first to fifth.
var choiceLists = [5]int{37, 39, 41, 43, 45}

type element struct{ id, name string }

// elements are a list's elements. The demo numbers a list's own from its id: 4701 is list 47's first.
func (p *Portal) elements(iblock int) []element {
	names := p.list(iblock)
	out := make([]element, 0, len(names))
	for i, n := range names {
		out = append(out, element{strconv.Itoa(iblock*100 + i + 1), n})
	}
	for slot, l := range choiceLists {
		if !p.allSchools || l != iblock || len(out) == 0 {
			continue
		}
		last := out[len(out)-1] // "Бусад" stays at the end
		out = out[:len(out)-1]
		for _, s := range realSchools {
			out = append(out, element{strconv.Itoa(s.ids[slot]), s.name})
		}
		out = append(out, last)
	}
	return out
}

// elementName is the name of an element of a list, "" when it has none.
func (p *Portal) elementName(iblock int, id string) string {
	for _, e := range p.elements(iblock) {
		if e.id == id {
			return e.name
		}
	}
	return ""
}
