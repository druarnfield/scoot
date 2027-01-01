# The server's own rowsets, read for their types (multidimensional)

Each `$SYSTEM` view read whole as text and as binary XML, as the administrator where the runner made one.

## The declared type of a column against the binary type its cells were sent as

| declared | sent as | cells | first seen in |
|---|---|---|---|
| `(none)` | (no value) | 0 | discover_schema_rowsets.Restrictions |
| `uuid` | (no value) | 0 | dbschema_catalogs.DATABASE_GUID |
| `uuid` | SQL-UUID | 10700 | discover_schema_rowsets.SchemaGuid |
| `xmlDocument` | (no value) | 0 | discover_locks.LOCK_OBJECT_ID |
| `xsd:boolean` | (no value) | 0 | tmschema_partitions.RetainDataTillForceCalculate |
| `xsd:boolean` | XSD-BOOLEAN | 36377 | discover_properties.IsRequired |
| `xsd:dateTime` | (no value) | 0 | tmschema_partitions.ModifiedTime |
| `xsd:dateTime` | SQL-DATETIME | 15201 | dbschema_catalogs.DATE_MODIFIED |
| `xsd:double` | (no value) | 0 | discover_storage_table_columns.DICTIONARY_TEMPERATURE |
| `xsd:double` | SQL-FLOAT | 3 | dbschema_catalogs.WEIGHTEDPOPULARITY |
| `xsd:float` | (no value) | 0 | discover_db_mem_stats.POPULARITY |
| `xsd:float` | SQL-REAL | 3 | dbschema_catalogs.POPULARITY |
| `xsd:int` | (no value) | 0 | mdschema_functions.HELP_CONTEXT |
| `xsd:int` | SQL-INT | 31133 | mdschema_functions.RETURN_TYPE |
| `xsd:int` | SQL-NVARCHAR | 38 | discover_literals.LiteralMaxLength |
| `xsd:int` | SQL-SMALLINT | 4841 | discover_xevent_object_columns.COLUMN_ID |
| `xsd:int` | XSD-UNSIGNEDINT | 350 | mdschema_measures.MEASURE_AGGREGATOR |
| `xsd:long` | (no value) | 0 | dbschema_catalogs.VERSION |
| `xsd:long` | SQL-BIGINT | 15 | discover_connections.CONNECTION_ELAPSED_TIME_MS |
| `xsd:long` | XSD-UNSIGNEDLONG | 22577 | discover_connections.CONNECTION_BYTES_SENT |
| `xsd:short` | (no value) | 0 | dbschema_provider_types.MINIMUM_SCALE |
| `xsd:short` | SQL-SMALLINT | 21228 | mdschema_measures.NUMERIC_SCALE |
| `xsd:string` | (no value) | 0 | mdschema_functions.DLL_NAME |
| `xsd:string` | SQL-BIGINT | 1 | discover_properties.Value |
| `xsd:string` | SQL-INT | 11 | discover_properties.Value |
| `xsd:string` | SQL-NVARCHAR | 229694 | discover_schema_rowsets.SchemaName |
| `xsd:string` | SQL-UUID | 3 | discover_sessions.SESSION_ID |
| `xsd:string` | XSD-BOOLEAN | 7 | discover_properties.Value |
| `xsd:unsignedInt` | (no value) | 0 | dbschema_tables.TABLE_PROPID |
| `xsd:unsignedInt` | SQL-INT | 2957 | mdschema_dimensions.DIMENSION_ORDINAL |
| `xsd:unsignedInt` | XSD-UNSIGNEDINT | 40074 | dbschema_catalogs.CLIENTCACHEREFRESHPOLICY |
| `xsd:unsignedLong` | (no value) | 0 | tmschema_partitions.ID |
| `xsd:unsignedLong` | XSD-UNSIGNEDLONG | 55865 | discover_memoryusage.MemoryID |
| `xsd:unsignedShort` | (no value) | 0 | mdschema_properties.NUMERIC_PRECISION |
| `xsd:unsignedShort` | XSD-UNSIGNEDSHORT | 39181 | dbschema_provider_types.DATA_TYPE |

