package aiassist

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"menata.app/internal/config"
)

// geminiModel is the specific Gemini model this package calls. Named once here rather than
// scattered as a literal, so upgrading it is a one-line change.
//
// gemini-2.5-flash-lite was tried first (the cheapest tier in the 2.5
// generation) and lasted under an hour in production: Google's own API refused it outright --
// "This model models/gemini-2.5-flash-lite is no longer available to new users" (404, logged
// 15:06:31, /var/log/menata-app/app.log) -- and named this model as the replacement in
// the same error message. Not a retirement date guess; a live API response.
const geminiModel = "gemini-3.5-flash-lite"

const geminiEndpoint = "https://generativelanguage.googleapis.com/v1beta/models/" + geminiModel + ":generateContent"

// Turn is one message in the conversation, either side.
type Turn struct {
	Role string // "user" or "model"
	Text string
}

// Reply is one assistant turn, decoded from Gemini's own structured JSON output (see
// responseSchema in newRequestBody) -- never free-form prose the caller has to parse itself.
type Reply struct {
	// Message is what to show the user in the conversation log.
	Message string `json:"message"`
	// Change is set only once the assistant has enough information to propose a complete,
	// schema-shaped metadata change -- nil means "still gathering information", which is this
	// package's own mechanical half of "confirm until metadata is complete".
	Change *GeneratedChange `json:"change,omitempty"`
	// CapabilityGaps lists every part of the request the assistant could not satisfy, whether or not
	// it also set Change (a reply may build most of an application and still name what it left out).
	// The model names the gap; internal/web's own handler records it (aiassist itself never touches
	// a database), per the kajian's "the model names the gap, the code decides nothing about what
	// counts as one".
	CapabilityGaps []CapabilityGap `json:"capability_gaps,omitempty"`
	// Requirements is the request split into what was asked, each with what became of it; asked for with every Change.
	Requirements []Requirement `json:"requirements,omitempty"`
	// LegacyCapabilityGap is the single gap older replies stored under "capability_gap", before WG. It is read back only so a stored conversation still decodes; nothing writes it.
	LegacyCapabilityGap *CapabilityGap `json:"capability_gap,omitempty"`
}

// The kinds of gap. GapUnclassified is only ever a stored row from before the kind existed, or a
// legacy reply; the response schema asks the model for one of the first two.
const (
	GapRuntime      = "runtime"      // the runtime cannot express it yet
	GapAssistant    = "assistant"    // the runtime can, but the assistant cannot write it yet
	GapUnclassified = "unclassified" // written before gaps carried a kind
)

// The classes of capability a gap can belong to. They separate what is core (a display component a common
// UI framework offers, the logic of a flow) from what follows from it, because the order of building
// differs. ClassUnclassified is a stored row from before migration 021, or a class the model got wrong.
const (
	ClassUIComponent   = "ui_component"   // a display component common UI frameworks offer
	ClassWorkflowLogic = "workflow_logic" // state moves, roles, rules, automation
	ClassDataModel     = "data_model"     // field types, relations, computed values
	ClassConfiguration = "configuration"  // settings a user changes without editing metadata
	ClassIntegration   = "integration"    // something outside the runtime
	ClassUnclassified  = "unclassified"
)

// GapClasses is every class the response schema offers the model, in the order the prompt explains them.
var GapClasses = []string{ClassUIComponent, ClassWorkflowLogic, ClassDataModel, ClassConfiguration, ClassIntegration}

// CapabilityGap is one thing the assistant told a user it cannot do yet, written as a specification for the
// people who will build it: IdealCapability is what the runtime ideally should be able
// to do, in general terms, and is required by the response schema; the rest is context when the model knows
// it. The assistant never records a stand-in here -- to the person, what cannot be built is declined.
type CapabilityGap struct {
	Requested string `json:"requested"`
	Note      string `json:"note"`
	Kind      string `json:"kind,omitempty"`
	// CapabilityKey is the stable slug gaps are counted by; Requested is only the human name.
	CapabilityKey   string `json:"capability_key,omitempty"`
	Class           string `json:"class,omitempty"`
	IdealCapability string `json:"ideal_capability,omitempty"`
	WantedShape     string `json:"wanted_shape,omitempty"`
	Where           string `json:"where,omitempty"`
	Intent          string `json:"intent,omitempty"`
	Benchmark       string `json:"benchmark,omitempty"`
}

// Gaps is every gap this reply names, the legacy single one included, each with a kind, a class and a key a
// store accepts: a kind or class the model got wrong becomes "unclassified" rather than failing the turn, and
// a key that is not a slug is made one (or taken from the name when absent), so a gap is never lost.
func (r Reply) Gaps() []CapabilityGap {
	all := append([]CapabilityGap(nil), r.CapabilityGaps...)
	if r.LegacyCapabilityGap != nil {
		all = append(all, *r.LegacyCapabilityGap)
	}
	all = append(all, requirementGaps(r.Requirements, all)...)
	for i := range all {
		if all[i].Kind != GapRuntime && all[i].Kind != GapAssistant {
			all[i].Kind = GapUnclassified
		}
		if !validGapClass(all[i].Class) {
			all[i].Class = ClassUnclassified
		}
		key := GapSlug(all[i].CapabilityKey)
		if key == "" {
			key = GapSlug(all[i].Requested)
		}
		all[i].CapabilityKey = key
	}
	return all
}

