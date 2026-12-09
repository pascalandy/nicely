------------------------------- MODULE Review -------------------------------
\* How the review test of providers/skill decides the verdict of one entry:
\* a check of review.md, or a title of reviewCases or reviewExempt. Moves is
\* the table checkMoves of providers/skill/review_verdict_test.go, row for
\* row: TestCheckMovesAreTheModel fails when the two differ. README.md maps
\* the names. The facts of the entry are chosen at the start, and the rules
\* judge each verdict by those facts.
EXTENDS Naturals

CONSTANT PreFix

Passes == {"inert", "exempt", "proven"}
Fails == {"orphan", "doubled", "unproven", "refused", "missed", "overreports"}
Phases == {"listed", "owed", "vetting", "searching"} \cup Passes \cup Fails

Moves == {
    [from |-> "listed", on |-> "quiet", to |-> "inert"],
    [from |-> "listed", on |-> "stray", to |-> "orphan"],
    [from |-> "listed", on |-> "runs", to |-> "owed"],
    [from |-> "owed", on |-> "exempted", to |-> "exempt"],
    [from |-> "owed", on |-> "cased", to |-> "vetting"],
    [from |-> "owed", on |-> "both", to |-> "doubled"],
    [from |-> "owed", on |-> "unclaimed", to |-> "unproven"],
    [from |-> "vetting", on |-> "rejected", to |-> "refused"],
    [from |-> "vetting", on |-> "vetted", to |-> "searching"],
    [from |-> "searching", on |-> "reported", to |-> "proven"],
    [from |-> "searching", on |-> "lost", to |-> "missed"],
    [from |-> "searching", on |-> "overreported", to |-> "overreports"]
}

\* The review test of 220d9be9 ran each command of a check with a case
\* through bash -c, with no vetting.
PreFixMoves ==
    {m \in Moves : m.from # "vetting" /\ ~(m.from = "owed" /\ m.on = "cased")}
    \cup {[from |-> "owed", on |-> "cased", to |-> "searching"]}

Table == IF PreFix THEN PreFixMoves ELSE Moves

\* The facts of the entry: whether review.md has a check of its title that
\* runs a command, whether it has a case, an exemption, and a reason, whether
\* each command is a read-only search, whether the output holds each planted
\* defect, and whether it holds a look-alike line. ran is whether a search
\* ran. last is the event of the last move, which names the step in a trace.
VARIABLES phase, runsCommand, hasCase, hasExemption, hasReason, searchOnly, found, lookalike, ran, last
vars == <<phase, runsCommand, hasCase, hasExemption, hasReason, searchOnly, found, lookalike, ran, last>>

\* A fact that no event reads stays FALSE, so that each state is one entry.
Init == /\ phase = "listed" /\ ran = FALSE /\ last = "none"
        /\ runsCommand \in BOOLEAN /\ hasCase \in BOOLEAN /\ hasExemption \in BOOLEAN
        /\ hasReason \in IF hasExemption THEN BOOLEAN ELSE {FALSE}
        /\ searchOnly \in IF hasCase THEN BOOLEAN ELSE {FALSE}
        /\ found \in IF hasCase THEN BOOLEAN ELSE {FALSE}
        /\ lookalike \in IF hasCase THEN BOOLEAN ELSE {FALSE}

\* The event that the test finds, from the facts of the entry.
Finds(e) == CASE e = "quiet" -> ~runsCommand /\ ~hasCase /\ ~hasExemption
              [] e = "stray" -> ~runsCommand /\ (hasCase \/ hasExemption)
              [] e = "runs" -> runsCommand
              [] e = "exempted" -> hasExemption /\ hasReason /\ ~hasCase
              [] e = "cased" -> hasCase /\ ~hasExemption
              [] e = "both" -> hasCase /\ hasExemption
              [] e = "unclaimed" -> ~hasCase /\ ~(hasExemption /\ hasReason)
              [] e = "rejected" -> ~searchOnly
              [] e = "vetted" -> searchOnly
              [] e = "reported" -> found /\ ~lookalike
              [] e = "lost" -> ~found /\ ~lookalike
              [] e = "overreported" -> lookalike

\* The test finds e, and nextCheck takes the move of the table. A search runs
\* only on a move out of the phase searching.
Take(e) == \E m \in Table :
    /\ m.from = phase /\ m.on = e /\ Finds(e)
    /\ phase' = m.to /\ last' = e
    /\ ran' = (ran \/ phase = "searching")
    /\ UNCHANGED <<runsCommand, hasCase, hasExemption, hasReason, searchOnly, found, lookalike>>

ReadCheck == Take("quiet") \/ Take("stray") \/ Take("runs")
ReadClaim == Take("exempted") \/ Take("cased") \/ Take("both") \/ Take("unclaimed")
Vet == Take("rejected") \/ Take("vetted")
Search == Take("reported") \/ Take("lost") \/ Take("overreported")
Done == phase \in Passes \cup Fails /\ UNCHANGED vars

Next == ReadCheck \/ ReadClaim \/ Vet \/ Search \/ Done
Spec == Init /\ [][Next]_vars

TypeOK == phase \in Phases /\ ran \in BOOLEAN

\* A search runs only when each command of its check is a read-only search.
NoUnvettedRun == ran => searchOnly
\* An entry passes only with its proof: no command at all, an exemption with
\* its reason and no case, or a case whose searches ran and found each
\* planted defect and no look-alike line.
PassNeedsProof ==
    phase \in Passes =>
        \/ phase = "inert" /\ ~runsCommand /\ ~hasCase /\ ~hasExemption
        \/ phase = "exempt" /\ runsCommand /\ hasExemption /\ hasReason /\ ~hasCase
        \/ phase = "proven" /\ runsCommand /\ hasCase /\ ~hasExemption /\ ran /\ searchOnly /\ found /\ ~lookalike
\* A case or an exemption that names no check that runs a command fails.
NoStrayPasses == (~runsCommand /\ (hasCase \/ hasExemption)) => phase \notin Passes
=============================================================================
