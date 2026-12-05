package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/jiayx/prep9/internal/pack"
	"github.com/jiayx/prep9/internal/scoring"
)

func TestParseExplanationSections(t *testing.T) {
	// 1. Multiline structured explanation (new pack format)
	multi := "（1）题目 31：In cities, the large amounts of horse manure led to ________.\n" +
		"题目翻译：城市里，大量马粪在街道造成________。\n" +
		"答案：H（unpleasant smells）\n" +
		"定位：正文第6段，第2句前半\n" +
		"原文：In cities, apart from their overpowering stench, the manure piles were prime breeding grounds\n" +
		"译文：在城市里，马粪堆不仅散发出强烈恶臭\n\n" +
		"解析：overpowering stench 对应强烈而令人不快的气味。"

	got := parseExplanationSections(multi)
	if len(got) != 5 {
		t.Fatalf("expected 5 sections (skipping redundant 题目 and 答案), got %d: %+v", len(got), got)
	}
	wantKinds := []string{"prompt_trans", "locate", "quote", "trans", "analysis"}
	for i, wk := range wantKinds {
		if got[i].Kind != wk {
			t.Errorf("section[%d].Kind = %q, want %q", i, got[i].Kind, wk)
		}
	}

	// 2. Flattened single-line legacy explanation (old pack compatibility)
	flat := "（1）题目 27：Why? 题目翻译：为什么？ 答案：A 定位：正文第1段，第2句 原文：Over three metres of snow fell. 译文：降雪超过三米。 解析：因此选 A。"
	gotFlat := parseExplanationSections(flat)
	if len(gotFlat) != 5 {
		t.Fatalf("flattened expected 5 sections, got %d: %+v", len(gotFlat), gotFlat)
	}
	if gotFlat[1].Kind != "locate" || gotFlat[1].Content != "正文第1段，第2句" {
		t.Errorf("unexpected locate section: %+v", gotFlat[1])
	}

	// 3. Plain unstructured explanation fallback
	plain := "The speaker mentions the library opens at 8:30 AM on weekdays."
	gotPlain := parseExplanationSections(plain)
	if len(gotPlain) != 1 || gotPlain[0].Kind != "plain" || gotPlain[0].Content != plain {
		t.Fatalf("plain fallback failed: %+v", gotPlain)
	}
}

func TestBuildReviewHighlightedSpans_EvidenceQuotes(t *testing.T) {
	paras := []pack.Paragraph{
		{Label: "A", Text: "In 1880, over three metres of snow fell on the northern plains, immobilising the railways and cutting off the settlers from the rest of the world."},
		{Label: "B", Text: "This was due in part to tea being very expensive (over $100 per pound), which immediately made it the domain of the wealthy."},
		{Label: "C", Text: "In 1903 her story appeared in the High School Reporter and she planned to take up professionally the cello."},
	}
	details := []scoring.QuestionResult{
		{
			// Tier 1: Explicit 原文： section
			Number:         27,
			CorrectAnswers: []string{"A"},
			Explanation:    "定位：正文第1段\n原文：Over three metres of snow fell on the northern plains, immobilising the railways... cutting off the settlers\n解析：因此选 A。",
		},
		{
			// Tier 2: Inline Chinese-quoted English inside 解析： (A Brief History of Tea format)
			Number:         28,
			Prompt:         "Paragraph B",
			CorrectAnswers: []string{"v"},
			Explanation:    "（2）题目 28：为 Paragraph B 选择正确标题\n答案：v\n解析：定位 Paragraph B 中 “This was due in part to tea being very expensive (over $100 per pound), which immediately made it the domain of the wealthy”。体现了奢侈品属性。",
		},
		{
			// Tier 2/3: Chinese paragraph ref ("第三段") + short inline quote & parenthetical English phrase
			Number:         29,
			CorrectAnswers: []string{"FALSE"},
			Explanation:    "答案：FALSE\n解析：第三段只提到她的故事“appeared in”该杂志上，并提到（take up professionally）。",
		},
	}
	quotes, hints := collectEvidenceQuotes(details, 27, 40, paras)
	if len(quotes) < 4 {
		t.Fatalf("expected >=4 quote segments across tiers, got %d: %+v", len(quotes), quotes)
	}
	if hints[28] != 1 || hints[29] != 2 {
		t.Fatalf("unexpected paragraph hints: %+v", hints)
	}

	// Verify Tier 1 in Paragraph 0
	m0, q0 := findParagraphEvidenceMatches(0, paras[0].Text, quotes)
	if len(m0) != 2 || len(q0) != 1 || q0[0] != 27 {
		t.Fatalf("expected 2 matches for Q27 in para 0, got matches=%+v qNums=%v", m0, q0)
	}
	spans, hits := buildReviewHighlightedSpans(paras[0].Text, 15.5, ui.Hex("#0f172a"), nil, m0, 27)
	hasBadge := false
	for _, sp := range spans {
		if sp.Text == " Q27 " {
			hasBadge = true
		}
	}
	if !hasBadge || len(hits) < 3 {
		t.Fatalf("expected inline Q27 badge and >=3 hit ranges, hasBadge=%v hits=%d", hasBadge, len(hits))
	}

	// Verify Tier 2 in Paragraph 1 (A Brief History of Tea format)
	m1, q1 := findParagraphEvidenceMatches(1, paras[1].Text, quotes)
	if len(m1) < 1 || len(q1) != 1 || q1[0] != 28 {
		t.Fatalf("expected inline quote match for Q28 in para 1, got matches=%+v qNums=%v", m1, q1)
	}

	// Verify Tier 2/3 scoped short quote in Paragraph 2
	m2, q2 := findParagraphEvidenceMatches(2, paras[2].Text, quotes)
	if len(m2) < 1 || len(q2) != 1 || q2[0] != 29 {
		t.Fatalf("expected scoped inline match for Q29 in para 2, got matches=%+v qNums=%v", m2, q2)
	}
}

