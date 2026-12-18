# What the fork's licence and provenance rule allow a Go port to carry over

Research for issue #99 (map #96). Not legal advice: the texts are quoted or paraphrased, and anything that is my reading of them is marked **Interpretation**.

Sources read, all at `druarnfield/xmla-extension` branch `claude/chunked-execute` (head `cdef590`) unless stated:

- `LICENSE` (Apache-2.0, unmodified text, boilerplate "Copyright 2026 the xmla extension authors").
- `.specify/memory/constitution.md`, section "Provenance Boundary" and Principle IV.
- `ARCHITECTURE.md`, section "`sealing` - the post-authentication frame".
- `README.md`, section "Licence" ("Apache-2.0.").
- Apache License 2.0 text (as shipped in the fork's `LICENSE`), the ASF License FAQ (apache.org/foundation/license-faq.html) and the ASF licensing how-to (infra.apache.org/licensing-howto.html).
- This repo: no `LICENSE` file; GitHub reports `licenseInfo: null` for `druarnfield/scoot` (public repo).

## Facts about the fork

- The fork is a GitHub fork of `hugr-lab/xmla-extention`, which is Apache-2.0 per GitHub.
- Neither the fork nor upstream has a `NOTICE` file (both return 404 for `NOTICE`).
- The fork's C++ source files carry no per-file copyright or licence header (first lines of `src/xmla_connection.cpp` and `src/xmla_extension.cpp` are `#include`s).
- The fork's `LICENSE` copyright line is a generic "the xmla extension authors".

## 1. What Apache-2.0 requires of a Go translation in another repo

**Is a translation a Derivative Work?** Section 1 defines "Derivative Works" as "any work, whether in Source or Object form, that is based on (or derived from) the Work and for which the editorial revisions, annotations, elaborations, or other modifications represent, as a whole, an original work of authorship." The full definition goes on to exclude works that "remain separable from, or merely link (or bind by name) to the interfaces of, the Work". The text does not name "translation into another language" in the part I read for the Derivative Works definition (the Section 1 "Object form" definition does mention "translations" of Source form, but that concerns compiled output, not porting).

**Interpretation.** A Go file written by reading a C++ file and reproducing its logic (structure, algorithm, names, comments) is "based on" it and is a Derivative Work. A Go file written from the [MS-SSAS] / [MS-NLMP] specs and the recorded findings, without following the C++ expression, is not based on the Work. Where a file sits between the two is a judgement call; the safe working assumption is "if I opened the C++ while writing it, treat it as derived".

**What Section 4 requires if you distribute a Derivative Work** (it applies on redistribution, not on private use):

- (a) give recipients a copy of the License.
- (b) "cause any modified files to carry prominent notices stating that You changed the files".
- (c) retain, in Source form, "all copyright, patent, trademark, and attribution notices from the Source form of the Work", except those that do not pertain to the derivative.
- (d) if the Work has a NOTICE file, carry its attribution notices. This fork has none, so (d) is empty today.
- You "may add Your own copyright statement to Your modifications and may provide additional or different license terms and conditions ... for any such Derivative Works as a whole", provided the rest of the conditions are met.

The ASF FAQ says the same in plain terms: "You may distribute the result under a different license, but you need to acknowledge the use of the Foundation's software", and "the original code is still covered by the Apache license and you must comply with its terms."

**What that means in practice.**

- (c): the source files have no notice headers, so there is nothing per-file to retain. The `LICENSE` line "Copyright 2026 the xmla extension authors" is the only notice. **Interpretation:** carrying it forward in a NOTICE-style attribution is cheap and removes doubt.
- (b): "prominent notices stating that You changed the files" is per modified file. A Go file ported from C++ is a new file, not a modified copy, so the clause fits awkwardly. **Interpretation:** a one-line comment at the top of each ported Go file ("Ported from druarnfield/xmla-extension src/..., Apache-2.0, changed: translated to Go") satisfies the clause under either reading, and also serves the provenance trail below.
- (a): ship the Apache-2.0 text with whatever is distributed. A copy under the package directory (so it travels if the package is lifted into its own module, as the map intends) is the straightforward way.
- ASF's NOTICE guidance (licensing-howto) says NOTICE is "reserved for a certain subset of legally required notifications" and to add nothing "not legally required". With no upstream NOTICE, scoot has no NOTICE content it must reproduce; a NOTICE is optional. The ASF page is written for ASF projects bundling third-party work, so it is guidance by analogy, not a rule on scoot.

## 2. The Provenance Boundary

Verbatim from the constitution:

> Understanding of the sealed frame was recovered by decompiling a Microsoft client assembly. That material is a **reference for understanding only**.
> - No decompiled source, IL listing, or verbatim extract of it may be copied, vendored, committed, or quoted at length in this repository.
> - Findings - a field layout, a byte order, a size, a control-flow fact - may be recorded and cited, because a fact about a wire format is not the expression that revealed it.
> - Where a finding is cited, the citation names the type and member it came from so a reader can verify it independently, without reproducing the code.
>
> Rationale: the reference repository holds findings and never decompiled source. That boundary is what makes this work distributable, and it does not survive being blurred once.

Related Principle IV: every byte "MUST be traceable to normative text in the Microsoft Open Specifications, cited at the point of implementation". Where the spec is silent ("which it is for the entire post-authentication sealed frame") the claim must trace to a recorded fixture or a named reproducible experiment and be marked UNVERIFIED until then. Observation beats spec where they disagree, recorded with the divergence. The constitution calls the project "a clean-room implementation".

What the boundary scopes: it governs the decompiled Microsoft material, "in this repository" (the fork). It does not itself restrict the fork's own C++, which is Apache-2.0 original work (plus upstream's). So there are three kinds of input to a Go port:

