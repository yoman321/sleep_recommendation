# Night labels and flags (v1)

One plain sentence per key of a `nights` row's `labels` and `flags` (`plans/oura-nights.md`, "Night rules v1"), and per column of a night flattened for an LLM (`nights.flatten_night`). An empty value means the source did not have it; it never means zero. A night's date is the wake date. Times are local to the ring's recorded time zone.

## Labels

| Key | Sentence |
| --- | --- |
| `main_sleep_start_local_time` | Clock time the main sleep started, `HH:MM`, in the time zone the ring recorded for that sleep. |
| `main_sleep_end_local_time` | Clock time the main sleep ended (wake time), `HH:MM`, in the time zone the ring recorded for that sleep. |
| `bedtime_minutes_after_6pm` | When the main sleep started, in minutes after 6 pm local on the evening before the night's date (no wrap at midnight, so 30 minutes past midnight is 390). |
| `wake_minutes_after_6pm` | When the main sleep ended, in minutes after 6 pm local on the evening before the night's date (8:40 am is 880). |
| `sleep_midpoint_minutes_after_6pm` | Halfway between the start and end of the main sleep, in minutes after 6 pm local on the evening before. |
| `timezone_offset` | The UTC offset the ring recorded for the main sleep, such as `-05:00`. |
| `time_in_bed_minutes` | Minutes from the start to the end of the main sleep, asleep or not. |
| `total_sleep_minutes` | Minutes actually asleep during the main sleep, as Oura measured it. |
| `deep_sleep_minutes` | Minutes of deep sleep in the main sleep, as Oura measured it. |
| `rem_sleep_minutes` | Minutes of REM sleep (rapid eye movement sleep, when most dreaming happens) in the main sleep, as Oura measured it. |
| `light_sleep_minutes` | Minutes of light sleep in the main sleep, as Oura measured it. |
| `awake_in_bed_minutes` | Minutes awake during the main sleep period, as Oura measured it. |
| `minutes_to_fall_asleep` | Minutes from the start of the main sleep to falling asleep (sleep latency), as Oura measured it. |
| `sleep_efficiency_percent` | Percent of the main sleep's time in bed spent asleep, from Oura (0 to 100). |
| `average_hrv_ms` | Average heart rate variability during the main sleep, in milliseconds, from Oura. |
| `lowest_heart_rate_bpm` | Lowest heart rate during the main sleep, in beats per minute, from Oura. |
| `average_heart_rate_bpm` | Average heart rate during the main sleep, in beats per minute, from Oura. |
| `nap_count` | Number of naps (sleeps of 15 minutes or more that are not the main sleep) with this night's date. |
| `nap_sleep_minutes` | Total minutes asleep across those naps; empty when there were none. |
| `oura_sleep_score` | Oura's sleep score for this night, 0 to 100. |
| `oura_readiness_score` | Oura's readiness score for the day after this night, 0 to 100. |
| `oura_activity_score_day_before` | Oura's activity score for the day that led into this night, 0 to 100. |
| `workouts_day_before_count` | Number of workouts that ended in the 24 hours before the main sleep started. |
| `workout_minutes_day_before` | Total minutes of those workouts. |
| `last_workout_sport` | The sport of the last of those workouts, as Oura names it (for example `walking`). |
| `last_workout_intensity` | How hard the last of those workouts was, as Oura labels it: `easy`, `moderate` or `hard`. |
| `last_workout_end_local_time` | Clock time the last of those workouts ended, `HH:MM`, in the time zone recorded for that workout. |
| `hours_from_last_workout_end_to_bedtime` | Hours from the end of the last of those workouts to the start of the main sleep. |
| `baseline_28_days` | For each of 8 measures, the median over the person's usable nights in the 28 days before this night, and how many nights it used; the median is empty below 7 nights. |
| `difference_from_baseline` | For each of the same 8 measures, this night's value minus its 28-day median; empty when either is missing. |
| `refs` | Database ids of the naps, fragments and scores this night used, so other code can fetch them; never shown to an LLM. |

## Flags

