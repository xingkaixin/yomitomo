package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/xingkaixin/yomitomo/apps/desktop-mygo/internal/llm"
	"github.com/xingkaixin/yomitomo/apps/desktop-mygo/internal/store"
)

type JudgmentClaim struct {
	Text        string   `json:"text"`
	EvidenceIDs []string `json:"evidenceIds"`
}

type EvidenceRelation struct {
	EvidenceID  string `json:"evidenceId"`
	Relation    string `json:"relation"` // same | complementary | opposite
	Explanation string `json:"explanation"`
}

type JudgmentResult struct {
	State             string     `json:"state"`            // generated | local
	Reason            string     `json:"reason,omitempty"` // unconfigured | no_evidence | input_too_large | failed
	Output            any        `json:"output,omitempty"`
	Evidence          []Evidence `json:"evidence"`
	InputTruncated    bool       `json:"inputTruncated"`
	SentEvidenceCount int        `json:"sentEvidenceCount"`
}

func (e *Engine) runJudgment(
	ctx context.Context,
	kind string,
	inputPayload map[string]any,
	evidence []Evidence,
	prov *store.LlmProvider,
	apiKey string,
	isChatGPT bool,
) JudgmentResult {
	if len(evidence) == 0 {
		return JudgmentResult{State: "local", Reason: "no_evidence", Evidence: []Evidence{}}
	}
	if prov == nil {
		return JudgmentResult{State: "local", Reason: "unconfigured", Evidence: evidence}
	}

	maxItems, maxBytes := 12, 6000
	if kind == "reading-relations" {
		maxItems, maxBytes = 3, 3000
	} else if kind == "evidence-comparison" {
		maxItems, maxBytes = 6, 4000
	}

	type packedEv struct {
		ID            string `json:"id"`
		Kind          string `json:"kind"`
		Text          string `json:"text"`
		NeedsEvidence bool   `json:"needsEvidence,omitempty"`
	}
	packed := make([]packedEv, 0, minInt(len(evidence), maxItems))
	aliasToReal := map[string]Evidence{}
	usedBytes := 0
	truncated := false

	for i, ev := range evidence {
		if i >= maxItems {
			truncated = true
			break
		}
		evKind := "source"
		switch ev.AssetType {
		case "distillation":
			evKind = "distillation"
		case "comment":
			if ev.AuthorKind == "ai" {
				evKind = "ai_discussion"
			} else {
				evKind = "user_judgment"
			}
		}
		text := strings.TrimSpace(ev.Content)
		if len(text) > 1200 {
			text = text[:1200]
			truncated = true
		}
		if usedBytes+len(text) > maxBytes && len(packed) > 0 {
			truncated = true
			break
		}
		usedBytes += len(text)
		alias := fmt.Sprintf("e%d", len(packed)+1)
		aliasToReal[alias] = ev
		packed = append(packed, packedEv{
			ID:            alias,
			Kind:          evKind,
			Text:          text,
			NeedsEvidence: ev.Review != nil && ev.Review.Decision == "need_evidence",
		})
	}
	if len(packed) == 0 {
		return JudgmentResult{State: "local", Reason: "input_too_large", Evidence: evidence}
	}

	userJSON, _ := json.Marshal(map[string]any{
		"kind":     kind,
		"input":    inputPayload,
		"evidence": packed,
	})

	var sysPrompt string
	if kind == "library-answer" {
		sysPrompt = `You synthesize a reader's past reading evidence strictly from the provided JSON.
Return ONLY a raw JSON object with no markdown fences and exact keys:
{"judgments":[{"text":"...","evidenceIds":["e1"]}],"supporting":[...],"opposingOrLimiting":[...],"gaps":[...]}
Rules:
- Every claim MUST cite at least one valid evidenceId from the input ("e1".."eN").
- "judgments" may ONLY cite user_judgment/distillation items without needsEvidence=true.
- Never invent evidence or claims not supported by the input. Use the same language as the user's question.`
	} else {
		sysPrompt = `You compare a reader's current quote/judgment against past reading evidence strictly from the provided JSON.
Return ONLY a raw JSON object with no markdown fences and exact key:
{"relations":[{"evidenceId":"e1","relation":"same|complementary|opposite","explanation":"..."}]}
Rules:
- Each evidenceId may appear at most once and MUST exist in the input.
- If no clear relation exists, return {"relations":[]}. Use the same language as the input.`
	}

	callCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	rawResp, err := e.llm.Complete(callCtx, llm.Request{
		ProviderType:    prov.Type,
		PresetID:        prov.PresetID,
		BaseURL:         prov.BaseURL,
		APIKey:          apiKey,
		IsChatGPTOAuth:  isChatGPT,
		Model:           prov.ModelName,
		System:          sysPrompt,
		Messages:        []llm.Message{{Role: "user", Content: string(userJSON)}},
		MaxTokens:       2048,
		Temperature:     0.1,
		ReasoningEffort: prov.ReasoningEffort,
	})
	if err != nil {
		return JudgmentResult{State: "local", Reason: "failed", Evidence: evidence, InputTruncated: truncated, SentEvidenceCount: len(packed)}
	}

	cleaned := stripJSONFences(rawResp)
	if len(cleaned) > 65536 {
		return JudgmentResult{State: "local", Reason: "failed", Evidence: evidence, InputTruncated: truncated, SentEvidenceCount: len(packed)}
	}

	if kind == "library-answer" {
		out, ok := validateLibraryAnswer(cleaned, aliasToReal)
		if !ok {
			return JudgmentResult{State: "local", Reason: "failed", Evidence: evidence, InputTruncated: truncated, SentEvidenceCount: len(packed)}
		}
		return JudgmentResult{
			State:             "generated",
			Output:            out,
			Evidence:          evidence,
			InputTruncated:    truncated,
			SentEvidenceCount: len(packed),
		}
	}

	out, ok := validateRelationsOutput(kind, cleaned, aliasToReal)
	if !ok {
		return JudgmentResult{State: "local", Reason: "failed", Evidence: evidence, InputTruncated: truncated, SentEvidenceCount: len(packed)}
	}
	return JudgmentResult{
		State:             "generated",
		Output:            out,
		Evidence:          evidence,
		InputTruncated:    truncated,
		SentEvidenceCount: len(packed),
	}
}

