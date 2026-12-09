------------------------------- MODULE Runner -------------------------------
\* The phases of one run of sdk/runner, from the start of its program to its
\* result. Moves is the table moves of sdk/runner/phases.go, row for row:
\* TestMovesAreTheModel fails when the two differ. README.md maps the names.
EXTENDS Naturals

CONSTANT PreFix

Phases == {"running", "settling", "stopping", "killing", "draining", "reading", "done"}
Events == {"exited", "signalled", "cancelled", "expired", "settled", "cleaned", "killed", "drained"}

Moves == {
    [from |-> "running", on |-> "exited", when |-> "always", to |-> "settling", mark |-> "unmarked"],
    [from |-> "running", on |-> "signalled", when |-> "ordinary", to |-> "stopping", mark |-> "stops"],
    [from |-> "running", on |-> "signalled", when |-> "completion", to |-> "killing", mark |-> "stops"],
    [from |-> "running", on |-> "cancelled", when |-> "ordinary", to |-> "stopping", mark |-> "stops"],
    [from |-> "running", on |-> "cancelled", when |-> "completion", to |-> "killing", mark |-> "stops"],
    [from |-> "running", on |-> "expired", when |-> "always", to |-> "killing", mark |-> "timesOut"],
    [from |-> "settling", on |-> "signalled", when |-> "ordinary", to |-> "stopping", mark |-> "stops"],
    [from |-> "settling", on |-> "signalled", when |-> "completion", to |-> "killing", mark |-> "stops"],
    [from |-> "settling", on |-> "cancelled", when |-> "toLimit", to |-> "reading", mark |-> "unmarked"],
    [from |-> "settling", on |-> "cancelled", when |-> "fromExit", to |-> "draining", mark |-> "unmarked"],
    [from |-> "settling", on |-> "settled", when |-> "toLimit", to |-> "reading", mark |-> "unmarked"],
    [from |-> "settling", on |-> "settled", when |-> "fromExit", to |-> "draining", mark |-> "unmarked"],
    [from |-> "stopping", on |-> "cleaned", when |-> "always", to |-> "draining", mark |-> "unmarked"],
    [from |-> "killing", on |-> "killed", when |-> "always", to |-> "done", mark |-> "unmarked"],
    [from |-> "draining", on |-> "drained", when |-> "always", to |-> "done", mark |-> "unmarked"],
    [from |-> "reading", on |-> "drained", when |-> "always", to |-> "done", mark |-> "unmarked"]
}

