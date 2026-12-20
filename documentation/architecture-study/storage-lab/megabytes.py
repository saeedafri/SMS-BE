#!/usr/bin/env python3
"""Bytes/message and MB/day for the step-7/8 designs (j..t), from results/columns.tsv
and results/parts.tsv. Per-message = column bytes / rows of that table."""
import csv, os
os.chdir(os.path.dirname(os.path.abspath(__file__)))
rows = {r["table"]: int(r["rows"]) for r in csv.DictReader(open("results/parts.tsv"), delimiter="\t")}
tbytes = {r["table"]: int(r["bytes_on_disk"]) for r in csv.DictReader(open("results/parts.tsv"), delimiter="\t")}
col = {(r["table"], r["name"]): int(r["data_compressed_bytes"]) for r in csv.DictReader(open("results/columns.tsv"), delimiter="\t")}

def pm(table, *names, per=None):
    """bytes per message of the named columns; per = rows to divide by (default the table's rows)"""
    return sum(col[(table, n)] for n in names) / (per or rows[table])

J, JD, BIG = "j_outcome", "jd_outcome", "big_outcome"
NJ = rows[J]                         # campaign messages in the dataset (85%)
key_small = pm(J, "campaign_id", "seq")
key_big = pm(BIG, "campaign_id", "seq")
# serialized bitmap sizes printed by 08_megabytes.sql (bytes): non-delivered share of the total
bm_share_big = (120262 + 40280 + 20130 + 20160) / (131224 + 120262 + 40280 + 20130 + 20160)
bm_share_small = (168155 + 66593 + 36128 + 36192) / (339095 + 168155 + 66593 + 36128 + 36192)

D = {}
D["p  status only, UInt8 ZSTD(19)"] = (pm(BIG, "status_z19") + key_big, pm("p_small", "status_z19", "campaign_id", "seq"))
D["p' status only, T64+ZSTD(19)"] = (pm(BIG, "status_t64") + key_big, pm("p_small", "status_t64", "campaign_id", "seq"))
D["o  roaring bitmaps, all statuses"] = (tbytes["o_bitmap_big"] / rows[BIG], tbytes["o_bitmap_small"] / NJ)
D["o' roaring bitmaps, delivered = complement (est.)"] = (D["o  roaring bitmaps, all statuses"][0] * bm_share_big,
                                                         D["o  roaring bitmaps, all statuses"][1] * bm_share_small)
q_big = tbytes["q_err_big"] / rows[BIG]; q_small = tbytes["q_err_small"] / NJ
D["q  p + sparse error table (failed only)"] = (D["p  status only, UInt8 ZSTD(19)"][0] + q_big, D["p  status only, UInt8 ZSTD(19)"][1] + q_small)
D["r1 q + per-campaign latency histogram (1 s buckets)"] = (D["q  p + sparse error table (failed only)"][0] + tbytes["r_hist_sec_big"] / rows[BIG],
                                                         D["q  p + sparse error table (failed only)"][1] + tbytes["r_hist_sec_small"] / NJ)
D["r2 q + per-message receipt minute (UInt8)"] = (D["q  p + sparse error table (failed only)"][0] + pm(BIG, "dlr_after_min8"),
                                               D["q  p + sparse error table (failed only)"][1] + pm("p_small", "dlr_after_min8"))
D["k2 outcome log, 1-min times, status+err packed"] = (key_big + pm(BIG, "status_z19", "err_z19", "dlr_after_min16") + pm(BIG, "sent_off_s") / 60,
                                                    key_small + pm(JD, "status_err", "sent_off_min", "dlr_after_min"))
D["k1 outcome log, 1-s times"] = (key_big + pm(BIG, "status_z19", "err_z19", "sent_off_s", "dlr_after_s"),
                                  key_small + pm(JD, "status_err", "sent_off_s", "dlr_after_s"))
D["j  outcome log, ms times"] = (key_big + pm(BIG, "status_z19", "err_z19", "sent_off_ms", "dlr_after_ms"),
                                 key_small + pm(JD, "status_err", "sent_off_ms_t64", "dlr_after_ms_z9"))
D["+ carrier per message (if routing is per message)"] = (pm(J, "carrier"), pm(J, "carrier"))
D["+ receipt arrival time, ms"] = (pm(J, "recv_after_ms"), pm(J, "recv_after_ms"))
D["+ carrier ref, random 64-bit"] = (pm("n_refs", "rand_u64"), pm("n_refs", "rand_u64"))
D["+ carrier ref, sequential per bind"] = (pm("n_refs", "seqbind_u64"), pm("n_refs", "seqbind_u64"))

S = {}
S["s  snapshot msisdn, 5-lakh+ list (1M sorted, T64)"] = pm("l2_snapshot_big", "msisdn_t64", "list_id")
S["s  snapshot msisdn, ~425-number lists (T64)"] = pm("l1_snapshot", "msisdn_t64", "campaign_id")
S["s  snapshot personalisation vars"] = pm("l1_snapshot", "vars")

A = {}
m = lambda *n: pm("m_api", *n)
A["m  API row, no vars (Verify OTP), 1-s receipt"] = m("tenant_id", "created_ms", "msisdn", "template_id", "status_err", "sent_after_ms", "dlr_after_s", "is_otp")
A["m  API row with template vars"] = A["m  API row, no vars (Verify OTP), 1-s receipt"] + m("vars")
t_dict = tbytes["t_dict"] / rows["t_msg"]
A["t  API row, number as UInt32 index + per-tenant dictionary"] = (A["m  API row, no vars (Verify OTP), 1-s receipt"] - m("msisdn")
                                                                 + pm("t_msg", "num_idx_t64") + t_dict)
A["   (number alone: UInt64 T64 / index T64 / dictionary share)"] = pm("t_msg", "msisdn_t64")

V = [4e7, 1e8, 1e9, 4e9]
f = lambda b: " | ".join(f"{b * v / 1e6:,.0f}" if b * v / 1e6 >= 10 else f"{b * v / 1e6:,.1f}" for v in V)
print("| Design | B/msg (5-lakh campaigns) | B/msg (425-msg campaigns) | MB/day 4 cr | 10 cr | 100 cr | 400 cr |")
print("|---|---:|---:|---:|---:|---:|---:|")
for k, (b, s) in D.items():
    print(f"| {k} | {b:.3f} | {s:.3f} | {f(b)} |")
print()
for k, b in S.items():
    print(f"| {k} | {b:.2f} per recipient | N=1: {f(b)} | N=10: {f(b / 10)} | N=30: {f(b / 30)} |")
print()
for k, b in A.items():
    print(f"| {k} | {b:.2f} | {f(b)} |")
print("dict bytes per distinct number:", tbytes["t_dict"] / rows["t_dict"], "per send:", t_dict, "idx t64:", pm("t_msg", "num_idx_t64"), "distinct:", rows["t_dict"])
print("rollups bytes/day:", tbytes["i_rollup_hourly"], tbytes["i2_rollup_hourly_campaign"])
