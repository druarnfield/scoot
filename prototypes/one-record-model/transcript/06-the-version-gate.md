# The version check before the commit, against a migration arriving at the same moment

Two real sessions on SQL Server 2019, taking turns. "Waits" means blocked by the other for 0.7 s. The database has `READ_COMMITTED_SNAPSHOT` on, as many warehouses do. The migration alters `pipeline_runs` and `load_state`, in that order.

### A. The run checks last, the migration writes the version last (what `migrate.go` does now, and #249 read literally)

| Who | Does | |
|---|---|---|
| the run | writes load state | done |
| the migration | alters `pipeline_runs` | done |
| the run | writes the run record | **waits** |
| the migration | alters `load_state` | **waits** |
| the migration | writes the version | done |
| the migration | commits | done |

- the run ends in: Transaction (Process ID 58) was deadlocked on lock resources with another process and has been chosen as the deadlock victim. Rerun the transaction. (SQL Server error 1205, state 56)
- the migration commits

### B. The migration takes the version row first, the run still checks last

| Who | Does | |
|---|---|---|
| the run | writes load state | done |
| the migration | takes the version row | done |
| the migration | alters `load_state` | **waits** |
| the run | checks the version | **waits** |
| the run | commits | done |

- the run commits
- the migration ends in: Transaction (Process ID 118) was deadlocked on lock resources with another process and has been chosen as the deadlock victim. Rerun the transaction. (SQL Server error 1205, state 56)

### C. Both take the version row first; the run gets there first

| Who | Does | |
|---|---|---|
| the run | checks the version | done |
| the migration | takes the version row | **waits** |
| the run | writes load state | done |
| the run | writes the run record | done |
| the run | commits | done |
| the migration | alters both tables | done |
| the migration | writes the version | done |
| the migration | commits | done |

- the run commits
- the migration commits

### D. Both take the version row first; the migration gets there first

| Who | Does | |
|---|---|---|
| the migration | takes the version row | done |
| the run | checks the version | **waits** |
| the migration | alters `load_state` | done |
| the migration | writes the version | done |
| the migration | commits | done |

- the run ends in: the state schema moved to version 3 while this run was going, and this engine knows version 2: nothing was changed
- the migration commits

### E. As C, but the run reads the version with no lock hint

| Who | Does | |
|---|---|---|
| the run | checks the version (plain `SELECT`) | done |
| the migration | takes the version row | done |
| the migration | alters `load_state` | done |
| the migration | writes the version | done |
| the migration | commits | done |
| the run | writes load state | done |
| the run | commits | done |

- the run commits
- the migration commits

In E both commit: the run has written version 2 records into a version 3 schema. A plain read under `READ_COMMITTED_SNAPSHOT` takes no lock.
