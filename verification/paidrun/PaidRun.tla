------------------------------ MODULE PaidRun ------------------------------
\* The paid step of ncly agent run under one run ID, as Records and replay
\* and Stops and failures of extensions/agent/spec.md define it.
\* README.md maps each action to the code of extensions/agent and sdk/record.
EXTENDS Naturals, FiniteSets

\* Calls are processes that make the same call with the same --run-id.
\* WriteFaults lets a durable write fail before or after its rename.
\* Fix FALSE is the code at a11788bc. Fix TRUE is the current code.
CONSTANTS Calls, WriteFaults, Fix

Nobody == "nobody"
Live == {"start", "new", "again", "created", "intent", "running", "exited", "publish"}

VARIABLES run, step, art, holder, pc, out, sig, codex, intent, faulted, launches
vars == <<run, step, art, holder, pc, out, sig, codex, intent, faulted, launches>>

\* run and step are the record on disk. art is a verified answer.txt that the record lists.
RunStates == {"none", "running", "completed", "failed", "interrupted", "unknown"}
StepStates == {"none", "pending", "unknown", "completed", "failed"}
Outs == {"none", "success", "TEMPORARY", "RESUME_UNSAFE", "RUNTIME", "stopped"}

Init == /\ run = "none" /\ step = "none" /\ art = FALSE
        /\ holder = Nobody
        /\ pc = [c \in Calls |-> "start"]
        /\ out = [c \in Calls |-> "none"]
        /\ sig = [c \in Calls |-> FALSE]
        /\ codex = [c \in Calls |-> "idle"]
        /\ intent = [c \in Calls |-> FALSE]
        /\ faulted = [c \in Calls |-> FALSE]
        /\ launches = 0

Release(c) == holder' = IF holder = c THEN Nobody ELSE holder
Done(c, o) == /\ pc' = [pc EXCEPT ![c] = "done"] /\ out' = [out EXCEPT ![c] = o] /\ Release(c)

\* A durable write: "ok", "before" (the rename never happened), or "after"
\* (the rename happened, then the flush of the folder failed).
Results == IF WriteFaults THEN {"ok", "before", "after"} ELSE {"ok"}
Fault(c, r) == faulted' = [faulted EXCEPT ![c] = faulted[c] \/ r # "ok"]

\* A signal reaches the process: Ctrl-C or SIGTERM ends its context.
Signal(c) == /\ pc[c] \in Live /\ ~sig[c]
             /\ sig' = [sig EXCEPT ![c] = TRUE]
             /\ UNCHANGED <<run, step, art, holder, pc, out, codex, intent, faulted, launches>>

\* SIGKILL or a power cut. The OS releases the lock. Codex keeps running.
Crash(c) == /\ pc[c] \in Live
            /\ pc' = [pc EXCEPT ![c] = "dead"] /\ Release(c)
            /\ UNCHANGED <<run, step, art, out, sig, codex, intent, faulted, launches>>

\* execute.go: Store.Open takes the run lock, then reads the record under it.
\* Another execution holds the run past 250 ms: TEMPORARY, exit 75.
Open(c) ==
    /\ pc[c] = "start"
    /\ CASE sig[c] -> Done(c, "stopped") /\ UNCHANGED <<run, step, art, sig, codex, intent, faulted, launches>>
         [] holder # Nobody -> Done(c, "TEMPORARY") /\ UNCHANGED <<run, step, art, sig, codex, intent, faulted, launches>>
         [] OTHER ->
            /\ holder' = c
            /\ CASE run = "none" ->
                      pc' = [pc EXCEPT ![c] = "new"] /\ out' = out
                 [] run = "completed" /\ step = "completed" /\ art ->
                      pc' = [pc EXCEPT ![c] = "done"] /\ out' = [out EXCEPT ![c] = "success"]
                 [] step = "pending" ->
                      pc' = [pc EXCEPT ![c] = "again"] /\ out' = out
                 [] OTHER ->
                      pc' = [pc EXCEPT ![c] = "done"] /\ out' = [out EXCEPT ![c] = "RESUME_UNSAFE"]
            /\ UNCHANGED <<run, step, art, sig, codex, intent, faulted, launches>>

\* A completed replay ends here: Close releases the lock once execute returns.
ReleaseAfterReplay(c) == /\ pc[c] = "done" /\ holder = c /\ holder' = Nobody
                         /\ UNCHANGED <<run, step, art, pc, out, sig, codex, intent, faulted, launches>>

\* execute.go: pick checks Codex, then a stop answers before any record.
\* run.Create writes running and a pending step, or run.Again writes running.
Write1(c) ==
    /\ pc[c] \in {"new", "again"}
    /\ IF sig[c]
          THEN Done(c, "stopped") /\ UNCHANGED <<run, step, art, sig, codex, intent, faulted, launches>>
          ELSE \E r \in Results :
                 /\ Fault(c, r)
                 /\ IF r = "before" THEN UNCHANGED <<run, step>>
                                    ELSE run' = "running" /\ step' = "pending"
                 /\ IF r = "ok" THEN pc' = [pc EXCEPT ![c] = "created"] /\ UNCHANGED <<out, holder>>
                                ELSE Done(c, "RUNTIME")
                 /\ UNCHANGED <<art, sig, codex, intent, launches>>

\* run.Begin persists the intent: the step turns unknown. A failed Begin answers
\* RUNTIME through unsaved(), with no End.
Begin(c) ==
    /\ pc[c] = "created"
    /\ \E r \in Results :
         /\ Fault(c, r)
         /\ IF r = "before" THEN step' = step ELSE step' = "unknown"
         /\ IF r = "ok"
               THEN /\ pc' = [pc EXCEPT ![c] = "intent"] /\ intent' = [intent EXCEPT ![c] = TRUE]
                    /\ UNCHANGED <<out, holder>>
               ELSE Done(c, "RUNTIME") /\ intent' = intent
         /\ UNCHANGED <<run, art, sig, codex, launches>>

