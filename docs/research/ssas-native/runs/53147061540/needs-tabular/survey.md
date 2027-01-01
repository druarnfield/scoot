# The server's own rowsets, read for their types (tabular)

Each `$SYSTEM` view read whole as text and as binary XML, as the administrator where the runner made one.

## The declared type of a column against the binary type its cells were sent as

| declared | sent as | cells | first seen in |
|---|---|---|---|
| `(none)` | (no value) | 0 | discover_schema_rowsets.Restrictions |
| `uuid` | (no value) | 0 | dbschema_catalogs.DATABASE_GUID |
| `uuid` | SQL-UUID | 41191 | discover_schema_rowsets.SchemaGuid |
| `xmlDocument` | (no value) | 0 | discover_locks.LOCK_OBJECT_ID |
| `xsd:boolean` | (no value) | 0 | tmschema_measures.IsHidden |
| `xsd:boolean` | XSD-BOOLEAN | 748 | discover_properties.IsRequired |
| `xsd:dateTime` | (no value) | 0 | mdschema_input_datasources.CREATED_ON |
| `xsd:dateTime` | SQL-DATETIME | 402 | dbschema_catalogs.DATE_MODIFIED |
| `xsd:double` | (no value) | 0 | discover_storage_table_columns.DICTIONARY_TEMPERATURE |
| `xsd:double` | SQL-FLOAT | 6 | dbschema_catalogs.WEIGHTEDPOPULARITY |
| `xsd:float` | SQL-REAL | 6 | dbschema_catalogs.POPULARITY |
| `xsd:int` | (no value) | 0 | mdschema_functions.HELP_CONTEXT |
| `xsd:int` | SQL-INT | 18363 | mdschema_functions.RETURN_TYPE |
| `xsd:int` | SQL-NVARCHAR | 38 | discover_literals.LiteralMaxLength |
| `xsd:int` | SQL-SMALLINT | 19223 | discover_xevent_object_columns.COLUMN_ID |
| `xsd:int` | XSD-UNSIGNEDINT | 17 | mdschema_measures.MEASURE_AGGREGATOR |
| `xsd:long` | (no value) | 0 | tmschema_measures.DataType |
| `xsd:long` | SQL-BIGINT | 314 | dbschema_catalogs.VERSION |
| `xsd:long` | XSD-UNSIGNEDLONG | 792 | discover_connections.CONNECTION_BYTES_SENT |
| `xsd:short` | (no value) | 0 | dbschema_provider_types.MINIMUM_SCALE |
| `xsd:short` | SQL-SMALLINT | 62 | mdschema_measures.NUMERIC_SCALE |
| `xsd:string` | (no value) | 0 | mdschema_functions.DLL_NAME |
| `xsd:string` | SQL-BIGINT | 1 | discover_properties.Value |
| `xsd:string` | SQL-INT | 11 | discover_properties.Value |
| `xsd:string` | SQL-NVARCHAR | 108296 | discover_schema_rowsets.SchemaName |
| `xsd:string` | SQL-UUID | 3 | discover_sessions.SESSION_ID |
| `xsd:string` | XSD-BOOLEAN | 7 | discover_properties.Value |
| `xsd:unsignedInt` | (no value) | 0 | dbschema_tables.TABLE_PROPID |
| `xsd:unsignedInt` | SQL-INT | 25 | mdschema_dimensions.DIMENSION_ORDINAL |
| `xsd:unsignedInt` | XSD-UNSIGNEDINT | 811 | dbschema_catalogs.CLIENTCACHEREFRESHPOLICY |
| `xsd:unsignedLong` | (no value) | 0 | tmschema_tables.DefaultDetailRowsDefinitionID |
| `xsd:unsignedLong` | XSD-UNSIGNEDLONG | 1569 | tmschema_tables.ID |
| `xsd:unsignedShort` | (no value) | 0 | mdschema_properties.NUMERIC_PRECISION |
| `xsd:unsignedShort` | XSD-UNSIGNEDSHORT | 139 | dbschema_provider_types.DATA_TYPE |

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
| dbschema_tables | 125 | 125 | read | read |
| dbschema_provider_types | 12 | 12 | read | read |
| mdschema_measures | 1 | 1 | read | read |
| mdschema_dimensions | 2 | 2 | read | read |
| mdschema_hierarchies | 7 | 7 | read | read |
| mdschema_levels | 13 | 13 | read | read |
| mdschema_properties | 45 | 45 | read | read |
| mdschema_measuregroups | 1 | 1 | read | read |
| mdschema_kpis | 0 | 0 | read | read |
| mdschema_sets | 0 | 0 | read | read |
| mdschema_input_datasources | 0 | 0 | read | read |
| tmschema_tables | 1 | 1 | read | read |
| tmschema_columns | 7 | 7 | read | read |
| tmschema_partitions | 1 | 1 | read | read |
| tmschema_measures | 0 | 0 | read | read |
| tmschema_model | 1 | 1 | read | read |
| tmschema_data_sources | 0 | 0 | read | read |
| tmschema_relationships | 0 | 0 | read | read |
| tmschema_roles | 1 | 1 | read | read |
| tmschema_hierarchies | 0 | 0 | read | read |
| tmschema_column_storages | 15 | 15 | read | read |
| tmschema_segment_map_storages | 7 | 7 | read | read |
| discover_sessions | 8 | 0 | read | xmla: the connection was lost during the statement: row 1, column "SESSION_ELAPSED_TIME_MS": a cell of declared type "xsd:unsignedLong" arrived as SQL-BIGINT |
| discover_connections | 2 | 2 | read | read |
| discover_commands | 9 | 9 | read | read |
| discover_object_memory_usage | 105 | 105 | read | read |
| discover_object_activity | 29 | 29 | read | read |
| discover_memoryusage | 231 | 231 | read | read |
| discover_memorygrant | 0 | 0 | read | read |
| discover_locks | 0 | 0 | xmla: row 1, column "LOCK_OBJECT_ID": the cell holds an element, Object, where only text is read | xmla: the connection was lost during the statement: binary XML, byte 2819: row 1, column "LOCK_OBJECT_ID": a cell holds token kind 1 |
| discover_transactions | 1 | 1 | read | read |
| discover_jobs | 1 | 1 | read | read |
| discover_traces | 1 | 1 | read | read |
| discover_trace_columns | 43 | 43 | read | read |
| discover_trace_event_categories | 15 | 15 | read | read |
| discover_xevent_packages | 9 | 9 | read | read |
| discover_xevent_objects | 1299 | 1299 | read | read |
| discover_xevent_object_columns | 19223 | 19223 | read | read |
| discover_xevent_sessions | 0 | 0 | read | read |
| discover_xevent_session_targets | 0 | 0 | read | read |
| discover_storage_tables | 7 | 7 | read | read |
| discover_storage_table_columns | 15 | 15 | read | read |
| discover_storage_table_column_segments | 23 | 23 | read | read |
| discover_performance_counters | 0 | 0 | xmla: the server failed the statement: 0xC1220035 The 'PERF_COUNTER_NAME' restriction is required but is missing from the request. Consider using SYSTEMRESTRICTSCHEMA to provide restrictions. | xmla: the server failed the statement: 0xC1220035 The 'PERF_COUNTER_NAME' restriction is required but is missing from the request. Consider using SYSTEMRESTRICTSCHEMA to provide restrictions. |
| discover_db_connections | 0 | 0 | read | read |
| discover_master_key | 1 | 1 | read | read |
| discover_calc_dependency | 0 | 0 | read | read |
| discover_datasources | 0 | 0 | xmla: the server refused the statement: 0xC10C0021 The 'DISCOVER_DATASOURCES' request type was not recognized by the server. | xmla: the server refused the statement: 0xC10C0021 The 'DISCOVER_DATASOURCES' request type was not recognized by the server. |
| discover_db_mem_stats | 4 | 4 | read | read |
| discover_mem_stats | 14 | 14 | read | read |
| discover_ring_buffers | 0 | 0 | read | read |
| discover_lock_waits | 0 | 0 | xmla: the server refused the statement: 0xC10C0021 The 'DISCOVER_LOCK_WAITS' request type was not recognized by the server. | xmla: the server refused the statement: 0xC10C0021 The 'DISCOVER_LOCK_WAITS' request type was not recognized by the server. |
| discover_csdl_metadata | 0 | 0 | xmla: the server refused the statement: 0xC10C002E The CATALOG_NAME restriction is required but is missing from the request. | xmla: the server refused the statement: 0xC10C002E The CATALOG_NAME restriction is required but is missing from the request. |
| discover_xml_metadata | 0 | 0 | xmla: the server refused the statement: 0xC10C0021 The 'DISCOVER_XML_METADATA' request type was not recognized by the server. | xmla: the server refused the statement: 0xC10C0021 The 'DISCOVER_XML_METADATA' request type was not recognized by the server. |
| dmschema_mining_services | 9 | 9 | read | read |

