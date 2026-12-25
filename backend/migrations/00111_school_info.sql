-- What our staff and the robots need to know about each school, kept per school and edited in the dashboard (Сургуулийн
-- мэдээлэл). It was fixed in the code before: postal addresses, application links, interviews, visa types, how tuition
-- is paid, the D4 rounds. The rows below are those values, with the known mistakes put right:
--   * Keimyung had Silla's address: empty until someone types it.
--   * Sunmoon's 4th-choice students got Silla's address (Silla's step checked Sunmoon's list element).
--   * Seoul Tech's 2nd-choice element was 495 at some steps and 1315 at another: both are its own.
--   * Inha's round 1 got round 2's dates.
--   * The Catholic University's master's link was only set when a student's 2nd and 3rd choices were both it (Seoul).
--   * The University of Seoul's master's link differed between the two D2 teams: the Mongolian team's is kept.
--   * Dongguk (D4) was marked "no interview" while its students waited at the interview step: it interviews.
-- +goose Up
create table app.school_info (
  id         uuid primary key default gen_random_uuid(),
  name       text not null unique check (name <> ''),
  school_id  uuid references app.schools (id) on delete set null, -- the same school in the student app
  teams      text[] not null default '{}',  -- d2kr, d2mn, d4mn: which teams send students there
  -- How Bitrix24 names it: its elements in the school lists (ids are unique across lists), and its option in "ҮНДСЭН
  -- АНГИЙН ИХ СУРГУУЛЬ" (UF_CRM_11_1792010235851) and "ҮНДСЭН АНГИЙН СОНГОСОН СУРГУУЛЬ" (UF_CRM_13_1791997308), 0 for
  -- none. A school without list elements goes by its name.
  bitrix_ids    int[] not null default '{}',
  bitrix_uni    int not null default 0,
  bitrix_chosen int not null default 0,
  created_by uuid references app.accounts (id) on delete set null,
  created_at timestamptz not null default now()
);

-- One small part of it, edited and approved on its own. team '' = the same for everyone, 'd2' = for both D2 teams. What value holds is in
-- internal/schoolinfo. source: seed (what the code had), person.
create table app.school_info_sections (
  info_id    uuid not null references app.school_info (id) on delete cascade,
  team       text not null default '' check (team in ('', 'd2', 'd2mn', 'd4mn')),
  section    text not null check (section in ('programs', 'address', 'notes', 'steps', 'online', 'visa', 'payment', 'rounds')),
  value      jsonb not null,
  source     text not null default 'person' check (source in ('seed', 'person')),
  updated_by uuid references app.accounts (id) on delete set null,
  updated_at timestamptz not null default now(),
  primary key (info_id, team, section)
);

