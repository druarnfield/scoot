# Load an encrypted workbook

For the author whose workbook asks for a password when it is opened: the key that gives scoot the password.

Give the password in the `excel` block, as a reference to an environment variable:

```yaml
# pipelines/people/payroll.yaml
source: people_share
files: payroll-{month}-protected.xlsx
format: excel
excel:
  password: {env: PAYROLL_WORKBOOK_PASSWORD}
  every_row_has: [emp_no]
  drop_rows: [Total]
columns:
  emp_no: nvarchar(20)
target: staging.payroll
strategy: append
```

```
export PAYROLL_WORKBOOK_PASSWORD='Harbour-Lane-26'
```

[An encrypted workbook](../reference/workbooks.md#an-encrypted-workbook) has every rule of the password, and what a workbook that does not open says.
