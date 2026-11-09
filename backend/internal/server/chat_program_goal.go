package server

import "strings"

// A program still uses the independently checked overall user goal. Read-only
// discovery may defer the check; a newly resolved effect must pass it first.
func (q *request) chatProgramReviewGoal(p, original, current, agent M, effect bool) bool {
	if boolean(agent, "program_function") {
		return true
	}
	understanding := obj(obj(p, "plan"), "understanding")
	if !effect && !boolean(agent, "goal_requires_revision") && !q.chatGoalReviewRequired("interpret", original, understanding, M{"action": "program"}, nil) {
		return true
	}
	key := hash([]any{understanding, current["user_updates"], q.chatModelObjectContext(original["object_context"]), q.chatActiveSkills(agent), str(q.settings(), "ai_instructions"), q.now().Format("2006-01-02")})
	if agent["program_goal_review_key"] == key {
		return true
	}
	context, problem := chatReferencedContext(original["history"], understanding)
	if problem == "" {
		review := q.chatGoalReview(original, current, understanding, context, agent)
		if !boolean(review, "faithful") {
			problem = strings.Join(stringsArray(review["issues"]), "; ")
			if problem == "" {
				problem = "Понимание не соответствует исходному поручению"
			}
		}
	}
	if problem != "" {
		agent["observations"] = append(workflowRecords(agent["observations"]), M{"status": "invalid_understanding", "proposed_understanding": understanding, "error": problem})
		// A rejected interpretation cannot constrain the model's correction.
		delete(agent, "understanding")
		delete(agent, "understanding_updates")
		delete(agent, "goal_reviewed")
		delete(agent, "program_goal_review_key")
		agent["goal_requires_revision"] = true
		q.chatProgramError(p, original, "goal", problem, nil)
		return false
	}
	agent["goal_reviewed"], agent["program_goal_review_key"] = true, key
	delete(agent, "goal_requires_revision")
	return true
}
