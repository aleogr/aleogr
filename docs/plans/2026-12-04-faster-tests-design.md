# Faster tests: design and plan

Approved by the owner on 2026-12-04, before the order of [section 17](../DESIGN.md#17-implementation-strategy), item 6. No rule of a skill changes; no real run in Cloud Shell: the proof is the time of the check on the pull request.

## Why

`self-test-skills` took 19 minutes on the pull request of stage 5c, against a limit of 30, and grows with every part: 1003 scenarios (997 run in the direct mode, 6 not converted) and 1853 unit tests. In a development session, `run-direct.sh` alone took more than ten minutes.

## What was measured, changing nothing

The check of the pull request of stage 5c:

| Step | Time |
|---|---|
| Set up and check out | 3 s |
| Unit tests | 53 s |
| Scenarios in the direct mode | 17 min 52 s |

The scenarios, four at a time in a development session (12 min 14 s in all; the check's runner is about one and a half times slower):

- Half of the scenarios take less than 0.3 s each.
- The 50 slowest are 53% of the time, the 200 slowest 87%.
- `project-apply` (113 scenarios) is 62% of the time, `project-plan` (117) 20%.
- The slowest, `project-apply-continue-tenants-batches`, took 130 s.

The cause: the fake CLI (`tests/bin/fake-cli`) started one `basename` for each response file on each call. One heavy scenario started more than 35 thousand of them. The time was in the test tool, not in the rules.

After that fix, what is left is the product's own shape: the heaviest scenario starts a plugin's command 134 times, at about 0.1 s each. It is not touched.

## What is done

| | Change | Gain |
|---|---|---|
| A | The fake finds its answer with the shell's own `${f##*/}`, and reads the call log without `cat`: no `basename` per response file | Measured: 12 min 14 s to about 4 min in a session; expected about 6 min for the scenarios in the check |
| B | The five scenarios with a `step-limit` of one second get a `wait` file: the call that opens every plan really waits 1.2 s | None in time: without it they pass only while a plan of the fakes takes more than a second, and two of them failed now and then once A was in |
| C | The workflow runs the unit tests and the scenarios in two jobs side by side | About one minute |

Expected: the check from 19 minutes to about 6.

## What was measured and left out

- **Compiled Python kept between the starts of a command** (`PYTHONPYCACHEPREFIX`): no gain measured.
- **The wrappers' `dirname`** (one per call): within the noise; left as it is.
- **The scenarios split over two or more jobs**: about two more minutes, for a more complicated workflow and `run-direct.sh`. Kept for the day the check passes ten minutes again.
- **Running only the scenarios of the skills a pull request changes, or merging scenarios**: refused. A rule would be left without its test.

## No rule loses its test

- No scenario and no line of an `expect.txt` is removed or loosened. The five scenarios of B gain one file.
- Every scenario was run with the fake of before and with the new one, and the call log, the answer and the commands of each run were compared, not only pass or fail (the result is in the pull request).
- `unit/test_fake_cli.py` pins every kind of answer of the fake (longest name, `%`, numbered, `+after+`, `.exit1`, `.exit127`, `{{log:}}`, `after/`, the default) with a `basename` on `PATH` that fails and leaves a mark: the fake must not start it. `unit/test_continue.py` pins the `wait` file on a copy of the harness, and `unit/test_fake_cli.py` that every scenario with a `step-limit` file has a `wait` file.

## Plan

1. Save the call log and the answer of every scenario with the fake of before.
2. Change `fake-cli`; add the `wait` file to `run.sh` and to the five scenarios; add the unit tests.
3. Run every scenario again and compare with step 1; run the whole of the unit tests.
4. Split the workflow in two jobs; update `tests/README.md`, `.github/workflows/README.md` and `docs/DESIGN.md`.
5. One review; the pull request; record the time of its check in [section 18](../DESIGN.md#18-open-items).