func validateLibraryAnswer(raw string, aliasToReal map[string]Evidence) (map[string]any, bool) {
	var parsed struct {
		Judgments          []JudgmentClaim `json:"judgments"`
		Supporting         []JudgmentClaim `json:"supporting"`
		OpposingOrLimiting []JudgmentClaim `json:"opposingOrLimiting"`
		Gaps               []JudgmentClaim `json:"gaps"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil, false
	}
	filterClaims := func(in []JudgmentClaim, requireUserJudgment bool) []JudgmentClaim {
		out := []JudgmentClaim{}
		for _, c := range in {
			if len(out) >= 12 {
				break
			}
			txt := strings.TrimSpace(c.Text)
			if txt == "" || len(txt) > 8192 {
				continue
			}
			seen := map[string]bool{}
			realIDs := []string{}
			hasUserJudge := false
			for _, alias := range c.EvidenceIDs {
				ev, ok := aliasToReal[alias]
				if !ok || seen[ev.ID] {
					continue
				}
				seen[ev.ID] = true
				realIDs = append(realIDs, ev.ID)
				if ev.Role == "judgment" && ev.AuthorKind == "user" && (ev.Review == nil || ev.Review.Decision != "need_evidence") {
					hasUserJudge = true
				}
			}
			if len(realIDs) == 0 {
				continue
			}
			if requireUserJudgment && !hasUserJudge {
				continue
			}
			out = append(out, JudgmentClaim{Text: txt, EvidenceIDs: realIDs})
		}
		return out
	}

	j := filterClaims(parsed.Judgments, true)
	s := filterClaims(parsed.Supporting, false)
	o := filterClaims(parsed.OpposingOrLimiting, false)
	g := filterClaims(parsed.Gaps, false)
	if len(j)+len(s)+len(o)+len(g) == 0 {
		return nil, false
	}
	return map[string]any{
		"kind":               "library-answer",
		"judgments":          j,
		"supporting":         s,
		"opposingOrLimiting": o,
		"gaps":               g,
	}, true
}

func validateRelationsOutput(kind, raw string, aliasToReal map[string]Evidence) (map[string]any, bool) {
	var parsed struct {
		Relations []EvidenceRelation `json:"relations"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil || parsed.Relations == nil {
		return nil, false
	}
	if len(parsed.Relations) == 0 {
		return map[string]any{"kind": kind, "relations": []EvidenceRelation{}}, true
	}
	counts := map[string]int{}
	for _, r := range parsed.Relations {
		counts[r.EvidenceID]++
	}
	out := []EvidenceRelation{}
	for _, r := range parsed.Relations {
		if len(out) >= 12 {
			break
		}
		if counts[r.EvidenceID] != 1 {
			continue
		}
		ev, ok := aliasToReal[r.EvidenceID]
		if !ok {
			continue
		}
		if r.Relation != "same" && r.Relation != "complementary" && r.Relation != "opposite" {
			continue
		}
		exp := strings.TrimSpace(r.Explanation)
		if exp == "" || len(exp) > 8192 {
			continue
		}
		out = append(out, EvidenceRelation{
			EvidenceID:  ev.ID,
			Relation:    r.Relation,
			Explanation: exp,
		})
	}
	if len(out) == 0 {
		return nil, false
	}
	return map[string]any{"kind": kind, "relations": out}, true
}

func stripJSONFences(s string) string {
	t := strings.TrimSpace(s)
	if strings.HasPrefix(t, "```") {
		if idx := strings.IndexByte(t, '\n'); idx > 0 {
			t = t[idx+1:]
		}
		t = strings.TrimSuffix(strings.TrimSpace(t), "```")
	}
	return strings.TrimSpace(t)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
