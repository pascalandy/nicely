------------------------------ MODULE Distill ------------------------------
EXTENDS Naturals

\* Each negative configuration removes one guard from the production rules.
CONSTANT Omit

\* TestJobMovesMatchModel compares each row to tools/cmd/distill/state.
Moves == {
    [from |-> "new", on |-> "identify", to |-> "missing"],
    [from |-> "missing", on |-> "implement", to |-> "implemented"],
    [from |-> "implemented", on |-> "verify", to |-> "tested"],
    [from |-> "missing", on |-> "block", to |-> "blocked"],
    [from |-> "implemented", on |-> "block", to |-> "blocked"],
    [from |-> "tested", on |-> "block", to |-> "blocked"],
    [from |-> "blocked", on |-> "resume-absent", to |-> "missing"],
    [from |-> "blocked", on |-> "resume-present", to |-> "implemented"],
    [from |-> "tested", on |-> "invalidate", to |-> "implemented"],
    [from |-> "implemented", on |-> "remove", to |-> "missing"],
    [from |-> "missing", on |-> "exclude", to |-> "out-of-scope"],
    [from |-> "out-of-scope", on |-> "restore", to |-> "missing"]
}

\* The other 66 selected jobs have proof. Only this internal job can disappear.
\* stage counts completed prerequisites from intake through verification.
VARIABLES stage, job, dropped, owner, revision, approved, rounds, extension
vars == <<stage, job, dropped, owner, revision, approved, rounds, extension>>

Limit == IF Omit = "budget" THEN 6 ELSE 5
Current == approved = revision \/ (Omit = "approval" /\ approved # 0)
Selected == 1..67
Present == IF dropped THEN 1..66 ELSE Selected
Expected == IF Omit = "selection" THEN Present ELSE Selected
Proven == IF ~dropped /\ job = "tested" /\ (owner = "here" \/ Omit = "owner")
          THEN Selected ELSE 1..66

Phase == IF rounds = Limit /\ ~Current THEN "stopped"
         ELSE IF job = "blocked" THEN "blocked"
         ELSE IF stage < 5 THEN <<"intake", "inventory", "scoped", "implementing", "verifying">>[stage + 1]
         ELSE IF ~(Expected \subseteq Proven) THEN "verifying"
         ELSE IF ~Current THEN "reviewing" ELSE "ready"

Init == /\ stage = 0 /\ job = "new" /\ dropped = FALSE /\ owner = "none"
        /\ revision = 1 /\ approved = 0 /\ rounds = 0 /\ extension = 0

Advance == /\ stage < 5 /\ stage' = stage + 1
           /\ UNCHANGED <<job, dropped, owner, revision, approved, rounds, extension>>

JobStep == \E m \in Moves :
    /\ m.from = job /\ ~dropped
    /\ job' = m.to
    /\ owner' \in IF m.on = "verify" THEN {"here", "other"} ELSE {"none"}
    /\ UNCHANGED <<stage, dropped, revision, approved, rounds, extension>>

Drop == /\ job = "tested" /\ ~dropped /\ dropped' = TRUE /\ owner' = "none"
        /\ UNCHANGED <<stage, job, revision, approved, rounds, extension>>

\* A text edit preserves job evidence but requires a review of revision 2.
Edit == /\ revision = 1 /\ approved = 1 /\ revision' = 2
        /\ UNCHANGED <<stage, job, dropped, owner, approved, rounds, extension>>

Authorize == /\ rounds >= 3 /\ rounds < Limit /\ extension' = rounds + 1
             /\ UNCHANGED <<stage, job, dropped, owner, revision, approved, rounds>>

Review == /\ Phase = "reviewing" /\ rounds < Limit
          /\ (rounds < 3 \/ extension = rounds + 1)
          /\ rounds' = rounds + 1 /\ extension' = 0 /\ approved' \in {0, revision}
          /\ UNCHANGED <<stage, job, dropped, owner, revision>>

Next == Advance \/ JobStep \/ Drop \/ Edit \/ Authorize \/ Review \/ UNCHANGED vars
Spec == Init /\ [][Next]_vars

FrozenSelection == Phase = "ready" => Selected \subseteq Present /\ job = "tested"
OwnEvidence == Phase = "ready" /\ ~dropped => owner = "here"
CurrentApproval == Phase = "ready" => approved = revision
ReviewBudget == rounds <= 5
=============================================================================
