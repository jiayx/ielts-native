package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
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
	details := []scoring.QuestionResult{
		{
			Number:         27,
			CorrectAnswers: []string{"A"},
			Explanation:    "定位：正文第1段\n原文：Over three metres of snow fell on the northern plains, immobilising the railways... cutting off the settlers\n解析：因此选 A。",
		},
	}
	quotes := collectEvidenceQuotes(details, 27, 40)
	if len(quotes) != 2 {
		t.Fatalf("expected 2 quote segments split by ellipsis, got %d: %v", len(quotes), quotes)
	}
	para := "In 1880, over three metres of snow fell on the northern plains, immobilising the railways and cutting off the settlers from the rest of the world."
	matches, qNums := findParagraphEvidenceMatches(para, quotes)
	if len(matches) != 2 || len(qNums) != 1 || qNums[0] != 27 {
		t.Fatalf("expected 2 matches for Q27, got matches=%+v qNums=%v", matches, qNums)
	}
	spans, hits := buildReviewHighlightedSpans(para, 15.5, ui.Hex("#0f172a"), nil, matches, 27)
	highlighted := 0
	hasBadge := false
	for _, sp := range spans {
		if sp.Text == " Q27 " {
			hasBadge = true
		}
		if sp.Background != (ui.Color{}) {
			highlighted++
		}
	}
	if !hasBadge {
		t.Fatalf("expected inline Q27 badge span, got %+v", spans)
	}
	if highlighted < 3 || len(hits) < 3 {
		t.Fatalf("expected badge + 2 evidence spans with hit ranges, got highlighted=%d hits=%d", highlighted, len(hits))
	}
}
