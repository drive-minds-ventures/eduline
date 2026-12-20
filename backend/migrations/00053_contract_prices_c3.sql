-- +goose Up
-- The academy's (C3, СУРГАЛТ) class fee for a month, which our app puts on the deal at ТӨЛБӨР НЭХЭМЖЛЭХ in place of
-- robot 555 (crm/contract_fee.go, CRM_CONTRACTS). From the robot as exported on 18 Dec 2026. fee_type is the class
-- type: an element of Bitrix24 list 69 (UF_CRM_1791775656). The robot's last row names no product (product_id 0:
-- the row goes to Bitrix24 by name). 1205 was 33,000 in the robot: a typo Cyberio fixed there on 20 Dec (330,000).
insert into app.contract_prices (category_id, fee_type, product_id, price)
select 3, v.fee_type, v.product_id, v.price
from (values (1201, 29, 330000), (1203, 31, 250000), (1205, 35, 330000), (1207, 33, 150000), (1209, 39, 200000),
  (1211, 0, 900000)) as v (fee_type, product_id, price)
where not exists (select 1 from app.contract_prices where category_id = 3);

-- +goose Down
delete from app.contract_prices where category_id = 3;
