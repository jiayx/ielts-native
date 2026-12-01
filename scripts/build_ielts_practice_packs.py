#!/usr/bin/env python3
"""
Zero-dependency converter that packages sallowayma-git/IELTS-practice reading exams
into ielts-native PACK_FORMAT.md v1 .zip packs + catalog.json.

Usage:
  python3 scripts/build_ielts_practice_packs.py \
      --source /path/to/IELTS-practice \
      --out /tmp/ielts-practice-packs \
      [--only p1-high-01,p1-low-02] \
      [--limit 10]
"""

import argparse
import hashlib
import html
import json
import os
import re
import shutil
import sys
import zipfile
from datetime import datetime, timezone
from html.parser import HTMLParser
from pathlib import Path


# ---------------------------------------------------------------------------
# Minimal stdlib HTML DOM parser (zero external deps)
# ---------------------------------------------------------------------------

VOID_TAGS = {"br", "hr", "img", "input", "meta", "link", "col", "source", "wbr"}


class Node:
    __slots__ = ("tag", "attrs", "children", "text")

    def __init__(self, tag="", attrs=None, text=""):
        self.tag = tag
        self.attrs = attrs or {}
        self.children = []
        self.text = text

    def attr(self, name, default=""):
        return self.attrs.get(name, default)

    def classes(self):
        return set(self.attr("class").split())

    def full_text(self, skip_tags=None):
        if not self.tag:
            return self.text
        if skip_tags and self.tag in skip_tags:
            return ""
        parts = []
        for ch in self.children:
            parts.append(ch.full_text(skip_tags))
        return "".join(parts)

    def walk(self):
        yield self
        for ch in self.children:
            if ch.tag:
                yield from ch.walk()

    def find_all(self, tag=None, cls=None):
        out = []
        for n in self.walk():
            if tag and n.tag != tag:
                continue
            if cls and cls not in n.classes():
                continue
            out.append(n)
        return out