## Each view

| view | rows, text | rows, binary | the text reader | the binary reader |
|---|---|---|---|---|
| discover_schema_rowsets | 0 | 0 | xmla: row 1, column "Restrictions": the cell holds an element, Name, where only text is read | xmla: the connection was lost during the statement: binary XML, byte 2706: row 1, column "Restrictions": a cell holds token kind 1 |
| discover_keywords | 688 | 688 | read | read |
| discover_literals | 19 | 19 | read | read |
| discover_enumerators | 25 | 25 | read | read |
| discover_properties | 141 | 141 | read | read |
| mdschema_functions | 154 | 154 | xmla: row 155, column "PARAMETERINFO": the cell holds an element, NAME, where only text is read | xmla: the connection was lost during the statement: binary XML, byte 51265: row 155, column "PARAMETERINFO": a cell holds token kind 1 |
| dbschema_catalogs | 3 | 3 | read | read |
| dbschema_tables | 303 | 303 | read | read |
| dbschema_provider_types | 12 | 12 | read | read |
| mdschema_measures | 337 | 337 | read | read |
| mdschema_dimensions | 170 | 170 | read | read |
| mdschema_hierarchies | 1389 | 1389 | read | read |
| mdschema_levels | 3174 | 3174 | read | read |
| mdschema_properties | 13919 | 13919 | read | read |
| mdschema_measuregroups | 47 | 47 | read | read |
| mdschema_kpis | 24 | 24 | read | read |
| mdschema_sets | 28 | 28 | read | read |
| mdschema_input_datasources | 1 | 1 | read | read |
| tmschema_tables | 0 | 0 | read | read |
| tmschema_columns | 0 | 0 | read | read |
| tmschema_partitions | 0 | 0 | read | read |
| tmschema_measures | 0 | 0 | read | read |
| tmschema_model | 0 | 0 | read | read |
| tmschema_data_sources | 0 | 0 | read | read |
| tmschema_relationships | 0 | 0 | read | read |
| tmschema_roles | 0 | 0 | read | read |
| tmschema_hierarchies | 0 | 0 | read | read |
| tmschema_column_storages | 0 | 0 | read | read |
| tmschema_segment_map_storages | 0 | 0 | read | read |
| discover_sessions | 6 | 0 | read | xmla: the connection was lost during the statement: row 1, column "SESSION_ELAPSED_TIME_MS": a cell of declared type "xsd:unsignedLong" arrived as SQL-BIGINT |
| discover_connections | 1 | 1 | read | read |
| discover_commands | 7 | 7 | read | read |
| discover_object_memory_usage | 3539 | 3539 | read | read |
| discover_object_activity | 762 | 762 | read | read |
| discover_memoryusage | 11173 | 11173 | read | read |
| discover_memorygrant | 0 | 0 | read | read |
| discover_locks | 0 | 0 | xmla: row 1, column "LOCK_OBJECT_ID": the cell holds an element, Object, where only text is read | xmla: the connection was lost during the statement: binary XML, byte 2819: row 1, column "LOCK_OBJECT_ID": a cell holds token kind 1 |
| discover_transactions | 1 | 1 | read | read |
| discover_jobs | 1 | 1 | read | read |
| discover_traces | 1 | 1 | read | read |
| discover_trace_columns | 43 | 43 | read | read |
| discover_trace_event_categories | 15 | 15 | read | read |
| discover_xevent_packages | 3 | 3 | read | read |
| discover_xevent_objects | 465 | 465 | read | read |
| discover_xevent_object_columns | 4841 | 4841 | read | read |
| discover_xevent_sessions | 0 | 0 | read | read |
| discover_xevent_session_targets | 0 | 0 | read | read |
| discover_storage_tables | 0 | 0 | xmla: the server failed the statement: 0xC1360001 Functionality available only when Analysis Services is in Tabular mode. | xmla: the server failed the statement: 0xC1360001 Functionality available only when Analysis Services is in Tabular mode. |
| discover_storage_table_columns | 0 | 0 | xmla: the server failed the statement: 0xC1360001 Functionality available only when Analysis Services is in Tabular mode. | xmla: the server failed the statement: 0xC1360001 Functionality available only when Analysis Services is in Tabular mode. |
| discover_storage_table_column_segments | 0 | 0 | xmla: the server failed the statement: 0xC1360001 Functionality available only when Analysis Services is in Tabular mode. | xmla: the server failed the statement: 0xC1360001 Functionality available only when Analysis Services is in Tabular mode. |
| discover_performance_counters | 0 | 0 | xmla: the server failed the statement: 0xC1220035 Errors from the SQL query module: The 'PERF_COUNTER_NAME' restriction is required but is missing from the request. Consider using SYSTEMRESTRICTSCHEMA to provide restrict… | xmla: the server failed the statement: 0xC1220035 Errors from the SQL query module: The 'PERF_COUNTER_NAME' restriction is required but is missing from the request. Consider using SYSTEMRESTRICTSCHEMA to provide restrict… |
| discover_db_connections | 0 | 0 | read | read |
| discover_master_key | 1 | 1 | read | read |
| discover_calc_dependency | 0 | 0 | xmla: the server refused the statement: 0xC10C000B XML for Analysis parser: The restriction value provided by the consumer either does not match other restrictions or refers to an unknown object. | xmla: the server refused the statement: 0xC10C000B XML for Analysis parser: The restriction value provided by the consumer either does not match other restrictions or refers to an unknown object. |
| discover_datasources | 0 | 0 | xmla: the server refused the statement: 0xC10C0021 XML for Analysis parser: The 'DISCOVER_DATASOURCES' request type was not recognized by the server. | xmla: the server refused the statement: 0xC10C0021 XML for Analysis parser: The 'DISCOVER_DATASOURCES' request type was not recognized by the server. |
| discover_db_mem_stats | 0 | 0 | read | read |
| discover_mem_stats | 0 | 0 | read | read |
| discover_ring_buffers | 0 | 0 | read | read |
| discover_lock_waits | 0 | 0 | xmla: the server refused the statement: 0xC10C0021 XML for Analysis parser: The 'DISCOVER_LOCK_WAITS' request type was not recognized by the server. | xmla: the server refused the statement: 0xC10C0021 XML for Analysis parser: The 'DISCOVER_LOCK_WAITS' request type was not recognized by the server. |
| discover_csdl_metadata | 0 | 0 | xmla: the server refused the statement: 0xC10C002E XML for Analysis parser: The CATALOG_NAME restriction is required but is missing from the request. | xmla: the server refused the statement: 0xC10C002E XML for Analysis parser: The CATALOG_NAME restriction is required but is missing from the request. |
| discover_xml_metadata | 0 | 0 | xmla: the server refused the statement: 0xC10C0021 XML for Analysis parser: The 'DISCOVER_XML_METADATA' request type was not recognized by the server. | xmla: the server refused the statement: 0xC10C0021 XML for Analysis parser: The 'DISCOVER_XML_METADATA' request type was not recognized by the server. |
| dmschema_mining_services | 9 | 9 | read | read |

