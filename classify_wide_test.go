package main

import "testing"

// Everyday requests from a wide audience (not just developers) must land in a sensible mode and domain.
func TestClassifierWideAudience(t *testing.T) {
	s := &Server{}
	cases := []struct{ text, variant, task string }{
		{"write a cover letter for a marketing job", "normal", "career"},
		{"help me plan a 5 day trip to Japan", "normal", "personal"},
		{"explain photosynthesis to my 10 year old", "normal", "education"},
		{"translate this email into Spanish", "normal", "translation"},
		{"fix the excel formula that sums by month", "normal", "data"},
		{"write a python script to rename files", "code", "refactor"},
		{"my react component re-renders too often", "code", "bugfix"},
		{"summarize this 40 page pdf", "normal", "writing"},
		{"draft a response to an angry customer", "normal", "support"},
		{"write a linkedin post about our launch", "normal", "marketing"},
		{"make a logo concept for a coffee shop", "normal", "design"},
		{"analyze our churn numbers and tell me why", "normal", "analysis"},
		{"what's the best laptop under 1000 dollars", "normal", "personal"},
		{"create a weekly meal plan for a vegetarian", "normal", "personal"},
		{"review this contract clause for risks", "normal", "legal-finance"},
		{"write unit tests for the payment service", "code", "test"},
		{"migrate the database from mysql to postgres", "code", "migration"},
		{"write a sql query for top customers by revenue", "code", "feature"},
		{"help me prepare for a job interview", "normal", "career"},
		{"brainstorm names for my startup", "normal", "design"},
		{"proofread my essay", "normal", "writing"},
		{"set up github actions ci for this repo", "code", "infra"},
		{"generate a monthly budget spreadsheet", "normal", "legal-finance"},
		{"write a birthday message for my mom", "normal", "writing"},
		{"compare aws vs gcp for our workload", "normal", "research"},
		{"refactor the auth module to remove duplication", "code", "refactor"},
		{"create a lesson plan on fractions", "normal", "education"},
		{"write product descriptions for 20 items", "normal", "marketing"},
		{"Résumé verbessern", "normal", "career"},
		{"escribe un correo a mi jefe pidiendo vacaciones", "normal", "writing"},
		{"diagnose why the server returns 500 errors", "code", "bugfix"},
		{"build a landing page in next.js", "code", "feature"},
		{"write a poem about autumn", "normal", "writing"},
		{"extract names and dates from these invoices into a table", "normal", "data"},
		{"plan our q3 roadmap", "normal", "planning"},
		{"write release notes for v2", "code", "docs"},
		{"tune my sourdough recipe", "normal", "personal"},
		{"give me feedback on my pitch deck", "normal", "analysis"},
		{"write a regex to validate emails", "code", "feature"},
		{"answer these customer support tickets", "normal", "support"},
		{"write an email to my landlord about the broken heater", "normal", "writing"},
		{"fix my resume", "normal", "career"},
		{"what should I cook tonight with chicken and rice", "normal", "personal"},
		{"my build fails with a null pointer exception in the user service", "code", "bugfix"},
		{"write a bash script to back up my photos", "code", "feature"},
		{"how do I negotiate my salary", "normal", "career"},
		{"draft terms and conditions for my online shop", "normal", "legal-finance"},
		{"make a study guide for my biology exam", "normal", "education"},
		{"compare iphone and pixel cameras", "normal", "personal"},
		{"add dark mode to the settings page", "code", "feature"},
		{"Traduce este texto al inglés", "normal", "translation"},
		{"Écris un email à mon client", "normal", "writing"},
		{"create a workout plan for beginners", "normal", "personal"},
		{"explain this error: cannot read property of undefined", "code", "bugfix"},
		{"write a haiku", "normal", "writing"},
	}
	miss := 0
	for _, c := range cases {
		v, e := s.doClassify(classifyReq{Text: c.text})
		if e != nil {
			t.Fatal(e)
		}
		m := v.(map[string]any)
		if m["variant"] != c.variant || m["task_type"] != c.task {
			miss++
			t.Errorf("%q -> %v/%v, want %s/%s", c.text, m["variant"], m["task_type"], c.variant, c.task)
		}
	}
	if miss > 0 {
		t.Logf("%d of %d misses", miss, len(cases))
	}
}
