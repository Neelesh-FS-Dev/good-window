#!/usr/bin/env python3
"""Checks the script against facts.json.

1. Every fact reference in script/beats.json (F-xx, L-xx, flow ids, top-level keys, dotted paths)
   must exist in facts.json.
2. The voiceover and on-screen text must not use hype or launch words that facts.json does not support.
3. Facts marked MISSING (app_link) must not appear as claims in the script.

Usage: check_claims.py <promo_dir>   (exit 1 on any failure)
"""
import json
import os
import re
import sys

PROMO = os.path.abspath(sys.argv[1] if len(sys.argv) > 1 else os.path.join(os.path.dirname(__file__), ".."))

# Words that imply a status, a rating, a store listing or a launch. None is supported by facts.json.
UNSUPPORTED = [
    "free", "launch", "store", "download", "fastest", "best app", "instant", "trusted", "award",
    "available now", "live now", "users", "rated", "million", "testimonial", "guaranteed", "perfect",
    "app store", "google play", "real device", "tested", "launched", "released", "production",
]


def resolve(facts, ref):
    if re.fullmatch(r"F-\d{2}", ref):
        return any(f["id"] == ref for f in facts.get("features", []))
    if re.fullmatch(r"L-\d{2}", ref):
        return any(f["id"] == ref for f in facts.get("limits", []))
    if ref.startswith("flow-"):
        return any(f["id"] == ref for f in facts.get("flows_on_screen", []))
    node = facts
    for part in ref.split("."):
        if isinstance(node, dict) and part in node:
            node = node[part]
        else:
            return False
    return True


def main():
    with open(os.path.join(PROMO, "facts.json"), encoding="utf-8") as f:
        facts = json.load(f)
    with open(os.path.join(PROMO, "script", "beats.json"), encoding="utf-8") as f:
        beats = json.load(f)["beats"]

    failures = []
    text_fields = []
    for b in beats:
        for ref in b.get("facts", []):
            if not resolve(facts, ref):
                failures.append(f"{b['id']}: fact reference '{ref}' not found in facts.json")
        for key in ("vo", "on_screen", "on_screen_large", "on_screen_caption"):
            if b.get(key):
                text_fields.append((b["id"], key, b[key]))
        if b.get("card"):
            text_fields += [(b["id"], "card.title", b["card"]["title"]), (b["id"], "card.line", b["card"]["line"])]

    for bid, key, text in text_fields:
        low = text.lower()
        for word in UNSUPPORTED:
            if re.search(r"\b" + re.escape(word) + r"\b", low):
                failures.append(f"{bid}.{key}: unsupported word '{word}' in: {text}")
        if "app link" in low and "MISSING" not in text:
            failures.append(f"{bid}.{key}: claims an app link, which facts.json marks MISSING")

    print(f"checked {len(beats)} beats, {sum(len(b.get('facts', [])) for b in beats)} fact references, {len(text_fields)} text fields")
    if failures:
        print("FAIL")
        for f_ in failures:
            print("  - " + f_)
        sys.exit(1)
    print("PASS: every reference resolves; no unsupported claim words")


if __name__ == "__main__":
    main()