\* The settle wait at the parent of e08b3e98 (#188): any end of ctx after the
\* exit stopped the program, also a deadline.
PreFixMoves ==
    {m \in Moves : ~(m.from = "settling" /\ m.on = "cancelled")}
    \cup {[from |-> "settling", on |-> "cancelled", when |-> "ordinary", to |-> "stopping", mark |-> "stops"],
          [from |-> "settling", on |-> "cancelled", when |-> "completion", to |-> "killing", mark |-> "stops"]}

Table == IF PreFix THEN PreFixMoves ELSE Moves

\* last is the event of the last move, which names the step in a trace.
VARIABLES phase, completion, limited, exited, ended, cause, endedAfterExit, signal, timedOut, visited, last
vars == <<phase, completion, limited, exited, ended, cause, endedAfterExit, signal, timedOut, visited, last>>

Holds(g) == CASE g = "always" -> TRUE
              [] g = "ordinary" -> ~completion
              [] g = "completion" -> completion
              [] g = "toLimit" -> completion /\ limited
              [] g = "fromExit" -> ~completion \/ ~limited

\* What the world allows: the program and ctx each end once, and the limit
\* passes only while both still run. Time passes for the other events.
Allowed(e) == CASE e = "exited" -> ~exited
                [] e \in {"signalled", "cancelled"} -> ~ended
                [] e = "expired" -> limited /\ ~exited /\ ~ended
                [] OTHER -> TRUE

Init == /\ phase = "running"
        /\ completion \in BOOLEAN /\ limited \in BOOLEAN
        /\ exited = FALSE /\ ended = FALSE /\ cause = "none" /\ endedAfterExit = FALSE
        /\ signal = "none" /\ timedOut = FALSE /\ visited = {"running"} /\ last = "none"

\* Run waits in phase, e happens, and next takes the one move of the table.
Take(e) == \E m \in Table :
    /\ m.from = phase /\ m.on = e /\ Holds(m.when) /\ Allowed(e)
    /\ phase' = m.to /\ last' = e
    /\ visited' = visited \cup {m.to}
    /\ exited' = (exited \/ e \in {"exited", "cleaned", "killed"})
    /\ ended' = (ended \/ e \in {"signalled", "cancelled"})
    /\ cause' = CASE e = "signalled" -> "signal" [] e = "cancelled" -> "other" [] OTHER -> cause
    /\ endedAfterExit' = (endedAfterExit \/ (e \in {"signalled", "cancelled"} /\ exited))
    /\ signal' = IF m.mark = "stops" THEN IF e = "signalled" THEN "signal" ELSE "SIGTERM" ELSE signal
    /\ timedOut' = (timedOut \/ m.mark = "timesOut")
    /\ UNCHANGED <<completion, limited>>

ProgramExits == Take("exited")
CtrlC == Take("signalled")
OtherEnd == Take("cancelled")
LimitPasses == Take("expired")
SettleEnds == Take("settled")
CleanupEnds == Take("cleaned")
KillEnds == Take("killed")
DrainEnds == Take("drained")
Done == phase = "done" /\ UNCHANGED vars

Next == ProgramExits \/ CtrlC \/ OtherEnd \/ LimitPasses \/ SettleEnds \/ CleanupEnds \/ KillEnds \/ DrainEnds \/ Done
Spec == Init /\ [][Next]_vars

TypeOK == /\ phase \in Phases /\ visited \subseteq Phases
          /\ completion \in BOOLEAN /\ limited \in BOOLEAN /\ exited \in BOOLEAN /\ ended \in BOOLEAN
          /\ cause \in {"none", "signal", "other"} /\ endedAfterExit \in BOOLEAN
          /\ signal \in {"none", "signal", "SIGTERM"} /\ timedOut \in BOOLEAN /\ last \in Events \cup {"none"}

\* A program that still runs at its limit gets SIGKILL at once, no cleanup.
TimeoutKillsAtOnce == timedOut => "stopping" \notin visited
\* A result never reports both a timeout and a signal.
OneOutcome == ~(timedOut /\ signal # "none")
\* An end of ctx that stops a program gives it Cleanup, unless it is a completion list.
StopGetsCleanup == (signal # "none" /\ ~completion) => "stopping" \in visited /\ "killing" \notin visited
\* A completion list that an end of ctx stops gets SIGKILL at once.
CompletionKillsOnStop == (signal # "none" /\ completion) => "killing" \in visited /\ "stopping" \notin visited
\* A deadline or a cancel after the exit keeps the result of the program (#188).
LateEndKeepsResult == (endedAfterExit /\ cause = "other") => signal = "none"
\* A Ctrl-C that reaches ncly within the settle wait stops the program.
LateSignalStops == (endedAfterExit /\ cause = "signal") => signal = "signal"
\* The result names the signal that ended ctx, or SIGTERM for another end.
SignalNamesItsCause == signal # "none" => ((signal = "signal") = (cause = "signal"))
\* Only a completion list with a limit, and no stop, reads its streams until the limit.
ReadToLimitOnlyForCompletion == "reading" \in visited => completion /\ limited /\ signal = "none"
\* The runner reads the streams to their deadline, and returns, only after the exit.
ReadAfterExit == phase \in {"draining", "reading", "done"} => exited
=============================================================================
