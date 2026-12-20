#!/usr/bin/env python3
"""Turn the measured bytes/message (results/*.tsv) into the variant table and the
100/400-crore projections printed into storage-lab.md. Bytes are decimal (1 GB = 1e9 B).
Usage: python3 project.py  (reads results/parts.tsv, columns.tsv, rocksdb.tsv, parquet.tsv)"""
import csv, os
os.chdir(os.path.dirname(os.path.abspath(__file__)))
N = 1_000_000
def tsv(name): return list(csv.DictReader(open(f"results/{name}"), delimiter="\t"))
parts = {r["table"]: int(r["bytes_on_disk"]) / N for r in tsv("parts.tsv")}
rocks = {r["table"]: int(r["dir_bytes"]) / N for r in tsv("rocksdb.tsv")}
cols = {(r["table"], r["name"]): int(r["data_compressed_bytes"]) / N for r in tsv("columns.tsv")}
pq = {r["file"]: int(r["bytes"]) / N for r in tsv("parquet.tsv")} if os.path.exists("results/parquet.tsv") else {}
x = lambda c: cols[("x_cols", c)]
size = {**parts, **rocks}

REFS_DAYS = 50 / 24
EBS, R2 = 0.08, 0.015
# variant: (label, messages B, events B, refs B, messages retention d, events retention d, archive parquet B)
z1m, z1e = size["a_z1_messages"], size["a_z1_message_events"]
steps = []
cur_m = z1m
d_ids = (x("id_uuid4") - x("id_snow_t64")) + (x("tenant_uuid") + x("campaign_uuid") + x("template_uuid") + x("sent_by_uuid")
        - x("tenant_u32") - x("campaign_u32") - x("template_u32") - x("sent_by_u32"))
d_phone = x("msisdn_str") - x("msisdn_u64_t64")
d_text = x("dlr_raw_z1") + x("text_z1") - x("tvars_arr")
V = [
    ("baseline (prod DDL, LZ4)", size["messages"], size["message_events"], size["message_refs"]),
    ("a. ZSTD(1) every column", z1m, z1e, size["message_refs"]),
    ("a. ZSTD(3) every column", size["a_z3_messages"], size["a_z3_message_events"], size["message_refs"]),
    ("a. ZSTD(6) every column", size["a_z6_messages"], size["a_z6_message_events"], size["message_refs"]),
    ("a. tuned (Delta/DoubleDelta/T64/LowCardinality + ZSTD(3))", size["a_tuned_messages"], size["a_tuned_message_events"], size["message_refs"]),
    ("b. a + 64-bit time-ordered id, UInt32 dictionary ids (column delta)", z1m - d_ids, z1e, size["message_refs"]),
    ("c. b + msisdn UInt64 (column delta)", z1m - d_ids - d_phone, z1e, size["message_refs"]),
    ("d. c + no dlr_raw, template vars instead of text (column delta)", z1m - d_ids - d_phone - d_text, z1e, size["message_refs"]),
    ("e. d + events folded into the row (no events table)", z1m - d_ids - d_phone - d_text, 0.0, size["message_refs"]),
    ("e'. lean events table kept instead (UInt64 ids, enums, ms offsets)", size["g1_messages"], size["e2_message_events"], size["f5_refs_mt_hash"]),
    ("g1. lean (measured table) + refs f5", size["g1_messages"], 0.0, size["f5_refs_mt_hash"]),
    ("g1. lean + refs derived from our id (f6)", size["g1_messages"], 0.0, 0.0),
    ("g2. lean-min (measured) + refs f5", size["g2_messages"], 0.0, size["f5_refs_mt_hash"]),
]
base_total = V[0][1] + V[0][2] + V[0][3]
print("| Variant | messages | events | refs | Total B/msg | vs baseline |\n|---|---:|---:|---:|---:|---:|")
for lbl, m, e, f in V:
    t = m + e + f
    print(f"| {lbl} | {m:.1f} | {e:.1f} | {f:.1f} | **{t:.1f}** | {100 * (t / base_total - 1):+.0f}% |")
print()
print("Column deltas used: ids %.2f, phone %.2f, text %.2f B/msg" % (d_ids, d_phone, d_text))
print()
print("refs variants (per message, 98% of messages have a ref):")
for k in ["message_refs", "f2_refs_rocks_lean", "f3_refs_rocks_hash", "f4_refs_mt", "f5_refs_mt_hash"]:
    print(f"  {k}: {size[k]:.2f}")
print("rollup bytes/day:", {k: int(size[k] * N) for k in ["i_rollup_hourly", "i2_rollup_hourly_campaign"]})
if "d_messages" in size:
    print("dense slice:", {k: round(size[k], 2) for k in size if k.startswith("d_")})
print("parquet:", {k: round(v, 2) for k, v in pq.items()})

# projections
def proj(m, e, f, ret_m, ret_e, vol):
    day = (m + e + f) * vol / 1e9
    held = (m * ret_m + e * ret_e + f * REFS_DAYS) * vol / 1e9
    return day, held
pqb = pq.get("baseline_messages_zstd.parquet", 0); pql = pq.get("g1_lean_zstd.parquet", 0); pqm = pq.get("g2_leanmin_zstd.parquet", 0)
SCEN = [
    ("baseline", size["messages"], size["message_events"], size["message_refs"], pqb),
    ("a. ZSTD(1) only", z1m, z1e, size["message_refs"], pqb),
    ("g1. lean", size["g1_messages"], 0.0, size["f5_refs_mt_hash"], pql),
    ("g2. lean-min", size["g2_messages"], 0.0, size["f5_refs_mt_hash"], pqm),
]
if "d_g1_messages" in size:
    SCEN.insert(1, ("baseline, dense slice", size["d_messages"], size["d_message_events"], size["message_refs"], pqb))
    SCEN.append(("g1. lean, dense slice", size["d_g1_messages"], 0.0, size["f5_refs_mt_hash"], pql))
print()
print("| Variant | Volume/day | Written GB/day | (i) today's retention: held TB | (i) $/month EBS | (i) $/month R2 | (ii) 30 d hot TB | (ii) 2-yr Parquet archive TB | (ii) $/month (hot EBS + archive R2) |")
print("|---|---|---:|---:|---:|---:|---:|---:|---:|")
for lbl, m, e, f, p in SCEN:
    for vol, vl in [(1e9, "100 crore"), (4e9, "400 crore")]:
        day, held = proj(m, e, f, 365, 90, vol)
        hot = (m * 30 + e * min(30, 90) + f * REFS_DAYS) * vol / 1e9
        arch = p * 730 * vol / 1e9
        print(f"| {lbl} | {vl} | {day:,.0f} | {held/1e3:,.1f} | {held*EBS:,.0f} | {held*R2:,.0f} | {hot/1e3:,.1f} | {arch/1e3:,.1f} | {hot*EBS + arch*R2:,.0f} |")
