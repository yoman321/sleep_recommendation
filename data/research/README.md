# Sleep research data

Published findings on what helps people sleep well, as two CSV tables. The recommendation engine's LLM reads them to explain and justify its defaults (bedtime, caffeine and workout cutoffs and the rest). Every row points to a paper or guideline that was checked against PubMed or Crossref.

- `sources.csv`: one row per paper or guideline (50 rows).
- `findings.csv`: one row per finding (80 rows), joined to `sources.csv` on `source_id`.
- `NOTES.md`: searches run, how sources were checked, and sources left out.

Plain CSV, UTF-8, comma-separated, one header row. A blank cell means the source did not give the value. It never means zero.

```python
import pandas as pd
df = pd.read_csv("data/research/findings.csv").merge(pd.read_csv("data/research/sources.csv"), on="source_id", how="left")
```

## sources.csv

| Column | Meaning |
| --- | --- |
| `source_id` | Short unique key: first author, year, topic. |
| `title` | Title as listed in PubMed (or Crossref when there is no PMID). |
| `first_author` | First author, PubMed style (surname and initials). |
| `year` | Publication year in PubMed (print issue year). |
| `journal` | Journal name, written out. |
| `study_type` | `meta-analysis`, `systematic review`, `scoping review`, `narrative review`, `consensus statement`, `guideline`, `RCT`, `controlled trial`, `crossover trial`, `within-subject experiment`, `cohort`, `case-control` or `cross-sectional`. |
| `n` | Number of participants, as the abstract states it. Blank if the abstract does not give one total (common for meta-analyses that give only a count of studies; that count is in `population`). |
| `population` | Who was studied, in short. |
| `doi` | DOI, without `https://doi.org/`. |
| `pmid` | PubMed ID. Blank for the one source not indexed in PubMed (`minor2022_heat`). |
| `url` | PubMed page, or the DOI link when there is no PMID. |
| `retrieved_on` | Date the record was checked (`YYYY-MM-DD`). |

## findings.csv

| Column | Meaning |
| --- | --- |
| `finding_id` | `F001`, `F002`, ... Unique. |
| `source_id` | The source it comes from. Every value exists in `sources.csv`. |
| `factor` | Topic: `caffeine`, `exercise`, `alcohol`, `light`, `screens`, `regularity`, `duration`, `naps`, `meals`, `temperature`, `wind_down`, `latency`, `recovery`. |
| `exposure` | What was done or compared, in plain words, with dose and timing when known. |
| `outcome` | What was measured (total sleep time, sleep onset latency, sleep efficiency, REM, HRV, mortality, ...). |
| `direction` | Effect of the exposure on the outcome: `improves`, `worsens` or `no clear effect`. "Worsens" means worse for the person (for example longer latency, less sleep, higher risk). |
| `effect_size` | The number the source reports, exposure minus comparison, signed. Negative means the outcome went down (for example `-45` minutes of total sleep). For ratios (`odds ratio`, `relative risk`, `hazard ratio`) it is the ratio itself. Blank when the abstract gives no number. |
| `effect_unit` | Unit of `effect_size`: `min`, `%`, `percentage points`, `lux`, `SMD`, `Hedges g`, `odds ratio`, `relative risk`, `hazard ratio`. Blank when `effect_size` is blank. |
| `ci_low`, `ci_high` | 95% confidence interval of `effect_size`, low end first. Blank when not reported. |
| `param_name` | The engine setting this finding informs, blank if none. See the list below. |
| `param_low`, `param_high` | The value or range the source supports for that setting. One end may be blank: `param_low` alone means "at least", `param_high` alone means "at most". |
| `param_unit` | Unit of the setting (`h`, `min`, `°C`, `lux melanopic EDI`, `days`, `h before bedtime`). |
| `evidence_level` | `high`, `moderate` or `low`, by the rule below. |
| `summary` | One or two sentences in our own words. Not quoted from the paper. |
| `caveats` | Limits that matter when using the row: population, design, what was not checked. |