-- +goose StatementBegin
create temporary table seed on commit drop as
  select x from jsonb_array_elements($seed$[
{"name":"Hanyang University / Seoul campus","norm":"hanyangseoul","uni":2505,"chosen":2367,"ids":[147,221,279,337,395,609],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["","address",{"address":"(04763) 서울시 성동구 왕십리로 222 한양대학교 국제관 218호 국제입학팀","office":"한양대학교 국제입학팀","phone":"82-2-2220-2445"}],
  ["d2","online",{"links":{"bachelor":"https://www.jinhakapply.com/","master":"https://www.jinhakapply.com/"}}],
  ["d2mn","visa",{"types":{"*":"top"}}],
  ["d4mn","online",{"online":"yes","links":{"*":"https://portal.hanyang.ac.kr/haksa/wons/wonsH.do?yim=1#!Q09OVFJPTExFUiRAXiNoeWluQ29udGVudHMkQF5sb2dpblluPTAmbG9jYWxlPSYkQF4vaGFrc2Evd29ucy9qaXdvbkFubmFlLmRv"}}],
  ["d4mn","payment",{"pay":"paper","room":"low"}],
  ["d4mn","rounds",{"rounds":[{"intake":"2026-12","n":1,"key":"HANYANG-SEOUL-D4-2026-12-R1"}]}]]},
{"name":"Hanyang University / ERICA campus","norm":"hanyangerica","uni":2507,"chosen":2369,"ids":[149,269,327,385,443,657],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["","address",{"address":"대한민국 안산시  상록구 한양대학로 55 한양대학교 행복복지관 3층 국제팀","office":"한양대학교 국제팀","phone":"82-31-400-4912"}],
  ["d2","online",{"links":{"bachelor":"https://www.jinhakapply.com/","master":"https://www.jinhakapply.com/"}}],
  ["d2","steps",{"interview":{"bachelor":"no","master":"yes"}}],
  ["d2mn","visa",{"types":{"*":"paper"}}],
  ["d4mn","online",{"online":"no"}],
  ["d4mn","steps",{"interview":{"*":"no"}}],
  ["d4mn","payment",{"pay":"paper","room":"good"}],
  ["d4mn","rounds",{"rounds":[{"intake":"2026-12","n":1,"key":"HANYANG-ERICA-D4-2026-12-R1"}]}]]},
{"name":"Korea University","norm":"korea","uni":2527,"chosen":2389,"ids":[151,225,283,341,399,613],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["","address",{"address":"(02841) 서울특별시 성북구 안암로 145 고려대학교 동원글로벌리더십홀 301호","office":"고려대학교 국제처 국제교육팀","phone":"82-2-3290-5156"}],
  ["d2","online",{"links":{"bachelor":"https://www.uwayapply.com/main.htm","master":"https://graduate2.korea.ac.kr/main/main.html"}}],
  ["d2","steps",{"interview":{"bachelor":"no","master":"no"}}],
  ["d2mn","visa",{"types":{"*":"top"}}],
  ["d4mn","online",{"online":"yes","links":{"*":"https://klc.korea.ac.kr/klckor/course/regular_intro.do"}}],
  ["d4mn","steps",{"interview":{"*":"no"}}],
  ["d4mn","payment",{"pay":"flywire_or_account","room":"low"}],
  ["d4mn","rounds",{"rounds":[{"intake":"2026-12","n":1,"key":"KOREA-D4-2026-12-R1"}]}]]},
{"name":"Chung-Ang University","norm":"chungang","uni":2487,"chosen":2349,"ids":[153,227,285,343,401,615],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["","address",{"address":"(06974) 서울시 동작구 흑석로 84 (흑석동 221) 중앙대학교 310관 (100주년 기념관) 2층","office":"중앙대학교 국제교류팀","phone":"82-02-820-6575"}],
  ["d2","online",{"links":{"bachelor":"http://korean.cau.ac.kr/apply","master":"http://korean.cau.ac.kr/apply"}}],
  ["d2","steps",{"interview":{"bachelor":"no","master":"yes"}}],
  ["d2mn","visa",{"types":{"*":"top"}}],
  ["d4mn","online",{"online":"yes","links":{"*":"https://korean.cau.ac.kr/apply/index.php?mid=P00&lang=ko"}}],
  ["d4mn","steps",{"interview":{"*":"no"}}],
  ["d4mn","payment",{"pay":"flywire_or_account","room":"low"}],
  ["d4mn","rounds",{"rounds":[{"intake":"2026-12","n":1,"key":"CHUNGANG-D4-2026-12-R1"},{"intake":"2026-12","n":2,"key":"CHUNGANG-D4-2026-12-R2"},{"intake":"2026-12","n":3,"key":"CHUNGANG-D4-2026-12-R3"}]}]]},
{"name":"Sungkyunkwan University / Seoul campus","norm":"sungkyunkwanseoul","uni":2559,"chosen":2421,"ids":[155,229,287,345,403,617],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["d2mn","visa",{"types":{"*":"top"}}],
  ["d4mn","online",{"online":"yes","links":{"*":"https://kingoinfo.skku.edu/gaia/nxui/outdex.html?language=EN&menuId=NHSLK010101M"}}],
  ["d4mn","steps",{"interview":{"*":"no"}}],
  ["d4mn","payment",{"pay":"email_account","room":"none"}],
  ["d4mn","rounds",{"rounds":[{"intake":"2026-12","n":1,"key":"SKKU-SEOUL-D4-2026-12-R1"}]}]]},
{"name":"Sungkyunkwan University / Suwon campus","norm":"sungkyunkwansuwon","uni":2561,"chosen":2423,"ids":[157,231,289,347,405,619],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["d2mn","visa",{"types":{"*":"top"}}],
  ["d4mn","online",{"online":"yes","links":{"*":"https://kingoinfo.skku.edu/gaia/nxui/outdex.html?language=EN&menuId=NHSLK010101M"}}],
  ["d4mn","steps",{"interview":{"*":"no"}}],
  ["d4mn","payment",{"pay":"email_account","room":"low"}],
  ["d4mn","rounds",{"rounds":[{"intake":"2026-12","n":1,"key":"SKKU-SUWON-D4-2026-12-R1"}]}]]},
{"name":"Konkuk University","norm":"konkuk","uni":2521,"chosen":2383,"ids":[159,233,291,349,407,621],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["","address",{"address":"(05029) 서울특별시 광진구 능동로 120 건국대학교 법학관(8번 건물) 105호 외국인학생센터","office":"건국대학교 국제처","phone":"82-02-2049-6202"}],
  ["d2","online",{"links":{"bachelor":"https://www.ek-apply.com/ku/","master":"https://www.ek-apply.com/ku/"}}],
  ["d2","steps",{"interview":{"bachelor":"no","master":"yes"}}],
  ["d2mn","visa",{"types":{"*":"top"}}],
  ["d4mn","online",{"online":"yes","links":{"*":"https://www.eformsign.com/eform/document/external_user_view_service.html?company_id=751721d109f7474c91b23c7b294d8370&template_id=1d2d7c8e16774cf2b1d1f6e022f941c5&recipient&country_code=kr&fbclid=IwY2xjawPtLbdleHRuA2FlbQIxMAABHW142lv45UaIFNcswaUUnO8BRBxMlhUt7YpxLxzyGWwDwI_wTorOELc8-g_aem_7vJqDOQZD1SIKOx5uSvG4g"}}],
  ["d4mn","steps",{"interview":{"*":"yes"}}],
  ["d4mn","payment",{"pay":"paper","room":"good"}],
  ["d4mn","rounds",{"rounds":[{"intake":"2026-12","n":1,"key":"KONKUK-D4-2026-12-R1"}]}]]},
{"name":"Inha University","norm":"inha","uni":2513,"chosen":2375,"ids":[161,235,293,351,409,623],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["","address",{"address":"(22212) 인천광역시 미추홀구 인하로 100 인하대학교 김현태 인하드림센터 5층 국제입학팀 외국인 특별전형 담당자 앞","office":"인하대학교 국제입학팀","phone":"032-860-8609"}],
  ["d2","online",{"links":{"bachelor":"https://internationalcenter.inha.ac.kr","master":"https://internationalcenter.inha.ac.kr"}}],
  ["d2","steps",{"interview":{"bachelor":"no","master":"yes"}}],
  ["d2mn","visa",{"types":{"*":"top"}}],
  ["d4mn","online",{"online":"no"}],
  ["d4mn","steps",{"interview":{"*":"no"}}],
  ["d4mn","payment",{"pay":"paper","room":"good"}],
  ["d4mn","rounds",{"rounds":[{"intake":"2026-12","n":1,"key":"INHA-D4-2026-12-R1"},{"intake":"2026-12","n":2,"key":"INHA-D4-2026-12-R2"}]}]]},
{"name":"Ajou University","norm":"ajou","uni":2481,"chosen":2343,"ids":[163,237,295,353,411,625],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["","address",{"address":"16499 경기도 수원시 영통구 월드컵로 206 율곡관 153","office":"아주대학교 유학생입학팀","phone":"82-31-219-2925"}],
  ["d2mn","visa",{"types":{"*":"top"}}],
  ["d4mn","online",{"online":"yes"}],
  ["d4mn","steps",{"interview":{"*":"no"}}]]},
{"name":"Hongik University","norm":"hongik","uni":2509,"chosen":2371,"ids":[165,239,297,355,413,627],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["d2","online",{"links":{"bachelor":"http://www.jinhak.com","master":"http://www.jinhak.com"}}],
  ["d2","steps",{"interview":{"bachelor":"no","master":"no"}}],
  ["d2mn","visa",{"types":{"*":"top"}}],
  ["d4mn","online",{"online":"no"}],
  ["d4mn","steps",{"interview":{"*":"yes"}}],
  ["d4mn","payment",{"pay":"paper","room":"none"}],
  ["d4mn","rounds",{"rounds":[{"intake":"2026-12","n":1,"key":"HONGIK-D4-2026-12-R1"}]}]]},
{"name":"Dongguk University","norm":"dongguk","uni":2497,"chosen":2359,"ids":[167,241,299,357,415,629],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["","address",{"address":"(04620) 서울특별시 중구 필동로 1길 30 동국대학교 신공학관 9층 9139호 글로벌학생팀","office":"동국대학교 글로벌학생팀","phone":"82-02-2260-4944"}],
  ["d2","online",{"links":{"bachelor":"http://www.jinhak.com","master":"http://www.jinhak.com"}}],
  ["d2mn","visa",{"types":{"*":"top"}}],
  ["d4mn","online",{"online":"yes","links":{"*":"https://support.dongguk.edu/unis/index.do?t=5653394862446C315A473131566E527064573535626C553064556B7A4B3239575456645A52465A6C546E70334B7A45724D45786C655778754D3049335748687A0D0A626B35575643397656464176636A52486130526E55673D3D"}}],
  ["d4mn","steps",{"interview":{"*":"yes"}}],
  ["d4mn","payment",{"pay":"paper","room":"low"}],
  ["d4mn","rounds",{"rounds":[{"intake":"2026-12","n":1,"key":"DONGGUK-D4-2026-12-R1"}]}]]},
{"name":"Kyung Hee University","norm":"kyunghee","uni":2533,"chosen":2395,"ids":[169,243,301,359,417,631],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["","address",{"address":"(02477) 서울특별시 동대문구 경희대로 26 경희대학교 청운관 1층 학생생활지원 ZONE 글로벌입학팀","office":"경희대학교 글로벌입학팀","phone":"82-2-961-9286"}],
  ["d2","online",{"links":{"bachelor":"https://www.uwayapply.com/main.htm","master":"https://www.uwayapply.com/main.htm"}}],
  ["d2mn","visa",{"types":{"*":"top"}}],
  ["d4mn","online",{"online":"yes"}],
  ["d4mn","steps",{"interview":{"*":"no"}}],
  ["d4mn","payment",{"room":"low"}]]},
{"name":"University of Seoul","norm":"seoul","uni":2569,"chosen":2431,"ids":[171,245,303,361,419,633],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["","address",{"address":"(02504) 서울특별시 동대문구 서울시립대로 163 서울시립대학교 대학본부 506호 국제처 학부 외국인특별전형 담당자 앞","office":"서울시립대학교 국제처","phone":"82-02-6490-6659"}],
  ["d2","online",{"links":{"bachelor":"https://studyinkorea.go.kr/ko/main.do","master":"http://www.jinhak.com"}}],
  ["d2","steps",{"interview":{"bachelor":"no","master":"yes"}}],
  ["d2mn","visa",{"types":{"*":"top"}}],
  ["d4mn","online",{"online":"yes","links":{"*":"https://uosklcp.uway.com/uosklcp/apply/login"}}],
  ["d4mn","steps",{"interview":{"*":"no"}}]]},
{"name":"Seoul Theological University","norm":"seoultheological","uni":2545,"chosen":2407,"ids":[173,247,305,363,421,635],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["d2mn","visa",{"types":{"*":"top"}}],
  ["d4mn","online",{"online":"yes","links":{"*":"https://klei.stu.ac.kr/application/?fbclid=IwZXh0bgNhZW0CMTAAAR2KAKKlzApUXhlET9n_FzS8D-3zh_i7jhrjOD7DYT_YrbHy3T9YjDLFUs0_aem_yeZRiZU_8QiQs33PA796_g"}}],
  ["d4mn","steps",{"interview":{"*":"no"}}]]},
{"name":"Sunmoon University","norm":"sunmoon","uni":2565,"chosen":2427,"ids":[175,249,307,365,423,637],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["","address",{"address":"(31460) 충남 아산시 탕정면 선문로 221번길 70본관 117호","office":"선문대학교 글로벌입학팀","phone":"82-041-530-2090"}],
  ["d2","online",{"links":{"bachelor":"https://ilove.sunmoon.ac.kr/main.do","master":"https://www.uwayapply.com/main.htm"}}],
  ["d2mn","visa",{"types":{"*":"top"}}],
  ["d4mn","online",{"online":"no","links":{"*":"https://smukli.uway.com/smukli/apply/appls"}}],
  ["d4mn","steps",{"interview":{"*":"yes"}}],
  ["d4mn","payment",{"pay":"paper"}],
  ["d4mn","rounds",{"rounds":[{"intake":"2026-12","n":1,"key":"SUNMOON-D4-2026-12-R1"}]}]]},
{"name":"Seoul Women's University","norm":"seoulwomens","uni":2547,"chosen":2409,"ids":[177,251,309,367,425,639],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["d2","online",{"links":{"bachelor":"https://enter.jinhakapply.com/","master":"https://enter.jinhakapply.com/"}}],
  ["d2","steps",{"interview":{"bachelor":"no","master":"no"}}],
  ["d2mn","visa",{"types":{"*":"top"}}],
  ["d4mn","online",{"online":"no"}],
  ["d4mn","steps",{"interview":{"*":"no"}}],
  ["d4mn","payment",{"pay":"flywire","room":"low"}],
  ["d4mn","rounds",{"rounds":[{"intake":"2026-12","n":1,"key":"SWU-D4-2026-12-R1"}]}]]},
{"name":"Sookmyung Women's University","norm":"sookmyungwomens","uni":2555,"chosen":2417,"ids":[179,253,311,369,427,641],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["","address",{"address":"(04310) 서울시 용산구 청파로 47길 100 숙명여자대학교 백주년기념관 106호","office":"숙명여자대학교 국제입학팀 학부 담당자 앞","phone":"82-2-710-9813"}],
  ["d2","online",{"links":{"bachelor":"https://enter.jinhakapply.com/","master":"https://enter.jinhakapply.com/"}}],
  ["d2","steps",{"interview":{"bachelor":"no","master":"yes"}}],
  ["d2mn","visa",{"types":{"*":"top"}}],
  ["d4mn","online",{"online":"yes"}],
  ["d4mn","steps",{"interview":{"*":"no"}}],
  ["d4mn","payment",{"pay":"paper"}]]},
{"name":"Busan University of Foreign Studies","norm":"busanforeignstudies","uni":2483,"chosen":2345,"ids":[181,255,313,371,429,643],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["d2mn","visa",{"types":{"*":"top"}}],
  ["d4mn","online",{"online":"yes"}],
  ["d4mn","steps",{"interview":{"*":"no"}}],
  ["d4mn","payment",{"pay":"paper","room":"low"}],
  ["d4mn","rounds",{"rounds":[{"intake":"2026-12","n":1,"key":"BUFS-D4-2026-12-R1"}]}]]},
{"name":"Keimyung University","norm":"keimyung","uni":2519,"chosen":2381,"ids":[183,257,315,373,431,645],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["","address",{"office":"계명대학교 국제협력팀","phone":"82-053-580-6557"}],
  ["d2mn","visa",{"types":{"*":"top"}}],
  ["d4mn","online",{"online":"no"}],
  ["d4mn","steps",{"interview":{"*":"yes"}}],
  ["d4mn","payment",{"pay":"paper","room":"low"}],
  ["d4mn","rounds",{"rounds":[{"intake":"2026-12","n":1,"key":"KEIMYUNG-D4-2026-12-R1"}]}]]},
{"name":"Silla University","norm":"silla","uni":2553,"chosen":2415,"ids":[185,259,317,375,433,647],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["","address",{"address":"(46958) 한국 부산광역시 사상구 백양대로 700번길 140(괘동) 신라대학교 국제교육관 316호, 국제교류팀","office":"신라대학교 국제교류팀","phone":"82-051-999-5511"}],
  ["d2","online",{"links":{"bachelor":"https://enter.jinhakapply.com/","master":"http://www.jinhak.com"}}],
  ["d2","steps",{"interview":{"bachelor":"no","master":"yes"}}],
  ["d2mn","visa",{"types":{"*":"paper","master":"evisa"}}],
  ["d4mn","online",{"online":"no"}],
  ["d4mn","steps",{"interview":{"*":"no"}}],
  ["d4mn","payment",{"pay":"paper","room":"good"}],
  ["d4mn","rounds",{"rounds":[{"intake":"2026-12","n":1,"key":"SILLA-D4-2026-12-R1"}]}]]},
{"name":"Chungbuk National University","norm":"chungbuknational","uni":2491,"chosen":2353,"ids":[187,261,319,377,435,649],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["d2mn","visa",{"types":{"*":"paper","doctor":"evisa","master":"evisa"}}],
  ["d4mn","online",{"online":"no"}],
  ["d4mn","steps",{"interview":{"*":"no"}}],
  ["d4mn","payment",{"pay":"paper","room":"good"}],
  ["d4mn","rounds",{"rounds":[{"intake":"2026-12","n":1,"key":"CHUNGBUK-D4-2026-12-R1"}]}]]},
{"name":"Yeungnam University","norm":"yeungnam","uni":2571,"chosen":2433,"ids":[189,263,321,379,437,651],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["d2","online",{"links":{"bachelor":"https://www.uwayapply.com/","master":"http://engraduate.yu.ac.kr/"}}],
  ["d2","steps",{"interview":{"bachelor":"no","master":"yes"}}],
  ["d2mn","visa",{"types":{"*":"paper"}}],
  ["d4mn","online",{"online":"no"}],
  ["d4mn","steps",{"interview":{"*":"no"}}],
  ["d4mn","payment",{"pay":"paper","room":"good"}],
  ["d4mn","rounds",{"rounds":[{"intake":"2026-12","n":1,"key":"YEUNGNAM-D4-2026-12-R1"}]}]]},
{"name":"Seoul National University","norm":"seoulnational","uni":2541,"chosen":2403,"ids":[191,265,323,381,439,653],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["d2","online",{"links":{"bachelor":"https://admission.snu.ac.kr","master":"https://admission.snu.ac.kr/international/notice"}}],
  ["d2","steps",{"interview":{"bachelor":"no","master":"no"}}],
  ["d2mn","visa",{"types":{"*":"paper"}}],
  ["d4mn","online",{"online":"yes","links":{"*":"https://lei.snu.ac.kr/mobile/en/klec/regular/application.jsp"}}],
  ["d4mn","steps",{"interview":{"*":"no"}}],
  ["d4mn","payment",{"pay":"paper","room":"low"}],
  ["d4mn","rounds",{"rounds":[{"intake":"2026-12","n":1,"key":"SNU-D4-2026-12-R1"}]}]]},
{"name":"Gachon University","norm":"gachon","uni":2501,"chosen":2363,"ids":[193,267,325,383,441,655],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["","address",{"address":"(13120) 경기도 성남시 수정구 성남대로 1342 가천대학교 글로벌센터 7층 731호 국제교류처 외국인입학팀","office":"가천대학교 외국인 학부 신 편입학 특별전형’ 담당자","phone":"82-031-750-8889"}],
  ["d2","online",{"links":{"bachelor":"https://enter.jinhakapply.com/","master":"https://enter.jinhakapply.com/"}}],
  ["d2","steps",{"interview":{"bachelor":"no","master":"yes"}}],
  ["d2mn","visa",{"types":{"*":"paper","master":"evisa"}}],
  ["d4mn","online",{"online":"yes","links":{"*":"https://www.jinhakapply.com/"}}],
  ["d4mn","steps",{"interview":{"*":"no"}}],
  ["d4mn","payment",{"pay":"paper","room":"good"}],
  ["d4mn","rounds",{"rounds":[{"intake":"2026-12","n":1,"key":"GACHON-D4-2026-12-R1"}]}]]},
{"name":"Seoul National University of Science and Technology","norm":"seoulnationalscienceandtechnology","uni":2543,"chosen":2405,"ids":[195,495,497,499,501,1315,1319,1321],"teams":["d2kr","d2mn"],"sections":[
  ["","address",{"address":"(01811) 서울특별시 노원구 공릉로 232, 서울과학기술대학교 국제교류처 국제관 (38번 건물) (115호) 외국인특별전형 담당자 (귀하)","office":"서울과학기술학교 국제처","phone":"82-2-970-9206"}],
  ["d2","online",{"links":{"bachelor":"http://www.jinhak.com","master":"http://www.jinhak.com"}}],
  ["d2mn","visa",{"types":{"*":"paper"}}]]},
{"name":"The Catholic University of Korea","norm":"catholickorea","uni":2567,"chosen":2429,"ids":[197,271,329,387,445,659],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["","address",{"address":"(14662) 경기도 부천시 지봉로 43 가톨릭대학교 성심교정 김수환관 K340 글로벌입학팀 원서접수 담당자 앞","office":"가톨릭대학교 글로벌입학팀","phone":"82-2-2164-4751"}],
  ["d2","online",{"links":{"bachelor":"https://enter.jinhakapply.com/","master":"https://uportal.catholic.ac.kr/stw/recu/gexa/20/gexaForeignerAply.do"}}],
  ["d2mn","visa",{"types":{"*":"paper","master":"evisa"}}],
  ["d4mn","online",{"online":"no"}],
  ["d4mn","steps",{"interview":{"*":"no"}}],
  ["d4mn","payment",{"pay":"paper","room":"low"}],
  ["d4mn","rounds",{"rounds":[{"intake":"2026-12","n":1,"key":"CATHOLIC-D4-2026-12-R1"}]}]]},
{"name":"Hanseo University","norm":"hanseo","uni":2503,"chosen":2365,"ids":[199,273,331,389,447,661],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["d2","online",{"links":{"master":"https://graduate.hanseo.ac.kr"}}],
  ["d2","steps",{"interview":{"bachelor":"no","master":"yes"}}],
  ["d2mn","visa",{"types":{"*":"paper"}}],
  ["d4mn","online",{"online":"no"}],
  ["d4mn","steps",{"interview":{"*":"no"}}]]},
{"name":"Shinhan University","norm":"shinhan","uni":2551,"chosen":2413,"ids":[201,275,333,391,449,663],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["d2","online",{"links":{"bachelor":"https://enter.jinhakapply.com/","master":"https://enter.jinhakapply.com/"}}],
  ["d2","steps",{"interview":{"bachelor":"no","master":"no"}}],
  ["d2mn","visa",{"types":{"*":"paper"}}],
  ["d4mn","online",{"online":"yes"}],
  ["d4mn","steps",{"interview":{"*":"no"}}],
  ["d4mn","payment",{"pay":"paper","room":"low"}],
  ["d4mn","rounds",{"rounds":[{"intake":"2026-12","n":1,"key":"SHINHAN-D4-2026-12-R1"}]}]]},
{"name":"Sungshin Women's University","norm":"sungshinwomens","uni":2563,"chosen":2425,"ids":[203,223,281,339,397,611],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["","address",{"address":"/03162/ 서울시 종로구 인사동 5길 25 하나로빌딩 10층 1007호","office":"성신여자대학교 국제교류처","phone":"82-920-7994"}],
  ["d2","online",{"links":{"bachelor":"https://enter.jinhakapply.com/","master":"https://enter.jinhakapply.com/"}}],
  ["d2","steps",{"interview":{"bachelor":"no","master":"yes"}}],
  ["d2mn","visa",{"types":{"*":"top"}}],
  ["d4mn","online",{"online":"yes","links":{"*":"https://tis.sungshin.ac.kr/comm/nxui/member/join.do?join=5&fbclid=IwZXh0bgNhZW0CMTAAAR2vIIR8U2Sos5qT36Exvl6EMbNudBptjHzb8WvpFpjaAuLZ08xmFJJMhXQ_aem_92PakmVeFHdzE5OMN9vJOg"}}],
  ["d4mn","steps",{"interview":{"*":"no"}}],
  ["d4mn","payment",{"pay":"paper","room":"good"}],
  ["d4mn","rounds",{"rounds":[{"intake":"2026-12","n":1,"key":"SUNGSHIN-D4-2026-12-R1"},{"intake":"2026-12","n":2,"key":"SUNGSHIN-D4-2026-12-R2"},{"intake":"2026-12","n":3,"key":"SUNGSHIN-D4-2026-12-R3"}]}]]},
{"name":"Korea Aerospace University","norm":"koreaaerospace","uni":2525,"chosen":2387,"ids":[205,511,513,515,517,681],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["d2","online",{"links":{"bachelor":"https://enter.jinhakapply.com/","master":"https://enter.jinhakapply.com/"}}],
  ["d2mn","visa",{"types":{"*":"top"}}],
  ["d4mn","online",{"online":"yes"}],
  ["d4mn","steps",{"interview":{"*":"no"}}],
  ["d4mn","payment",{"pay":"paper"}],
  ["d4mn","rounds",{"rounds":[{"intake":"2026-12","n":1,"key":"KAU-D4-2026-12-R1"}]}]]},
{"name":"Shinansan University","norm":"shinansan","uni":2549,"chosen":2411,"ids":[207,1219,1221,1223,1225],"teams":["d2kr","d2mn"],"sections":[
  ["d2","steps",{"interview":{"bachelor":"no","master":"yes"}}],
  ["d2mn","visa",{"types":{"*":"paper"}}]]},
{"name":"Jangan University","norm":"jangan","uni":2515,"chosen":2377,"ids":[209,1227,1229,1231,1233],"teams":["d2kr","d2mn"],"sections":[
  ["d2","steps",{"interview":{"bachelor":"no","master":"yes"}}],
  ["d2mn","visa",{"types":{"*":"paper"}}]]},
{"name":"Induk University","norm":"induk","uni":2511,"chosen":2373,"ids":[211,519,521,523,525],"teams":["d2kr","d2mn"],"sections":[
  ["","address",{"address":"(01878) 서울시 노원구 초안산로 12, 인덕대학교 국제교류원 외국인전형 담당자 앞 (귀하)","office":"인덕대학교 외국인전형 담당자","phone":"82-02-950-7196"}],
  ["d2","online",{"links":{"bachelor":"https://idu.induk.ac.kr/ipsiJiwon.do"}}],
  ["d2mn","visa",{"types":{"*":"paper"}}]]},
{"name":"Yewon Arts University","norm":"yewonarts","uni":2573,"chosen":2435,"ids":[213,503,505,507,509],"teams":["d2kr","d2mn"],"sections":[
  ["d2","steps",{"interview":{"bachelor":"no","master":"no"}}],
  ["d2mn","visa",{"types":{"*":"paper"}}]]},
{"name":"Kyung In Women's University","norm":"kyunginwomens","uni":2535,"chosen":2397,"ids":[215,1401,1425],"teams":["d2kr","d2mn"],"sections":[
  ["d2mn","visa",{"types":{"*":"paper"}}]]},
{"name":"Yonsei University","norm":"yonsei","uni":2575,"chosen":2437,"ids":[527,557,559,589,591],"teams":["d2kr","d2mn"],"sections":[
  ["","address",{"address":"(03722) 서울특별시 서대문구 연세로 50 연세대학교 201동 (백주년기념관) 3층 입학전형실 외국인전형 담당자 앞","office":"연세대학교 입학전형실 외국인전형 담당자 앞","phone":"82-02-2123-4131"}],
  ["d2","online",{"links":{"master":"https://graduate.yonsei.ac.kr"}}],
  ["d2","steps",{"interview":{"bachelor":"no","master":"no"}}],
  ["d2mn","visa",{"types":{"*":"paper"}}]]},
{"name":"Sungkyunkwan University","norm":"sungkyunkwan","uni":0,"chosen":2887,"ids":[529,555,561,587,593],"teams":["d2kr","d2mn"],"sections":[
  ["","address",{"address":"(03063) 서울특별시 종로구 성균관로 25-2 성균관대학교 국제관 2층  90213호","office":"인문사회과학캠퍼스 국제처 외국인유학생지원팀","phone":"82- 02-760-0026"}],
  ["d2","online",{"links":{"master":"http://admission-global.skku.edu"}}],
  ["d2","steps",{"interview":{"bachelor":"no","master":"yes"}}]]},
{"name":"Ewha Women's University","norm":"ewhawomens","uni":2499,"chosen":2361,"ids":[531,553,563,585,595],"teams":["d2kr","d2mn"],"sections":[
  ["d2","online",{"links":{"master":"http://isa.ewha.ac.kr/"}}],
  ["d2","steps",{"interview":{"bachelor":"no","master":"yes"}}],
  ["d2mn","visa",{"types":{"*":"top"}}]]},
{"name":"Kookmin University","norm":"kookmin","uni":2523,"chosen":2385,"ids":[533,551,565,583,597,673],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["","address",{"address":"(02707) 서울시 성북구 정릉로 77 국민대학교 글로벌센터 203호 국제교류팀 외국인유학생 학부과정 입학 담당자","office":"국민대학교 외국인유학생 학부과정 입학 담당자","phone":"82-02-910-5823"}],
  ["d2","online",{"links":{"master":"https://www.uwayapply.com/main.htm"}}],
  ["d2","steps",{"interview":{"bachelor":"no","master":"yes"}}],
  ["d2mn","visa",{"types":{"*":"paper"}}],
  ["d4mn","online",{"online":"no"}],
  ["d4mn","steps",{"interview":{"*":"no"}}],
  ["d4mn","payment",{"pay":"paper","room":"good"}]]},
{"name":"Sejong University","norm":"sejong","uni":2537,"chosen":2399,"ids":[535,549,567,581,599,665],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["","address",{"address":"(05006) 서울시 광진구 능동로 209 세종대학교 원스탑서비스센터 (학생회관 209호) 입학팀","office":"세종대학교 국제입학팀","phone":"82-02-3408-3973"}],
  ["d2","online",{"links":{"master":"https://sos.sejong.ac.kr/eng/index.do"}}],
  ["d2mn","visa",{"types":{"*":"top"}}],
  ["d4mn","online",{"online":"yes","links":{"*":"https://sos.sejong.ac.kr/kor/admission/guide/koreanEdu.do"}}],
  ["d4mn","steps",{"interview":{"*":"no"}}],
  ["d4mn","rounds",{"rounds":[{"intake":"2026-12","n":1,"key":"SEJONG-D4-2026-12-R1"}]}]]},
{"name":"Soongsil University","norm":"soongsil","uni":2557,"chosen":2419,"ids":[537,547,569,579,601],"teams":["d2kr","d2mn"],"sections":[
  ["","address",{"address":"(06978) 서울시 동작구 상도로 369 숭실대학교 웨스트민스터홀541호 중소기업대학원 교학팀","office":"숭실대학교 중소기업대학원 교학팀 대학원 담당자","phone":"82-02-820-0263"}],
  ["d2","online",{"links":{"master":"https://grad.ssu.ac.kr/"}}],
  ["d2mn","visa",{"types":{"*":"paper","master":"evisa"}}]]},
{"name":"Kwangwoon University","norm":"kwangwoon","uni":2531,"chosen":2393,"ids":[539,545,571,577,603,1265,1267,1269,1271,1273],"teams":["d2kr","d2mn"],"sections":[
  ["d2","online",{"links":{"master":"https://www.studyinkorea.go.kr"}}],
  ["d2","steps",{"interview":{"bachelor":"no","master":"yes"}}],
  ["d2mn","visa",{"types":{"*":"paper"}}]]},
{"name":"Chungwoon University","norm":"chungwoon","uni":2495,"chosen":2357,"ids":[541,543,573,575,605],"teams":["d2kr","d2mn"],"sections":[
  ["d2","online",{"links":{"master":"https://applynow.kr/cwu_iec/main"}}],
  ["d2","steps",{"interview":{"bachelor":"yes","master":"no"}}],
  ["d2mn","visa",{"types":{"*":"paper"}}]]},
{"name":"Calvin University","norm":"calvin","uni":2485,"chosen":2347,"ids":[1235,1237,1239,1241,1243],"teams":["d2kr","d2mn"],"sections":[
  ["d2mn","visa",{"types":{"*":"paper"}}]]},
{"name":"Seojeong University","norm":"seojeong","uni":2539,"chosen":2401,"ids":[1245,1247,1249,1251,1253],"teams":["d2kr","d2mn"],"sections":[
  ["d2mn","visa",{"types":{"*":"paper"}}]]},
{"name":"Chungcheong University","norm":"chungcheong","uni":2493,"chosen":2355,"ids":[1255,1257,1259,1261,1263],"teams":["d2kr","d2mn"],"sections":[
  ["d2mn","visa",{"types":{"*":"paper"}}]]},
{"name":"Kunjang University","norm":"kunjang","uni":2529,"chosen":2391,"ids":[1275,1277,1279,1281,1283],"teams":["d2kr","d2mn"],"sections":[
  ["d2mn","visa",{"types":{"*":"paper"}}]]},
{"name":"Chungbuk Health & Science University","norm":"chungbukhealthscience","uni":2489,"chosen":2351,"ids":[1285,1287,1289,1291,1293],"teams":["d2kr","d2mn"],"sections":[
  ["d2mn","visa",{"types":{"*":"paper"}}]]},
{"name":"Ajou Motor College","norm":"ajoumotorcollege","uni":2479,"chosen":2341,"ids":[1295,1297,1299,1301,1303],"teams":["d2kr","d2mn"],"sections":[
  ["d2mn","visa",{"types":{"*":"paper"}}]]},
{"name":"KAIST","norm":"kaist","uni":2517,"chosen":2379,"ids":[1305,1307,1309,1311,1313],"teams":["d2kr","d2mn"],"sections":[
  ["d2mn","visa",{"types":{"*":"paper"}}]]},
{"name":"Hansung University","norm":"hansung","uni":0,"chosen":2901,"ids":[667,1335,1359,1383,1407,1431],"teams":["d2kr","d2mn","d4mn"],"sections":[
  ["d4mn","online",{"online":"yes","links":{"*":"https://koreandev.hansung.ac.kr/agency/login.php"}}],
  ["d4mn","steps",{"interview":{"*":"yes"}}],
  ["d4mn","payment",{"room":"none"}],
  ["d4mn","rounds",{"rounds":[{"intake":"2026-12","n":1,"key":"HANSUNG-D4-2026-12-R1"}]}]]},
{"name":"Sunchon National University","norm":"sunchonnational","uni":0,"chosen":0,"ids":[675],"teams":["d4mn"],"sections":[
  ["d4mn","online",{"online":"yes"}],
  ["d4mn","steps",{"interview":{"*":"no"}}],
  ["d4mn","payment",{"pay":"paper"}]]},
{"name":"Namseoul University","norm":"namseoul","uni":0,"chosen":0,"ids":[677],"teams":["d4mn"],"sections":[
  ["d4mn","online",{"online":"yes"}],
  ["d4mn","steps",{"interview":{"*":"no"}}],
  ["d4mn","payment",{"pay":"paper"}]]},
{"name":"Korea Nazarene University","norm":"koreanazarene","uni":0,"chosen":0,"ids":[679],"teams":["d4mn"],"sections":[
  ["d4mn","online",{"online":"yes"}],
  ["d4mn","steps",{"interview":{"*":"no"}}],
  ["d4mn","payment",{"pay":"paper"}]]},
{"name":"George Mason University Korea","norm":"georgemasonkorea","uni":0,"chosen":2889,"ids":[1323,1345,1369,1393,1417],"teams":["d2kr","d2mn"],"sections":[]},
{"name":"Ghent University Global Campus","norm":"ghentglobal","uni":0,"chosen":2891,"ids":[1325,1347,1371,1395,1419],"teams":["d2kr","d2mn"],"sections":[]},
{"name":"Daegu University","norm":"daegu","uni":0,"chosen":2893,"ids":[1327,1349,1373,1397,1421],"teams":["d2kr","d2mn"],"sections":[]},
{"name":"Hankuk University of Foreign Studies","norm":"hankukforeignstudies","uni":0,"chosen":2895,"ids":[1329,1351,1375,1399,1423],"teams":["d2kr","d2mn"],"sections":[]},
{"name":"University of Suwon","norm":"suwon","uni":0,"chosen":2897,"ids":[1331,1355,1379,1403,1427],"teams":["d2kr","d2mn"],"sections":[]},
{"name":"Suwon Science College","norm":"suwonsciencecollege","uni":0,"chosen":2899,"ids":[1333,1357,1381,1405,1429],"teams":["d2kr","d2mn"],"sections":[]},
{"name":"Ansan University","norm":"ansan","uni":0,"chosen":2903,"ids":[1337,1361,1385,1409,1433],"teams":["d2kr","d2mn"],"sections":[]},
{"name":"Kyonggi University","norm":"kyonggi","uni":0,"chosen":2905,"ids":[1339,1363,1387,1411,1435],"teams":["d2kr","d2mn"],"sections":[]},
{"name":"Hosan University","norm":"hosan","uni":0,"chosen":2907,"ids":[1341,1365,1389,1413,1437],"teams":["d2kr","d2mn"],"sections":[]},
{"name":"Seoyeong University","norm":"seoyeong","uni":0,"chosen":2909,"ids":[1343,1367,1391,1415,1439],"teams":["d2kr","d2mn"],"sections":[]}
]$seed$::jsonb) x;
-- +goose StatementEnd

