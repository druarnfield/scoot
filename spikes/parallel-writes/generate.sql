-- The same 5,000,000-row, 10-column fact table wh2 spike 01 used, so rates compare directly.
CREATE OR REPLACE TABLE fact_sales AS
WITH base AS (
  SELECT i AS sale_id,
         hash(i)              AS h1,
         hash(i + 1000000007) AS h2,
         hash(i + 2000000011) AS h3
  FROM range(1, 5000001) AS t(i)
),
shaped AS (
  SELECT
    CAST(sale_id AS BIGINT) AS sale_id,
    DATE '2023-01-01' + CAST(h1 % 1096 AS INTEGER)                     AS d,
    CAST(1 + h2 % 50000 AS INTEGER)                                    AS customer_key,
    CAST(1 + h3 % 2000 AS INTEGER)                                     AS product_key,
    CAST(1 + (h1 >> 20) % 200 AS INTEGER)                              AS store_key,
    CAST(1 + (h2 >> 20) % 12 AS INTEGER)                               AS quantity,
    CAST(1 + ((h3 >> 20) % 49900) / 100.0 AS DECIMAL(12, 2))           AS unit_price,
    CAST(((h1 >> 40) % 30) / 100.0 AS DECIMAL(5, 4))                   AS discount,
    CAST((h2 >> 30) % 86400 AS BIGINT)                                 AS sec_of_day
  FROM base
)
SELECT
  sale_id,
  CAST(strftime(d, '%Y%m%d') AS INTEGER)                               AS date_key,
  customer_key, product_key, store_key, quantity, unit_price, discount,
  CAST(quantity * unit_price * (1 - discount) AS DECIMAL(18, 4))       AS net_amount,
  CAST(d AS TIMESTAMP) + to_seconds(sec_of_day)                        AS sold_at
FROM shaped;

SELECT count(*) AS fact_sales_rows FROM fact_sales;
