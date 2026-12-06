------------------------------ MODULE Reserve ------------------------------
\* The result folder of ncly transcript run youtube, as Output and cookies of
\* extensions/transcript/spec defines it. README.md maps it to the code.
EXTENDS Naturals, FiniteSets

\* Runs have distinct run IDs, one output parent, and one proposed name.
\* Taken are candidates that a user folder already holds. MaxN bounds name-n.
CONSTANTS Runs, MaxN, Taken

Cands == 1..MaxN

VARIABLES owner, writers, recorded, n, pc
vars == <<owner, writers, recorded, n, pc>>

Init == /\ owner = [c \in Cands |-> IF c \in Taken THEN "user" ELSE "none"]
        /\ writers = [c \in Cands |-> {}]
        /\ recorded = [r \in Runs |-> 0]
        /\ n = [r \in Runs |-> 1]
        /\ pc = [r \in Runs |-> "record"]

\* reserve: Begin durably records the candidate as output_dir.
Record(r) == /\ pc[r] = "record"
             /\ recorded' = [recorded EXCEPT ![r] = n[r]]
             /\ pc' = [pc EXCEPT ![r] = "mkdir"]
             /\ UNCHANGED <<owner, writers, n>>

\* os.Mkdir is exclusive. EEXIST tries the next candidate, up to MaxN.
Mkdir(r) == /\ pc[r] = "mkdir"
            /\ IF owner[n[r]] = "none"
                  THEN /\ owner' = [owner EXCEPT ![n[r]] = r]
                       /\ pc' = [pc EXCEPT ![r] = "acked"]
                       /\ UNCHANGED n
                  ELSE /\ owner' = owner
                       /\ IF n[r] < MaxN
                             THEN n' = [n EXCEPT ![r] = n[r] + 1] /\ pc' = [pc EXCEPT ![r] = "record"]
                             ELSE n' = n /\ pc' = [pc EXCEPT ![r] = "failed"]
            /\ UNCHANGED <<writers, recorded>>

\* After the ack, Python writes the three files into the reserved folder.
Write(r) == /\ pc[r] = "acked"
            /\ writers' = [writers EXCEPT ![n[r]] = writers[n[r]] \cup {r}]
            /\ pc' = [pc EXCEPT ![r] = "done"]
            /\ UNCHANGED <<owner, recorded, n>>

\* SIGKILL at any point. The record keeps the last recorded candidate.
Crash(r) == /\ pc[r] \in {"record", "mkdir", "acked"}
            /\ pc' = [pc EXCEPT ![r] = "dead"]
            /\ UNCHANGED <<owner, writers, recorded, n>>

Next == \E r \in Runs : Record(r) \/ Mkdir(r) \/ Write(r) \/ Crash(r)

Spec == Init /\ [][Next]_vars

TypeOK == /\ owner \in [Cands -> Runs \cup {"user", "none"}]
          /\ writers \in [Cands -> SUBSET Runs]
          /\ recorded \in [Runs -> 0..MaxN]
          /\ n \in [Runs -> Cands]
          /\ pc \in [Runs -> {"record", "mkdir", "acked", "done", "failed", "dead"}]

\* "Two new runs never share a result folder or write into an existing one."
\* (output-and-cookies.md)
NoSharedFolder == \A c \in Cands : \A r \in writers[c] : owner[c] = r

\* "The domain records output_dir before creating or writing that folder."
\* (record-format.md)
RecordedFirst == \A c \in Cands : owner[c] \in Runs => recorded[owner[c]] = c
=============================================================================
