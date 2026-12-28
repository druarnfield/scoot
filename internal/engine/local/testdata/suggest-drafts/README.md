# The drafts of `scoot suggest` for the generated messy workbooks

Written by `TestADraftAndItsPreviewForEveryMessyWorkbook` (`internal/engine/local/suggest_messy_test.go`), which fails when a draft changes; `-update-drafts` writes them again. Each file holds the command, the declaration the tests hold for the workbook, the draft as `scoot suggest` prints it, and the draft's preview. A draft is RIGHT when a run through it would read the table the declaration gives, row for row and column for column, whatever names and types it guessed.

| Draft | Set against | Verdict | How |
|---|---|---|---|
| [`regional-sales-2026-09.xlsx`](regional-sales-2026-09.txt) | `sales_09` | RIGHT | its preview is the expected table: 8 rows, every column; not looked for, as the table holds nothing in it and the workbook has no such column: channel |
| [`regional-sales-2026-10.xlsx`](regional-sales-2026-10.txt) | `sales_10` | RIGHT | its preview is the expected table: 8 rows, every column |
| [`regional-sales-2026-11.xlsx`](regional-sales-2026-11.txt) | `sales_11` | RIGHT | its preview is the expected table: 8 rows, every column |
| [`regional-sales-2026-12.xlsx`](regional-sales-2026-12.txt) | `sales_12` | WRONG, WITHOUT SAYING SO | a run through the declaration fails, and the draft reads the workbook with nothing said |
| [`stock-count-2026-10.xlsx`](stock-count-2026-10.txt) | `stock` | RIGHT | its preview is the expected table: 7 rows, every column |
| [`stock-count-truncated.xlsx`](stock-count-truncated.txt) | `stock_truncated` | AS THE DECLARATION | no draft: the workbook is refused in the words a run through the declaration fails in |
| [`stock-count-empty.xlsx`](stock-count-empty.txt) | `stock_empty` | AS THE DECLARATION | no draft: the workbook is refused in the words a run through the declaration fails in |
| [`stock-count-really-html.xlsx`](stock-count-really-html.txt) | `stock_html` | AS THE DECLARATION | no draft: the workbook is refused in the words a run through the declaration fails in |
| [`~$stock-count-2026-10.xlsx`](lock-file-of-stock-count-2026-10.txt) | `stock_lock_file` | AS THE DECLARATION | no draft: the workbook is refused in the words a run through the declaration fails in |
| [`rebates-never-calculated.xlsx`](rebates-never-calculated.txt) | `rebates` | AS THE DECLARATION | a run through the draft would fail as one through the declaration does |
| [`order-export-touched.xlsx`](order-export-touched.txt) | `export_touched` | WRONG, AND IT SAYS SO | the declaration gives its table, and a run through the draft would fail |
| [`order-export-bad-cells.xlsx`](order-export-bad-cells.txt) | `export_bad_cells` | WRONG, AND IT SAYS SO | a run through the draft would fail, and not as one through the declaration does |
| [`price-list-1904.xlsx`](price-list-1904.txt) | `price_list` | WRONG, WITHOUT SAYING SO | it reads 6 rows of data, and the table has 5 |
| [`price-list-1904.xlsx --sheet Rates`](price-list-1904.sheet-Rates.txt) | `freight_rates` | RIGHT | its preview is the expected table: 4 rows, every column |
| [`payroll   (a pipeline with files: payroll-2026-10-protected.xlsx and excel.password)`](payroll-2026-10-protected.txt) | `payroll` | RIGHT | its preview is the expected table: 5 rows, every column |
| [`payroll_agile   (a pipeline with files: payroll-2026-10-protected-agile.xlsx and excel.password)`](payroll-2026-10-protected-agile.txt) | `payroll_agile` | RIGHT | its preview is the expected table: 5 rows, every column |
| [`supplier-invoices-2026-11.xlsx`](supplier-invoices-2026-11.txt) | `invoices_11` | WRONG, AND IT SAYS SO | the declaration gives its table, and a run through the draft would fail |
| [`supplier-invoices-2026-12.xlsx`](supplier-invoices-2026-12.txt) | `invoices_12` | WRONG, AND IT SAYS SO | a run through the draft would fail, and not as one through the declaration does |
| [`finance-pack-2026-10.xlsx`](finance-pack-2026-10.txt) | `finance_pack` | WRONG, WITHOUT SAYING SO | it reads 12 rows of data, and the table has 10 |
| [`depot-roster-2026-11.xlsx`](depot-roster-2026-11.txt) | `depot_roster` | WRONG, WITHOUT SAYING SO | it reads 10 rows of data, and the table has 8 |
| [`department-budgets-2027.xlsm`](department-budgets-2027.txt) | `department_budgets` | WRONG, AND IT SAYS SO | the declaration gives its table, and a run through the draft would fail |
| [`operations-dashboard-week-45.xlsx`](operations-dashboard-week-45.txt) | `-` | NOT COMPARED | the tests hold no declaration of the whole sheet: it holds three tables, drafted below by their ranges |
| [`operations-dashboard-week-45.xlsx --range B:E`](operations-dashboard-week-45.range-B-E.txt) | `depots` | WRONG, WITHOUT SAYING SO | it reads 4 rows of data, and the table has 3 |
| [`operations-dashboard-week-45.xlsx --range G:J`](operations-dashboard-week-45.range-G-J.txt) | `incidents` | RIGHT | its preview is the expected table: 6 rows, every column |
| [`operations-dashboard-week-45.xlsx --range B15:D28`](operations-dashboard-week-45.range-B15-D28.txt) | `carriers` | RIGHT | its preview is the expected table: 6 rows, every column |

- RIGHT: 9
- AS THE DECLARATION: 5
- WRONG, AND IT SAYS SO: 5
- WRONG, WITHOUT SAYING SO: 5
- NOT COMPARED: 1

25 drafts of 21 workbooks, set against 24 declarations.
