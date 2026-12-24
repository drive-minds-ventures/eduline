// Korean university names as the Seoul team writes them → the word their English name has in our lists. Only a first
// guess for the price list's import: the manager sees each pair and corrects it, and the saved list is what counts.
const WORDS: Record<string, string> = {
  가천: 'gachon', 가톨릭: 'catholicuniversityofkorea', 강동: 'gangdong', 강릉영동: 'gangneungyeongdong', 강원: 'kangwon', 강원도립: 'gangwonstate', 거제: 'geoje', 건국: 'konkuk',
  경기: 'kyonggi', 경남정보: 'kyungnamcollege', 경민: 'kyungmin', 경복: 'kyungbok', 경북: 'kyungpook', 경상국립: 'gyeongsang', 경인여: 'kyungin', 경희: 'kyunghee', 계명: 'keimyung',
  계명문화: 'keimyungcollege', 계원예술: 'kaywon', 고려: 'koreauniversity', 광운: 'kwangwoon', 광주: 'gwangju', 구미: 'gumi', 국립부경: 'pukyong', 국민: 'kookmin', 국제: 'kookje', 군장: 'kunjang', 김포: 'kimpo', 김해: 'gimhae',
  단국: 'dankook', 대구: 'daegu', 대구보건: 'daeguhealth', 대덕: 'daeduk', 대림: 'daelim', 대원: 'daewon', 대전: 'daejeon', 대진: 'daejin', 동강: 'donggang', 동국: 'dongguk', 동남보건: 'dongnamhealth', 동덕여: 'dongduk',
  동아: 'donga', 동아방송예술: 'dongainstituteofmedia', 동양미래: 'dongyangmirae', 동원: 'tongwon', 동의과학: 'dongeui', 동주: 'dongju', 두원공과: 'doowon', 마산: 'masan', 명지: 'myongjiuniversity', 명지전문: 'myongjicollege',
  목포과학: 'mokpo', 문경: 'munkyung', 배재: 'paichai', 백석문화: 'baekseok', 부산과학기술: 'busaninstituteofscience', 부산여: 'busanwomens', 부천: 'bucheon', 삼육보건: 'sahmyook', 서강: 'sogang', 서경: 'seokyeong',
  서영: 'seoyeong', 서울과기: 'seoultech', 서울: 'seoulnational', 서울시립: 'universityofseoul', 서울여: 'seoulwomens', 서울예술: 'seoulinstituteofthearts', 서일: 'seoil', 서정: 'seojeong', 선린: 'sunlin', 선문: 'sunmoon',
  성균관: 'sungkyunkwan', 성신여: 'sungshin', 세경: 'saekyung', 세종: 'sejong', 송곡: 'songgok', 송호: 'songho', 수성: 'suseong', 수원과학: 'suwonscience', 수원: 'universityofsuwon', 숙명여: 'sookmyung', 순천향: 'soonchunhyang',
  숭실: 'soongsil', 신구: 'shingu', 신라: 'silla', 신성: 'shinsung', 신안산: 'shinansan', 신한: 'shinhan', 아주: 'ajouuniversity', 아주자동차: 'ajoumotor', 안산: 'ansanuniversity', 안양: 'anyang', 여주: 'yeoju', 연성: 'yeonsung',
  연세: 'yonsei', 연암: 'yonam', 영남: 'yeungnam', 영진전문: 'yeungjin', 오산: 'osan', 용인예술과학: 'yonginarts', 우송정보: 'woosonginformation', 울산과학: 'ulsancollege', 웅진세무: 'woongjin', 원광: 'wonkwanguniversity',
  웨스트민스터대학원: 'westminster', 유원: 'u1', 유한: 'yuhan', 이화여: 'ewha', 인덕: 'induk', 인제: 'inje', 인천: 'incheonnational', 인천재능: 'jeiuniversity', 인하공업전문: 'inhatechnical', 인하: 'inhauniversity', 장안: 'jangan',
  전남과학: 'chunnamtechno', 전북: 'jeonbuk', 전주기전: 'jeonjukijeon', 전주비전: 'visioncollege', 제주관광: 'jejutourism', 제주한라: 'chejuhalla', 조선: 'chosun', 중앙: 'chungang', 차의과학: 'cha', 창원: 'changwon',
  청강문화산업: 'chungkang', 청운: 'chungwoon', 충남: 'chungnam', 충청: 'chungcheong', 카이스트: 'kaist', 칼빈: 'calvin', 포항: 'pohang', 한국관광: 'koreatourism', 한국영상: 'koreauniversityofmedia', 한국외국어: 'hankukuniversityofforeign',
  한국조지메이슨: 'georgemason', 한국항공: 'aerospace', 한국헨트: 'ghent', 한밭: 'hanbat', 한서: 'hanseo', 한성: 'hansung', 한양: 'hanyanguniversity', 한양여: 'hanyangwomens', 한영: 'hanyeong', 혜전: 'hyejeon', 호산: 'hosan', 호서: 'hoseo', 홍익: 'hongik',
};

/** "한양대(ERICA)" → the option that must be it, when exactly one fits. */
export function guessSchool(nameKo: string, options: { key: string; name: string }[]): string {
  const [, base, place = ''] = /^([^(]+)(?:\(([^)]*)\))?/.exec(nameKo.trim()) || [];
  if (!base) return '';
  const latin = /^[A-Z]{3,}/i.exec(base)?.[0].toLowerCase();
  const word = latin || WORDS[base.trim().replace(/대(학교)?$/, '')] || WORDS[base.trim()];
  if (!word) return '';
  let hits = options.filter((o) => o.key.includes(word));
  const campus = { erica: /erica|ansan/, 국제: /global|yongin|suwon/, 서울: /seoul/, 수원: /suwon|natural/, 자연: /natural|yongin/ }[place.toLowerCase()];
  if (hits.length > 1) hits = campus ? hits.filter((o) => campus.test(o.key)) : hits.filter((o) => !/erica|global|ansan|suwon|natural|campus/.test(o.key));
  return hits.length === 1 ? hits[0].key : '';
}
