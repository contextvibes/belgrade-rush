#!/usr/bin/env python3
"""The load check's numbers from one run's out dir (cmd/loadcheck/run.sh). Standard library only.

    python3 cmd/loadcheck/report.py <out dir>

Reads events.jsonl (the referee's event log), referee.log (its "events:" and "tick:" lines),
polls.csv and procs.csv (cmd/loadcheck), and prints the load check's numbers.
"""
import csv
import json
import re
import sys
from collections import Counter, defaultdict
from datetime import datetime, timedelta


def q(xs, f):
    if not xs:
        return 0.0
    xs = sorted(xs)
    return xs[int(f * (len(xs) - 1))]


def ts(s):
    s = s.replace("Z", "+00:00")
    if "." in s:  # Go writes up to nine fraction digits; Python takes six
        head, rest = s.split(".", 1)
        frac, tz = re.match(r"(\d+)(.*)", rest).groups()
        s = f"{head}.{frac[:6].ljust(6, '0')}{tz}"
    return datetime.fromisoformat(s)


def main(out):
    kind = {}
    try:
        with open(f"{out}/taxis.csv") as f:
            kind = {r["name"]: r["kind"] for r in csv.DictReader(f)}
    except FileNotFoundError:
        pass
    ans = defaultdict(list)
    missed = defaultdict(Counter)
    intervals = defaultdict(list)
    per10 = defaultdict(lambda: defaultdict(list))
    types = Counter()
    taxis = defaultdict(set)
    first = last = None
    bad_lines = 0
    with open(f"{out}/events.jsonl") as f:
        for line in f:
            try:
                e = json.loads(line)
            except ValueError:
                bad_lines += 1
                continue
            types[e["type"]] += 1
            taxis[e["class"]].add(e["taxi"])
            t = ts(e["time"])
            first = t if first is None or t < first else first
            last = t if last is None or t > last else last
            if e["type"] != "answer":
                continue
            c = e["class"] + ("/" + kind[e["taxi"]] if e["taxi"] in kind and e["class"] != "hosted" else "")
            ms = e["answer_ms"]
            ans[c].append(ms)
            if not e["ok"]:
                missed[c][e.get("missed", "?")] += 1
            intervals[c].append((t - timedelta(milliseconds=ms), t))
    print(f"## events.jsonl\n\nfirst {first:%H:%M:%SZ}, last {last:%H:%M:%SZ}, {sum(types.values())} lines, "
          f"{bad_lines} not JSON; by type {dict(types)}")
    print(f"taxis by class: { {c: len(s) for c, s in taxis.items()} }\n")
    print("| class | answers | missed | missed by reason | p50 ms | p95 ms | p99 ms | max ms |")
    print("|---|---|---|---|---|---|---|---|")
    for c in sorted(ans):
        xs = ans[c]
        print(f"| {c} | {len(xs)} | {sum(missed[c].values())} | {dict(missed[c])} | {q(xs,.5):.1f} | "
              f"{q(xs,.95):.1f} | {q(xs,.99):.1f} | {max(xs):.1f} |")
    # Answers by 10-minute window from the first event: does the answer time drift?
    for c, ivs in intervals.items():
        for (s, e), ms in zip(ivs, ans[c]):
            per10[c][int((e - first).total_seconds() // 600)].append(ms)
    print("\nanswer p95 ms by 10-minute window from the first event:")
    for c in sorted(per10):
        print(f"  {c}: " + ", ".join(f"{k*10}m {q(v,.95):.1f} (n={len(v)})" for k, v in sorted(per10[c].items())))
    # The hosted service's load: asks a second, and asks in flight at once, from each answer's
    # end (time) and length (answer_ms).
    for c in sorted(intervals):
        ivs = intervals[c]
        pts = sorted([(s, 1) for s, _ in ivs] + [(e, -1) for _, e in ivs])
        cur = peak = 0
        for _, d in pts:
            cur += d
            peak = max(peak, cur)
        secs = Counter(e.replace(microsecond=0) for _, e in ivs)
        rates = list(secs.values())
        span = max((last - first).total_seconds(), 1)
        print(f"  {c}: asks in flight at once, peak {peak}; asks a second, mean {len(ivs)/span:.1f}, "
              f"busiest second {max(rates) if rates else 0}")

    print("\n## referee.log\n")
    ev, ticks = [], []
    restarts = 0
    with open(f"{out}/referee.log") as f:
        for line in f:
            m = re.search(r"events: (\d+) lines written, (\d+) lost, (\d+) waiting", line)
            if m:
                ev.append(tuple(map(int, m.groups())))
            m = re.search(r"tick: n=(\d+) mean=(\S+) max=(\S+)", line)
            if m:
                ticks.append((int(m.group(1)), dur_ms(m.group(2)), dur_ms(m.group(3))))
            if "referee on " in line:
                restarts += 1
    if ev:
        print(f"events lines: {len(ev)}; last: {ev[-1][0]} written, {ev[-1][1]} lost, {ev[-1][2]} waiting; "
              f"most waiting at a report {max(e[2] for e in ev)}; any lost: {any(e[1] for e in ev)}")
    if ticks:
        means = [t[1] for t in ticks]
        print(f"tick lines: {len(ticks)}; ticks a line {min(t[0] for t in ticks)}-{max(t[0] for t in ticks)} "
              f"(120 is on time); mean of means {sum(means)/len(means):.2f} ms, highest mean {max(means):.2f} ms, "
              f"worst tick {max(t[2] for t in ticks):.2f} ms; lines with a tick over 250 ms: "
              f"{sum(1 for t in ticks if t[2] > 250)}")
    print(f"referee starts in the log: {restarts}")

    print("\n## polls.csv\n")
    by = defaultdict(list)
    with open(f"{out}/polls.csv") as f:
        for r in csv.DictReader(f):
            by[r["kind"]].append(r)
    for k, rows in sorted(by.items()):
        reads = sum(int(r["reads"]) for r in rows)
        failed = sum(int(r["failed"]) for r in rows)
        mb = sum(float(r["mb"]) for r in rows)
        p50s = [float(r["p50_ms"]) for r in rows]
        print(f"{k}: {reads} reads over {len(rows)} minutes, {failed} failed, {mb:.0f} MB; per-minute p50 "
              f"median {q(p50s,.5):.1f} ms; worst per-minute p95 {max(float(r['p95_ms']) for r in rows):.1f} ms, "
              f"p99 {max(float(r['p99_ms']) for r in rows):.1f} ms; slowest read {max(float(r['max_ms']) for r in rows):.1f} ms; "
              f"bytes a read {mb*1e6/max(reads,1)/1000:.1f} kB")

    print("\n## procs.csv\n")
    pr = defaultdict(list)
    with open(f"{out}/procs.csv") as f:
        for r in csv.DictReader(f):
            if r["rss_mb"]:
                pr[r["name"]].append(r)
    for k, rows in sorted(pr.items()):
        rss = [float(r["rss_mb"]) for r in rows]
        cpu = [float(r["cpu_pct"]) for r in rows]
        print(f"{k}: {len(rows)} samples; RSS first {rss[0]:.0f} MB, max {max(rss):.0f} MB, last {rss[-1]:.0f} MB; "
              f"CPU % mean {sum(cpu)/len(cpu):.1f}, max {max(cpu):.1f}; CPU time at the end {rows[-1]['cpu_time']}")


def dur_ms(s):
    m = re.fullmatch(r"([\d.]+)(ns|µs|us|ms|s)", s)
    if not m:  # e.g. 1m2.5s
        total, rest = 0.0, s
        for v, u in re.findall(r"([\d.]+)(h|ms|m|s|µs|us|ns)", rest):
            total += float(v) * {"h": 3.6e6, "m": 6e4, "s": 1e3, "ms": 1, "µs": 1e-3, "us": 1e-3, "ns": 1e-6}[u]
        return total
    v, u = float(m.group(1)), m.group(2)
    return v * {"ns": 1e-6, "µs": 1e-3, "us": 1e-3, "ms": 1, "s": 1e3}[u]


if __name__ == "__main__":
    main(sys.argv[1])
