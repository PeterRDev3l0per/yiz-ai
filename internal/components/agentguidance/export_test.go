package agentguidance

// CorrectionBoundsClauses are the rules every rendered Correction bounds bullet
// carries: a blocker is work, correction repeats while it makes progress, and
// only three stops leave the unit partial.
var CorrectionBoundsClauses = []string{
	"**Correction bounds**: a verifier blocker is work, not a stop: batch-fix all reported, then recheck only those and their regressions, never a full sweep.",
	"Repeat while a round closes one or tries a new cause.",
	"From round two, ask for every case of that class; fix them with one rule, test each.",
	"After three failed fixes for one cause (regressions count), rethink from the root.",
	"An unrequested base problem not worsened is separate work.",
	"Stop only for a genuine human decision, explicit limit, or the same blocker back with no new hypothesis: leave the unit `status: partial`, logging attempts and next step; independent authorized work continues.",
	"A worker-local stop ends its cycle, not the unit: you diagnose; fix inline only if small and clear, else a bounded writer with cause and new hypothesis.",
	"Worker, setup, native, and user limits stay separate; changed state earns a fresh check, not a reset.",
}

// RetiredCorrectionCaps are the counted-round texts no orchestrator keeps.
var RetiredCorrectionCaps = []string{
	"a new finding never earns one",
	"loop-until-clean",
	"A second correction runs only when",
}