func validGapClass(c string) bool {
	for _, k := range GapClasses {
		if c == k {
			return true
		}
	}
	return false
}

// Client is the one method this package needs from an AI backend -- narrow on purpose, so a test
// fake never has to implement more than a conversation actually uses.
type Client interface {
	Generate(ctx context.Context, systemPrompt string, turns []Turn) (Reply, error)
}

// NewClientFromConfig returns a real GeminiClient if cfg declares an API key, else an
// UnconfiguredClient -- mirrors internal/mail.NewMailerFromConfig's own posture, except this
// feature has no graceful degraded mode: an unconfigured assistant cannot converse at all, so its
// own entry point is hidden by internal/web rather than offered and then failing every message.
func NewClientFromConfig(cfg config.Config) Client {
	if cfg.GeminiAPIKey == "" {
		return UnconfiguredClient{}
	}
	return GeminiClient{APIKey: cfg.GeminiAPIKey, HTTPClient: &http.Client{Timeout: 60 * time.Second}}
}

// UnconfiguredClient is what NewClientFromConfig returns when no GEMINI_API_KEY is set. Unlike
// mail.LogMailer, it does not degrade to a working no-op -- there is no meaningful "log the
// conversation instead of having one" -- so it returns a clear, actionable error instead. In
// practice internal/web never lets a request reach this: the feature's own entry point is hidden
// from navigation whenever GeminiAPIKey is empty (same "hide, don't offer-then-403" convention
// ShowMembersAndGroups already uses).
type UnconfiguredClient struct{}

func (UnconfiguredClient) Generate(context.Context, string, []Turn) (Reply, error) {
	return Reply{}, fmt.Errorf("the AI assistant is not configured (GEMINI_API_KEY is unset)")
}

// GeminiClient calls Google's Generative Language API directly over HTTPS/JSON -- no SDK: the
// call is a plain REST request well within net/http/encoding/json, and this repo's own go.mod
// carries no HTTP client dependency today (confirmed by direct read); adding one for a single
// endpoint would be the first such dependency in the whole codebase.
type GeminiClient struct {
	APIKey     string
	HTTPClient *http.Client
}

func (c GeminiClient) Generate(ctx context.Context, systemPrompt string, turns []Turn) (Reply, error) {
	body, err := json.Marshal(newRequestBody(systemPrompt, turns))
	if err != nil {
		return Reply{}, fmt.Errorf("encode gemini request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, geminiEndpoint, bytes.NewReader(body))
	if err != nil {
		return Reply{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", c.APIKey)

	resp, err := providerCall(c.HTTPClient, req)
	if err != nil {
		return Reply{}, fmt.Errorf("call gemini: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return Reply{}, fmt.Errorf("read gemini response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return Reply{}, &ProviderError{StatusCode: resp.StatusCode, Status: resp.Status, Body: truncate(string(respBody), 500)}
	}

	var parsed geminiResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return Reply{}, fmt.Errorf("parse gemini response: %w", err)
	}
	if len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return Reply{}, fmt.Errorf("gemini returned no candidates")
	}
	text := parsed.Candidates[0].Content.Parts[0].Text

	var reply Reply
	if err := json.Unmarshal([]byte(text), &reply); err != nil {
		return Reply{}, fmt.Errorf("gemini's own structured output did not match the expected shape: %w (raw: %s)", err, truncate(text, 500))
	}
	return reply, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// --- Gemini's own wire shapes --------------------------------------------------------------------

type geminiRequest struct {
	SystemInstruction geminiContent          `json:"system_instruction"`
	Contents          []geminiContent        `json:"contents"`
	GenerationConfig  geminiGenerationConfig `json:"generationConfig"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text string `json:"text"`
}

type geminiGenerationConfig struct {
	ResponseMIMEType string       `json:"responseMimeType"`
	ResponseSchema   geminiSchema `json:"responseSchema"`
}

type geminiResponse struct {
	Candidates []struct {
		Content geminiContent `json:"content"`
	} `json:"candidates"`
}

func newRequestBody(systemPrompt string, turns []Turn) geminiRequest {
	contents := make([]geminiContent, 0, len(turns))
	for _, t := range turns {
		contents = append(contents, geminiContent{Role: t.Role, Parts: []geminiPart{{Text: t.Text}}})
	}
	return geminiRequest{
		SystemInstruction: geminiContent{Parts: []geminiPart{{Text: systemPrompt}}},
		Contents:          contents,
		GenerationConfig: geminiGenerationConfig{
			ResponseMIMEType: "application/json",
			ResponseSchema:   replySchema,
		},
	}
}
