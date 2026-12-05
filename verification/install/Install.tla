------------------------------ MODULE Install ------------------------------
\* The install of one extension into the extensions folder, as Extension
\* repository defines it. README.md maps each action to sdk/extensionrepo.
EXTENDS Naturals, Sequences

\* Fix FALSE is the code at a11788bc, before the restore. Fix TRUE restores.
\* FixRestore FALSE is the code at 4a91f609, whose failed restore removed the
\* stage. FixRestore TRUE is the current code.
CONSTANTS Fix, FixRestore

Files == {"toml", "locales", "skill", "exe"}
\* install.go moves the old sidecars aside, then publishes in this order.
AsideOrder == IF Fix THEN <<"toml", "locales", "skill">> ELSE <<"locales", "skill">>
PublishOrder == <<"toml", "locales", "skill", "exe">>

\* inst is what the extensions folder holds. prev is what the stage keeps aside.
\* first is a first install, with nothing installed before. lost holds the
\* kept files that a failed restore could not put back.
VARIABLES first, inst, prev, pc, k, lost
vars == <<first, inst, prev, pc, k, lost>>

Before == IF first THEN "none" ELSE "old"

Init == /\ first \in BOOLEAN
        /\ inst = [f \in Files |-> IF first THEN "none" ELSE "old"]
        /\ prev = [f \in Files |-> "none"]
        /\ pc = "aside" /\ k = 1 /\ lost = {}

\* moveIfPresent: one rename into the stage, or nothing when the file is absent.
\* The fix copies the manifest instead, so it stays in place until its publication.
Aside == /\ pc = "aside" /\ k <= Len(AsideOrder)
         /\ LET f == AsideOrder[k] IN
              /\ prev' = [prev EXCEPT ![f] = inst[f]]
              /\ inst' = IF f = "toml" THEN inst ELSE [inst EXCEPT ![f] = "none"]
         /\ k' = k + 1
         /\ UNCHANGED <<first, pc, lost>>

StartPublish == /\ pc = "aside" /\ k > Len(AsideOrder)
                /\ pc' = "publish" /\ k' = 1
                /\ UNCHANGED <<first, inst, prev, lost>>

\* One rename from the stage over the destination, the executable last.
Publish == /\ pc = "publish"
           /\ inst' = [inst EXCEPT ![PublishOrder[k]] = "new"]
           /\ IF k = Len(PublishOrder) THEN pc' = "ok" ELSE pc' = pc
           /\ k' = k + 1
           /\ UNCHANGED <<first, prev, lost>>

\* A rename fails, such as EBUSY, EIO, or ENOSPC. install returns the error,
\* and the deferred RemoveAll deletes the stage with what it kept aside.
\* Fix first moves each file that the stage kept back into its place. Each of
\* these renames can fail too, and the files in l stay in the stage. With
\* FixRestore, such a file keeps the stage, and the error names it.
Fail == /\ pc \in {"aside", "publish"}
        /\ pc' = "failed"
        /\ \E l \in SUBSET {f \in Files : Fix /\ prev[f] # "none"} :
              /\ lost' = l
              /\ inst' = [f \in Files |-> IF Fix /\ prev[f] # "none" /\ f \notin l THEN prev[f] ELSE inst[f]]
              /\ prev' = [f \in Files |-> IF FixRestore /\ f \in l THEN prev[f] ELSE "none"]
        /\ UNCHANGED <<first, k>>

\* SIGKILL skips the deferred RemoveAll, so the stage stays, hidden by its name.
Crash == /\ pc \in {"aside", "publish"}
         /\ pc' = "crashed"
         /\ UNCHANGED <<first, inst, prev, k, lost>>

Next == Aside \/ StartPublish \/ Publish \/ Fail \/ Crash

Spec == Init /\ [][Next]_vars

TypeOK == /\ first \in BOOLEAN
          /\ inst \in [Files -> {"none", "old", "new"}]
          /\ prev \in [Files -> {"none", "old"}]
          /\ pc \in {"aside", "publish", "ok", "failed", "crashed"}
          /\ k \in 1..(Len(PublishOrder) + 1)
          /\ lost \subseteq Files

\* "A failed sidecar publication keeps the previous executable, or leaves no
\* executable on a first install." (extension-repository.md)
KeepsExe == pc = "failed" => inst["exe"] = Before

\* "A failed install restores the previous install: it puts each file that the
\* stage kept back in its place, before the stage goes." (extension-repository.md)
\* Read as the previous install still working: discovery needs the manifest
\* and the en catalog beside the executable (discovery.md).
KeepsUsable == pc = "failed" /\ ~first /\ lost = {} => \A f \in Files : inst[f] = "old"

\* "If a file cannot go back, the stage stays with that file, and the error
\* gives both failures and the folder of the stage." (extension-repository.md)
Recoverable == pc = "failed" /\ ~first => \A f \in Files : inst[f] = "old" \/ prev[f] = "old"

\* A finished install holds the new build only.
OkIsNew == pc = "ok" => \A f \in Files : inst[f] = "new"
=============================================================================