| Key | Sentence |
| --- | --- |
| `no_main_sleep` | True when the night has no main sleep (no Oura long sleep of 15 minutes or more). |
| `fragment_count` | Number of very short sleeps (under 15 minutes asleep, or with no sleep total) with this night's date; they are kept out of every value. |
| `rest_session_count` | Number of Oura rest periods with this night's date; counted, not used. |
| `heart_rate_coverage_fraction` | Share of the main sleep's 5-minute heart-rate readings that have a value, 0 to 1; empty when there are none. |
| `ring_in_charger_during_sleep` | True if a ring battery reading during the main sleep says the ring was in its charger; empty when there is no reading. |
| `timezone_changed_since_previous_night` | True if the main sleep's UTC offset differs from the previous night's; empty when either night has no main sleep. |
| `missing_scores` | Which of the three Oura scores (sleep, readiness, activity the day before) are missing for this night. |
| `unusable_reasons` | Why this night is left out of baselines: `no_main_sleep`, `ring_in_charger`, `no_heart_rate_data`, `low_heart_rate_coverage` (under 0.75). |
| `usable_for_baseline` | True when no reason above applies, so the night counts in 28-day baselines. |

## Flat columns

What `nights.flatten_night` gives: one column per key, `refs` left out, the two baseline objects spread into one column per measure, lists joined with `;`.

