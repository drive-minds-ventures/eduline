-- +goose Up
-- The three student groups use the names in Eduline's own ads and documents. Only the display name changes; the ids
-- (academy, language, higher) stay. A name someone already changed by hand is left alone.
update app.groups set name = 'Сургалтын төв' where id = 'academy' and name = 'Хэлний бэлтгэл академи';
update app.groups set name = 'Хэлний бэлтгэл' where id = 'language' and name = 'Хэлний сургууль';
update app.groups set name = 'Үндсэн анги' where id = 'higher' and name = 'Үндсэн хөтөлбөр';

-- +goose Down
update app.groups set name = 'Хэлний бэлтгэл академи' where id = 'academy' and name = 'Сургалтын төв';
update app.groups set name = 'Хэлний сургууль' where id = 'language' and name = 'Хэлний бэлтгэл';
update app.groups set name = 'Үндсэн хөтөлбөр' where id = 'higher' and name = 'Үндсэн анги';