## The first three rows of each view, text against binary

1005 cells in views both readers read to the same number of rows; 26 differ by bits. A view of the server's state may have moved between the two reads.

| view | column | declared | text | binary |
|---|---|---|---|---|
| discover_connections | `CONNECTION_ID` | `xsd:int` | int `245` | int `246` |
| discover_connections | `CONNECTION_HOST_NAME` | `xsd:string` | string `[::1]:58783` 11 UTF-16 units: 005b 003a 003a 0031 005d 003a 0035 0038 0037 0038 0033 | string `[::1]:58785` 11 UTF-16 units: 005b 003a 003a 0031 005d 003a 0035 0038 0037 0038 0035 |
| discover_connections | `CONNECTION_START_TIME` | `xsd:dateTime` | time `2027-01-01T13:52:50.9533330` ticks 639344083709533330, 0 ns beyond a tick | time `2027-01-01T13:52:50.9600000` ticks 639344083709600000, 0 ns beyond a tick |
| discover_connections | `CONNECTION_LAST_COMMAND_START_TIME` | `xsd:dateTime` | time `2027-01-01T13:52:50.9533330` ticks 639344083709533330, 0 ns beyond a tick | time `2027-01-01T13:52:50.9633330` ticks 639344083709633330, 0 ns beyond a tick |
| discover_connections | `CONNECTION_LAST_COMMAND_END_TIME` | `xsd:dateTime` | time `2027-01-01T13:52:50.9533330` ticks 639344083709533330, 0 ns beyond a tick | time `2027-01-01T13:52:50.9633330` ticks 639344083709633330, 0 ns beyond a tick |
| discover_commands | `SESSION_SPID` | `xsd:int` | int `1934` | int `936` |
| discover_commands | `COMMAND_START_TIME` | `xsd:dateTime` | time `2027-01-01T13:52:50.9700000` ticks 639344083709700000, 0 ns beyond a tick | time `2027-01-01T13:52:47.9566670` ticks 639344083679566670, 0 ns beyond a tick |
| discover_commands | `COMMAND_CPU_TIME_MS` | `xsd:long` | int `0` | int `15` |
| discover_commands | `COMMAND_TEXT` | `xsd:string` | string `SELECT * FROM $SYSTEM.DISCOVER_COMMANDS` 39 UTF-16 units: 0053 0045 004c 0045 0043 0054 0020 002a 0020 0046 0052 004f 004d 0020 0024 0053 0059 0053 0054 0045 004d 002e 0044 0049 0053 0043 004f 0056 0045 0052 005f 0043 004f 004d 004d 0041 004e 0044 0053 | string `WITH MEMBER [Measures].[p_ctl] AS "a" + Chr(1) + "b"
SELECT {[Measures].[p_ctl]} ON COLUMNS FROM [Adventure Works]` 114 UTF-16 units |
| discover_commands | `COMMAND_END_TIME` | `xsd:dateTime` | null `` | time `2027-01-01T13:52:47.9566670` ticks 639344083679566670, 0 ns beyond a tick |
| discover_commands | `SESSION_SPID` | `xsd:int` | int `936` | int `1329` |
| discover_commands | `COMMAND_START_TIME` | `xsd:dateTime` | time `2027-01-01T13:52:47.9566670` ticks 639344083679566670, 0 ns beyond a tick | time `2027-01-01T13:52:49.1800000` ticks 639344083691800000, 0 ns beyond a tick |
| discover_commands | `COMMAND_CPU_TIME_MS` | `xsd:long` | int `15` | int `0` |
| discover_commands | `COMMAND_TEXT` | `xsd:string` | string `WITH MEMBER [Measures].[p_ctl] AS "a" + Chr(1) + "b"
SELECT {[Measures].[p_ctl]} ON COLUMNS FROM [Adventure Works]` 114 UTF-16 units | string `SELECT * FROM $SYSTEM.MDSCHEMA_FUNCTIONS` 40 UTF-16 units: 0053 0045 004c 0045 0043 0054 0020 002a 0020 0046 0052 004f 004d 0020 0024 0053 0059 0053 0054 0045 004d 002e 004d 0044 0053 0043 0048 0045 004d 0041 005f 0046 0055 004e 0043 0054 0049 004f 004e 0053 |
| discover_commands | `COMMAND_END_TIME` | `xsd:dateTime` | time `2027-01-01T13:52:47.9566670` ticks 639344083679566670, 0 ns beyond a tick | time `2027-01-01T13:52:49.1833330` ticks 639344083691833330, 0 ns beyond a tick |
| discover_memoryusage | `BaseObjectType` | `xsd:unsignedInt` | int `7143542` | int `6619234` |
| discover_memoryusage | `BaseObjectType` | `xsd:unsignedInt` | int `1881461353` | int `6684783` |
| discover_memoryusage | `BaseObjectType` | `xsd:unsignedInt` | int `352911360` | int `6357060` |
| discover_transactions | `TRANSACTION_ID` | `xsd:string` | string `79FD5D08-4298-40CD-9C1A-2DEA8CA5EA55` 36 UTF-16 units: 0037 0039 0046 0044 0035 0044 0030 0038 002d 0034 0032 0039 0038 002d 0034 0030 0043 0044 002d 0039 0043 0031 0041 002d 0032 0044 0045 0041 0038 0043 0041 0035 0045 0041 0035 0035 | string `C24F7142-196D-45A3-A0AE-E73FE2696079` 36 UTF-16 units: 0043 0032 0034 0046 0037 0031 0034 0032 002d 0031 0039 0036 0044 002d 0034 0035 0041 0033 002d 0041 0030 0041 0045 002d 0045 0037 0033 0046 0045 0032 0036 0039 0036 0030 0037 0039 |
| discover_transactions | `TRANSACTION_SESSION_ID` | `xsd:string` | string `6932B473-1ACD-45F1-AB35-6692F21A181A` 36 UTF-16 units: 0036 0039 0033 0032 0042 0034 0037 0033 002d 0031 0041 0043 0044 002d 0034 0035 0046 0031 002d 0041 0042 0033 0035 002d 0036 0036 0039 0032 0046 0032 0031 0041 0031 0038 0031 0041 | string `3537A6CA-F995-4BB1-BEFA-1F5B3EAE34DC` 36 UTF-16 units: 0033 0035 0033 0037 0041 0036 0043 0041 002d 0046 0039 0039 0035 002d 0034 0042 0042 0031 002d 0042 0045 0046 0041 002d 0031 0046 0035 0042 0033 0045 0041 0045 0033 0034 0044 0043 |
| discover_transactions | `TRANSACTION_START_TIME` | `xsd:dateTime` | time `2027-01-01T13:52:51.3700000` ticks 639344083713700000, 0 ns beyond a tick | time `2027-01-01T13:52:51.3800000` ticks 639344083713800000, 0 ns beyond a tick |
| discover_jobs | `SPID` | `xsd:int` | int `1976` | int `1979` |
| discover_jobs | `JOB_ID` | `xsd:int` | int `2093` | int `2099` |
| discover_jobs | `JOB_CREATION_TIME` | `xsd:dateTime` | time `2027-01-01T13:52:51.3866670` ticks 639344083713866670, 0 ns beyond a tick | time `2027-01-01T13:52:51.3933330` ticks 639344083713933330, 0 ns beyond a tick |
| discover_jobs | `JOB_START_TIME` | `xsd:dateTime` | time `2027-01-01T13:52:51.3866670` ticks 639344083713866670, 0 ns beyond a tick | time `2027-01-01T13:52:51.3933330` ticks 639344083713933330, 0 ns beyond a tick |
| discover_master_key | `KEY` | `xsd:string` | string `mLwhXS2N5k6o5dA4qslEQQQAAAAwAAAAUAAAABAAAAABAAAABwAAAP////8AAAAAAQIAAANmAAAA 
pAAAcHx/qLWALJQQudlRHJekXZRApHC2Ma7LAI1Jgc0EXgHYz4clFkMDphIcYkP9SxkzByMfIZms 
UsCy2vACXOcCAAAAAACYvCFdLY3mTqjl0DiqyURB 
` 198 UTF-16 units | string `mLwhXS2N5k6o5dA4qslEQQQAAAAwAAAAUAAAABAAAAABAAAABwAAAP////8AAAAAAQIAAANmAAAA 
pAAAcHx/qLWALJQQudlRHJekXZRApHC2Ma7LAPgamd8T2l9XdkoQoi5hVTka9vhKfU+VuZgn4xiW 
zcs7FzogpH0CAAAAAACYvCFdLY3mTqjl0DiqyURB 
` 198 UTF-16 units |
