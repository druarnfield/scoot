# PROTOTYPE: each messy workbook, its declaration and its preview (#347)

Written by `go run . gallery`. The settings and what they mean are in the README.

| Declaration | Lines under `excel:` | Columns listed |
|---|---|---|
| [finance-pack](#finance-pack) | 4 | 11 |
| [finance-pack-strict](#finance-pack-strict) | 6 | 11 |
| [depot-roster](#depot-roster) | 3 | 4 |
| [department-budgets](#department-budgets) | 3 | 17 |
| [order-export](#order-export) | 3 | 11 |
| [regional-sales](#regional-sales) | 2 | 8 |
| [regional-sales-strict](#regional-sales-strict) | 3 | 8 |
| [stock-count](#stock-count) | 2 | 6 |
| [stock-count-strict](#stock-count-strict) | 4 | 6 |
| [depots](#depots) | 2 | 4 |
| [incidents](#incidents) | 1 | 4 |
| [carriers](#carriers) | 1 | 4 |
| [price-list](#price-list) | 2 | 4 |
| [freight-rates](#freight-rates) | 1 | 3 |
| [payroll](#payroll) | 2 | 6 |
| [rebates](#rebates) | 1 | 4 |

## finance-pack

Finance pack: titles above, a header three rows deep, section headings, totals, footnotes.

```yaml
source: finance_share
files: finance-pack-*.xlsx
excel:
  sheet: P&L
  header_rows: 3
  keep_rows_with: [code, account]
  null_words: ["#DIV/0!"]
columns:
  section: {heading_in: code}
  code: text
  account: text
  october_actual: {type: number, header: "* 20?? / Actual / £000"}
  october_budget: {type: number, header: "* 20?? / Budget / £000"}
  october_variance: {type: number, header: "* 20?? / Variance / £000"}
  october_variance_pct: {type: number, header: "* 20?? / Variance / %"}
  ytd_actual: {type: number, header: Year to date / Actual / £000}
  ytd_budget: {type: number, header: Year to date / Budget / £000}
  ytd_variance: {type: number, header: Year to date / Variance / £000}
  ytd_variance_pct: {type: number, header: Year to date / Variance / %}
target: stg.finance_pack
strategy: full
```

```
finance-pack-2026-10.xlsx, sheet "P&L"
  10 rows read. The header is on rows 6 to 8.

  COLUMNS
  section               text      the heading above, in code                    Revenue
  code                  text      B Code                                        4000
  account               text      C Account                                     Wholesale
  october_actual        number    D October 2026 / Actual / £000                1284.615
  october_budget        number    E October 2026 / Budget / £000                1250
  october_variance      number    F October 2026 / Variance / £000              34.615
  october_variance_pct  number    G October 2026 / Variance / %                 0.0277
  ytd_actual            number    I Year to date / Actual / £000                12410.2
  ytd_budget            number    J Year to date / Budget / £000                12500
  ytd_variance          number    K Year to date / Variance / £000              -89.8
  ytd_variance_pct      number    L Year to date / Variance / %                 -0.0072

     6  header
     9  heading   Revenue
    10  read      Revenue | 4000 | Wholesale | 1284.615 | 1250 | 34.615 | 0.0277 | 12410.2 | 12500 | -89.8 | -0.0072
    11  read      Revenue | 4010 | Retail counters | 312.48 | 340 | -27.52 | -0.0809 | 3207.75 | 3400 | -192.25 | -0.…
    12  read      Revenue | 4090 | Carriage recharged * | 41.07 | 0 | 41.07 | | 388.9 | 0 | 388.9 |
    13  dropped   no code: Total revenue | 1,638 | 1,590 | 48 | 3.0% | 16,007 | 15,900 | 107 | 0.7%
    14  blank
    15  heading   Cost of sales
    16  read      Cost of sales | 5000 | Goods for resale | -802.33 | -790 | -12.33 | -0.0156 | -7911.04 | -7900 | -1…
    17  read      Cost of sales | 5010 | Freight inwards | -96.5 | -88 | -8.5 | -0.0966 | -915.625 | -880 | -35.625 |…
    18  read      Cost of sales | 5050 | Stock written off | 0 | -5 | 5 | 1 | -61.2 | -50 | -11.2 | -0.224
    19  dropped   no code: Total cost of sales | (899) | (883) | (16) | (1.8%) | (8,888) | (8,830) | (58) | (0.7%)
    20  blank
    21  dropped   no code: Gross profit | 739 | 707 | 32 | 4.6% | 7,119 | 7,070 | 49 | 0.7%
    22  blank
    23  heading   Overheads
    24  read      Overheads | 6000 | Wages and salaries | -318.904 | -325 | 6.096 | 0.0188 | -3190.41 | -3250 | 59.59…
    25  read      Overheads | 6100 | Rent, rates and ser… | -74.25 | -74.25 | 0 | 0 | -742.5 | -742.5 | 0 | 0
    26  read      Overheads | 6200 | Vehicle leases | -38.115 | -36 | -2.115 | -0.0588 | -371.8 | -360 | -11.8 | -0.0…
    27  read      Overheads | 6900 | Bad debts ** | 12.75 | 0 | 12.75 | | -4.1 | -20 | 15.9 | 0.795
    28  dropped   no code: Total overheads | (419) | (435) | 17 | 3.8% | (4,309) | (4,373) | 64 | 1.5%
    29  blank
    30  dropped   no code: Operating profit | 321 | 272 | 49 | 18.1% | 2,810 | 2,698 | 113 | 4.2%
    31  blank
    32  dropped   a heading with no rows under it: * Restated from September. See note 4.
    33  dropped   a heading with no rows under it: ** A credit in October: a balance written off in 2025 was paid.
    34  blank
    35  dropped   a heading with no rows under it: Source: general ledger, run 11/11/2026 17:42. Unaudited.
```

## finance-pack-strict

Finance pack again, with every dropped row declared.

```yaml
source: finance_share
files: finance-pack-*.xlsx
excel:
  sheet: P&L
  header_rows: 3
  every_row_has: [code, account]
  drop_rows: [Total *, Gross profit]
  ends_at: Operating profit
  null_words: ["#DIV/0!"]
columns:
  section: {heading_in: code}
  code: text
  account: text
  october_actual: {type: number, header: "* 20?? / Actual / £000"}
  october_budget: {type: number, header: "* 20?? / Budget / £000"}
  october_variance: {type: number, header: "* 20?? / Variance / £000"}
  october_variance_pct: {type: number, header: "* 20?? / Variance / %"}
  ytd_actual: {type: number, header: Year to date / Actual / £000}
  ytd_budget: {type: number, header: Year to date / Budget / £000}
  ytd_variance: {type: number, header: Year to date / Variance / £000}
  ytd_variance_pct: {type: number, header: Year to date / Variance / %}
target: stg.finance_pack
strategy: full
```

```
finance-pack-2026-10.xlsx, sheet "P&L"
  10 rows read. The header is on rows 6 to 8.

  COLUMNS
  section               text      the heading above, in code                    Revenue
  code                  text      B Code                                        4000
  account               text      C Account                                     Wholesale
  october_actual        number    D October 2026 / Actual / £000                1284.615
  october_budget        number    E October 2026 / Budget / £000                1250
  october_variance      number    F October 2026 / Variance / £000              34.615
  october_variance_pct  number    G October 2026 / Variance / %                 0.0277
  ytd_actual            number    I Year to date / Actual / £000                12410.2
  ytd_budget            number    J Year to date / Budget / £000                12500
  ytd_variance          number    K Year to date / Variance / £000              -89.8
  ytd_variance_pct      number    L Year to date / Variance / %                 -0.0072

     6  header
     9  heading   Revenue
    10  read      Revenue | 4000 | Wholesale | 1284.615 | 1250 | 34.615 | 0.0277 | 12410.2 | 12500 | -89.8 | -0.0072
    11  read      Revenue | 4010 | Retail counters | 312.48 | 340 | -27.52 | -0.0809 | 3207.75 | 3400 | -192.25 | -0.…
    12  read      Revenue | 4090 | Carriage recharged * | 41.07 | 0 | 41.07 | | 388.9 | 0 | 388.9 |
    13  dropped   "Total *": Total revenue | 1,638 | 1,590 | 48 | 3.0% | 16,007 | 15,900 | 107 | 0.7%
    14  blank
    15  heading   Cost of sales
    16  read      Cost of sales | 5000 | Goods for resale | -802.33 | -790 | -12.33 | -0.0156 | -7911.04 | -7900 | -1…
    17  read      Cost of sales | 5010 | Freight inwards | -96.5 | -88 | -8.5 | -0.0966 | -915.625 | -880 | -35.625 |…
    18  read      Cost of sales | 5050 | Stock written off | 0 | -5 | 5 | 1 | -61.2 | -50 | -11.2 | -0.224
    19  dropped   "Total *": Total cost of sales | (899) | (883) | (16) | (1.8%) | (8,888) | (8,830) | (58) | (0.7%)
    20  blank
    21  dropped   "Gross profit": Gross profit | 739 | 707 | 32 | 4.6% | 7,119 | 7,070 | 49 | 0.7%
    22  blank
    23  heading   Overheads
    24  read      Overheads | 6000 | Wages and salaries | -318.904 | -325 | 6.096 | 0.0188 | -3190.41 | -3250 | 59.59…
    25  read      Overheads | 6100 | Rent, rates and ser… | -74.25 | -74.25 | 0 | 0 | -742.5 | -742.5 | 0 | 0
    26  read      Overheads | 6200 | Vehicle leases | -38.115 | -36 | -2.115 | -0.0588 | -371.8 | -360 | -11.8 | -0.0…
    27  read      Overheads | 6900 | Bad debts ** | 12.75 | 0 | 12.75 | | -4.1 | -20 | 15.9 | 0.795
    28  dropped   "Total *": Total overheads | (419) | (435) | 17 | 3.8% | (4,309) | (4,373) | 64 | 1.5%
    29  blank
    30  end       the table ends at "Operating profit": Operating profit | 321 | 272 | 49 | 18.1% | 2,810 | 2,698 | 1…
    31  below     rows 31 to 35 are below the end
```

## depot-roster

Depot roster: merged cells to fill down, two header rows, the header repeated.

```yaml
source: ops_share
files: depot-roster-*.xlsx
excel:
  sheet: Roster
  header_rows: 2
  keep_rows_with: [emp_no]
  other_columns: load
columns:
  depot: {fill_down: true}
  team: {fill_down: true}
  emp_no: text
  hours: hours
target: stg.depot_roster
strategy: full
```

```
depot-roster-2026-11.xlsx, sheet "Roster"
  8 rows read. The header is on rows 4 to 5.

  COLUMNS
  depot       text      A Depot, filled down                          Kelso Street
  team        text      B Team, filled down                           Inbound
  emp_no      text      C Emp no                                      00417
  name        text      D Name                                        A. Trevanion
  week_1_mon  text      E Week 1 / Mon                                E
  week_1_tue  text      F Week 1 / Tue                                E
  week_1_wed  text      G Week 1 / Wed                                E
  week_1_thu  text      H Week 1 / Thu                                E
  week_1_fri  text      I Week 1 / Fri                                E
  week_1_sat  text      J Week 1 / Sat                                L
  week_1_sun  text      K Week 1 / Sun                                E
  week_2_mon  text      L Week 2 / Mon                                L
  week_2_tue  text      M Week 2 / Tue                                L
  week_2_wed  text      N Week 2 / Wed                                L
  week_2_thu  text      O Week 2 / Thu                                L
  week_2_fri  text      P Week 2 / Fri                                L
  week_2_sat  text      Q Week 2 / Sat                                E
  week_2_sun  text      R Week 2 / Sun                                E
  hours       hours     S Hours                                       76
  notes       text      T Notes                                       Forklift licence expires 14…

     4  header
     6  read      Kelso Street | Inbound | 00417 | A. Trevanion | E | E | E | E | E | | | L | L | L | L | L | | | 76 |
     7  read      Kelso Street | Inbound | 00422 | R. Oduya | L | L | RDO | L | L | L | | E | E | RDO | E | E | E | |…
     8  read      Kelso Street | Inbound | 00980 | M. Castellan | AL | AL | AL | AL | AL | | | E | E | E | E | E | | …
   ...            2 more rows read
    11  dropped   no emp_no: On shift | 3 | 3 | 3 | 4 | 3 | 2 | 1 | 4 | 4 | 4 | 5 | 4 | 2 | 1
    12  blank     to row 13
    14  header    repeated
    15  header    repeated
    16  read      Tarn Road | Inbound | 00388 | P. Lindqvist | E | E | E | E | E | | | E | E | E | E | E | | | 76 |
    17  read      Tarn Road | Inbound | 00731 | K. Abernethy | L | L | L | L | L | | | | | | | | | | 38 | Leaves 8 No…
    18  read      Tarn Road | Outbound | 01207 | D. Moreau | | L | L | L | L | L | | | L | L | L | L | L | | 76.5 |
    19  dropped   no emp_no: On shift | 2 | 3 | 3 | 3 | 3 | 1 | 0 | 1 | 2 | 2 | 2 | 2 | 1 | 0
```

## department-budgets

Department budgets: a sheet each, numbers as text, cells above the table.

```yaml
source: finance_share
files: department-budgets-*.xlsm
excel:
  sheets: Budget - *
  keep_rows_with: [item]
  null_words: [n/a, tbc, "-"]
columns:
  department: {right_of: "Department:"}
  cost_centre: {right_of: "Cost centre:"}
  category: {fill_down: true}
  item: text
  owner: {header: Budget holder}
  jan: number
  feb: number
  mar: number
  apr: number
  may: number
  jun: number
  jul: number
  aug: number
  sep: number
  oct: number
  nov: number
  dec: number
target: stg.department_budgets
strategy: full
```

```
department-budgets-2027.xlsm, sheet "Budget - Warehouse"
  4 rows read. The header is on row 5.

  COLUMNS
  department   text      cell B2, right of "Department:"               Warehouse
  cost_centre  text      cell B3, right of "Cost centre:"              CC-210
  category     text      A Category, filled down                       People
  item         text      B Item                                        Agency staff
  owner        text      C Budget holder                               R. Oduya
  jan          number    D Jan                                         4200
  feb          number    E Feb                                         4200
  mar          number    F Mar                                         4200
  apr          number    G Apr                                         4200
  may          number    H May                                         4200
  jun          number    I Jun                                         4200
  jul          number    J Jul                                         4200
  aug          number    K Aug                                         4200
  sep          number    L Sep                                         4200
  oct          number    M Oct                                         4200
  nov          number    N Nov                                         6300
  dec          number    O Dec                                         7150.5
  Not read: P "Total"

     5  header
     6  read      Warehouse | CC-210 | People | Agency staff | R. Oduya | 4200 | 4200 | 4200 | 4200 | 4200 | 4200 | 4…
     7  read      Warehouse | CC-210 | People | Training | R. Oduya | | | 1500 | | | | | | 1500 | | |
     8  read      Warehouse | CC-210 | Equipment | Racking repairs | | 350.25 | 350.25 | 350.25 | 350.25 | 350.25 | 9…
     9  read      Warehouse | CC-210 | Equipment | Shrink wrap and pal… | A. Trevanion | 1100 | 1100 | 1100 | 1100 | …
    10  blank     to row 17 nothing in the columns read, but P10 is "0"
    18  dropped   no item: TOTAL

department-budgets-2027.xlsm, sheet "Budget - Transport"
  3 rows read. The header is on row 6.

  COLUMNS
  department   text      cell B2, right of "Department:"               Transport
  cost_centre  text      cell B3, right of "Cost centre:"              CC-340
  category     text      A Category, filled down                       People
  item         text      B Item                                        Overtime
  owner        text      C Budget holder                               D. Moreau
  jan          number    D Jan                                         2750
  feb          number    E Feb                                         2750
  mar          number    F Mar                                         2750
  apr          number    G Apr                                         2750
  may          number    H May                                         2750
  jun          number    I Jun                                         2750
  jul          number    J Jul                                         610
  aug          number    K Aug                                         610
  sep          number    L Sep                                         2750
  oct          number    M Oct                                         2750
  nov          number    N Nov                                         2750
  dec          number    O Dec                                         2750
  Not read: P "Total"

     6  header
     7  read      Transport | CC-340 | People | Overtime | D. Moreau | 2750 | 2750 | 2750 | 2750 | 2750 | 2750 | | | …
     8  read      Transport | CC-340 | Equipment | Tyres | D. Moreau | | 610 | 610 | 610 | 610 | 610 | 610 | 610 | 61…
     9  read      Transport | CC-340 | Equipment | Tail lift inspection | D. Moreau | | | | 1840 | | | | | | 1840 | |
    10  blank     to row 18 nothing in the columns read, but P10 is "0"
    19  dropped   no item: TOTAL

department-budgets-2027.xlsm, sheet "Budget - IT "
  3 rows read. The header is on row 5.

  COLUMNS
  department   text      cell B2, right of "Department:"               IT
  cost_centre  text      cell B3, right of "Cost centre:"              CC-905
  category     text      A Category, filled down                       Other
  item         text      B Item                                        Handheld scanners
  owner        text      C Budget holder                               K. Abernethy
  jan          number    D Jan                                         2015
  feb          number    E Feb                                         12400
  mar          number    F Mar                                         2015
  apr          number    G Apr                                         2015
  may          number    H May                                         2015
  jun          number    I Jun                                         2015
  jul          number    J Jul                                         2015
  aug          number    K Aug                                         2015
  sep          number    L Sep                                         2015
  oct          number    M Oct                                         2015
  nov          number    N Nov                                         2015
  dec          number    O Dec                                         2015
  Not read: P "Total"

     5  header
     6  read      IT | CC-905 | Other | Handheld scanners | K. Abernethy | | 12400 | | | | | | | | | |
     7  read      IT | CC-905 | Other | Licences | K. Abernethy | 2015 | 2015 | 2015 | 2015 | 2015 | 2015 | 2015 | 20…
     8  read      IT | CC-905 | Other | Credit from old sup… | K. Abernethy | -3250 | | | | | | | | | | |
     9  blank     to row 17 nothing in the columns read, but P9 is "0"
    18  dropped   no item: TOTAL
```

## order-export

Order export: mixed types, errors, two columns of one name, columns with none. One file loads and one fails.

```yaml
source: shop_share
files: order-export-*.xlsx
excel:
  sheet: Export
  keep_rows_with: [order_no]
  null_words: ["-", "NULL", "#N/A", "#REF!", "#VALUE!"]
columns:
  order_no: text
  order_date: {type: date, formats: [d/m/yyyy, yyyy-mm-dd, d mmm yyyy]}
  despatched: {type: datetime, formats: yyyy-mm-dd hh:mm:ss, null_words: ["0"]}
  customer: text
  qty: number
  unit_price: number
  amount: {type: number, header: Amount, column: H}
  amount_gbp: {type: number, header: Amount, column: I}
  paid: yes_no
  ean: text
  region: {column: L}
target: stg.orders
strategy: full
```

```
order-export-bad-cells.xlsx, sheet "Export"
  FAILS, and nothing is loaded:
  - B5 (order_date): "31/11/2026" is not a date in any of the formats: d/m/yyyy, yyyy-mm-dd, d mmm yyyy.
  - F8 (qty): "forty" is not a number.

  8 rows read. The header is on row 1.

  COLUMNS
  order_no    text      A Order No                                    0010441
  order_date  date      B Order Date                                  2026-11-02
  despatched  datetime  C Despatched                                  2026-11-03 09:15:00
  customer    text      D Customer                                    Bramble Hardware
  qty         number    F Qty                                         12
  unit_price  number    G Unit Price                                  4.5
  amount      number    H Amount                                      54
  amount_gbp  number    I Amount                                      54
  paid        yes_no    J Paid                                        true
  ean         text      K EAN                                         9312350001234
  region      text      L (no header)                                 South

     1  header
     2  read      0010441 | 2026-11-02 | 2026-11-03 09:15:00 | Bramble Hardware | 12 | 4.5 | 54 | 54 | true | 9312350…
     3  read      0010442 | 2026-11-02 | 2026-11-03 09:40:00 | Quill & Sons | 3 | 18.99 | 56.97 | 56.97 | true | 9312…
     4  read      0010443 | 2026-11-03 | 2026-11-04 14:05:00 | Oakhaven Stores | 20 | 1.25 | 25 | 25 | true | 9312350…
     5  FAILS     a cell above does not fit: 0010444 | !31/11/2026 | 2026-11-05 08:30:00 | Quill & Sons | 1200 | 0.85…
     6  read      0010445 | 2026-11-04 | | Pemberley Garden Ce… | 6 | 22 | 132 | 132 | false | 9312350009993 | East
     7  read      0010446 | 2026-11-04 | | Bramble Hardware | -2 | 4.5 | -9 | -9 | false | 9312350001234 | South
     8  FAILS     a cell above does not fit: 0010447 | 2026-11-05 | 2026-11-06 11:00:00 | O'Dowd Électrique | !forty …
     9  read      0010448 | 2026-11-05 | 2026-11-06 11:20:00 | Tidewater Chandlery | 1 | 310 | -310 | -310 | true | |…
    10  read      0010449 | 2026-11-05 | | Quill & Sons | | 18.99 | | | | 9312350004518 | North
    11  read      0010450 | 2026-11-06 | 2026-11-09 07:55:00 | Fennimore Café | 15 | 12 | 180 | 155.7 | true | 931235…
    12  blank     to row 13
    14  dropped   no order_no: #REF!

order-export-touched.xlsx, sheet "Export"
  10 rows read. The header is on row 1.

  COLUMNS
  order_no    text      A Order No                                    0010441
  order_date  date      B Order Date                                  2026-11-02
  despatched  datetime  C Despatched                                  2026-11-03 09:15:00
  customer    text      D Customer                                    Bramble Hardware
  qty         number    F Qty                                         12
  unit_price  number    G Unit Price                                  4.5
  amount      number    H Amount                                      54
  amount_gbp  number    I Amount                                      54
  paid        yes_no    J Paid                                        true
  ean         text      K EAN                                         9312350001234
  region      text      L (no header)                                 South

     1  header
     2  read      0010441 | 2026-11-02 | 2026-11-03 09:15:00 | Bramble Hardware | 12 | 4.5 | 54 | 54 | true | 9312350…
     3  read      0010442 | 2026-11-02 | 2026-11-03 09:40:00 | Quill & Sons | 3 | 18.99 | 56.97 | 56.97 | true | 9312…
     4  read      0010443 | 2026-11-03 | 2026-11-04 14:05:00 | Oakhaven Stores | 20 | 1.25 | 25 | 25 | true | 9312350…
   ...            7 more rows read
    12  blank     to row 13
    14  dropped   no order_no: #REF!
```

## regional-sales

Regional sales: three months that drift, and a fourth that has lost a column.

```yaml
source: sales_share
files: regional-sales-2026-*.xlsx
excel:
  sheet: [Sales, Sales ???-??]
  keep_rows_with: [customer_no]
columns:
  region: text
  customer_no: {header: [Cust No, Customer Number]}
  customer: text
  product: text
  channel: {optional: true}
  units: number
  net_sales: {type: number, header: [Net Sales, Net Sales (£)]}
  invoice_date: date
target: stg.regional_sales
strategy: append
```

```
regional-sales-2026-09.xlsx, sheet "Sales"
  8 rows read. The header is on row 4.

  COLUMNS
  region        text      A Region                                      North
  customer_no   text      B Cust No                                     C0114
  customer      text      C Customer                                    Quill & Sons
  product       text      D Product                                     Twine, 500 m
  channel       text      not in this file, loaded as null              
  units         number    E Units                                       40
  net_sales     number    F Net Sales                                   212
  invoice_date  date      G Invoice Date                                2026-09-03

     4  header
     5  read      North | C0114 | Quill & Sons | Twine, 500 m | | 40 | 212 | 2026-09-03
     6  read      North | C0114 | Quill & Sons | Hessian sack | | 120 | 354 | 2026-09-09
     7  read      North | C0190 | Larkfield Mills | Twine, 500 m | | 15 | 79.5 | 2026-09-14
   ...            5 more rows read
    13  dropped   no customer_no: Total | 3,330.28

regional-sales-2026-10.xlsx, sheet "Sales"
  8 rows read. The header is on row 5.

  COLUMNS
  region        text      A Region                                      North
  customer_no   text      B Cust No                                     C0114
  customer      text      C Customer                                    Quill & Sons
  product       text      D Product                                     Twine, 500 m
  channel       text      E Channel                                     Counter
  units         number    F Units                                       40
  net_sales     number    G Net Sales                                   212
  invoice_date  date      H Invoice Date                                2026-10-03

     5  header
     6  read      North | C0114 | Quill & Sons | Twine, 500 m | Counter | 40 | 212 | 2026-10-03
     7  read      North | C0114 | Quill & Sons | Hessian sack | Online | 121 | 356.95 | 2026-10-09
     8  read      North | C0190 | Larkfield Mills | Twine, 500 m | Counter | 17 | 90.1 | 2026-10-14
   ...            5 more rows read
    14  dropped   no customer_no: Total | 3,418.26

regional-sales-2026-11.xlsx, sheet "Sales Nov-26"
  8 rows read. The header is on row 5.

  COLUMNS
  region        text      B Region                                      North
  customer_no   text      C Customer Number                             C0114
  customer      text      D Customer                                    Quill & Sons
  product       text      F Product                                     Twine, 500 m
  channel       text      E Channel                                     Counter
  units         number    H Units                                       40
  net_sales     number    G Net Sales (£)                               212
  invoice_date  date      A Invoice Date                                2026-11-03

     5  header
     6  read      North | C0114 | Quill & Sons | Twine, 500 m | Counter | 40 | 212 | 2026-11-03
     7  read      North | C0114 | Quill & Sons | Hessian sack | Online | 122 | 359.9 | 2026-11-09
     8  read      North | C0190 | Larkfield Mills | Twine, 500 m | Counter | 19 | 100.7 | 2026-11-14
   ...            5 more rows read
    14  dropped   no customer_no: 3,506.24 | Total

regional-sales-2026-12.xlsx, sheet "Sales Dec-26"
  FAILS, and nothing is loaded:
  - units: no column is headed "units". The nearest header is on row 5, with 6 of 7 columns found. Every header there is another column's.
```

## regional-sales-strict

Regional sales again, with every dropped row declared.

```yaml
source: sales_share
files: regional-sales-2026-*.xlsx
excel:
  sheet: [Sales, Sales ???-??]
  every_row_has: [customer_no]
  drop_rows: [Total]
columns:
  region: text
  customer_no: {header: [Cust No, Customer Number]}
  customer: text
  product: text
  channel: {optional: true}
  units: number
  net_sales: {type: number, header: [Net Sales, Net Sales (£)]}
  invoice_date: date
target: stg.regional_sales
strategy: append
```

```
regional-sales-2026-09.xlsx, sheet "Sales"
  8 rows read. The header is on row 4.

  COLUMNS
  region        text      A Region                                      North
  customer_no   text      B Cust No                                     C0114
  customer      text      C Customer                                    Quill & Sons
  product       text      D Product                                     Twine, 500 m
  channel       text      not in this file, loaded as null              
  units         number    E Units                                       40
  net_sales     number    F Net Sales                                   212
  invoice_date  date      G Invoice Date                                2026-09-03

     4  header
     5  read      North | C0114 | Quill & Sons | Twine, 500 m | | 40 | 212 | 2026-09-03
     6  read      North | C0114 | Quill & Sons | Hessian sack | | 120 | 354 | 2026-09-09
     7  read      North | C0190 | Larkfield Mills | Twine, 500 m | | 15 | 79.5 | 2026-09-14
   ...            5 more rows read
    13  dropped   "Total": Total | 3,330.28

regional-sales-2026-10.xlsx, sheet "Sales"
  8 rows read. The header is on row 5.

  COLUMNS
  region        text      A Region                                      North
  customer_no   text      B Cust No                                     C0114
  customer      text      C Customer                                    Quill & Sons
  product       text      D Product                                     Twine, 500 m
  channel       text      E Channel                                     Counter
  units         number    F Units                                       40
  net_sales     number    G Net Sales                                   212
  invoice_date  date      H Invoice Date                                2026-10-03

     5  header
     6  read      North | C0114 | Quill & Sons | Twine, 500 m | Counter | 40 | 212 | 2026-10-03
     7  read      North | C0114 | Quill & Sons | Hessian sack | Online | 121 | 356.95 | 2026-10-09
     8  read      North | C0190 | Larkfield Mills | Twine, 500 m | Counter | 17 | 90.1 | 2026-10-14
   ...            5 more rows read
    14  dropped   "Total": Total | 3,418.26

regional-sales-2026-11.xlsx, sheet "Sales Nov-26"
  8 rows read. The header is on row 5.

  COLUMNS
  region        text      B Region                                      North
  customer_no   text      C Customer Number                             C0114
  customer      text      D Customer                                    Quill & Sons
  product       text      F Product                                     Twine, 500 m
  channel       text      E Channel                                     Counter
  units         number    H Units                                       40
  net_sales     number    G Net Sales (£)                               212
  invoice_date  date      A Invoice Date                                2026-11-03

     5  header
     6  read      North | C0114 | Quill & Sons | Twine, 500 m | Counter | 40 | 212 | 2026-11-03
     7  read      North | C0114 | Quill & Sons | Hessian sack | Online | 122 | 359.9 | 2026-11-09
     8  read      North | C0190 | Larkfield Mills | Twine, 500 m | Counter | 19 | 100.7 | 2026-11-14
   ...            5 more rows read
    14  dropped   "Total": 3,506.24 | Total

regional-sales-2026-12.xlsx, sheet "Sales Dec-26"
  FAILS, and nothing is loaded:
  - units: no column is headed "units". The nearest header is on row 5, with 6 of 7 columns found. Every header there is another column's.
```

## stock-count

Stock count: aisle headings, headers repeated, and the files that are not workbooks.

```yaml
source: ops_share
files: "*stock-count-*.xlsx"
excel:
  sheet: Count
  keep_rows_with: [bin, item]
columns:
  aisle: {heading_in: bin, like: Aisle *}
  bin: text
  item: text
  counted: number
  system: number
  difference: number
target: stg.stock_count
strategy: full
```

```
stock-count-2026-10.xlsx, sheet "Count"
  7 rows read. The header is on row 4.

  COLUMNS
  aisle       text      the heading above, in bin                     Aisle 01 - Ambient
  bin         text      B Bin                                         01-A-1
  item        text      C Item                                        Twine, 500 m
  counted     number    D Counted                                     118
  system      number    E System                                      120
  difference  number    F Difference                                  -2

     3  heading   Aisle 01 - Ambient
     4  header
     5  read      Aisle 01 - Ambient | 01-A-1 | Twine, 500 m | 118 | 120 | -2
     6  read      Aisle 01 - Ambient | 01-A-2 | Hessian sack | 940 | 940 | 0
     7  read      Aisle 01 - Ambient | 01-B-1 | Tea towel, linen | 0 | 6 | -6
     8  dropped   no bin: Total | 1058 | 1066
     9  blank
    10  heading   Aisle 02 - Hardware
    11  header    repeated
    12  read      Aisle 02 - Hardware | 02-A-1 | Galvanised pail | 77 | 75 | 2
    13  read      Aisle 02 - Hardware | 02-A-2 | Total Clean degreas… | 31 | 31 | 0
    14  read      Aisle 02 - Hardware | 02-C-4 | Rope, 12 mm | | 14 |
    15  dropped   no bin: Total | 108 | 120
    16  blank
    17  heading   Aisle 03 - Returns
    18  header    repeated
    19  read      Aisle 03 - Returns | 03-A-1 | Hessian sack | 12 | 0 | 12
    20  dropped   no bin: Total | 12 | 0
    21  blank
    22  dropped   no item: Grand total | 1178 | 1186
    23  blank
    24  dropped   no item: Counted by: _______…

stock-count-empty.xlsx
  FAILS  the file is empty. It may still be being written.

stock-count-really-html.xlsx
  FAILS  this is a web page saved under the name of a workbook. Open it in Excel and save it as .xlsx.

stock-count-truncated.xlsx
  FAILS  the workbook is not whole: its end is missing. It may still be being copied.

~$stock-count-2026-10.xlsx
  passed over: the lock file Excel keeps while the workbook is open.
```

## stock-count-strict

Stock count again, with every dropped row declared.

```yaml
source: ops_share
files: "*stock-count-*.xlsx"
excel:
  sheet: Count
  every_row_has: [bin, item]
  drop_rows: [Total]
  ends_at: Grand total
columns:
  aisle: {heading_in: bin, like: Aisle *}
  bin: text
  item: text
  counted: number
  system: number
  difference: number
target: stg.stock_count
strategy: full
```

```
stock-count-2026-10.xlsx, sheet "Count"
  7 rows read. The header is on row 4.

  COLUMNS
  aisle       text      the heading above, in bin                     Aisle 01 - Ambient
  bin         text      B Bin                                         01-A-1
  item        text      C Item                                        Twine, 500 m
  counted     number    D Counted                                     118
  system      number    E System                                      120
  difference  number    F Difference                                  -2

     3  heading   Aisle 01 - Ambient
     4  header
     5  read      Aisle 01 - Ambient | 01-A-1 | Twine, 500 m | 118 | 120 | -2
     6  read      Aisle 01 - Ambient | 01-A-2 | Hessian sack | 940 | 940 | 0
     7  read      Aisle 01 - Ambient | 01-B-1 | Tea towel, linen | 0 | 6 | -6
     8  dropped   "Total": Total | 1058 | 1066
     9  blank
    10  heading   Aisle 02 - Hardware
    11  header    repeated
    12  read      Aisle 02 - Hardware | 02-A-1 | Galvanised pail | 77 | 75 | 2
    13  read      Aisle 02 - Hardware | 02-A-2 | Total Clean degreas… | 31 | 31 | 0
    14  read      Aisle 02 - Hardware | 02-C-4 | Rope, 12 mm | | 14 |
    15  dropped   "Total": Total | 108 | 120
    16  blank
    17  heading   Aisle 03 - Returns
    18  header    repeated
    19  read      Aisle 03 - Returns | 03-A-1 | Hessian sack | 12 | 0 | 12
    20  dropped   "Total": Total | 12 | 0
    21  blank
    22  end       the table ends at "Grand total": Grand total | 1178 | 1186
    23  below     rows 23 to 24 are below the end

stock-count-empty.xlsx
  FAILS  the file is empty. It may still be being written.

stock-count-really-html.xlsx
  FAILS  this is a web page saved under the name of a workbook. Open it in Excel and save it as .xlsx.

stock-count-truncated.xlsx
  FAILS  the workbook is not whole: its end is missing. It may still be being copied.

~$stock-count-2026-10.xlsx
  passed over: the lock file Excel keeps while the workbook is open.
```

## depots

Dashboard, first table of three on one sheet.

```yaml
source: ops_share
files: operations-dashboard-*.xlsx
excel:
  range: B:E
  ends_at: All depots
columns:
  depot: text
  orders: number
  picked_on_time: number
  late: number
target: stg.depot_performance
strategy: full
```

```
operations-dashboard-week-45.xlsx, sheet "Week 45"
  3 rows read. The header is on row 4, within B:E.

  COLUMNS
  depot           text      B Depot                                       Kelso Street
  orders          number    C Orders                                      1412
  picked_on_time  number    D Picked on time                              0.978
  late            number    E Late                                        31

     4  header
     5  read      Kelso Street | 1412 | 0.978 | 31
     6  read      Tarn Road | 906 | 0.9514 | 44
     7  read      Pier Nine | 377 | 1 | 0
     8  end       the table ends at "All depots": All depots | 2695 | 75
     9  below     rows 9 to 28 are below the end
```

## incidents

Dashboard, second table.

```yaml
source: ops_share
files: operations-dashboard-*.xlsx
excel:
  range: G:J
columns:
  ref: text
  raised: date
  depot: text
  what_happened: text
target: stg.incidents
strategy: full
```

```
operations-dashboard-week-45.xlsx, sheet "Week 45"
  6 rows read. The header is on row 4, within G:J.

  COLUMNS
  ref            text      G Ref                                         INC-0871
  raised         date      H Raised                                      2026-10-29
  depot          text      I Depot                                       Tarn Road
  what_happened  text      J What happened                               Dock leveller stuck half way

     4  header
     5  read      INC-0871 | 2026-10-29 | Tarn Road | Dock leveller stuck…
     6  read      INC-0874 | 2026-11-02 | Kelso Street | Scanner battery swe…
     7  read      INC-0875 | 2026-11-03 | Tarn Road | Pallet dropped, no …
   ...            3 more rows read
    11  blank     to row 28
```

## carriers

Dashboard, third table: a block for each region.

```yaml
source: ops_share
files: operations-dashboard-*.xlsx
excel:
  range: B:D
columns:
  region: {heading_in: carrier}
  carrier: text
  parcels: number
  cost: number
target: stg.carrier_spend
strategy: full
```

```
operations-dashboard-week-45.xlsx, sheet "Week 45"
  6 rows read. The header is on row 16, within B:D.

  COLUMNS
  region   text      the heading above, in carrier                 North
  carrier  text      B Carrier                                     Swiftway
  parcels  number    C Parcels                                     410
  cost     number    D Cost                                        2050.5

    15  heading   North
    16  header
    17  read      North | Swiftway | 410 | 2050.5
    18  read      North | Ferrant Freight | 32 | 1180
    19  blank
    20  heading   South
    21  header    repeated
    22  read      South | Swiftway | 268 | 1340
    23  read      South | Ferrant Freight | 11 | 402.75
    24  read      South | Own van | 90 | 0
    25  blank
    26  heading   East
    27  header    repeated
    28  read      East | Own van | 145 | 0
```

## price-list

Price list: a table Excel knows by name.

```yaml
source: sales_share
files: price-list-*.xlsx
excel:
  excel_table: PriceList
  keep_rows_with: [description]
columns:
  sku: text
  description: text
  price: number
  effective_from: date
target: stg.price_list
strategy: full
```

```
price-list-1904.xlsx, sheet "Price list"
  5 rows read. The header is on row 3, within A3:D9.

  COLUMNS
  sku             text      A SKU                                         TW-500
  description     text      B Description                                 Twine, 500 m
  price           number    C Price                                       5.3
  effective_from  date      D Effective from                              2026-07-01

     3  header
     4  read      TW-500 | Twine, 500 m | 5.3 | 2026-07-01
     5  read      HS-001 | Hessian sack | 2.95 | 2026-07-01
     6  read      GP-010 | Galvanised pail | 12.49 | 2026-09-14
   ...            2 more rows read
     9  dropped   no description: Items | 5
```

## freight-rates

Freight rates: a named range.

```yaml
source: sales_share
files: price-list-*.xlsx
excel:
  named_range: FreightRates
columns:
  zone: text
  up_to_kg: number
  rate: number
target: stg.freight_rates
strategy: full
```

```
price-list-1904.xlsx, sheet "Rates"
  4 rows read. The header is on row 4, within B4:D8.

  COLUMNS
  zone      text      B Zone                                        A
  up_to_kg  number    C Up to kg                                    5
  rate      number    D Rate                                        6.2

     4  header
     5  read      A | 5 | 6.2
     6  read      A | 25 | 11.4
     7  read      B | 5 | 8.9
     8  read      B | 25 | 17.25
```

## payroll

Payroll: locked with a password.

```yaml
source: payroll_share
files: payroll-*.xlsx
excel:
  password: {env: PAYROLL_PASSWORD}
  keep_rows_with: [name]
columns:
  emp_no: text
  name: text
  pay_date: date
  gross: number
  deductions: number
  net: number
target: stg.payroll
strategy: full
```

```
payroll-2026-10-protected-agile.xlsx, sheet "Payroll"
  5 rows read. The header is on row 3.

  COLUMNS
  emp_no      text      A Emp no                                      00417
  name        text      B Name                                        A. Trevanion
  pay_date    date      C Pay date                                    2026-10-30
  gross       number    D Gross                                       3120.4
  deductions  number    E Deductions                                  702.18
  net         number    F Net                                         2418.22

     3  header
     4  read      00417 | A. Trevanion | 2026-10-30 | 3120.4 | 702.18 | 2418.22
     5  read      00422 | R. Oduya | 2026-10-30 | 3480 | 811.95 | 2668.05
     6  read      00980 | M. Castellan | 2026-10-30 | 2755.1 | 588.02 | 2167.08
   ...            2 more rows read
     9  dropped   no name: Total | 16568.16 | 3856.88 | 12711.28

payroll-2026-10-protected.xlsx, sheet "Payroll"
  5 rows read. The header is on row 3.

  COLUMNS
  emp_no      text      A Emp no                                      00417
  name        text      B Name                                        A. Trevanion
  pay_date    date      C Pay date                                    2026-10-30
  gross       number    D Gross                                       3120.4
  deductions  number    E Deductions                                  702.18
  net         number    F Net                                         2418.22

     3  header
     4  read      00417 | A. Trevanion | 2026-10-30 | 3120.4 | 702.18 | 2418.22
     5  read      00422 | R. Oduya | 2026-10-30 | 3480 | 811.95 | 2668.05
     6  read      00980 | M. Castellan | 2026-10-30 | 2755.1 | 588.02 | 2167.08
   ...            2 more rows read
     9  dropped   no name: Total | 16568.16 | 3856.88 | 12711.28
```

## rebates

Rebates: formulas never calculated.

```yaml
source: finance_share
files: rebates-*.xlsx
excel:
  sheet: Rebates
columns:
  customer: text
  sales: number
  rate: number
  rebate: number
target: stg.rebates
strategy: full
```

```
rebates-never-calculated.xlsx, sheet "Rebates"
  FAILS, and nothing is loaded:
  - D2 (rebate) is a formula with no saved value. Open the workbook in Excel and save it.
  - D3 (rebate) is a formula with no saved value. Open the workbook in Excel and save it.

  0 rows read. The header is on row 1.

  COLUMNS
  customer  text      A Customer                                    
  sales     number    B Sales                                       
  rate      number    C Rate                                        
  rebate    number    D Rebate                                      

     1  header
     2  FAILS     a cell above does not fit: Quill & Sons | 18400 | 0.02 |
     3  FAILS     a cell above does not fit: Bramble Hardware | 9120.5 | 0.015 |
```

## The other preview: the table alone

`go run . preview finance-pack -table`

```
finance-pack-2026-10.xlsx, sheet "P&L"
  10 rows read. The header is on rows 6 to 8.

  COLUMNS
  section               text      the heading above, in code                    Revenue
  code                  text      B Code                                        4000
  account               text      C Account                                     Wholesale
  october_actual        number    D October 2026 / Actual / £000                1284.615
  october_budget        number    E October 2026 / Budget / £000                1250
  october_variance      number    F October 2026 / Variance / £000              34.615
  october_variance_pct  number    G October 2026 / Variance / %                 0.0277
  ytd_actual            number    I Year to date / Actual / £000                12410.2
  ytd_budget            number    J Year to date / Budget / £000                12500
  ytd_variance          number    K Year to date / Variance / £000              -89.8
  ytd_variance_pct      number    L Year to date / Variance / %                 -0.0072

   row  section        code  account                 october_actual  october_budget  october_variance  +5
    10  Revenue        4000  Wholesale               1284.615        1250            34.615
    11  Revenue        4010  Retail counters         312.48          340             -27.52
    12  Revenue        4090  Carriage recharged *    41.07           0               41.07
    16  Cost of sales  5000  Goods for resale        -802.33         -790            -12.33
    17  Cost of sales  5010  Freight inwards         -96.5           -88             -8.5
    18  Cost of sales  5050  Stock written off       0               -5              5
    24  Overheads      6000  Wages and salaries      -318.904        -325            6.096
    25  Overheads      6100  Rent, rates and servi…  -74.25          -74.25          0
   ...  2 more

  ROWS NOT READ
  heading                           rows 9, 15, 23                     Revenue
  no code                           rows 13, 19, 21, 28, 30            Total revenue | 1,638 | 1,590 | 48 | 3.0% | 1…
  blank                             rows 14, 20, 22, 29, 31, 34
  a heading with no rows under it   rows 32, 33, 35                    * Restated from September. See note 4.
```

## What the two rules for rows do when a file changes

### A real sale arrives with no customer number: `regional-sales`

```
sales-no-customer-number.xlsx, sheet "Sales"
  7 rows read. The header is on row 5.

  COLUMNS
  region        text      A Region                                      North
  customer_no   text      B Cust No                                     C0114
  customer      text      C Customer                                    Quill & Sons
  product       text      D Product                                     Twine, 500 m
  channel       text      E Channel                                     Counter
  units         number    F Units                                       40
  net_sales     number    G Net Sales                                   212
  invoice_date  date      H Invoice Date                                2026-10-03

     5  header
     6  read      North | C0114 | Quill & Sons | Twine, 500 m | Counter | 40 | 212 | 2026-10-03
     7  read      North | C0114 | Quill & Sons | Hessian sack | Online | 121 | 356.95 | 2026-10-09
     8  read      North | C0190 | Larkfield Mills | Twine, 500 m | Counter | 17 | 90.1 | 2026-10-14
     9  dropped   no customer_no: South | Bramble Hardware | Galvanised pail | Phone | 24 | 299.76 | 4-Oct-26
    10  read      South | C0022 | Bramble Hardware | Hessian sack | Phone | 61 | 179.95 | 2026-10-17
    11  read      East | C0301 | Pemberley Garden Ce… | Galvanised pail | Online | 50 | 624.5 | 2026-10-21
    12  read      East | C0318 | Fennimore Café | Tea towel, linen | Online | 200 | 1190 | 2026-10-22
    13  read      West | C0407 | Tidewater Chandlery | Rope, 12 mm | Counter | 10 | 465 | 2026-10-27
    14  dropped   no customer_no: Total | 3,418.26
```

### A real sale arrives with no customer number: `regional-sales-strict`

```
sales-no-customer-number.xlsx, sheet "Sales"
  FAILS, and nothing is loaded:
  - row 9 has no customer_no: South | Bramble Hardware | Galvanised pail | Phone | 24 | 2…. If it is not a row of data, add it to drop_rows.

  7 rows read. The header is on row 5.

  COLUMNS
  region        text      A Region                                      North
  customer_no   text      B Cust No                                     C0114
  customer      text      C Customer                                    Quill & Sons
  product       text      D Product                                     Twine, 500 m
  channel       text      E Channel                                     Counter
  units         number    F Units                                       40
  net_sales     number    G Net Sales                                   212
  invoice_date  date      H Invoice Date                                2026-10-03

     5  header
     6  read      North | C0114 | Quill & Sons | Twine, 500 m | Counter | 40 | 212 | 2026-10-03
     7  read      North | C0114 | Quill & Sons | Hessian sack | Online | 121 | 356.95 | 2026-10-09
     8  read      North | C0190 | Larkfield Mills | Twine, 500 m | Counter | 17 | 90.1 | 2026-10-14
     9  FAILS     no customer_no: South | Bramble Hardware | Galvanised pail | Phone | 24 | 299.76 | 4-Oct-26
    10  read      South | C0022 | Bramble Hardware | Hessian sack | Phone | 61 | 179.95 | 2026-10-17
    11  read      East | C0301 | Pemberley Garden Ce… | Galvanised pail | Online | 50 | 624.5 | 2026-10-21
    12  read      East | C0318 | Fennimore Café | Tea towel, linen | Online | 200 | 1190 | 2026-10-22
    13  read      West | C0407 | Tidewater Chandlery | Rope, 12 mm | Counter | 10 | 465 | 2026-10-27
    14  dropped   "Total": Total | 3,418.26
```

### The total row is now called Grand total: `regional-sales`

```
sales-grand-total.xlsx, sheet "Sales"
  8 rows read. The header is on row 5.

  COLUMNS
  region        text      A Region                                      North
  customer_no   text      B Cust No                                     C0114
  customer      text      C Customer                                    Quill & Sons
  product       text      D Product                                     Twine, 500 m
  channel       text      E Channel                                     Counter
  units         number    F Units                                       40
  net_sales     number    G Net Sales                                   212
  invoice_date  date      H Invoice Date                                2026-10-03

     5  header
     6  read      North | C0114 | Quill & Sons | Twine, 500 m | Counter | 40 | 212 | 2026-10-03
     7  read      North | C0114 | Quill & Sons | Hessian sack | Online | 121 | 356.95 | 2026-10-09
     8  read      North | C0190 | Larkfield Mills | Twine, 500 m | Counter | 17 | 90.1 | 2026-10-14
   ...            5 more rows read
    14  dropped   no customer_no: Grand total | 3,418.26
```

### The total row is now called Grand total: `regional-sales-strict`

```
sales-grand-total.xlsx, sheet "Sales"
  FAILS, and nothing is loaded:
  - row 14 has no customer_no: Grand total | 3,418.26. If it is not a row of data, add it to drop_rows.

  8 rows read. The header is on row 5.

  COLUMNS
  region        text      A Region                                      North
  customer_no   text      B Cust No                                     C0114
  customer      text      C Customer                                    Quill & Sons
  product       text      D Product                                     Twine, 500 m
  channel       text      E Channel                                     Counter
  units         number    F Units                                       40
  net_sales     number    G Net Sales                                   212
  invoice_date  date      H Invoice Date                                2026-10-03

     5  header
     6  read      North | C0114 | Quill & Sons | Twine, 500 m | Counter | 40 | 212 | 2026-10-03
     7  read      North | C0114 | Quill & Sons | Hessian sack | Online | 121 | 356.95 | 2026-10-09
     8  read      North | C0190 | Larkfield Mills | Twine, 500 m | Counter | 17 | 90.1 | 2026-10-14
   ...            5 more rows read
    14  FAILS     no customer_no: Grand total | 3,418.26
```

### A new column, Discount, appears: `regional-sales`

```
sales-new-column.xlsx, sheet "Sales"
  8 rows read. The header is on row 5.

  COLUMNS
  region        text      A Region                                      North
  customer_no   text      B Cust No                                     C0114
  customer      text      C Customer                                    Quill & Sons
  product       text      D Product                                     Twine, 500 m
  channel       text      E Channel                                     Counter
  units         number    F Units                                       40
  net_sales     number    G Net Sales                                   212
  invoice_date  date      H Invoice Date                                2026-10-03
  Not read: I "Discount"

     5  header
     6  read      North | C0114 | Quill & Sons | Twine, 500 m | Counter | 40 | 212 | 2026-10-03
     7  read      North | C0114 | Quill & Sons | Hessian sack | Online | 121 | 356.95 | 2026-10-09
     8  read      North | C0190 | Larkfield Mills | Twine, 500 m | Counter | 17 | 90.1 | 2026-10-14
   ...            5 more rows read
    14  dropped   no customer_no: Total | 3,418.26
```

