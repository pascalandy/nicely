------------------------------ MODULE Cancel ------------------------------
\* The host's cleanup after Ctrl-C or SIGTERM, as Cancellation in
\* programs-that-ncly-runs defines it. README.md maps it to sdk/runner.
EXTENDS Naturals

\* Fix FALSE is the code at a11788bc, before this fix. Fix TRUE is the current code.
\* FinalPass FALSE leaves out the last pass at 15 s, so BoundAt15 must fail.
CONSTANTS Fix, FinalPass

\* t counts whole seconds since the first signal. ext is the extension that
\* the host started. desc is a descendant in its own session that ignores
\* INT and TERM, such as a worker that an extension left behind.
VARIABLES t, ext, desc, pass13, host
vars == <<t, ext, desc, pass13, host>>

Init == /\ t = 0 /\ ext = "running" /\ desc = "running"
        /\ pass13 = FALSE /\ host = "cleanup"

\* The extension stops on its own at any second of the cleanup.
ExtExits == /\ host = "cleanup" /\ ext = "running"
            /\ ext' = "exited"
            /\ UNCHANGED <<t, desc, pass13, host>>

\* waitCleanup sends SIGKILL to every descendant but the extension at
\* Cleanup - CleanupReserve, 13 s, while the extension runs. stopDescendants
\* sends it after the extension exited, which only the fix does.
Pass13Due == host = "cleanup" /\ t >= 13 /\ ~pass13 /\ (Fix \/ ext = "running")
Pass13 == /\ Pass13Due
          /\ desc' = "killed" /\ pass13' = TRUE
          /\ UNCHANGED <<t, ext, host>>

\* At 15 s, one last pass sends SIGKILL to every process that still runs,
\* unless the cleanup already ended.
Pass15 == IF FinalPass /\ host = "cleanup"
          THEN /\ desc' = "killed"
               /\ ext' = IF ext = "running" THEN "killed" ELSE ext
               /\ host' = "done"
          ELSE UNCHANGED <<ext, desc, host>>

\* stopDescendants returns once no descendant runs and the extension ended.
HostEnds == /\ host = "cleanup" /\ ext # "running" /\ desc = "killed"
            /\ host' = "done"
            /\ UNCHANGED <<t, ext, desc, pass13>>

\* A second passes, whether or not the cleanup ended, up to one second after
\* the deadline. A pass that is due runs first, as its timer fires. So the
\* second that leaves 15 s runs Pass15 first.
Tick == /\ t < 16 /\ ~Pass13Due
        /\ t' = t + 1
        /\ IF t = 15 THEN Pass15 ELSE UNCHANGED <<ext, desc, host>>
        /\ UNCHANGED pass13

Next == ExtExits \/ Pass13 \/ HostEnds \/ Tick

Spec == Init /\ [][Next]_vars

TypeOK == /\ t \in 0..16
          /\ ext \in {"running", "exited", "killed"}
          /\ desc \in {"running", "killed"}
          /\ pass13 \in BOOLEAN
          /\ host \in {"cleanup", "done"}

\* "After 13 seconds, it force-stops descendants, leaving a nominal 2-second
\* reservation for the extension handler." (cancellation.md)
ForceStopAt13 == t > 13 => desc # "running"

\* "The host keeps a 15-second cleanup bound." (cancellation.md)
\* After the deadline, no process of the call runs, whether or not the
\* cleanup ended.
BoundAt15 == t > 15 => ext # "running" /\ desc # "running"
=============================================================================