insert into app.school_info (name, school_id, teams, bitrix_ids, bitrix_uni, bitrix_chosen)
select x->>'name',
  (select s.id from app.schools s where x->>'norm' = any(s.match_names) order by s.sort, s.name limit 1),
  array(select jsonb_array_elements_text(x->'teams')), array(select jsonb_array_elements_text(x->'ids')::int), (x->>'uni')::int, (x->>'chosen')::int
from seed;

insert into app.school_info_sections (info_id, team, section, value, source)
select i.id, s->>0, s->>1, s->2, 'seed'
from seed join app.school_info i on i.name = x->>'name' cross join jsonb_array_elements(x->'sections') s;

-- Programme types: from the student app's pages, and the language school for the D4 team.
insert into app.school_info_sections (info_id, team, section, value, source)
select id, '', 'programs', jsonb_build_object('degrees', to_jsonb(degrees)), 'seed' from (
  select i.id, array(
    select d from unnest(array['bachelor', 'master', 'doctor', 'college', 'language']) with ordinality u(d, n)
    where (d = 'language' and 'd4mn' = any(i.teams)) or exists (select 1 from app.school_pages p where p.school_id = i.school_id
      and p.level = case d when 'bachelor' then 'undergrad' when 'college' then 'college' when 'language' then '' else 'grad' end)
    order by n) degrees
  from app.school_info i) x
where cardinality(degrees) > 0;

-- +goose Down
drop table app.school_info_sections;
drop table app.school_info;
