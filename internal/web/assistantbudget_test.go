package web

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"menata.app/internal/aiassist"
	"menata.app/internal/data"
)

// countingAIClient answers every call the same way and counts them: the number that must NOT grow once a cap is hit.
type countingAIClient struct{ calls int }

func (c *countingAIClient) Generate(context.Context, string, []aiassist.Turn) (aiassist.Reply, error) {
	c.calls++
	return aiassist.Reply{Message: "ok"}, nil
}

// TestAssistantTurnsAreRefusedBeforeTheModelIsAskedOnceTheUserCapIsHit: the cap is on turns people send, counted from
// the stored conversations (the document reader's pattern), so it survives a restart and a metadata reload. The refused
// message is neither stored nor sent: nothing was spent, and a cap that left half a turn behind would leave a
// conversation the model sees as two user messages in a row.
func TestAssistantTurnsAreRefusedBeforeTheModelIsAskedOnceTheUserCapIsHit(t *testing.T) {
	s := newAssistantRouteSetup(t, "Assistant Cap User", "assistant-cap-user-workspace", "assistant_cap_user@example.com")
	s.cfg.MaxAssistantTurnsPerUserHour = 2
	client := &countingAIClient{}

	first := s.postMessage(t, client, "", "one")
	session := s.sessionFromRedirect(t, first)
	if rec := s.postMessage(t, client, session.ID, "two"); rec.Code != http.StatusSeeOther && rec.Code != http.StatusFound {
		t.Fatalf("the second turn, inside a cap of 2, answered %d", rec.Code)
	}
	rec := s.postMessage(t, client, session.ID, "three")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("the third turn answered %d, want 429; body=%s", rec.Code, firstChars(rec.Body.String()))
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Error("a refusal with no Retry-After tells the person nothing about when to come back")
	}
	if client.calls != 2 {
		t.Errorf("the model was asked %d times, want 2: the refused turn must not reach it", client.calls)
	}
	after, err := s.store.GetAISession(s.wsCtx, s.workspaceID, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, turn := range after.Turns {
		if strings.Contains(turn.Content, "three") {
			t.Error("the refused message was stored in the conversation")
		}
	}
}

// TestAWorkspaceCapStopsEveryoneInThatWorkspaceAndNobodyElse: the cap per Workspace is what keeps one busy Workspace
// from spending what the host pays for; it must bind a person who has sent nothing, and must not see another Workspace's turns.
func TestAWorkspaceCapStopsEveryoneInThatWorkspaceAndNobodyElse(t *testing.T) {
	s := newAssistantRouteSetup(t, "Assistant Cap Workspace", "assistant-cap-ws-workspace", "assistant_cap_ws@example.com")
	s.cfg.MaxAssistantTurnsPerWorkspaceHour = 3
	ctx := context.Background()

	// Three turns from colleagues already in this Workspace.
	for _, who := range []string{"usr_colleague_1", "usr_colleague_2"} {
		sess, err := s.store.CreateAISession(ctx, s.workspaceID, who, aiassist.KindNewApplication)
		if err != nil {
			t.Fatal(err)
		}
		n := 1
		if who == "usr_colleague_1" {
			n = 2
		}
		for i := 0; i < n; i++ {
			if err := s.store.AppendAISessionTurn(ctx, sess.ID, "user", "m"); err != nil {
				t.Fatal(err)
			}
		}
	}
	// A great many in somebody else's Workspace, which must not count.
	other, err := s.store.CreateWorkspace(ctx, "Assistant Cap Other", "assistant-cap-other-workspace")
	if err != nil {
		t.Fatal(err)
	}
	cleanupAuthTest(t, s.pool, other.ID, "assistant_cap_other@example.com")
	osess, err := s.store.CreateAISession(ctx, other.ID, "usr_x", aiassist.KindNewApplication)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 50; i++ {
		_ = s.store.AppendAISessionTurn(ctx, osess.ID, "user", "m")
	}

	client := &countingAIClient{}
	if rec := s.postMessage(t, client, "", "mine"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("a Workspace at its cap answered %d to a person who had sent nothing, want 429", rec.Code)
	}
	if client.calls != 0 {
		t.Errorf("the model was asked %d times for a refused turn", client.calls)
	}
	s.cfg.MaxAssistantTurnsPerWorkspaceHour = 4 // one turn of room: the 50 in the other Workspace are not in this count
	if rec := s.postMessage(t, client, "", "mine"); rec.Code == http.StatusTooManyRequests {
		t.Error("another Workspace's turns were counted against this one")
	}
}

// TestEveryAssistantTurnAsksTheBudgetFirst reads the sources, as the gates beside it do. the model is called from one chain,
// runAssistantTurn -> generateReply -> Generate (a turn may call it twice: one correction round), and every function that calls it must ask overAssistantBudget earlier in its own body;
// a new route that reaches the model without that call fails here, where a behavioural test of the two routes known
// today would not notice it.
func TestEveryAssistantTurnAsksTheBudgetFirst(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var turnCallers, generateCalls int
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || strings.HasSuffix(f, "_templ.go") {
			continue
		}
		file, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			var budgetAt, turnAt token.Pos
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				switch name := calleeName(call); name {
				case "overAssistantBudget":
					if budgetAt == 0 || call.Pos() < budgetAt {
						budgetAt = call.Pos()
					}
				case "runAssistantTurn":
					if turnAt == 0 || call.Pos() < turnAt {
						turnAt = call.Pos()
					}
				case "Generate":
					if fn.Name.Name != "generateReply" {
						t.Errorf("%s: %s calls the model's Generate itself; only generateReply may", f, fn.Name.Name)
					}
					generateCalls++
				case "generateReply":
					if fn.Name.Name != "runAssistantTurn" {
						t.Errorf("%s: %s calls generateReply itself; only runAssistantTurn may (the budget is asked before it)", f, fn.Name.Name)
					}
				}
				return true
			})
			if turnAt != 0 {
				turnCallers++
				if budgetAt == 0 || budgetAt > turnAt {
					t.Errorf("%s: %s reaches the model through runAssistantTurn without asking overAssistantBudget first", f, fn.Name.Name)
				}
			}
		}
	}
	if turnCallers < 2 || generateCalls < 1 {
		t.Errorf("the gate saw %d callers of runAssistantTurn and %d Generate calls, want at least 2 and 1: it no longer reads what it guards", turnCallers, generateCalls)
	}
}

func calleeName(call *ast.CallExpr) string {
	switch f := call.Fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		return f.Sel.Name
	}
	return ""
}

var _ = data.AISessionStatusOpen
