# Fingerprints after the hashing method changes, with a window

Twelve months are loaded by engine 2, hashing by method 1 (MD5 here). Engine 3 hashes by method 2. Its pipeline has a window of three months, so its first run extracts October to December: it compares those by method 1, finds none changed, and records them by method 2.

| method | groups | from | to |
|---|---|---|---|
| 1 | 9 | ["202601"] | ["202609"] |
| 2 | 3 | ["202610"] | ["202612"] |

**The table now holds two methods, and will until every group has been extracted again.** Then someone widens the window to a year. No row has changed at the source:

| Where the method is kept | Groups that look changed, of 12 |
|---|---|
| One format number for the target, in its load state row | 9 |
| On each fingerprint | 0 |

So the method goes on each row, and an old method's code can never be removed: a group outside the window may keep its first fingerprint for years.
