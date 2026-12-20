# An Oracle 19c for tests, and under what terms

Research for issue #159 (map #152). Read 2026-12-20. Nothing was installed, pulled, downloaded or connected to; every page was read in a browser-style fetch only.

**This is not legal advice.** The author is not a lawyer. Licence text is quoted; what it "appears to allow" is a reading, marked **Reading**. Only a person who accepts the terms, or Oracle, can say what they mean for scoot. Labels used below: **Verified** (a page that says it, linked) and **Inference** (the author's, to be checked).

## Answer in brief

- A 19c can be had three ways with Oracle's own bits: the registry image `container-registry.oracle.com/database/enterprise_ru` (Oracle SSO login and a click-through, 3.6 GB), an image built from `oracle/docker-images` with the installer zip (Oracle SSO login and a click-through, build-it-yourself), or an Oracle-published Azure Marketplace VM image. No third-party 19c image is the right route: `gvenzl/oci-oracle-xe` has no 19c tag.
- All 19c routes sit under Oracle's *development-only* terms, not the Free Use terms that cover XE 21 and Free 23/26. **Reading:** that suits a developer's own machine and probably a private CI, but the same terms forbid use once "Your application" has been used for production data processing, and scoot is production software. That needs the owner's call, or Oracle's, before any 19c is wired into CI.
- **Recommended:** keep XE 21 in `compose.yaml` and CI as is (redistributable terms, no login); add 19c as a developer-machine route, pulled from `enterprise_ru` by the owner after accepting the terms, started by a compose profile and never by CI. The owner's checklist is at the end.

## What exists in the repo today

- `compose.yaml` runs `gvenzl/oracle-xe:21-slim-faststart`, published on `127.0.0.1:11521`, service `XEPDB1`, user `system`, healthcheck `healthcheck.sh`.
- `internal/testdb/testdb.go` reads `SCOOT_TEST_ORACLE_{HOST,PORT,SERVICE,USER,PASSWORD}` (defaults `127.0.0.1`, `11521`, `XEPDB1`, `system`), so pointing it at a 19c needs no code change, only the service name (a 19c container's PDB is `ORCLPDB1` by default, **Inference**: the registry page examples do not name it for 19c).
- `docs/maintainers/testing.md` says the compose Oracle is XE 21c and that `o.Version()` lets a test skip a type the server lacks.
- CI (`.github/workflows/pull-request.yml`) runs `make test-integration` on `ubuntu-24.04` with a 30-minute timeout; the repo is public. The SSAS job (`ssas.yml`) uses `windows-2022` and the Azure VM described in `docs/agents/ssas-vm.md` (Terraform in `infra/ssas-vm/`: resource group, VM, a firewall rule admitting one IP, auto-shutdown at 21:30, a budget alert; 0.408 USD an hour for a `Standard_D4as_v5`). The VM runs Windows for SSAS; an Oracle there would be a second VM, not a change to that one, and the rules in that file say agents may not create resources.

## The routes

### 1. Oracle Container Registry: `database/enterprise` and `database/enterprise_ru`

Verified, from [the enterprise repository](https://container-registry.oracle.com/ords/ocr/ba/database/enterprise) and [the enterprise_ru repository](https://container-registry.oracle.com/ords/ocr/ba/database/enterprise_ru), read 2026-12-20:

- The pages now document Release 26ai ("Oracle AI Database server Release 26ai Container Image Documentation") but list 19c tags. In `enterprise`, tag `19.19.0.0` is listed as **linux/arm64**, 3.16 GB, last updated "2 years ago". The page does not list an amd64 19c in `enterprise`.
- In `enterprise_ru` the amd64 19c tags are `19.33.0.0` (3.6 GB, "7 weeks ago"), `latest-19` (same image ID, 3.6 GB), and `19.32.0.0` (4.04 GB, "5 months ago").
- The `enterprise` page: "This repository contains base-version images that may not include security fixes published in subsequent Release Updates (RUs)... You must accept the Oracle Container Registry CPU Repository Terms and Restrictions before downloading from an RU repository."
- Not logged in, each page says: "Please sign in using your Oracle Account to accept the license agreement for the Oracle container you have selected."
- Env vars on the page: `ORACLE_CHARACTERSET` ("The character set to use when creating the database (default: AL32UTF8)"), `INIT_SGA_SIZE`, `INIT_PGA_SIZE`, `ENABLE_ARCHIVELOG` ("Supported 19.3 onwards"). The page text is written for 26ai, so that these apply to a 19c tag is **Inference**; the build README below says the same variable exists for 19.3.
- Microsoft's [Google-independent corroboration](https://docs.cloud.google.com/distributed-cloud/hosted/docs/latest/gdch/platform-application/pa-ao-operations/oracle-image-distribution) of the flow (a GDC guide, 23.26.1.0, not 19c): "create an account and obtain an API token at container-registry.oracle.com" and "accept the license agreement" before pulling.

Licence for this route. I could not read the text of the "Oracle Standard Terms and Restrictions" or the "CPU Repository Terms and Restrictions": they show only after sign-in. Third-party instructions say accepting happens in a pop-up with an Accept button ([Oracle's TimesTen operator doc, same registry flow](https://docs.oracle.com/en/database/other-databases/timesten/22.1/kubernetes-operator/accept-oracle-license-agreement.html)), and a web search result describes the same. What those terms say about development and testing is therefore **unknown to this research**; the owner must read them at the click. The 19c software itself, being Enterprise Edition and not under the Free Use terms, **Inference**: is governed by whatever the pop-up shows (probably the OTN terms in the next section).

Hand steps: an Oracle account; sign in at the registry; accept for the Enterprise Edition repository (and the CPU terms for `enterprise_ru`); `docker login container-registry.oracle.com` with the SSO credentials.

Size and start: 3.6 GB per the registry (the registry's figure is the stored image; unpacked size on disk is **Inference**: larger). Start-up time is not given for 19c. The same registry's Free image says a new database with a non-default character set takes "approximately ten minutes or longer" ([database/free](https://container-registry.oracle.com/ords/ocr/ba/database/free)), which is the right order for a first start creating a 19c database (**Inference**).

Character set: set `-e ORACLE_CHARACTERSET=WE8MSWIN1252` (or another) on the first start with an empty data volume; per the Free page, a set applies only when a new database is created ("It has no effect when `/opt/oracle/oradata` already contains a database").

GitHub Actions: possible only with the Oracle SSO login stored as secrets and the terms accepted by the account holder; a pull costs a 3.6 GB download per cold run and the public-repo runner has 14 GB of SSD ([GitHub-hosted runners](https://docs.github.com/en/actions/reference/runners/github-hosted-runners): public 4 vCPU, 16 GB RAM, 14 GB SSD; private 2 vCPU, 8 GB RAM, 14 GB). The licence point below decides whether it should.

### 2. Build from `oracle/docker-images` with the installer

Verified, from [the SingleInstance README](https://github.com/oracle/docker-images/blob/main/OracleDatabase/SingleInstance/README.md) and [`buildContainerImage.sh`](https://github.com/oracle/docker-images/blob/main/OracleDatabase/SingleInstance/dockerfiles/buildContainerImage.sh):

- Versions offered: `12.1.0.2 12.2.0.1 19.3.0 21.3.0 23.26.0`. Command: `./buildContainerImage.sh -v 19.3.0 -e -t oracle/database:19.3.0-ee`.
- You "provide the installation binaries of Oracle Database" in the version folder, un-extracted. On x86-64 the file is `linuxx64_19.3.0_database.zip`. (Oracle's own download page names it `LINUX.X64_193000_db_home.zip`, 3,059,705,302 bytes, [Oracle Database 19c Download for Linux x86-64](https://www.oracle.com/database/technologies/oracle19c-linux-downloads.html); the build script checks an MD5 against `Checksum.*`, so the file name the script expects may differ from the download page's: **Inference**, check the version folder's `Checksum` and README at the time.) The ARM64 build uses `LINUX.ARM64_1919000_db_home.zip`.
- "you must download the binaries from the Oracle website and accept the license indicated at that page." The scripts themselves are under UPL 1.0.
- `ORACLE_CHARACTERSET`: "The character set to use when creating the database (default: AL32UTF8)... The character set for the database is set during database creation." `ORACLE_EDITION` (enterprise or standard) is supported from 19.3.
- Image size and start-up time are not stated there. The only size figure found was a third-party "13.5GB" for a locally built 19.3, from a search snippet, not read on its page: treat as **Inference** (built-from-installer images are several times the registry image).

Licence: the 19c download page links "Oracle License Agreement" and requires accepting it with an Oracle login. I could not retrieve the text behind that link; the page `https://www.oracle.com/downloads/software-license-agreement.html` shows only the accept box. The text that Oracle publishes for development downloads is the OTN licence below, so I take it to be the one shown (**Inference**; the owner reads what is displayed).

Hand steps: Oracle account; accept the licence and download the zip in a browser (no `curl` without the SSO flow); put it in the build folder on the machine that builds; `docker build`.

GitHub Actions: the zip cannot be fetched anonymously, and the licence below forbids handing it to third parties, so it would have to live in a private store and be copied into each run. This is the most fragile route; there is no reason to pick it over route 1 except to pin a specific 19.3 base with no RU.

### 3. A 19c VM on Azure, or another cloud

Verified from [Microsoft's quickstart](https://learn.microsoft.com/en-us/azure/virtual-machines/workloads/oracle/oracle-database-quick-create) (updated 2026-11-20): an Oracle-published image exists, `--image Oracle:oracle-database-19-3:oracle-database-19-0904:latest`, quickstart size `Standard_DS2_v2`, Oracle software preinstalled, then `lsnrctl start`, `dbca -silent -createDatabase ... -characterSet AL32UTF8 ...`, "It takes a few minutes to create the database". The Microsoft overview says Oracle supports 12.1 and later Standard and Enterprise on Oracle Linux images in Azure. Opening ports 1521 and 22 is via NSG rules.

What I could not verify: the Marketplace terms and price of that image (the listing was not reachable). AWS listings for 19c Enterprise from third parties are described as BYOL ("you must hold valid Oracle Database 19c Enterprise Edition licenses") per a [listing](https://aws.amazon.com/marketplace/pp/prodview-bmrlghycabnli) the search returned; I read none in full. **Inference:** a 19c Enterprise VM on a cloud is a BYOL product; the licence for it is the owner's employer's, not a developer licence.

Character set: DBCA's `-characterSet` flag, chosen at creation (verified in the quickstart command).

What it would resemble here: a second VM in the same pattern as `infra/ssas-vm/`: a Linux VM, a firewall rule admitting one IP, auto-shutdown, a budget alert, started and deallocated on demand, hourly. Cost for a DS2_v2 class VM is not given by Microsoft's page; do not quote one. It would be reachable only from the dev machine's IP, which a GitHub-hosted runner is not, so CI cannot use it unless the firewall admits runners (the SSAS rules forbid widening the rule; a self-hosted runner in the VNet would be the alternative). Per the repo's own rule, an agent may not create it; the owner applies it.

### 4. Other ways considered

- **gvenzl images.** [`gvenzl/oci-oracle-xe`](https://github.com/gvenzl/oci-oracle-xe) offers 21 (21.3.0), 18 (18.4.0) and 11 (11.2.0.2); no 19. It says it "will be further maintained but only for a limited time" and points to [`gvenzl/oci-oracle-free`](https://github.com/gvenzl/oci-oracle-free) (23 series) as the successor. Apache-2.0 covers the repo's scripts; the Oracle software inside is under Oracle's terms (the repo page says nothing on them). Neither README documents `ORACLE_CHARACTERSET`; its `ImageDetails.md` says `NLS_LANG=.AL32UTF8` is set for the `oracle` user. So a non-UTF-8 database is **not documented as possible** with these images (**Inference**: the XE database is created at image build time, so it is not changeable at start).
- **Oracle Free** (`database/free`, 23.26.4.0; Lite 845 MB amd64, Full larger). "The container image you have selected and all of the software that it contains is licensed under the Oracle Free Use Terms and Conditions". `ORACLE_CHARACTERSET` works only with the Full image on a new empty volume, example `WE8ISO8859P1`; "Lite does not support changing the database character set." This is the route for **non-UTF-8 code-page cases without any click-through**, at 23ai/26ai rather than 19c.
- **XE 21 installed from the RPM.** The 21c licensing page says XE "is released under the Oracle Free Use Terms and Conditions" ([Licensing Information, 21](https://docs.oracle.com/en/database/oracle/oracle-database/21/dblic/Licensing-Information.html)). Not needed; the gvenzl image is the same software.
- **19c Standard or Enterprise from a Software Delivery Cloud / support download under a purchased licence.** Not researched: it depends on what the production licence holder owns (see the checklist).

## Licence terms, quoted

Pages read 2026-12-20.

### Oracle Free Use Terms and Conditions (XE 21, Free 23/26ai)

[oracle-free-license.html](https://www.oracle.com/downloads/licenses/oracle-free-license.html), "Last updated: 9 June 2021":

> Oracle grants to You, as a recipient of this Program, a nonexclusive, nontransferable, limited license to, subject to the conditions stated herein, (a) internally use the unmodified Programs for the purposes of developing, testing, prototyping and demonstrating your applications, and running the Programs for your own internal business operations; and (b) redistribute unmodified Programs and Programs Documentation, under the terms of this License, provided that You do not charge Your end users any additional fees for the use of the Programs.

The conditions: include a copy of the licence with any distribution; keep the markings; comply with export and sanctions law; no reverse engineering. **Reading:** development, testing and automated testing in CI are within this; production internal use is too; a public image of the unmodified program may be redistributed. Resource limits for XE 21 (2 CPU threads, 2 GB RAM, 12 GB user data) come from a cloud listing and Oracle's XE page, not from this licence text; I did not verify them on Oracle's page for 21c.

### OTN licence for Oracle downloads of 19c (the likely terms for routes 1 to 3)

[standard-license.html](https://www.oracle.com/downloads/licenses/standard-license.html), titled "Oracle Technology Network License Agreement", "Last updated: 09 September 2014":

> Oracle grants You a nonexclusive, nontransferable, limited license to internally use the Programs, subject to the restrictions stated in this Agreement, only for the purpose of developing, testing, prototyping, and demonstrating Your application and only as long as Your application has not been used for any data processing, business, commercial, or production purposes, and not for any other purpose. You may allow Your Contractor(s) to use the Programs, provided they are acting on Your behalf...

> make the Programs available in any manner to any third party (other than Contractors acting on Your behalf...)

> assign this Agreement or distribute, give, or transfer the Programs or an interest in them to any third party...

> If You want to use the Programs or Your application for any purpose other than as expressly permitted under this Agreement, You must obtain from Oracle or an Oracle reseller a valid Programs license under a separate agreement permitting such use.

> Oracle may audit Your use of the Programs. ... This Agreement shall automatically terminate without notice if You fail to comply with any of the terms of this Agreement...

**Reading, which may be wrong:**

1. Developing and testing an application on a developer's own machine, with the 19c as a test server, is the grant. An automated test run on that machine is "testing".
2. The grant is conditioned on "Your application has not been used for any data processing, business, commercial, or production purposes". Scoot is used in production to load data from an Oracle 19c; a literal reading is that the condition fails once it is. Whether "Your application" means scoot, or the company's applications, is the question for a lawyer.
3. The licence is not a Free Use licence: no redistribution. So no public image of 19c, no copy in a public registry, and a public repository's CI that pulls through shared credentials is something to check: the licensee is the account holder, the runner is a third-party machine, and results are public. GitHub-hosted runners belong to GitHub, not to a "Contractor acting on Your behalf" under "a written agreement" (**Inference**).
4. An organisation that already holds a paid Oracle Database 19c licence may be covered by that licence's terms rather than this one. That is the one thing that would change the reading and only the owner's licence record, or Oracle, can say.

I did not read the "Oracle Standard Terms and Restrictions" or "CPU Repository Terms and Restrictions" that the registry shows after sign-in; they may differ from the OTN text above.

## What differs between XE 21 and 19c that matters to a driver

All Verified from the Database Net Services Reference for [19](https://docs.oracle.com/en/database/oracle/oracle-database/19/netrf/parameters-for-the-sqlnet.ora.html) and [21](https://docs.oracle.com/en/database/oracle/oracle-database/21/netrf/parameters-for-the-sqlnet.ora.html) unless marked.

| Matter | 19c | XE 21 | Effect |
|---|---|---|---|
| `SQLNET.ALLOWED_LOGON_VERSION_SERVER` default | `12`: "A setting of 12 (the default) enables only the 11G and 12C password versions" | same text: `12` is the default | The same on both: a server accepts only 11G (SHA-1) and 12C (SHA-512 PBKDF2) verifiers. A driver must speak the 11g and 12c verifier. Both mean a user whose password has only a `10G` verifier cannot log in until the DBA changes it. |
| Exclusive mode | enabled by default | enabled by default | Password case-sensitive; `SEC_CASE_SENSITIVE_LOGON=FALSE` unsupported. |
| `SQLNET.ENCRYPTION_SERVER` / `_CLIENT` default | `accepted` | `accepted` | Encryption is used only if the other side asks. A go-ora client that does not ask will not be encrypted; if production sets `required`, go-ora must be told: its README gives `"encryption": "required"` and `"data integrity": "required"` (values accepted, rejected, required), AES data encryption and SHA integrity negotiated by Diffie-Hellman. |
| `SQLNET.CRYPTO_CHECKSUM_*` default | `accepted` | `accepted` | As above. |
| Default `ENCRYPTION_TYPES_*` | "All available algorithms"; DES, DES40, 3DES112, 3DES168 and the RC4 family are "deprecated in this release" | not re-read for 21 | A production server that is hardened will offer AES only; go-ora offers AES and SHA, per its README. |
| Release number, other | 19c: a non-CDB or CDB is possible; image default PDB name not documented | XE 21: CDB with `XEPDB1`; type set of 21c (the 23ai-only `BOOLEAN`, `VECTOR`, `JSON`... not present; testing.md already says `BOOLEAN` and `VECTOR` need 23ai) | Service name differs; a 19c has no native JSON type (**Inference**, from the go-ora README listing JSON as 23c). |

The wire protocol version (TNS) is negotiated by go-ora; its README says "Requires Oracle server 10.2+" and the module version in the repo is whatever `go.mod` pins (go-ora is not yet in `go.mod` at this commit). Neither Oracle nor go-ora publishes a table of TNS protocol numbers by release that I could cite; the 19c-versus-21c difference at the protocol level is **not established** here. What the round trip adds on 19c, then, is: the same verifiers and encryption defaults, a different server version string and type set, and, the thing XE cannot show, the real behaviour of the production-like configuration if the production `sqlnet.ora` differs from the defaults. The owner should ask the DBA for the production values of `SQLNET.ENCRYPTION_SERVER`, `SQLNET.CRYPTO_CHECKSUM_SERVER`, `SQLNET.ALLOWED_LOGON_VERSION_SERVER` and the database character set (`SELECT value FROM nls_database_parameters WHERE parameter = 'NLS_CHARACTERSET'`); the test server should then be set to match (a `sqlnet.ora` can be mounted into the registry image, **Inference**).

## Setting the database character set to a non-UTF-8 one

| Route | How | Verified |
|---|---|---|
| Registry `enterprise_ru` 19c | `-e ORACLE_CHARACTERSET=<set>` on the first start with an empty data volume | variable on the page (26ai text); 19c honouring it is Inference |
| Build from `oracle/docker-images` | same variable; "set during database creation" | yes (README) |
| Azure VM, or any installed 19c | `dbca -silent -createDatabase ... -characterSet <set>` | yes (Microsoft quickstart) |
| Oracle Free Full image (23/26ai) | `ORACLE_CHARACTERSET`, new empty volume, "approximately ten minutes or longer"; Lite cannot | yes |
| `gvenzl/oracle-xe` 21 (today's) | not documented; database built into the image | no (**Inference**: not possible) |

A character set cannot be changed on an existing data volume (verified for Free; true of the build image by its README). Use a fresh volume and a distinct compose service or project name per character set.

## Can a GitHub Actions job use it

- XE 21 and Free: yes, anonymous Docker Hub / registry pulls, redistributable terms. Already in CI (XE).
- 19c from `enterprise_ru`: technically yes with stored Oracle credentials and a 3.6 GB pull per cold run on a 14 GB disk; whether the licence lets a public repo's shared runner hold it is the open question above. I would not do it without the owner's decision. Caching an image tarball in the Actions cache is a "copy" that stays on GitHub's storage: the same question.
- 19c built from the installer: needs the zip in a private store, same question, more work.
- Azure VM: the runner's address must be admitted by the firewall, or a self-hosted runner used.
- Windows runner (`windows-2022`, used for SSAS): no Linux containers on it by default (**Inference**; not verified in this research). An Oracle there would need a hosted service the job reaches over the network, so it adds nothing over reaching the same server from a Linux job.

## Recommendation

1. **Developer machine:** add an opt-in compose service for 19c: `container-registry.oracle.com/database/enterprise_ru:19.33.0.0` (amd64, 3.6 GB), under a compose `profiles: ["oracle19"]` entry so `make databases` is unchanged, with `ORACLE_CHARACTERSET` unset by default and a second profile for a non-UTF-8 set on its own volume. Pinned by tag, not `latest-19`. The owner pulls it once (checklist) and the image stays in the local Docker store; the image is never pushed anywhere.
2. **CI:** leave XE 21 as the CI Oracle. It is the only one under redistributable terms with no login. Run 19c manually on the dev machine for the #162 round trip; decide on CI only after the owner has read the terms and the licence question is answered. If Free Use terms are wanted for a non-UTF-8 code-page check in CI, use `database/free` Full with `ORACLE_CHARACTERSET` (23/26ai), accepting that it is not 19c.
3. **Azure VM:** not recommended. It repeats the SSAS VM's cost and rules, the Marketplace terms were not verifiable, and a Linux container route already covers it. Revisit only if the dev machine cannot run the 3.6 GB image.
4. **Building from the installer:** only if the registry image is unavailable or the owner wants 19.3 without Release Updates.

## Checklist only the owner can do

1. Ask whoever holds Oracle licences at work whether the company's Oracle Database 19c licence covers a non-production test copy for developers, and whether Oracle support (a CSI) is available. If yes, download 19c from the company's licensed channel instead; this can change the licence reading entirely.
2. Create an Oracle account (free) at `https://profile.oracle.com` if there is none.
3. Sign in at `https://container-registry.oracle.com`, open Database, then `enterprise_ru` (and `enterprise` if wanting the base 19.19.0.0 arm64), click the licence prompt, **read the text shown** (this research could not), and accept it. The CPU Repository Terms for `enterprise_ru` are a separate acceptance.
4. On the dev machine: `docker login container-registry.oracle.com` with those credentials, then `docker pull container-registry.oracle.com/database/enterprise_ru:19.33.0.0`. (An agent should not hold or use the Oracle password; the owner runs the login.)
5. Decide whether a CI job may use 19c: if yes, add the registry credentials as repository secrets; if unsure, leave CI on XE 21 and say so on #164.
6. Obtain from the DBA the production `sqlnet.ora` values named above and the production database `NLS_CHARACTERSET` and `NLS_NCHAR_CHARACTERSET`, so #162 and #164 can match them.
7. Only for the installer route: accept the licence and download `LINUX.X64_193000_db_home.zip` (3,059,705,302 bytes, SHA256 `ba8329c757133da313ed3b6d7f86c5ac42cd9970a28bf2e6233f3235233aa8d8` as listed on the download page) in a browser; keep it out of the repo.
8. Only for the Azure route: accept the Marketplace terms for `Oracle:oracle-database-19-3:oracle-database-19-0904` (`az vm image terms accept`, the owner's) and apply any Terraform; agents may not.

## Gaps

- The registry's terms text, the CPU terms, and the licence text behind the 19c download's "Oracle License Agreement" link were not readable without signing in.
- Start-up time and unpacked size of the 19c registry image are not published; the figures given are the registry's compressed size and an analogy to the Free image.
- No source gives a TNS protocol-version difference between 19c and 21c, and the default `ENCRYPTION_TYPES` for 21 was not re-read.
- The Azure image's Marketplace terms and price, and which image tags the 19c registry page documents separately from its 26ai text.
- XE 21's resource limits were not checked on an Oracle page.
