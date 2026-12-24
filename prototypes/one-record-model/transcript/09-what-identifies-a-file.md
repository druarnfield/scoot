# What identifies a file already loaded (a sketch)

Computed, not run against files: there is no file source yet. `jan.csv` has been loaded under `append`. What does each identity do next?

| What arrives | Holds new rows | path | path, size, modified time | path, content hash | content hash |
|---|---|---|---|---|---|
| the same file again | no | right | right | right | right |
| the same file, copied again (new modified time) | no | right | **loads twice** | right | right |
| the same file, moved to another folder | no | **loads twice** | **loads twice** | **loads twice** | right |
| a corrected file under the same name | yes | **misses it** | right | right | right |
| a second file that happens to be identical | yes | right | right | right | **misses it** |

No identity is right in every row, so this is the file sources' decision, perhaps the author's. A corrected file is worse than the table says: under `append` its old rows are still there, so loading it duplicates whatever did not change.

**Room in the model:** yes. It is a table hanging from the target's load state row, as fingerprints are, with one difference. Losing a fingerprint costs a rewrite; losing one of these loads a file twice. So a changed identity must follow the same rule as a changed hash: compare each file by the identity recorded on its row, and record the new one. It also grows for ever, since load state is never pruned (#248).