class DOMBuilder(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.root = Node("root")
        self.stack = [self.root]

    def handle_starttag(self, tag, attrs):
        tag = tag.lower()
        node = Node(tag, {k.lower(): (v or "") for k, v in attrs})
        self.stack[-1].children.append(node)
        if tag not in VOID_TAGS:
            self.stack.append(node)

    def handle_startendtag(self, tag, attrs):
        tag = tag.lower()
        node = Node(tag, {k.lower(): (v or "") for k, v in attrs})
        self.stack[-1].children.append(node)

    def handle_endtag(self, tag):
        tag = tag.lower()
        for i in range(len(self.stack) - 1, 0, -1):
            if self.stack[i].tag == tag:
                del self.stack[i:]
                break

    def handle_data(self, data):
        if data:
            self.stack[-1].children.append(Node(text=data))


def parse_html(fragment: str) -> Node:
    b = DOMBuilder()
    b.feed(fragment or "")
    b.close()
    return b.root


def clean_ws(s: str) -> str:
    return re.sub(r"\s+", " ", html.unescape(s or "")).strip()


# ---------------------------------------------------------------------------
# JS registry JSON extractor
# ---------------------------------------------------------------------------

def extract_registered_json(js_path: Path):
    txt = js_path.read_text(encoding="utf-8")
    reg_idx = txt.find(".register(")
    if reg_idx == -1:
        raise ValueError(f"no .register( found in {js_path}")
    brace_idx = txt.find("{", reg_idx)
    if brace_idx == -1:
        raise ValueError(f"no JSON object found in {js_path}")
    obj, _ = json.JSONDecoder().raw_decode(txt, brace_idx)
    return obj


def extract_manifest_json(manifest_path: Path):
    txt = manifest_path.read_text(encoding="utf-8")
    m = re.search(r"const\s+manifest\s*=\s*\{", txt)
    if not m:
        raise ValueError(f"no manifest object in {manifest_path}")
    obj, _ = json.JSONDecoder().raw_decode(txt, m.end() - 1)
    return obj


# ---------------------------------------------------------------------------
# Passage & Question conversion
# ---------------------------------------------------------------------------

Q_NUM_RE = re.compile(r"q(\d+)", re.IGNORECASE)
LEADING_QNUM_RE = re.compile(r"^\s*(\d{1,2})\s*[.):]?\s*")
PARA_LABEL_RE = re.compile(r"^\s*([A-Z])\s+(.+)$")


def qid_to_num(qid: str) -> int:
    m = Q_NUM_RE.search(str(qid))
    return int(m.group(1)) if m else 0


def parse_passage(exam: dict, media_dir: Path, copied_images: dict):
    blocks = exam.get("passage", {}).get("blocks", [])
    html_str = "\n".join(b.get("html", "") for b in blocks if b.get("html"))
    dom = parse_html(html_str)

    meta = exam.get("meta", {})
    title = clean_ws(meta.get("title", exam.get("examId", "")))
    time_advice = "You should spend about 20 minutes on this passage."

    # Prefer English <h3> inside passage if present
    for h3 in dom.find_all("h3"):
        t = clean_ws(h3.full_text())
        if t:
            title = t
            break

    paragraphs = []
    for p in dom.find_all("p"):
        txt = clean_ws(p.full_text())
        if not txt:
            continue
        if txt.lower().startswith("you should spend about"):
            time_advice = txt
            continue
        # Extract leading bold paragraph label ("A", "B", ...) if present
        label = ""
        if p.children and p.children[0].tag in ("strong", "b"):
            lbl_txt = clean_ws(p.children[0].full_text())
            if re.fullmatch(r"[A-Z]", lbl_txt):
                label = lbl_txt
                rest = clean_ws("".join(ch.full_text() for ch in p.children[1:]))
                if rest:
                    txt = rest
        if not label:
            m = PARA_LABEL_RE.match(txt)
            if m and len(m.group(2)) > 25:
                label, txt = m.group(1), m.group(2)
        paragraphs.append({"label": label, "text": txt} if label else {"text": txt})

    # Fallback if passage used <div> blocks instead of <p>
    if not paragraphs:
        fallback = clean_ws(dom.full_text())
        if fallback:
            paragraphs.append({"text": fallback})

    # Extract passage paragraph dropzone labels (e.g. data-question="q1" data-paragraph="A" -> "Paragraph A")
    para_drop_prompts = {}
    for dz in dom.find_all(cls="paragraph-dropzone") + dom.find_all(cls="dropzone"):
        qn = qid_to_num(dz.attr("data-question"))
        para_lbl = clean_ws(dz.attr("data-paragraph"))
        if qn and para_lbl:
            para_drop_prompts[qn] = f"Paragraph {para_lbl}"

    # Collect any passage images
    for img in dom.find_all("img"):
        src = img.attr("src")
        if src:
            copy_media_asset(src, media_dir, copied_images)

    return title, time_advice, paragraphs, para_drop_prompts


def copy_media_asset(src: str, media_dir: Path, copied_images: dict) -> str:
    base = os.path.basename(src.split("?")[0])
    if not base:
        return ""
    candidate = media_dir / base
    if candidate.is_file():
        rel = f"images/{base}"
        copied_images[rel] = candidate
        return rel
    return ""


def normalize_answers(val):
    if val is None:
        return []
    if isinstance(val, list):
        return [clean_ws(str(x)) for x in val if clean_ws(str(x))]
    if isinstance(val, dict):
        return [clean_ws(str(v)) for v in val.values() if clean_ws(str(v))]
    s = clean_ws(str(val))
    if not s:
        return []
    if "/" in s and len(s) < 60:
        parts = [clean_ws(p) for p in s.split("/") if clean_ws(p)]
        if parts:
            return parts
    return [s]


def extract_explanations(exp_obj: dict) -> dict:
    out = {}
    if not exp_obj:
        return out
    for grp in exp_obj.get("questionExplanations", []):
        for item in grp.get("items", []):
            num = item.get("questionNumber")
            if not num and item.get("questionId"):
                num = qid_to_num(item["questionId"])
            text = clean_ws(item.get("text", ""))
            if num and text:
                out[int(num)] = text
    return out


def node_text_with_blanks(node: Node, qnums_iter: list) -> str:
    """Serialize HTML node text, replacing <input> or dropzones with {{N}} or ___."""
    if not node.tag:
        return node.text
    if node.tag == "input":
        t = node.attr("type", "text").lower()
        if t in ("radio", "checkbox"):
            return ""
        qattr = node.attr("name") or node.attr("id") or node.attr("data-question")
        n = qid_to_num(qattr)
        if not n and qnums_iter:
            n = qnums_iter.pop(0)
        return f" {{{{{n}}}}} " if n else " ___ "
    if "dropzone" in node.classes() or "match-dropzone" in node.classes():
        n = qid_to_num(node.attr("data-question"))
        if n:
            return f" {{{{{n}}}}} "
    return "".join(node_text_with_blanks(ch, qnums_iter) for ch in node.children)


def parse_question_group(g: dict, answer_key: dict, explanations: dict, para_drop_prompts: dict, media_dir: Path, copied_images: dict):
    gid = g.get("groupId", "group")
    raw_kind = (g.get("kind") or "").lower()
    qids = g.get("questionIds", [])
    qnums = [qid_to_num(qid) for qid in qids if qid_to_num(qid) > 0]
    if not qnums:
        return None

    dom = parse_html(g.get("bodyHtml", ""))

    # Title & Instruction
    title = ""
    h4s = dom.find_all("h4") or dom.find_all("h3")
    if h4s:
        title = clean_ws(h4s[0].full_text())

    # Collect instruction paragraphs (before question items / tables / pools)
    instr_parts = []
    for ch in dom.walk():
        if ch.tag == "p":
            # Stop collecting instructions once we're inside a question-item or tfng-item
            txt = clean_ws(ch.full_text())
            if not txt:
                continue
            if re.match(r"^\d{1,2}\s+", txt):
                break
            if len(instr_parts) < 3 and not txt.lower().startswith("paragraph "):
                instr_parts.append(txt)
    instruction = " ".join(instr_parts)

    # Extract image if present in group
    image_url = ""
    for img in dom.find_all("img"):
        rel = copy_media_asset(img.attr("src"), media_dir, copied_images)
        if rel:
            image_url = rel
            break

    # Extract drag-item / options pool for ReferenceBox + match options
    # (works whether container uses class="options-pool", id="headings-pool-container", or bare .drag-item)
    ref_items = []
    pool_title = "Options"
    seen_keys = set()
    drag_items = dom.find_all(cls="drag-item")
    if drag_items:
        # Look for a heading/strong title in any pool container (by class or id containing "pool")
        for n in dom.walk():
            nid = n.attr("id").lower()
            if "pool" in nid or "options-pool" in n.classes() or "headings-pool-container" in n.classes():
                strongs = n.find_all("strong") or n.find_all("h5") or n.find_all("h4")
                if strongs:
                    pool_title = clean_ws(strongs[0].full_text())
                    break
        for item in drag_items:
            key = item.attr("data-heading") or item.attr("data-option") or item.attr("data-value")
            txt = clean_ws(item.full_text())
            if not key:
                m = re.match(r"^([A-Za-zivxIVX]+)[.):]?\s+(.*)$", txt)
                if m:
                    key, txt = m.group(1), m.group(2)
            else:
                txt = re.sub(rf"^{re.escape(key)}[.):]?\s+", "", txt)
            if key and key not in seen_keys:
                seen_keys.add(key)
                ref_items.append({"key": key, "text": txt})

    # Detect matching-table headers (e.g. A..J)
    table_match_opts = []
    for tbl in dom.find_all("table", cls="matching-table"):
        ths = tbl.find_all("th")
        for th in ths:
            t = clean_ws(th.full_text())
            if re.fullmatch(r"[A-Za-z]{1,2}|[ivxIVX]{1,4}", t):
                table_match_opts.append({"value": t, "label": t})

    # Determine ielts-native question type & official Inspera layout
    q_type = "fill"
    layout = ""
    if "true_false" in raw_kind or "tfng" in raw_kind:
        q_type = "tfng"
    elif "yes_no" in raw_kind or "ynng" in raw_kind:
        q_type = "ynng"
    elif "multi_choice" in raw_kind or ("multi" in raw_kind and ("select" in raw_kind or "answer" in raw_kind)):
        q_type = "multi"
    elif "single_choice" in raw_kind or "multiple_choice" in raw_kind or "mcq" in raw_kind:
        q_type = "mcq"
    elif table_match_opts:
        q_type = "match"
        layout = "matrix"
    elif "match" in raw_kind or "heading" in raw_kind or "classification" in raw_kind or ref_items:
        q_type = "match"
        if ref_items and not any(qn in para_drop_prompts for qn in qnums):
            layout = "drag-match"
    elif dom.find_all("select"):
        q_type = "match"
    else:
        # Check answer shapes as fallback
        sample_ans = normalize_answers(answer_key.get(qids[0])) if qids else []
        if sample_ans and sample_ans[0].upper() in ("TRUE", "FALSE", "NOT GIVEN"):
            q_type = "tfng"
        elif sample_ans and sample_ans[0].upper() in ("YES", "NO", "NOT GIVEN"):
            q_type = "ynng"

    # Extract per-question prompts & options from DOM
    prompts_by_num = {}
    options_by_num = {}

    # 1. Matching table rows
    for tbl in dom.find_all("table", cls="matching-table"):
        for tr in tbl.find_all("tr"):
            tds = tr.find_all("td")
            if not tds:
                continue
            first_txt = clean_ws(tds[0].full_text())
            m = LEADING_QNUM_RE.match(first_txt)
            if m:
                qn = int(m.group(1))
                prompts_by_num[qn] = first_txt[m.end():].strip()

    # 2. question-item / tfng-item / mcq-item divs
    for cls_name in ("question-item", "tfng-item", "mcq-item", "match-question-item"):
        for div in dom.find_all(cls=cls_name):
            # Identify question number from id, data-question, input name, or leading bold number
            qn = qid_to_num(div.attr("id") or div.attr("data-question"))
            if not qn:
                for inp in div.find_all("input"):
                    qn = qid_to_num(inp.attr("name") or inp.attr("id"))
                    if qn:
                        break
            ps = div.find_all("p")
            p_txt = clean_ws(ps[0].full_text()) if ps else clean_ws(div.full_text())
            if not qn:
                m = LEADING_QNUM_RE.match(p_txt)
                if m:
                    qn = int(m.group(1))
            if qn and qn not in prompts_by_num:
                prompts_by_num[qn] = LEADING_QNUM_RE.sub("", p_txt, count=1).strip()

            # Extract radio/checkbox options for mcq/multi
            if qn and q_type in ("mcq", "multi"):
                opts = []
                for lbl in div.find_all("label"):
                    inps = lbl.find_all("input")
                    val = inps[0].attr("value") if inps else ""
                    ltxt = clean_ws(lbl.full_text())
                    if not val:
                        m = re.match(r"^([A-H])[.):]?\s+", ltxt)
                        if m:
                            val = m.group(1)
                    if val:
                        opts.append({"value": val, "label": ltxt})
                if opts:
                    options_by_num[qn] = opts

    # 3. <select> dropdown options
    for sel in dom.find_all("select"):
        qn = qid_to_num(sel.attr("name") or sel.attr("id") or sel.attr("data-question"))
        opts = []
        for op in sel.find_all("option"):
            v = clean_ws(op.attr("value"))
            l = clean_ws(op.full_text())
            if v:
                opts.append({"value": v, "label": l or v})
        if qn and opts:
            options_by_num[qn] = opts

    # 4. Fill-in-the-blank sentences (<li>, <p>, <tr>, or <div> containing <input>)
    if q_type == "fill":
        remaining = list(qnums)
        for tag in ("li", "p", "tr"):
            for el in dom.find_all(tag):
                if el.find_all("input"):
                    line_txt = clean_ws(node_text_with_blanks(el, remaining))
                    for m in re.finditer(r"\{\{(\d+)\}\}", line_txt):
                        qn = int(m.group(1))
                        if qn not in prompts_by_num:
                            prompts_by_num[qn] = re.sub(rf"\{{\{{{qn}\}}\}}", "___", line_txt)

    # Build ExamQuestion list
    match_opts = table_match_opts or [{"value": it["key"], "label": f"{it['key']} {it['text']}"} for it in ref_items]
    questions = []
    for qid, qn in zip(qids, qnums):
        ans = normalize_answers(answer_key.get(qid))
        prompt = prompts_by_num.get(qn) or para_drop_prompts.get(qn, "")
        if not prompt and q_type == "match" and ("heading" in raw_kind or "heading" in pool_title.lower()):
            prompt = f"Paragraph {chr(ord('A') + (qn - qnums[0]))}"
        if not prompt:
            prompt = f"Question {qn}"

        q_obj = {
            "number": qn,
            "type": q_type,
            "prompt": prompt,
            "answers": ans,
        }
        if qn in options_by_num:
            q_obj["options"] = options_by_num[qn]
        elif q_type == "match" and match_opts:
            q_obj["options"] = match_opts
        if qn in explanations:
            q_obj["explanation"] = explanations[qn]
        questions.append(q_obj)

    grp_obj = {
        "id": gid,
        "title": title,
        "instruction": instruction,
        "questions": questions,
    }
    if layout:
        grp_obj["layout"] = layout
    if g.get("allowOptionReuse"):
        grp_obj["allowReuse"] = True
    if image_url:
        grp_obj["imageUrl"] = image_url
    if ref_items:
        grp_obj["referenceBox"] = {"title": pool_title, "items": ref_items}
    return grp_obj


def build_pack(exam_id: str, exam_js: Path, exp_js: Path, media_dir: Path, manifest_meta: dict, out_dir: Path):
    exam = extract_registered_json(exam_js)
    exp = extract_registered_json(exp_js) if exp_js.is_file() else {}
    explanations = extract_explanations(exp)

    copied_images = {}
    title, time_advice, paragraphs, para_drop_prompts = parse_passage(exam, media_dir, copied_images)

    answer_key = exam.get("answerKey", {})
    groups = []
    total_q = 0
    for g in exam.get("questionGroups", []):
        grp = parse_question_group(g, answer_key, explanations, para_drop_prompts, media_dir, copied_images)
        if grp and grp["questions"]:
            groups.append(grp)
            total_q += len(grp["questions"])

    if not groups or total_q == 0:
        raise ValueError(f"{exam_id}: no questions parsed")

    meta = exam.get("meta", {})
    cat = (meta.get("category") or manifest_meta.get("category") or "P1").upper()
    part_num = int(cat[1]) if len(cat) == 2 and cat[1].isdigit() else 1
    freq = manifest_meta.get("frequency") or meta.get("frequency") or ""
    freq_month = manifest_meta.get("frequencyMonth") or meta.get("frequencyMonth") or ""
    tags = [t for t in [cat, freq, freq_month] if t]
    for qt in manifest_meta.get("questionTypes", [])[:3]:
        tags.append(qt)

    facets = {}
    if cat:
        facets["Part"] = cat
    if freq:
        facets["Frequency"] = freq
    if freq_month:
        facets["Month"] = freq_month

    display_title = clean_ws(manifest_meta.get("title") or meta.get("title") or title)

    test_json = {
        "id": exam_id,
        "book": f"IELTS Reading {cat}",
        "testNumber": part_num,
        "title": display_title,
        "year": 2026,
        "tags": tags,
        "listening": {"durationMinutes": 0, "parts": []},
        "reading": {
            "durationMinutes": 20,
            "passages": [
                {
                    "partNumber": 1,
                    "title": title,
                    "timeAdvice": time_advice,
                    "paragraphs": paragraphs,
                    "groups": groups,
                }
            ],
        },
        "writing": {
            "durationMinutes": 0,
            "task1": {"title": "", "instruction": "", "recommendedMinutes": 0, "minWords": 0, "visual": {}, "sampleAnswer": ""},
            "task2": {"title": "", "instruction": "", "prompt": "", "recommendedMinutes": 0, "minWords": 0, "sampleAnswer": ""},
        },
    }

    manifest_json = {
        "schemaVersion": 1,
        "id": exam_id,
        "kind": "reading-passage",
        "book": f"IELTS Reading {cat}",
        "testNumber": part_num,
        "title": display_title,
        "year": 2026,
        "version": "1.0.0",
        "tags": tags,
        "facets": facets,
    }

    zip_path = out_dir / f"{exam_id}.zip"
    with zipfile.ZipFile(zip_path, "w", compression=zipfile.ZIP_DEFLATED) as zf:
        zf.writestr("manifest.json", json.dumps(manifest_json, ensure_ascii=False, indent=2))
        zf.writestr("test.json", json.dumps(test_json, ensure_ascii=False, indent=2))
        for rel, src_path in copied_images.items():
            zf.write(src_path, rel)

    raw_bytes = zip_path.read_bytes()
    sha256 = hashlib.sha256(raw_bytes).hexdigest()

    return {
        "id": exam_id,
        "kind": "reading-passage",
        "book": manifest_json["book"],
        "testNumber": part_num,
        "title": display_title,
        "year": 2026,
        "version": "1.0.0",
        "sizeBytes": len(raw_bytes),
        "sha256": sha256,
        "downloadUrl": f"{exam_id}.zip",
        "tags": tags,
        "facets": facets,
    }


def main():
    ap = argparse.ArgumentParser(description="Build ielts-native packs from sallowayma-git/IELTS-practice")
    ap.add_argument("--source", required=True, help="Path to cloned IELTS-practice repository")
    ap.add_argument("--out", required=True, help="Output directory for .zip packs and catalog.json")
    ap.add_argument("--only", default="", help="Comma-separated exam IDs to build (e.g. p1-high-01,p1-low-02)")
    ap.add_argument("--limit", type=int, default=0, help="Max number of packs to build (0 = all)")
    args = ap.parse_args()

    src_root = Path(args.source)
    exams_dir = src_root / "assets" / "generated" / "reading-exams"
    exps_dir = src_root / "assets" / "generated" / "reading-explanations"
    media_dir = exams_dir / "media"
    manifest_js = exams_dir / "manifest.js"

    if not exams_dir.is_dir():
        sys.exit(f"ERROR: reading-exams directory not found: {exams_dir}")

    manifest_map = extract_manifest_json(manifest_js) if manifest_js.is_file() else {}
    out_dir = Path(args.out)
    out_dir.mkdir(parents=True, exist_ok=True)

    if args.only:
        exam_ids = [x.strip() for x in args.only.split(",") if x.strip()]
    else:
        exam_ids = sorted(
            p.stem for p in exams_dir.glob("*.js") if p.stem != "manifest"
        )
    if args.limit > 0:
        exam_ids = exam_ids[: args.limit]

    entries = []
    failures = []
    for eid in exam_ids:
        exam_js = exams_dir / f"{eid}.js"
        if not exam_js.is_file():
            failures.append((eid, "file not found"))
            continue
        try:
            entry = build_pack(eid, exam_js, exps_dir / f"{eid}.js", media_dir, manifest_map.get(eid, {}), out_dir)
            entries.append(entry)
        except Exception as exc:
            failures.append((eid, str(exc)))

    catalog = {
        "schemaVersion": 1,
        "sourceName": "IELTS Reading Practice (sallowayma-git)",
        "updatedAt": datetime.now(timezone.utc).isoformat(),
        "packs": entries,
    }
    catalog_path = out_dir / "catalog.json"
    catalog_path.write_text(json.dumps(catalog, ensure_ascii=False, indent=2), encoding="utf-8")

    print(f"Built {len(entries)} packs ({len(failures)} failed) -> {catalog_path}")
    for eid, err in failures[:10]:
        print(f"  WARN {eid}: {err}", file=sys.stderr)
    if len(entries) == 0:
        sys.exit(1)


if __name__ == "__main__":
    main()
