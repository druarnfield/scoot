# PROTOTYPE: what SSAS sends when something fails

Throwaway code for map #96. Starts from `spikes/xmla-multidimensional` (NTLM login, sealing, DIME, unchanged in `wire.go`) and provokes one failure per `-case`: stale session, unknown database, refused statement, cancel from a second connection, refresh during a query, refused login, unknown instance. It prints the whole unsealed reply, whether the socket stayed open, and whether a following statement works.

Run against the SSAS test VM (read `docs/agents/ssas-vm.md` first): `go build -o probe . && ./run.sh tab -case session`. Results: `FINDINGS.md`; raw replies, scrubbed: `logs/`.
