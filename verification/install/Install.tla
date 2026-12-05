------------------------------ MODULE Install ------------------------------
\* The install of one extension into the extensions folder, as Extension
\* repository defines it. README.md maps each action to sdk/extensionrepo.
EXTENDS Naturals, Sequences

\* Fix FALSE is the code at a11788bc, before this fix. Fix TRUE is the current code.
CONSTANTS Fix

Files == {"toml", "locales", "skill", "exe"}
\* install.go moves the old sidecars aside, then publishes in this order.
AsideOrder == IF Fix THEN <<"toml", "locales", "skill">> ELSE <<"locales", "skill">>
PublishOrder == <<"toml", "locales", "skill", "exe">>

\* inst is what the extensions folder holds. prev is what the stage keeps aside.
\* first is a first install, with nothing installed before.
VARIABLES first, inst, prev, pc, k
vars == <<first, inst, prev, pc, k>>

Before == IF first THEN "none" ELSE "old"

Init == /\ first \in BOOLEAN
        /\ inst = [f \in Files |-> IF first THEN "none" ELSE "old"]
        /\ prev = [f \in Files |-> "none"]
        /\ pc = "aside" /\ k = 1

\* moveIfPresent: one rename into the stage, or nothing when the file is absent.
\* The fix copies the manifest instead, so it stays in place until its publication.
Aside == /\ pc = "aside" /\ k <= Len(AsideOrder)
         /\ LET f == AsideOrder[k] IN
              /\ prev' = [prev EXCEPT ![f] = inst[f]]
              /\ inst' = IF f = "toml" THEN inst ELSE [inst EXCEPT ![f] = "none"]
         /\ k' = k + 1
         /\ UNCHANGED <<first, pc>>

StartPublish == /\ pc = "aside" /\ k > Len(AsideOrder)
                /\ pc' = "publish" /\ k' = 1
                /\ UNCHANGED <<first, inst, prev>>

\* One rename from the stage over the destination, the executable last.
Publish == /\ pc = "publish"
           /\ inst' = [inst EXCEPT ![PublishOrder[k]] = "new"]
           /\ IF k = Len(PublishOrder) THEN pc' = "ok" ELSE pc' = pc
           /\ k' = k + 1
           /\ UNCHANGED <<first, prev>>

\* A rename fails, such as EBUSY, EIO, or ENOSPC. install returns the error,
\* and the deferred RemoveAll deletes the stage with what it kept aside.
\* The fix first moves each file that the stage kept back into its place.
Fail == /\ pc \in {"aside", "publish"}
        /\ pc' = "failed"
        /\ inst' = IF Fix THEN [f \in Files |-> IF prev[f] # "none" THEN prev[f] ELSE inst[f]]
                          ELSE inst
        /\ prev' = [f \in Files |-> "none"]
        /\ UNCHANGED <<first, k>>

\* SIGKILL skips the deferred RemoveAll, so the stage stays, hidden by its name.
Crash == /\ pc \in {"aside", "publish"}
         /\ pc' = "crashed"
         /\ UNCHANGED <<first, inst, prev, k>>

Next == Aside \/ StartPublish \/ Publish \/ Fail \/ Crash

Spec == Init /\ [][Next]_vars

TypeOK == /\ first \in BOOLEAN
          /\ inst \in [Files -> {"none", "old", "new"}]
          /\ prev \in [Files -> {"none", "old"}]
          /\ pc \in {"aside", "publish", "ok", "failed", "crashed"}
          /\ k \in 1..(Len(PublishOrder) + 1)

\* "A failed sidecar publication keeps the previous executable, or leaves no
\* executable on a first install." (extension-repository.md)
KeepsExe == pc = "failed" => inst["exe"] = Before

\* The same sentence, read as the previous install still working: discovery
\* needs the manifest and the en catalog beside the executable (discovery.md).
KeepsUsable == pc = "failed" /\ ~first => \A f \in Files : inst[f] = "old"

\* A finished install holds the new build only.
OkIsNew == pc = "ok" => \A f \in Files : inst[f] = "new"
=============================================================================