\* launch: a stop before the start or a start that fails ran no task, so the
\* step turns failed, and the run interrupted after a signal, or failed.
StartFails(c) ==
    /\ pc[c] = "intent"
    /\ \E r \in Results :
         /\ Fault(c, r)
         /\ IF r = "before" THEN UNCHANGED <<run, step>>
                            ELSE step' = "failed" /\ run' = IF sig[c] THEN "interrupted" ELSE "failed"
         /\ Done(c, IF sig[c] THEN "stopped" ELSE "RUNTIME")
         /\ UNCHANGED <<art, sig, codex, intent, launches>>

Start(c) == /\ pc[c] = "intent" /\ ~sig[c]
            /\ codex' = [codex EXCEPT ![c] = "running"] /\ launches' = launches + 1
            /\ pc' = [pc EXCEPT ![c] = "running"]
            /\ UNCHANGED <<run, step, art, holder, out, sig, intent, faulted>>

\* Codex exits 0 with a non-blank answer, or ends without one. A signal while
\* it runs reaches it too, and it may still finish its answer.
CodexExits(c) == /\ pc[c] = "running"
                 /\ \E a \in {"answered", "nothing"} : codex' = [codex EXCEPT ![c] = a]
                 /\ pc' = [pc EXCEPT ![c] = "exited"]
                 /\ UNCHANGED <<run, step, art, holder, out, sig, intent, faulted, launches>>

\* runner.Run sets Result.Signal for a signal before the exit, or within the
\* 25 ms of signalSettle after it. A Signal step in "exited" is that window.
\* Without Fix, launch tests result.Signal before result.Exit and the answer file.
Verdict(c) ==
    /\ pc[c] = "exited"
    /\ IF codex[c] = "answered" /\ (Fix \/ ~sig[c])
          THEN pc' = [pc EXCEPT ![c] = "publish"]
               /\ UNCHANGED <<run, step, art, holder, out, faulted>>
          ELSE \E r \in Results :
                 /\ Fault(c, r)
                 /\ IF r = "before" THEN UNCHANGED <<run, step>>
                                    ELSE run' = "unknown" /\ step' = "unknown"
                 /\ Done(c, IF sig[c] THEN "stopped" ELSE "RUNTIME")
                 /\ art' = art
    /\ UNCHANGED <<sig, codex, intent, launches>>

\* run.Publish writes answer.txt, then run.Complete writes the completion.
\* A failure of either ends the step unknown. A signal after the completion
\* still answers INTERRUPTED or TERMINATED, with the keys of the saved answer.
\* After a fault, End(unknown) writes again and may fail too. So the record
\* keeps the intent, or holds unknown, or keeps a completion that landed.
AfterFault == {<<"running", "unknown", FALSE>>, <<"unknown", "unknown", FALSE>>,
               <<"unknown", "unknown", TRUE>>, <<"completed", "completed", TRUE>>}
Publish(c) ==
    /\ pc[c] = "publish"
    /\ \E r \in Results :
         /\ Fault(c, r)
         /\ IF r = "ok"
               THEN /\ run' = "completed" /\ step' = "completed" /\ art' = TRUE
                    /\ Done(c, IF sig[c] THEN "stopped" ELSE "success")
               ELSE /\ \E d \in AfterFault : run' = d[1] /\ step' = d[2] /\ art' = d[3]
                    /\ Done(c, "RUNTIME")
         /\ UNCHANGED <<sig, codex, intent, launches>>

Next == \E c \in Calls :
          \/ Signal(c) \/ Crash(c) \/ Open(c) \/ ReleaseAfterReplay(c)
          \/ Write1(c) \/ Begin(c) \/ StartFails(c) \/ Start(c)
          \/ CodexExits(c) \/ Verdict(c) \/ Publish(c)

Spec == Init /\ [][Next]_vars

TypeOK == /\ run \in RunStates /\ step \in StepStates /\ art \in BOOLEAN
          /\ holder \in Calls \cup {Nobody}
          /\ pc \in [Calls -> Live \cup {"done", "dead"}]
          /\ out \in [Calls -> Outs] /\ sig \in [Calls -> BOOLEAN]
          /\ codex \in [Calls -> {"idle", "running", "answered", "nothing"}]
          /\ intent \in [Calls -> BOOLEAN] /\ faulted \in [Calls -> BOOLEAN]
          /\ launches \in 0..Cardinality(Calls)

\* "A repeated call with the same ID therefore never repeats an effect that
\* the record does not prove safe" (run-ids.md). At most one paid launch.
OneLaunch == launches <= 1

\* "Publish the answer and completed record before printing success."
\* (agent spec.md)
SuccessFromRecord == \A c \in Calls : out[c] = "success" => run = "completed" /\ step = "completed" /\ art

\* "exit 75 requires every step whose intent this invocation persisted to
\* declare the none or repeatable effect" (retry-safety.md). This step is paid.
NoRetryAfterIntent == \A c \in Calls : out[c] = "TEMPORARY" => ~intent[c]

\* "Once launch is possible, the step stays unknown until a verified answer
\* is saved." (agent spec.md)
UnknownUntilVerified == launches > 0 => step \in {"unknown", "completed"}

\* "Once Codex exited with its answer, the work is finished, and the record
\* keeps finished work ... the call still saves the verified answer and the
\* completion." (agent spec.md, Stops and failures)
FinishedWorkKept == \A c \in Calls :
    pc[c] = "done" /\ codex[c] = "answered" /\ ~faulted[c] => step = "completed" /\ art
=============================================================================