| Key | Sentence |
| --- | --- |
| `day` | The night's date: the morning the person woke up, `YYYY-MM-DD`. |
| `main_sleep_start_local_time` | Clock time the main sleep started, `HH:MM`, in the time zone the ring recorded for that sleep. |
| `main_sleep_end_local_time` | Clock time the main sleep ended (wake time), `HH:MM`, in the time zone the ring recorded for that sleep. |
| `bedtime_minutes_after_6pm` | When the main sleep started, in minutes after 6 pm local on the evening before the night's date (no wrap at midnight, so 30 minutes past midnight is 390). |
| `wake_minutes_after_6pm` | When the main sleep ended, in minutes after 6 pm local on the evening before the night's date (8:40 am is 880). |
| `sleep_midpoint_minutes_after_6pm` | Halfway between the start and end of the main sleep, in minutes after 6 pm local on the evening before. |
| `timezone_offset` | The UTC offset the ring recorded for the main sleep, such as `-05:00`. |
| `time_in_bed_minutes` | Minutes from the start to the end of the main sleep, asleep or not. |
| `total_sleep_minutes` | Minutes actually asleep during the main sleep, as Oura measured it. |
| `deep_sleep_minutes` | Minutes of deep sleep in the main sleep, as Oura measured it. |
| `rem_sleep_minutes` | Minutes of REM sleep (rapid eye movement sleep, when most dreaming happens) in the main sleep, as Oura measured it. |
| `light_sleep_minutes` | Minutes of light sleep in the main sleep, as Oura measured it. |
| `awake_in_bed_minutes` | Minutes awake during the main sleep period, as Oura measured it. |
| `minutes_to_fall_asleep` | Minutes from the start of the main sleep to falling asleep (sleep latency), as Oura measured it. |
| `sleep_efficiency_percent` | Percent of the main sleep's time in bed spent asleep, from Oura (0 to 100). |
| `average_hrv_ms` | Average heart rate variability during the main sleep, in milliseconds, from Oura. |
| `lowest_heart_rate_bpm` | Lowest heart rate during the main sleep, in beats per minute, from Oura. |
| `average_heart_rate_bpm` | Average heart rate during the main sleep, in beats per minute, from Oura. |
| `nap_count` | Number of naps (sleeps of 15 minutes or more that are not the main sleep) with this night's date. |
| `nap_sleep_minutes` | Total minutes asleep across those naps; empty when there were none. |
| `oura_sleep_score` | Oura's sleep score for this night, 0 to 100. |
| `oura_readiness_score` | Oura's readiness score for the day after this night, 0 to 100. |
| `oura_activity_score_day_before` | Oura's activity score for the day that led into this night, 0 to 100. |
| `workouts_day_before_count` | Number of workouts that ended in the 24 hours before the main sleep started. |
| `workout_minutes_day_before` | Total minutes of those workouts. |
| `last_workout_sport` | The sport of the last of those workouts, as Oura names it (for example `walking`). |
| `last_workout_intensity` | How hard the last of those workouts was, as Oura labels it: `easy`, `moderate` or `hard`. |
| `last_workout_end_local_time` | Clock time the last of those workouts ended, `HH:MM`, in the time zone recorded for that workout. |
| `hours_from_last_workout_end_to_bedtime` | Hours from the end of the last of those workouts to the start of the main sleep. |
| `no_main_sleep` | True when the night has no main sleep (no Oura long sleep of 15 minutes or more). |
| `fragment_count` | Number of very short sleeps (under 15 minutes asleep, or with no sleep total) with this night's date; they are kept out of every value. |
| `rest_session_count` | Number of Oura rest periods with this night's date; counted, not used. |
| `heart_rate_coverage_fraction` | Share of the main sleep's 5-minute heart-rate readings that have a value, 0 to 1; empty when there are none. |
| `ring_in_charger_during_sleep` | True if a ring battery reading during the main sleep says the ring was in its charger; empty when there is no reading. |
| `timezone_changed_since_previous_night` | True if the main sleep's UTC offset differs from the previous night's; empty when either night has no main sleep. |
| `missing_scores` | Which of the three Oura scores (sleep, readiness, activity the day before) are missing for this night. Several values are joined with `;`. |
| `unusable_reasons` | Why this night is left out of baselines: `no_main_sleep`, `ring_in_charger`, `no_heart_rate_data`, `low_heart_rate_coverage` (under 0.75). Several values are joined with `;`. |
| `usable_for_baseline` | True when no reason above applies, so the night counts in 28-day baselines. |
| `baseline_28_days.total_sleep_minutes.median` | Median minutes asleep over the person's usable nights in the 28 days before this night; empty below 7 nights. |
| `baseline_28_days.total_sleep_minutes.nights_used` | How many usable nights in those 28 days had a value for minutes asleep. |
| `baseline_28_days.bedtime_minutes_after_6pm.median` | Median bedtime in minutes after 6 pm over the person's usable nights in the 28 days before this night; empty below 7 nights. |
| `baseline_28_days.bedtime_minutes_after_6pm.nights_used` | How many usable nights in those 28 days had a value for bedtime in minutes after 6 pm. |
| `baseline_28_days.wake_minutes_after_6pm.median` | Median wake time in minutes after 6 pm over the person's usable nights in the 28 days before this night; empty below 7 nights. |
| `baseline_28_days.wake_minutes_after_6pm.nights_used` | How many usable nights in those 28 days had a value for wake time in minutes after 6 pm. |
| `baseline_28_days.sleep_midpoint_minutes_after_6pm.median` | Median sleep midpoint in minutes after 6 pm over the person's usable nights in the 28 days before this night; empty below 7 nights. |
| `baseline_28_days.sleep_midpoint_minutes_after_6pm.nights_used` | How many usable nights in those 28 days had a value for sleep midpoint in minutes after 6 pm. |
| `baseline_28_days.minutes_to_fall_asleep.median` | Median minutes to fall asleep over the person's usable nights in the 28 days before this night; empty below 7 nights. |
| `baseline_28_days.minutes_to_fall_asleep.nights_used` | How many usable nights in those 28 days had a value for minutes to fall asleep. |
| `baseline_28_days.sleep_efficiency_percent.median` | Median sleep efficiency percent over the person's usable nights in the 28 days before this night; empty below 7 nights. |
| `baseline_28_days.sleep_efficiency_percent.nights_used` | How many usable nights in those 28 days had a value for sleep efficiency percent. |
| `baseline_28_days.average_hrv_ms.median` | Median average heart rate variability in milliseconds over the person's usable nights in the 28 days before this night; empty below 7 nights. |
| `baseline_28_days.average_hrv_ms.nights_used` | How many usable nights in those 28 days had a value for average heart rate variability in milliseconds. |
| `baseline_28_days.lowest_heart_rate_bpm.median` | Median lowest heart rate in beats per minute over the person's usable nights in the 28 days before this night; empty below 7 nights. |
| `baseline_28_days.lowest_heart_rate_bpm.nights_used` | How many usable nights in those 28 days had a value for lowest heart rate in beats per minute. |
| `difference_from_baseline.total_sleep_minutes` | This night's minutes asleep minus its 28-day median; empty when either is missing. |
| `difference_from_baseline.bedtime_minutes_after_6pm` | This night's bedtime in minutes after 6 pm minus its 28-day median; empty when either is missing. |
| `difference_from_baseline.wake_minutes_after_6pm` | This night's wake time in minutes after 6 pm minus its 28-day median; empty when either is missing. |
| `difference_from_baseline.sleep_midpoint_minutes_after_6pm` | This night's sleep midpoint in minutes after 6 pm minus its 28-day median; empty when either is missing. |
| `difference_from_baseline.minutes_to_fall_asleep` | This night's minutes to fall asleep minus its 28-day median; empty when either is missing. |
| `difference_from_baseline.sleep_efficiency_percent` | This night's sleep efficiency percent minus its 28-day median; empty when either is missing. |
| `difference_from_baseline.average_hrv_ms` | This night's average heart rate variability in milliseconds minus its 28-day median; empty when either is missing. |
| `difference_from_baseline.lowest_heart_rate_bpm` | This night's lowest heart rate in beats per minute minus its 28-day median; empty when either is missing. |
