-- +goose Up
-- MU-4: the student app's Korean language centres come from app.schools (kind language_school) instead of sample
-- data bundled in the app. The details column holds what the app shows: shortName, fullName, district, terms,
-- openTerm, installments, dormNote, noDorm (has_dorm false alone means not known), fees and paymentNote; anything not known is left out, and the app says to ask
-- the consultant. Staff keep these rows up to date. Only verifiable facts are seeded here (name, city, district,
-- the four yearly intakes), never fees, dorm terms or which intake is open.
insert into app.schools (slug, name, city, kind, degrees, languages, has_dorm, details, published, sort)
values
  ('yonsei-klc', 'Ёнсэй их сургуулийн хэлний төв', 'Сөүл', 'language_school', '{d4}', '{ko}', false,
   '{"shortName": "Ёнсэй хэлний төв", "fullName": "Ёнсэй их сургуулийн Солонгос хэлний төв", "district": "Сэдэмүн"}', true, 10),
  ('hanyang-klc', 'Ханян их сургуулийн хэлний төв', 'Сөүл', 'language_school', '{d4}', '{ko}', false,
   '{"shortName": "Ханян хэлний төв", "fullName": "Ханян их сургуулийн Солонгос хэлний төв", "district": "Сондон"}', true, 20),
  ('kyunghee-klc', 'Кёнхи их сургуулийн хэлний төв', 'Сөүл', 'language_school', '{d4}', '{ko}', false,
   '{"shortName": "Кёнхи хэлний төв", "fullName": "Кёнхи их сургуулийн Солонгос хэлний төв", "district": "Тондэмүн"}', true, 30),
  ('pusan-klc', 'Пусаны үндэсний их сургуулийн хэлний төв', 'Пусан', 'language_school', '{d4}', '{ko}', false,
   '{"shortName": "Пусан хэлний төв", "fullName": "Пусаны үндэсний их сургуулийн Солонгос хэлний төв", "district": "Кымжон"}', true, 40),
  ('chungnam-klc', 'Чуннам их сургуулийн хэлний төв', 'Тэжон', 'language_school', '{d4}', '{ko}', false,
   '{"shortName": "Чуннам хэлний төв", "fullName": "Чуннам их сургуулийн Солонгос хэлний төв", "district": "Юсон"}', true, 50),
  ('inha-klc', 'Инха их сургуулийн хэлний төв', 'Инчон', 'language_school', '{d4}', '{ko}', false,
   '{"shortName": "Инха хэлний төв", "fullName": "Инха их сургуулийн Солонгос хэлний төв", "district": "Мичухол"}', true, 60),
  ('kyungpook-klc', 'Кёнбук их сургуулийн хэлний төв', 'Тэгү', 'language_school', '{d4}', '{ko}', false,
   '{"shortName": "Кёнбук хэлний төв", "fullName": "Кёнбук их сургуулийн Солонгос хэлний төв", "district": "Бук"}', true, 70),
  ('chonnam-klc', 'Чоннам их сургуулийн хэлний төв', 'Кванжу', 'language_school', '{d4}', '{ko}', false,
   '{"shortName": "Чоннам хэлний төв", "fullName": "Чоннам их сургуулийн Солонгос хэлний төв", "district": "Бук"}', true, 80)
on conflict (slug) do nothing;

-- The language centre a D4 student picked in the app, and the intake. It stays here: the consultant sees it on the
-- student's card and sets the deal's D4 Сонгосон сургууль (UF_CRM_1787655271, list 55) in Bitrix24 themselves,
-- because robot 265 makes the school item from that field when the deal is won.
create table app.student_language_schools (
  student_id uuid primary key references app.students (account_id) on delete cascade,
  school_id  uuid not null references app.schools (id) on delete cascade,
  intake     text not null default '',
  chosen_at  timestamptz not null default now()
);

-- +goose Down
drop table app.student_language_schools;