| Input | May the Go port carry it over? |
|---|---|
| The fork's C++ logic (DIME framing, SOAP `Authenticate` loop, rowset parser, chunking) | Yes as a Derivative Work under Apache-2.0, with the Section 4 steps above. |
| Findings recorded in the fork (`ARCHITECTURE.md`: sealed frame is `uint16 dataSize \| uint16 tokenSize \| ciphertext \| token`, ciphertext first; the UTF-8 BOM sealed as its own frame; `specs/001-xmla-tcp-binding/` decisions) | Yes. Per the constitution, a wire-format fact is not the expression that revealed it. Cite the finding and its type/member citation, and mark UNVERIFIED where the fork does. |
| Decompiled Microsoft source, IL, verbatim extracts | No. Never copied, vendored or committed. The scoot repo must hold none, and that includes anything the fork's `specs/` or notes might quote at length (check before lifting text from there). |

**Interpretation, the part the issue actually asks about:** the sealed-frame layer is the only part with no [MS-SSAS] basis, so there the Go port is re-derived from the recorded findings and fixtures, not from the C++ logic of how Microsoft's client does it. For the parts that [MS-SSAS] / [MS-NLMP] do document (DIME records, SOAP Authenticate, NTLM messages), the port can either translate the fork's C++ (Apache-2.0) or be written from the spec; the spec citation at the point of implementation is wanted either way (Principle IV). Translating the C++ is allowed by the licence; the Go package should still be spec-cited so it stands on its own if lifted out.

Whether the boundary binds scoot is a question for scoot's owner: the constitution is the fork's, and its text says "this repository". **Interpretation:** scoot is the same author, the rationale (distributability) transfers fully, and the findings are being re-used, so adopting the same three rules for the Go package costs nothing. Recommend writing them into the package's own notes or a scoot ADR.

## 3. Scoot's own licence

Scoot has no `LICENSE` file and GitHub shows no licence. Apache-2.0 Section 4 allows a Derivative Work to be "under additional or different license terms" for "Your modifications ... as a whole", provided the Section 4 conditions are met; the ASF FAQ confirms redistribution "under a different license" is fine with acknowledgement. Nothing requires scoot to adopt Apache-2.0 or any licence.

Consequences (**Interpretation**):

- No conflict. An unlicensed or differently licensed scoot can contain an Apache-2.0 derived package. The ported files stay Apache-2.0 in the sense that recipients get them with the Apache-2.0 text and notices; scoot's other files are not touched by it.
- Having no licence is itself a separate matter. Under default copyright, others have no right to use or redistribute scoot's code at all; scoot is public, so that is worth a deliberate choice. That is independent of this port and not forced by it.
- The cleanest layout, given the map's plan to lift the package into its own module: put the XMLA client in its own directory with its own `LICENSE` (Apache-2.0), a short attribution to `druarnfield/xmla-extension` and, through it, `hugr-lab/xmla-extention`, and a per-file "ported from ... changed" line. Then the licence boundary matches the package boundary and scoot's licence decision stays open.
- If scoot later picks Apache-2.0 for itself, nothing changes beyond removing the need for a separate file. If it picks a copyleft licence, check compatibility: the ASF FAQ says Apache-2.0 is compatible with GPLv3 and not with GPLv2.
- Attribution should name the upstream (`hugr-lab/xmla-extention`) as well as the fork: the fork is a GitHub fork of it, and the Work the port derives from includes upstream's code. **Open point:** which fork files are upstream's and which are ours was not examined here; it does not change the obligations, only whose name the attribution carries.

## What to do (checklist for the spec)

1. Package directory carries a copy of the Apache-2.0 `LICENSE` and a short attribution file naming `druarnfield/xmla-extension` (branch/commit) and `hugr-lab/xmla-extention`. No upstream NOTICE exists, so none needs reproducing.
2. Each ported Go file starts with a comment: source file in the fork, Apache-2.0, "translated to Go; changed". Files written from the specs only get a spec citation instead.
3. Cite [MS-SSAS] / [MS-NLMP] section at the point of implementation (the fork's Principle IV). For the sealed frame, cite the recorded finding (including its type/member citation) and mark UNVERIFIED as the fork does.
4. Nothing decompiled enters scoot: no source, IL or long extracts. Check any fork `specs/` text before lifting it.
5. Record the choice (Apache-2.0 for the package, scoot's own licence open) in an ADR or the package notes. A scoot-wide licence is a separate decision.