### Engine settings (`param_name`)

| Name | Meaning |
| --- | --- |
| `caffeine_cutoff_h` | Hours between the last caffeine and bedtime. Depends on dose; read `exposure`. |
| `workout_cutoff_h` | Hours between the end of a workout and bedtime (or sleep onset). Depends on intensity. |
| `evening_dim_light_start_h` | Hours before bedtime to start keeping light low. |
| `evening_light_max_lux` | Highest evening light level at the eye (melanopic EDI). |
| `bedroom_light_max_lux` | Highest light level in the bedroom during sleep (melanopic EDI). |
| `sleep_need_default_h` | Default nightly sleep need before personal data exists. Depends on age. |
| `long_latency_flag_min` | Average minutes to fall asleep that marks a likely problem. |
| `nap_cutoff_h` | Hours before bedtime after which a nap is "late". |
| `nap_length_min` | Nap length that worked best. |
| `meal_cutoff_h` | Hours between the last meal and bedtime. |
| `bedroom_temp_c` | Bedroom temperature range. |
| `warm_bath_before_bed_h` | Hours before bedtime for a warm bath or shower. |
| `wake_duration_threshold_h` | Hours awake per day past which attention lapses rise. |
| `recovery_days_per_h_debt` | Days of extended sleep needed to repay one hour of sleep debt. |

## Evidence level rule

Each finding gets a level in three steps.

1. **Start from the design.**
   - `high`: the main pooled result of a meta-analysis of controlled trials or experiments; or a recommendation from a formal consensus or guideline process (RAND/UCLA or GRADE) built on a systematic literature search.
   - `moderate`: one RCT or controlled experiment with at least 20 participants; a cohort with at least 1,000 people; a meta-analysis of observational studies; a systematic review without pooling whose studies agree; an expert consensus without a formal rating process.
   - `low`: a trial or experiment with fewer than 20 participants, or whose size the abstract does not give; a cohort of unknown or small size; cross-sectional and case-control studies; narrative and scoping reviews; reviews whose studies disagree.
2. **Move down one level for each of these** (never below `low`): the row is a subgroup, moderator, dose band or model-derived cutoff rather than the main result; the analysis was post hoc; the source hedges ("may", "appears", "might") or says the evidence is scarce; a guideline recommendation is only conditional.
3. **If the source grades its own evidence** (GRADE or similar), use that grade instead: high stays `high`, moderate is `moderate`, low or very low is `low`. If the source says an effect could not be determined, the row is `low`.

## How rows were picked

- Topics are the things the engine can act on tonight: caffeine, exercise, alcohol, evening light and screens, regularity, sleep need by age, naps, late meals, bedroom temperature, wind-down, sleep latency, and recovery after short sleep.
- Meta-analyses, systematic reviews, consensus statements and guidelines (AASM, National Sleep Foundation) came first. Single trials or cohorts were added when they gave a dose, a timing or a wearable-scale result that the reviews lacked.
- Each source was found by PubMed search or web search, then checked: the DOI resolves at doi.org, and the PubMed record (or Crossref for `minor2022_heat`) matches title, first author, year and DOI.
- Numbers come from the abstract. A few come from full text that was openly readable: AASM adult and pediatric statements (PMC), Brown 2022 light recommendations (PMC) and Minor 2022 (publisher page). Paywalled numbers were not guessed; those cells are blank and the caveat says so.
- Summaries are short paraphrases. No abstract text is copied.
- Most findings are about healthy adults. Rows on children or patients say so in `population` or `caveats`.

## Check the files

This needs only the Python standard library:

```bash
python3 -c "import csv; S={r['source_id'] for r in csv.DictReader(open('data/research/sources.csv'))}; F=list(csv.DictReader(open('data/research/findings.csv'))); assert {r['source_id'] for r in F} <= S; assert len({r['finding_id'] for r in F}) == len(F); [float(r[c]) for r in F for c in ('effect_size','ci_low','ci_high','param_low','param_high') if r[c]]; print('ok', len(S), len(F))"
```