func TestLocateListeningQuestions_AndQuotedExplanation(t *testing.T) {
	lines := []pack.TranscriptLine{
		{Speaker: "Amber", Text: "Hello William. This is Amber — is now a good time?"},
		{Speaker: "William", Text: "Yes, sure. Her name is Jamieson, J-A-M-I-E-S-O-N."},
		{Speaker: "William", Text: "I wouldn't call her until the afternoon if I were you — she's always really busy in the morning."},
		{Speaker: "Erica", Text: "What we do is build on our many years' experience - more than almost any other rail holiday company. Our holiday starts in Heysham, where your tour manager will meet you."},
	}
	details := []scoring.QuestionResult{
		{
			Number:         1,
			CorrectAnswers: []string{"Jamieson"},
			Explanation:    `William spells the agent’s surname: "Jamieson, J-A-M-I-E-S-O-N."`,
		},
		{
			Number:         2,
			CorrectAnswers: []string{"afternoon"},
			Explanation:    `William advises: "I wouldn't call her until the afternoon if I were you — she's always really busy in the morning."`,
		},
		{
			Number:         3,
			CorrectAnswers: []string{"Heysham"},
			Explanation:    `She states: "Our holiday starts in Heysham, where your tour manager will meet you."`,
		},
	}

	anchors, lineQNums, _, badges := locateListeningQuestions(lines, details, 1, 10, 2)
	if len(anchors) != 3 {
		t.Fatalf("expected 3 located listening questions, got %d: %+v", len(anchors), anchors)
	}
	if anchors[1].LineIdx != 1 || anchors[2].LineIdx != 2 || anchors[3].LineIdx != 3 {
		t.Fatalf("unexpected line anchors: %+v", anchors)
	}
	if anchors[3].WordStart < 15 {
		t.Fatalf("expected Q3 to anchor at 'Our holiday starts in Heysham' inside monologue, got WordStart=%d", anchors[3].WordStart)
	}
	if len(lineQNums[1]) != 1 || lineQNums[1][0] != 1 || len(badges[3][anchors[3].WordStart]) != 1 {
		t.Fatalf("unexpected lineQNums=%+v badges=%+v", lineQNums, badges)
	}

	// Verify Listening quoted explanation structuring
	secs := parseExplanationSections(details[1].Explanation)
	if len(secs) != 1 || secs[0].Kind != "quote" || secs[0].Label != "原文依据 · William advises" {
		t.Fatalf("unexpected structured listening explanation: %+v", secs)
	}
}

func TestLocateListeningQuestions_SharedMultiPair(t *testing.T) {
	// Reproduces cam15-t2 Part 3 Q23 & Q24 where Line 0 contains "both" and Q23 holds both evidence quotes
	lines := []pack.TranscriptLine{
		{Speaker: "Cathy", Text: "OK, Graham, so let's check we both know what we're supposed to be doing."},
		{Speaker: "Cathy", Text: "That's a good idea. Most people have heard of him, and have probably read some of his novels."},
		{Speaker: "Graham", Text: "Exactly. And his novels show the awful conditions that most people had to live in: he wanted to shock people into doing something about it."},
	}
	details := []scoring.QuestionResult{
		{
			Number:         23,
			CorrectAnswers: []string{"B", "C"},
			Explanation:    `Cathy says "Most people have heard of him, and have probably read some of his novels" (C), and Graham adds "his novels show the awful conditions" (B).`,
		},
		{
			Number:         24,
			CorrectAnswers: []string{"B", "C"},
			Explanation:    `Both B and C are accepted in either order for Q23 and Q24.`,
		},
	}

	anchors, _, _, _ := locateListeningQuestions(lines, details, 21, 30, 24)
	if anchors[23].LineIdx != 1 || anchors[24].LineIdx != 2 {
		t.Fatalf("expected Q23->Line 1 and Q24->Line 2 (not Line 0), got %+v", anchors)
	}
}
