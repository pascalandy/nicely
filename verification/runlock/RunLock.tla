------------------------------ MODULE RunLock ------------------------------
\* The run lock of one run ID, as Record format and Run IDs define it.
\* README.md maps each action to the code of sdk/platform and sdk/record.
EXTENDS Naturals, FiniteSets

\* Execs run the call, such as ncly transcript run --run-id X.
\* DryRuns run it with --dry-run. Views run ncly run view X or ncly run list.
\* FixProbe FALSE is the code at a11788bc. FixProbe TRUE is the current code.
\* FixUnreadable FALSE is the code before its fix. FixUnreadable TRUE is the current code.
CONSTANTS Execs, DryRuns, Views, FixProbe, FixUnreadable

Probes == DryRuns \cup Views
Procs == Execs \cup Probes

VARIABLES exists, readable, ex, sh, pc, answer, sawExec
vars == <<exists, readable, ex, sh, pc, answer, sawExec>>

\* "busy" is TEMPORARY for a call, and active: true for a view.
\* "free" is a probe that found no process. "ran" is an execution that held the run.
Answers == {"none", "busy", "free", "ran", "TEMPORARY", "RUNTIME", "RESUME_UNSAFE"}
LockRefusals == {"RUNTIME", "RESUME_UNSAFE"}

\* flock(2): LOCK_EX needs no holder, LOCK_SH needs no exclusive holder.
FreeEx == ex = {} /\ sh = {}
FreeSh == ex = {}

\* A lock file that exists may have lost its read and write rights, such as mode 000.
Init == /\ exists \in BOOLEAN
        /\ readable \in IF exists THEN BOOLEAN ELSE {TRUE}
        /\ ex = {} /\ sh = {}
        /\ pc = [p \in Procs |-> "start"]
        /\ answer = [p \in Procs |-> "none"]
        /\ sawExec = [p \in Probes |-> FALSE]

Finish(p, a) == pc' = [pc EXCEPT ![p] = "done"] /\ answer' = [answer EXCEPT ![p] = a]

\* platform.Lock opens the file with O_RDWR|O_CREATE. A file of mode 000
\* refuses the open, and execution answers RUNTIME with record_failed.
ExecOpen(e) == /\ pc[e] = "start"
               /\ IF exists /\ ~readable
                     THEN /\ Finish(e, "RUNTIME")
                          /\ UNCHANGED <<exists, readable, ex, sh, sawExec>>
                     ELSE /\ exists' = TRUE
                          /\ pc' = [pc EXCEPT ![e] = "wait"]
                          /\ UNCHANGED <<readable, ex, sh, answer, sawExec>>

ExecAcquire(e) == /\ pc[e] = "wait" /\ FreeEx
                  /\ ex' = ex \cup {e}
                  /\ pc' = [pc EXCEPT ![e] = "hold"]
                  /\ UNCHANGED <<exists, readable, sh, answer, sawExec>>

\* A probe holds the lock for microseconds, far below the wait of 250 ms.
\* So an execution gives up only while another execution holds the run.
ExecGiveUp(e) == /\ pc[e] = "wait" /\ ex \cap (Execs \ {e}) # {}
                 /\ Finish(e, "TEMPORARY")
                 /\ UNCHANGED <<exists, readable, ex, sh, sawExec>>

\* A normal end or a crash: the operating system releases the lock either way.
ExecEnd(e) == /\ pc[e] = "hold"
              /\ ex' = ex \ {e}
              /\ Finish(e, "ran")
              /\ UNCHANGED <<exists, readable, sh, sawExec>>

\* platform.Held opens the file read-only and never creates it.
\* A missing file is a free lock. An unreadable file is an error.
ProbeOpen(p) ==
    /\ pc[p] = "start"
    /\ CASE ~exists ->
              /\ Finish(p, "free")
              /\ UNCHANGED <<exists, readable, ex, sh, sawExec>>
         [] ~readable ->
              /\ Finish(p, IF FixUnreadable /\ p \in DryRuns THEN "RUNTIME" ELSE "RESUME_UNSAFE")
              /\ UNCHANGED <<exists, readable, ex, sh, sawExec>>
         [] OTHER ->
              /\ pc' = [pc EXCEPT ![p] = "wait"]
              /\ UNCHANGED <<exists, readable, ex, sh, answer, sawExec>>

\* Without FixProbe, a probe tries LOCK_EX|LOCK_NB. With it, LOCK_SH|LOCK_NB.
\* sawExec records whether an execution held the run when the try failed.
ProbeTry(p) ==
    /\ pc[p] = "wait"
    /\ IF (IF FixProbe THEN FreeSh ELSE FreeEx)
          THEN /\ IF FixProbe THEN sh' = sh \cup {p} /\ ex' = ex
                         ELSE ex' = ex \cup {p} /\ sh' = sh
               /\ pc' = [pc EXCEPT ![p] = "hold"]
               /\ UNCHANGED <<exists, readable, answer, sawExec>>
          ELSE /\ sawExec' = [sawExec EXCEPT ![p] = ex \cap Execs # {}]
               /\ Finish(p, "busy")
               /\ UNCHANGED <<exists, readable, ex, sh>>

ProbeRelease(p) == /\ pc[p] = "hold"
                   /\ ex' = ex \ {p} /\ sh' = sh \ {p}
                   /\ Finish(p, "free")
                   /\ UNCHANGED <<exists, readable, sawExec>>

Next == \/ \E e \in Execs : ExecOpen(e) \/ ExecAcquire(e) \/ ExecGiveUp(e) \/ ExecEnd(e)
        \/ \E p \in Probes : ProbeOpen(p) \/ ProbeTry(p) \/ ProbeRelease(p)

Spec == Init /\ [][Next]_vars

TypeOK == /\ exists \in BOOLEAN /\ readable \in BOOLEAN
          /\ ex \subseteq Procs /\ sh \subseteq Probes
          /\ pc \in [Procs -> {"start", "wait", "hold", "done"}]
          /\ answer \in [Procs -> Answers]
          /\ sawExec \in [Probes -> BOOLEAN]

\* "The execution process takes the run lock before it reads the record,
\* and holds it until it exits." (record-format.md): one execution at a time.
ExecMutex == Cardinality({e \in Execs : pc[e] = "hold"}) <= 1

\* "the execution lock establishes whether a process owns the run now"
\* (vision.md). A dry run "answers what execution would answer: TEMPORARY
\* while another process holds the run" (agent spec.md). So busy means that
\* an execution held the run.
BusyMeansExecution == \A p \in Probes : answer[p] = "busy" => sawExec[p]

\* "A repeated call that execution would refuse fails its dry run with the
\* same error." (dry-run-answer.md)
SameRefusal == \A d \in DryRuns, e \in Execs :
                   answer[d] \in LockRefusals /\ answer[e] \in LockRefusals
                       => answer[d] = answer[e]
=============================================================================
