-- +goose Up
-- The language course's (C5, ХЭЛНИЙ БЭЛТГЭЛ) registration fee, which our app puts on the deal at 4.1 in place of robot
-- 261 (crm/contract_fee.go, CRM_CONTRACTS). From the live robot on 19 Dec 2026: product 7, 330,000₮ for "Үндсэн"
-- (the deal's discount % applies), 0 for "Урамшуулалтай" and "Сургалтын төвийн суралцагч". fee_type is an option of
-- UF_CRM_1787840057199.
insert into app.contract_prices (category_id, fee_type, product_id, price) values
  (5, 1683, 7, 330000),
  (5, 1685, 7, 0),
  (5, 1687, 7, 0);

-- +goose Down
delete from app.contract_prices where category_id = 5;