## The first three rows of each view, text against binary

1357 cells in views both readers read to the same number of rows; 24 differ by bits. A view of the server's state may have moved between the two reads.

| view | column | declared | text | binary |
|---|---|---|---|---|
| discover_connections | `CONNECTION_ELAPSED_TIME_MS` | `xsd:long` | int `1237` | int `1239` |
| discover_connections | `CONNECTION_IDLE_TIME_MS` | `xsd:long` | int `1234` | int `1236` |
| discover_connections | `CONNECTION_ID` | `xsd:int` | int `218` | int `219` |
| discover_connections | `CONNECTION_HOST_NAME` | `xsd:string` | string `[::1]:52783` 11 UTF-16 units: 005b 003a 003a 0031 005d 003a 0035 0032 0037 0038 0033 | string `[::1]:52784` 11 UTF-16 units: 005b 003a 003a 0031 005d 003a 0035 0032 0037 0038 0034 |
| discover_connections | `CONNECTION_START_TIME` | `xsd:dateTime` | time `2027-01-01T13:50:36.6133330` ticks 639344082366133330, 0 ns beyond a tick | time `2027-01-01T13:50:36.6166670` ticks 639344082366166670, 0 ns beyond a tick |
| discover_connections | `CONNECTION_LAST_COMMAND_START_TIME` | `xsd:dateTime` | time `2027-01-01T13:50:36.6166670` ticks 639344082366166670, 0 ns beyond a tick | time `2027-01-01T13:50:36.6200000` ticks 639344082366200000, 0 ns beyond a tick |
| discover_connections | `CONNECTION_LAST_COMMAND_END_TIME` | `xsd:dateTime` | time `2027-01-01T13:50:36.6166670` ticks 639344082366166670, 0 ns beyond a tick | time `2027-01-01T13:50:36.6200000` ticks 639344082366200000, 0 ns beyond a tick |
| discover_commands | `SESSION_SPID` | `xsd:int` | int `856` | int `685` |
| discover_commands | `COMMAND_START_TIME` | `xsd:dateTime` | time `2027-01-01T13:50:36.6200000` ticks 639344082366200000, 0 ns beyond a tick | time `2027-01-01T13:50:36.4866670` ticks 639344082364866670, 0 ns beyond a tick |
| discover_commands | `COMMAND_TEXT` | `xsd:string` | string `SELECT * FROM $SYSTEM.DISCOVER_COMMANDS` 39 UTF-16 units: 0053 0045 004c 0045 0043 0054 0020 002a 0020 0046 0052 004f 004d 0020 0024 0053 0059 0053 0054 0045 004d 002e 0044 0049 0053 0043 004f 0056 0045 0052 005f 0043 004f 004d 004d 0041 004e 0044 0053 | string `SELECT * FROM $SYSTEM.MDSCHEMA_FUNCTIONS` 40 UTF-16 units: 0053 0045 004c 0045 0043 0054 0020 002a 0020 0046 0052 004f 004d 0020 0024 0053 0059 0053 0054 0045 004d 002e 004d 0044 0053 0043 0048 0045 004d 0041 005f 0046 0055 004e 0043 0054 0049 004f 004e 0053 |
| discover_commands | `COMMAND_END_TIME` | `xsd:dateTime` | null `` | time `2027-01-01T13:50:36.4866670` ticks 639344082364866670, 0 ns beyond a tick |
| discover_commands | `SESSION_SPID` | `xsd:int` | int `685` | int `859` |
| discover_commands | `COMMAND_START_TIME` | `xsd:dateTime` | time `2027-01-01T13:50:36.4866670` ticks 639344082364866670, 0 ns beyond a tick | time `2027-01-01T13:50:36.6233330` ticks 639344082366233330, 0 ns beyond a tick |
| discover_commands | `COMMAND_TEXT` | `xsd:string` | string `SELECT * FROM $SYSTEM.MDSCHEMA_FUNCTIONS` 40 UTF-16 units: 0053 0045 004c 0045 0043 0054 0020 002a 0020 0046 0052 004f 004d 0020 0024 0053 0059 0053 0054 0045 004d 002e 004d 0044 0053 0043 0048 0045 004d 0041 005f 0046 0055 004e 0043 0054 0049 004f 004e 0053 | string `SELECT * FROM $SYSTEM.DISCOVER_COMMANDS` 39 UTF-16 units: 0053 0045 004c 0045 0043 0054 0020 002a 0020 0046 0052 004f 004d 0020 0024 0053 0059 0053 0054 0045 004d 002e 0044 0049 0053 0043 004f 0056 0045 0052 005f 0043 004f 004d 004d 0041 004e 0044 0053 |
| discover_commands | `COMMAND_END_TIME` | `xsd:dateTime` | time `2027-01-01T13:50:36.4866670` ticks 639344082364866670, 0 ns beyond a tick | null `` |
| discover_memoryusage | `BaseObjectType` | `xsd:unsignedInt` | int `7143542` | int `4294967295` |
| discover_transactions | `TRANSACTION_ID` | `xsd:string` | string `2C588450-FB5C-453A-81E3-C0C254C3045B` 36 UTF-16 units: 0032 0043 0035 0038 0038 0034 0035 0030 002d 0046 0042 0035 0043 002d 0034 0035 0033 0041 002d 0038 0031 0045 0033 002d 0043 0030 0043 0032 0035 0034 0043 0033 0030 0034 0035 0042 | string `27388BCF-582E-4187-8DFB-B226248E1760` 36 UTF-16 units: 0032 0037 0033 0038 0038 0042 0043 0046 002d 0035 0038 0032 0045 002d 0034 0031 0038 0037 002d 0038 0044 0046 0042 002d 0042 0032 0032 0036 0032 0034 0038 0045 0031 0037 0036 0030 |
| discover_transactions | `TRANSACTION_SESSION_ID` | `xsd:string` | string `1F999820-F39F-46E8-93BA-3B12DB49D81E` 36 UTF-16 units: 0031 0046 0039 0039 0039 0038 0032 0030 002d 0046 0033 0039 0046 002d 0034 0036 0045 0038 002d 0039 0033 0042 0041 002d 0033 0042 0031 0032 0044 0042 0034 0039 0044 0038 0031 0045 | string `9FB39289-100D-44B8-AE2E-E076D34C2CE7` 36 UTF-16 units: 0039 0046 0042 0033 0039 0032 0038 0039 002d 0031 0030 0030 0044 002d 0034 0034 0042 0038 002d 0041 0045 0032 0045 002d 0045 0030 0037 0036 0044 0033 0034 0043 0032 0043 0045 0037 |
| discover_transactions | `TRANSACTION_START_TIME` | `xsd:dateTime` | time `2027-01-01T13:50:36.6533330` ticks 639344082366533330, 0 ns beyond a tick | time `2027-01-01T13:50:36.6566670` ticks 639344082366566670, 0 ns beyond a tick |
| discover_jobs | `SPID` | `xsd:int` | int `898` | int `901` |
| discover_jobs | `JOB_ID` | `xsd:int` | int `2196` | int `2202` |
| discover_jobs | `JOB_CREATION_TIME` | `xsd:dateTime` | time `2027-01-01T13:50:36.6633330` ticks 639344082366633330, 0 ns beyond a tick | time `2027-01-01T13:50:36.6666670` ticks 639344082366666670, 0 ns beyond a tick |
| discover_jobs | `JOB_START_TIME` | `xsd:dateTime` | time `2027-01-01T13:50:36.6633330` ticks 639344082366633330, 0 ns beyond a tick | time `2027-01-01T13:50:36.6666670` ticks 639344082366666670, 0 ns beyond a tick |
| discover_master_key | `KEY` | `xsd:string` | string `mLwhXS2N5k6o5dA4qslEQQQAAAAwAAAAUAAAABAAAAABAAAABwAAAP////8AAAAAAQIAAANmAAAA 
pAAAvzRztlSSPb+J32FSiZ62QzudGuUc/RpAAD/RCs3za4YfVrCjcsNS0K2nQBH0TyTRCZ3gdXHC 
L5k0BD1hcQ8CAAAAAACYvCFdLY3mTqjl0DiqyURB 
` 198 UTF-16 units | string `mLwhXS2N5k6o5dA4qslEQQQAAAAwAAAAUAAAABAAAAABAAAABwAAAP////8AAAAAAQIAAANmAAAA 
pAAAvzRztlSSPb+J32FSiZ62QzudGuUc/RpAACXVEa1bFObzxEZR8k4ucDYnVQmloF5j3dg+s21l 
qxFGOS2HKGACAAAAAACYvCFdLY3mTqjl0DiqyURB 
` 198 UTF-16 units |
