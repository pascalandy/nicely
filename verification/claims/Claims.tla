------------------------------- MODULE Claims -------------------------------
\* How the docs check of tools/cmd/plan reads a count claim, such as "has
\* twelve recipes:", and the list below it, one line at a time. Moves is the
\* table countMoves of tools/cmd/plan/counts.go, row for row:
\* TestCountMovesAreTheModel fails when the two differ. README.md maps the
\* names. The rules compare what the counter reports with Stale, a definition
\* of the list of a count that reads the whole file at once.
EXTENDS Naturals, Sequences, FiniteSets

CONSTANTS MaxLines, Counts, PreFix

Kinds == {"item", "indented", "blank", "intro", "other"}
Lines == {[kind |-> k, want |-> 0] : k \in Kinds \ {"intro"}} \cup {[kind |-> "intro", want |-> n] : n \in Counts}

Moves == {
    [from |-> "prose", on |-> "item", to |-> "prose", act |-> "keep"],
    [from |-> "prose", on |-> "indented", to |-> "prose", act |-> "keep"],
    [from |-> "prose", on |-> "blank", to |-> "prose", act |-> "keep"],
    [from |-> "prose", on |-> "intro", to |-> "seeking", act |-> "restart"],
    [from |-> "prose", on |-> "other", to |-> "prose", act |-> "keep"],
    [from |-> "prose", on |-> "end", to |-> "prose", act |-> "keep"],
    [from |-> "seeking", on |-> "item", to |-> "listing", act |-> "count"],
    [from |-> "seeking", on |-> "indented", to |-> "prose", act |-> "settle"],
    [from |-> "seeking", on |-> "blank", to |-> "seeking", act |-> "keep"],
    [from |-> "seeking", on |-> "intro", to |-> "seeking", act |-> "restart"],
    [from |-> "seeking", on |-> "other", to |-> "prose", act |-> "settle"],
    [from |-> "seeking", on |-> "end", to |-> "prose", act |-> "settle"],
    [from |-> "listing", on |-> "item", to |-> "listing", act |-> "count"],
    [from |-> "listing", on |-> "indented", to |-> "listing", act |-> "keep"],
    [from |-> "listing", on |-> "blank", to |-> "listing", act |-> "keep"],
    [from |-> "listing", on |-> "intro", to |-> "seeking", act |-> "restart"],
    [from |-> "listing", on |-> "other", to |-> "prose", act |-> "settle"],
    [from |-> "listing", on |-> "end", to |-> "prose", act |-> "settle"]
}

\* last is the kind of the last line read, which names the step in a trace.
VARIABLES doc, at, line, want, got, reported, ended, last
vars == <<doc, at, line, want, got, reported, ended, last>>

Init == doc = <<>> /\ at = "prose" /\ line = 0 /\ want = 0 /\ got = 0 /\ reported = {} /\ ended = FALSE /\ last = "none"

\* The counter reads a line of kind k, with count w, at line n. At the parent
\* of 0cbe36f8, PreFix, the docs check read no count claim.
Read(k, w, n) == \E m \in Moves :
    /\ m.from = at /\ m.on = k
    /\ at' = m.to /\ last' = k
    /\ reported' = IF ~PreFix /\ m.act \in {"settle", "restart"} /\ got > 0 /\ got # want
                   THEN reported \cup {line} ELSE reported
    /\ line' = CASE m.act = "restart" -> n [] m.act = "settle" -> 0 [] OTHER -> line
    /\ want' = CASE m.act = "restart" -> w [] m.act = "settle" -> 0 [] OTHER -> want
    /\ got' = CASE m.act = "count" -> got + 1 [] m.act \in {"settle", "restart"} -> 0 [] OTHER -> got

\* The author writes one more line of the file, and the counter reads it.
Write(l) == /\ ~ended /\ Len(doc) < MaxLines
            /\ doc' = Append(doc, l) /\ ended' = FALSE
            /\ Read(l.kind, l.want, Len(doc) + 1)
WriteItem == \E l \in Lines : l.kind = "item" /\ Write(l)
WriteIndented == \E l \in Lines : l.kind = "indented" /\ Write(l)
WriteBlank == \E l \in Lines : l.kind = "blank" /\ Write(l)
WriteIntro == \E l \in Lines : l.kind = "intro" /\ Write(l)
WriteOther == \E l \in Lines : l.kind = "other" /\ Write(l)
\* The file ends, and the counter reads its end.
EndFile == ~ended /\ ended' = TRUE /\ doc' = doc /\ Read("end", 0, 0)
Done == ended /\ UNCHANGED vars

Next == WriteItem \/ WriteIndented \/ WriteBlank \/ WriteIntro \/ WriteOther \/ EndFile \/ Done
Spec == Init /\ [][Next]_vars

\* The list of a count, read over the whole file. After its count and any
\* blank lines, a list starts at an item and continues through items,
\* indented blocks, and blank lines until another line.
Min(S) == CHOOSE x \in S : \A y \in S : x <= y
After(i) == {k \in (i + 1)..Len(doc) : doc[k].kind # "blank"}
StartsList(i) == After(i) # {} /\ doc[Min(After(i))].kind = "item"
Stop(start) == LET s == {j \in start..Len(doc) : doc[j].kind \notin {"item", "indented", "blank"}}
               IN IF s = {} THEN Len(doc) + 1 ELSE Min(s)
Items(i) == IF ~StartsList(i) THEN 0
            ELSE LET start == Min(After(i))
                 IN Cardinality({j \in start..(Stop(start) - 1) : doc[j].kind = "item"})
\* A count is stale when its list holds items, but not as many as it counts.
Stale(i) == doc[i].kind = "intro" /\ Items(i) > 0 /\ Items(i) # doc[i].want

TypeOK == /\ doc \in Seq(Lines) /\ Len(doc) <= MaxLines
          /\ at \in {"prose", "seeking", "listing"}
          /\ got \in Nat /\ want \in {0} \cup Counts /\ line \in Nat
          /\ reported \subseteq 1..MaxLines /\ ended \in BOOLEAN
          /\ (at = "prose" => line = 0 /\ want = 0 /\ got = 0)
          /\ (at = "seeking" => line > 0 /\ got = 0)
          /\ (at = "listing" => line > 0 /\ got > 0)

\* Once the file ends, the check reports each stale count.
NoMissedCount == ended => \A i \in 1..Len(doc) : Stale(i) => i \in reported
\* The check reports only a stale count.
NoFalseCount == ended => \A i \in reported : i \in 1..Len(doc) /\ Stale(i)
=============================================================================
