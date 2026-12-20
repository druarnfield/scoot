| sent | path | varchar bytes | varchar reads back as | equals the nvarchar |
|---|---|---|---|---|
| plain ascii | go-mssqldb | 706C61696E206173636969 | plain ascii | yes |
| café | go-mssqldb | 636166C3A9 | cafÃ© | NO |
| naïve Zoë | go-mssqldb | 6E61C3AF7665205A6FC3AB | naÃ¯ve ZoÃ« | NO |
| price €5 | go-mssqldb | 707269636520E282AC35 | price â‚¬5 | NO |
| Ærøskøbing | go-mssqldb | C38672C3B8736BC3B862696E67 | Ã†rÃ¸skÃ¸bing | NO |
| plain ascii | extension | 706C61696E206173636969 | plain ascii | yes |
| café | extension | 636166E9 | café | yes |
| naïve Zoë | extension | 6E61EF7665205A6FEB | naïve Zoë | yes |
| price €5 | extension | 7072696365208035 | price €5 | yes |
| Ærøskøbing | extension | C672F8736BF862696E67 | Ærøskøbing | yes |
