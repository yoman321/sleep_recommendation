# Research notes

Log for `sources.csv` and `findings.csv`, gathered 2026-12-14.

## How each source was checked

1. Found by PubMed search (E-utilities `esearch`) or web search.
2. PubMed record read (`esummary`, `efetch` abstract): title, first author, year, journal, DOI.
3. `https://doi.org/<doi>` fetched for every row: all 50 answered with a redirect to the publisher (HTTP 302).
4. Every row's title, first author, year and DOI were matched against its PubMed record by script: 0 mismatches. `minor2022_heat` has no PMID; it was matched against Crossref and read on the publisher page.
5. Numbers were taken from abstracts. Full text was read only where it was open: AASM adult and pediatric statements (PMC4434546, PMC4877308), Brown 2022 (PMC8929548), Minor 2022 (cell.com).

## Searches

PubMed queries (author + key title words unless noted):

- Caffeine: "Gardiner caffeine subsequent sleep meta-analysis"; "Drake caffeine 0 3 6 hours before going to bed" (no hit; found with `Drake[au]`); "Clark Landolt coffee caffeine sleep systematic review"; "caffeine dose timing subsequent sleep randomized crossover 2025".
- Exercise: "Stutz evening exercise sleep meta-analysis"; "Frimpong evening high-intensity exercise sleep meta-analysis"; "Kredlow effects of physical activity on sleep"; "Leota dose-response evening exercise sleep"; "evening exercise sleep vigorous wearable meta-analysis 2023 2024 timing" (no hit).
- Alcohol: "Gardiner alcohol subsequent sleep healthy adults meta-analysis"; "Ebrahim alcohol and sleep I" (no hit; found with "Ebrahim IO alcohol sleep 2013"); "Pietila acute effect alcohol ... Finnish employees"; "alcohol dose sleep heart rate variability wearable".
- Light and screens: "Brown recommendations daytime evening nighttime indoor light exposure"; "Phillips high sensitivity ... evening light"; "Chang evening use light-emitting eReaders"; "Carter portable screen-based media device sleep meta-analysis"; "National Sleep Foundation consensus screen use sleep health lifespan"; "blue-light filtering spectacles Cochrane".
- Regularity: "Windred sleep regularity mortality"; "Sletten importance of sleep regularity consensus"; "Chaput sleep timing sleep consistency systematic review".
- Duration: "Hirshkowitz NSF sleep duration recommendations"; "Watson recommended amount of sleep healthy adult AASM SRS"; "Paruthi recommended amount of sleep pediatric"; "Cappuccio sleep duration all-cause mortality meta-analysis".
- Latency and quality: "Ohayon meta-analysis quantitative sleep parameters"; "Ohayon NSF sleep quality recommendations"; "Lineberger defining insomnia quantitative criteria".
- Naps: "Mograss effects of napping on night-time sleep"; "Brooks Lack brief afternoon nap"; "Dutheil short daytime nap meta-analysis"; "napping older adults nighttime sleep systematic review" (only off-topic hits); "Staton napping children meta-analysis".
- Meals: "Fujiwara dinner-to-bed time reflux"; "meal timing sleep systematic review late eating bedtime" (no hit); "late dinner sleep randomized crossover polysomnography"; "dinner timing bedtime sleep quality cohort" (off-topic hit).
- Temperature: "Haghayegh passive body heating warm shower bath meta-analysis"; "Baniassadi nighttime ambient temperature older adults"; "Okamoto-Mizuno thermal environment sleep"; "Minor rising temperatures erode human sleep" (not in PubMed).
- Wind-down: "Rusch mindfulness meditation sleep quality meta-analysis"; "Scullin bedtime writing to-do lists"; "Edinger behavioral treatments insomnia AASM guideline"; "Irish sleep hygiene public health review".
- Recovery: "Banks Van Dongen one night recovery"; "Van Dongen cumulative cost additional wakefulness"; "Depner weekend recovery sleep metabolic"; "Akerstedt weekend sleep mortality"; "Belenky performance degradation restoration"; "Kitamura optimal sleep duration sleep debt"; "Lowe Safati Hall sleep restriction meta-analytic".

Web searches:

- "systematic review meal timing late evening eating and sleep quality": no review that isolates late meals and sleep. Led to the time-restricted eating review (Bohlman 2024) and the chrono-nutrition scoping review (Saidi 2024).
- "Minor 2022 Rising temperatures erode human sleep globally One Earth": gave the DOI.
- "meta-analysis naps nighttime sleep timing late afternoon nap duration effect sleep onset": no pooled study of nap timing and night sleep. Led to Mesas 2023, Boukhris 2024 and Staton 2020.

## Sources found but left out

| Source | Why |
| --- | --- |
| Staton 2020, Sleep Med Rev, napping in children 0-12 (PMID 31862445) | Child nap cessation; nothing the engine can act on for adults. |
| Boukhris 2024, Sports Med, napping and physical performance (PMID 37700141) | Sport performance only; no sleep outcome. |
| Irish 2015, Sleep Med Rev, sleep hygiene review (PMID 25454674) | Verified, then cut to keep about 80 rows; narrative review adding nothing the other rows lack. |
| Hirshkowitz 2015 final report (PMID 29073398) | Same recommendations as the methodology summary already used. |
| Watson 2015, J Clin Sleep Med copy (PMID 25979105) | Duplicate of the Sleep copy that is used. |
| Morrow 2024, summary of the Cochrane blue-light review (PMID 38281849) | Secondary; the Cochrane review itself is used. |
| Gardiner 2024, theacrine and sleep (PMID 39562624) | Off topic. |

Nine findings from kept sources were also cut for length (weaker moderator results and near-duplicates).

## Gaps and things not checked

- **Late meals** are the weakest topic. No systematic review of late eating and sleep exists that we found. The two small crossover trials found no change in sleep stages. The 3-hour meal cutoff comes from a reflux case-control study, not from sleep outcomes.
- **Naps and night sleep**: no pooled data on nap timing. The 7-hour "late nap" line comes from one 62-person cross-sectional study.
- **Bedroom temperature**: one cohort of older adults (20-25 °C) and one global study of outdoor temperature. No trial of bedroom set-points in healthy adults.
- **Screens in adults**: the NSF panel's agreed conclusions cover children and teens; evidence for adults is one small lab study (Chang 2015). Blue-light glasses: effect unknown.
- **Wind-down**: no trial of a nightly wind-down period length. Rows cover mindfulness, to-do lists, warm baths and insomnia therapy.
- **Paywalled numbers left blank**: NSF sleep quality cut-offs (Ohayon 2017, publisher page answered 403 and only the abstract loaded), minutes saved by a warm bath (Haghayegh 2019), NSF age-band cut-offs (Hirshkowitz 2015), normative values by age (Ohayon 2004).
- **Sample size not in the abstract**, left blank: Drake 2013, Chang 2015, Kitamura 2016, Baniassadi 2023, and most meta-analyses (study counts are in `population`).
- A fetch tool could not read jcsm.aasm.org (404) or Elsevier pages (redirect stub). The AASM statements were read on PMC instead; Minor 2022 on cell.com.

## Later change, same day

The user decided an LLM will read these rows, after pandas filters them. So every `findings.csv` row was rewritten to stand alone: full plain sentences, abbreviations spelled out, units in words, and `caveats` naming who the finding applies to and its main limit. A `recommendation` column was added at the end (63 of 80 rows have one; the rest give no clear action). Numbers, sources and evidence levels did not change.
