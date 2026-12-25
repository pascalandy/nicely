-------------------------------- MODULE Tree --------------------------------
\* The rounds of signals that sdk/runner sends to a program and its
\* descendants when an end of ctx stops it. README.md maps the names.
EXTENDS Naturals, Sequences

\* LeavesFirst is the order since cfeb881a, and Untracked forgets an orphan.
CONSTANTS LeavesFirst, Untracked

\* 1 is the program, 2 its child, and 3 the child of 2.
Program == 1
Processes == 1..3
MaxStarts == 2

VARIABLES live, told, seen, queue, round, starts, lost, noisy
vars == <<live, told, seen, queue, round, starts, lost, noisy>>

\* An orphan leaves the tree, as on macOS. Linux always reaches it. The runner
\* finds what hangs from the root, or from a process that it saw.
Below(a, p) == \A b \in a..p : b \in live
Found == {p \in live : Below(1, p) \/ (~Untracked /\ \E a \in 1..p : a \in seen /\ Below(a, p))}

Ascending(s) == SelectSeq(<<1, 2, 3>>, LAMBDA p : p \in s)
Descending(s) == SelectSeq(<<3, 2, 1>>, LAMBDA p : p \in s)
Order(s) == IF LeavesFirst THEN Descending(s) ELSE Ascending(s)

Init == /\ live = Processes /\ told = {} /\ seen = Processes
        /\ queue = Order(Processes) /\ round = "ask"
        /\ starts = 0 /\ lost = FALSE /\ noisy = FALSE

\* The runner signals the next process of its list. SIGKILL ends it at once.
Send == /\ queue # <<>>
        /\ queue' = Tail(queue)
        /\ LET p == Head(queue) IN
           IF round = "ask"
           THEN /\ told' = told \cup ({p} \cap live)
                /\ UNCHANGED <<live, noisy>>
           ELSE /\ live' = live \ {p}
                /\ noisy' = (noisy \/ (round = "final" /\ p \in live /\ p > 1 /\ (p - 1) \in live))
                /\ UNCHANGED told
        /\ UNCHANGED <<seen, round, starts, lost>>

\* The program handles its signal: it writes its answer and exits.
Answer == /\ Program \in live /\ Program \in told
          /\ live' = live \ {Program}
          /\ UNCHANGED <<told, seen, queue, round, starts, lost, noisy>>

\* A descendant ends on its signal, at any time or never.
End(p) == /\ p > 1 /\ p \in live /\ p \in told
          /\ live' = live \ {p}
          /\ UNCHANGED <<told, seen, queue, round, starts, lost, noisy>>

\* A parent waits for its child. The child ends before the parent has its own
\* signal, so the parent exits too, and the program has no answer.
Notice(p) == /\ round = "ask" /\ p < 3 /\ p \in live /\ p \notin told /\ (p + 1) \notin live
             /\ live' = live \ {p}
             /\ lost' = (lost \/ p = Program)
             /\ UNCHANGED <<told, seen, queue, round, starts, noisy>>

\* A process that still runs starts a new child between two rounds.
Start(p) == /\ queue = <<>> /\ round # "done" /\ starts < MaxStarts
            /\ p < 3 /\ p \in live /\ \A d \in (p + 1)..3 : d \notin live
            /\ live' = live \cup {p + 1} /\ told' = told \ {p + 1} /\ seen' = seen \ {p + 1}
            /\ starts' = starts + 1
            /\ UNCHANGED <<queue, round, lost, noisy>>

\* The reservation passes: SIGKILL to each descendant, never to the program.
Reserve == /\ queue = <<>> /\ round = "ask" /\ Program \in live
           /\ round' = "reserve" /\ seen' = seen \cup Found
           /\ queue' = Order(Found \ {Program})
           /\ UNCHANGED <<live, told, starts, lost, noisy>>

\* Cleanup ends: SIGKILL to what still runs, again until nothing does. Without
\* a reservation, or once the program has exited, no Reserve comes before it.
Final == /\ queue = <<>> /\ round # "done" /\ Found # {}
         /\ round' = "final" /\ seen' = seen \cup Found
         /\ queue' = Order(Found)
         /\ UNCHANGED <<live, told, starts, lost, noisy>>

Return == /\ queue = <<>> /\ round # "done" /\ Found = {}
          /\ round' = "done"
          /\ UNCHANGED <<live, told, seen, queue, starts, lost, noisy>>
Done == round = "done" /\ UNCHANGED vars

Next == Send \/ Answer \/ Reserve \/ Final \/ Return \/ Done
        \/ \E p \in Processes : End(p) \/ Notice(p) \/ Start(p)
Spec == Init /\ [][Next]_vars

TypeOK == /\ live \subseteq Processes /\ told \subseteq Processes /\ seen \subseteq Processes
          /\ queue \in Seq(Processes) /\ round \in {"ask", "reserve", "final", "done"}
          /\ starts \in 0..MaxStarts /\ lost \in BOOLEAN /\ noisy \in BOOLEAN

\* The program never exits for the end of a child before its own signal.
AnswerKept == ~lost
\* The final SIGKILL never ends a child whose parent can still report it.
QuietKill == ~noisy
\* The runner returns only once no process that it saw runs. On macOS, a child
\* that it never saw outlives a parent that exits, as contract.md says.
NoSurvivor == round = "done" => live \cap seen = {}
=============================================================================
