# Scoot's brand

How scoot presents itself to a reader of its README and its documentation. Read this before you write or rewrite the README, the docs index, a tutorial, a how-to guide or an explanation page. Settled with the owner on 29 December 2026.

The parts a writer needs most are [the account](#the-account) and [the voice](#the-voice).

## The reader

A stranger with the setup scoot was built for: a SQL Server warehouse fed by Oracle, SSAS and files, competent in SQL and YAML, new to scoot, and with nobody to ask. A page that works for that reader works for the owner's team too.

## What scoot is known for

In this order:

1. **It is safe to run again.** The target changes in one transaction together with scoot's record of the run, so a failed, killed or interrupted run leaves the target as it was. Scoot writes only to targets it created. Recovery is running it again.
2. **It guesses nothing.** What a pipeline reads and how it loads are declared, and nothing is sniffed from a data file.
3. **It does one thing.** It loads into SQL Server. It has no scheduler of its own.

The first is the claim. The other two are what make it believable.

## The account

The opening paragraph of the README. Only the owner changes it.

> Scoot loads data into SQL Server. It reads from Oracle, SQL Server and SSAS, and from CSV, Parquet and Excel files, and each load is a short YAML file that says where the rows come from, which table they land in, and how they change it: replace it, add to it, replace part of it, or merge into it. A load either happens whole or leaves your table as it was, so when a run fails you fix the cause and run it again. Scoot is one program, shipped as a container image or a binary for Linux or Windows, and loading is all it does. It doesn't schedule: Airflow, or you, decide when it runs.

It says "load" where the glossary says "pipeline", and names the four strategies in plain words. The glossary's terms come in the section after it.

**The short line,** for the repository's description and under the README's title, and the only slogan anywhere:

> Loads data into SQL Server, safely and one run at a time.

**The name** implies motion, and a small runabout beside heavy integration suites. The README may say so in one sentence below the opening paragraph, such as "The name is the idea: a small runabout for a job that usually gets a lorry." No other page explains the name, plays on it or uses scooter imagery.

## The voice

Light and inviting, and still professional. Six rules, for every page that is written new:

1. **Talk to the reader.** Use "you", the present tense and the active voice. Use "we" only in a tutorial, for reader and writer together.
2. **Say what happens, then why it matters to the reader.** The reason comes in the same breath, not in a later section.
3. **State limits as facts.** Say what scoot doesn't do and what is untested, without apology or hedging, and say who or what does it instead. A limit stated early is part of the invitation: the reader learns in a minute whether scoot fits.
4. **One word, one meaning.** Use the words of `GLOSSARY.md` and none that it says to avoid. Introduce a term in a sentence that makes it clear.
5. **Don't sell.** Leave out "simply", "just", "easy", "powerful", "seamless", "robust" and "blazing". A claim is measured, and says where, or it is left out.
6. **Light, not jokey.** Contractions are welcome. A dry aside comes at most once a page and never in a step. No exclamation marks, no emoji.

### By kind of page

| Page | Register | An example to match |
|---|---|---|
| README, docs index | Inviting | "New here? The tutorial takes you from an empty folder to rows in a table, and needs nothing but Docker." |
| Tutorial | Companionable | "Run it a second time. Nothing loads, and that's the point: scoot remembers the file it has already loaded." |
| How-to guide | Friendly and brisk | "You'll need an Oracle source that scoot can reach and a login that can read the table." |
| Explanation | Conversational and reasoned | "Scoot only writes to tables it created, so it can't harm one you made by hand. It doesn't retry anything either: if a run fails, you find out why and run it again." |
| Reference, and what scoot prints (messages, codes) | Plain, as it is today | "`scoot validate` checks the project's files without connecting to anything." |

A reader who is looking something up, or reading a failure at night, wants no company. The lighter voice stops at the reference pages and never reaches scoot's own output.

## The README

- It persuades by showing: the account, one example pipeline that shows how little there is to write, and a first link to the tutorial.
- It has no list of features, no wall of badges and no "why scoot" section.
- Its opening paragraph uses at most five of the glossary's words (project, source, pipeline, target, strategy), with no bolding and no list of terms. One link to the glossary follows it.

## Alternatives

Scoot names what its reader is leaving, once: linked servers, and load scripts written by hand. It names no product and compares itself to none, because nothing has been measured against one.

## Conventions

- "Scoot" at the start of a sentence or in a heading, `scoot` in code for the command, and "scoot" otherwise.
- British spelling: "licence", "catalogue".
- Headings in sentence case.
- A number that was measured is given with where it was measured.

## Touchstones

- The Go project's documentation and blog, for warmth: plain, in the second person, quietly confident.
- SQLite's documentation, for candour about what is tested and what a reader may rely on.

## The next twelve months

A stranger with a SQL Server warehouse can load their first table from the docs alone, and scoot reaches 1.0 with its compatibility contract kept.

## What was left out

This was worked through with skills written for consumer and commercial brands. Left out because they do not fit an open-source command-line tool: revenue goals and metrics, a market position of premium or value, packaging, social media and campaigns. Visual identity (a logo, colour, type) and a separate guidelines document were put off: scoot's whole surface is Markdown on GitHub and text in a terminal, and a logo is worth making when there is a site or a release page to put it on. Until then this file is the guidelines.
