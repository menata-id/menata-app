package web

import (
	"fmt"
	"log"
	"net/http"
	"time"

	"menata.app/internal/config"
	"menata.app/internal/data"
)

// assistantBudgetWindow is the hour the assistant's caps count over.
const assistantBudgetWindow = time.Hour

// overAssistantBudget answers 429 and reports true when the person, or their Workspace, has already sent the assistant
// this hour's share of messages (config.AssistantTurnsPerUserHour / PerWorkspaceHour). Every route that makes the
// assistant take a turn calls it before it stores anything or asks the model, so a refusal leaves no half-turn behind and
// spends nothing (TestEveryAssistantTurnAsksTheBudgetFirst reads the sources for that). The count is read from the stored
// conversations, the document reader's pattern: no in-memory state, so a restart or a metadata reload cannot reset it.
//
// detail, when set, is put after the refusal so a person is still told what they were trying to learn (a failed publish's
// problem); it is never a reason to ask the model anyway.
func overAssistantBudget(w http.ResponseWriter, req *http.Request, store *data.Store, cfg config.Config, workspaceID, detail string) bool {
	ctx := req.Context()
	actor := currentActor(req, store, cfg)
	byActor, byWorkspace, err := store.CountAssistantTurns(ctx, workspaceID, actor.ID, time.Now().Add(-assistantBudgetWindow))
	if err != nil {
		serverError(w, err)
		return true
	}
	userCap, workspaceCap := cfg.AssistantTurnsPerUserHour(), cfg.AssistantTurnsPerWorkspaceHour()
	if byActor < userCap && byWorkspace < workspaceCap {
		return false
	}
	// One line a review can count and attribute: who, where, how far over which cap.
	log.Printf("ASSISTANT-LIMIT ws=%s user=%s turns_user=%d/%d turns_workspace=%d/%d%s", workspaceID, actor.ID, byActor, userCap, byWorkspace, workspaceCap, requestIDField(ctx))
	msg := "the assistant has been asked a lot this hour -- try again in a few minutes, or make the change by hand in the builder"
	if detail != "" {
		msg += "\n\n" + detail
	}
	w.Header().Set("Retry-After", fmt.Sprint(int(assistantBudgetWindow/time.Second/6))) // ten minutes: turns age out of the hour gradually
	http.Error(w, msg, http.StatusTooManyRequests)
	return true
}
