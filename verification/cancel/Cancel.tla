------------------------------ MODULE Cancel ------------------------------
\* The host's cleanup after Ctrl-C or SIGTERM, as Cancellation in
\* programs-that-ncly-runs defines it. README.md maps it to sdk/runner.
EXTENDS Naturals

\* Fix FALSE is the code at a11788bc, before this fix. Fix TRUE is the current code.
CONSTANTS Fix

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

\* At 15 s, one last pass sends SIGKILL to every process that still runs.
Pass15 == /\ host = "cleanup" /\ t = 15
          /\ desc' = "killed"
          /\ ext' = IF ext = "running" THEN "killed" ELSE ext
          /\ host' = "done"
          /\ UNCHANGED <<t, pass13>>

\* stopDescendants returns once no descendant runs and the extension ended.
HostEnds == /\ host = "cleanup" /\ ext # "running" /\ desc = "killed"
            /\ host' = "done"
            /\ UNCHANGED <<t, ext, desc, pass13>>

\* A second passes. A pass that is due runs first, as its timer fires.
Tick == /\ host = "cleanup" /\ t < 15 /\ ~Pass13Due
        /\ t' = t + 1
        /\ UNCHANGED <<ext, desc, pass13, host>>

Next == ExtExits \/ Pass13 \/ Pass15 \/ HostEnds \/ Tick

Spec == Init /\ [][Next]_vars

TypeOK == /\ t \in 0..15
          /\ ext \in {"running", "exited", "killed"}
          /\ desc \in {"running", "killed"}
          /\ pass13 \in BOOLEAN
          /\ host \in {"cleanup", "done"}

\* "After 13 seconds, it force-stops descendants, leaving a nominal 2-second
\* reservation for the extension handler." (cancellation.md)
ForceStopAt13 == t > 13 => desc # "running"

\* "The host keeps a 15-second cleanup bound." (cancellation.md)
BoundAt15 == t = 15 /\ host = "done" => ext # "running" /\ desc # "running"
=============================================================================
