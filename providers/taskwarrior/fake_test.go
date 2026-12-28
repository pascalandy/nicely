package taskwarrior

// fake answers as task does. Its database holds one JSON task per line, and undo.log counts the changes.
const fake = `#!/bin/sh
if [ "$1" = --version ]; then echo 3.5.0; exit 0; fi
[ "$LC_ALL" = C ] || exit 9
hooks=on; server=; all=" $* "; d="$TASKDATA"; db="$d/taskchampion.sqlite3"
ids=; project=; verb=; mods=; text=; dash=
for a; do
  case "$dash$verb:$a" in
  -*) text="$a";;
  :rc.hooks=0) hooks=off;;
  *:rc.sync.local.server_dir=*) server="${a#*=}";;
  *:rc.*=*) ;;
  *:--) dash=-;;
  ?*:project:*) mods="$mods $a"; project="${a#project:}";;
  :????????-????-????-????-????????????) ids="$ids $a";;
  :*) verb="$a";;
  *) mods="$mods $a";;
  esac
done
[ $hooks = off ] || exit 9
say() { echo "$1" >&2; exit "$2"; }
log() { echo x >> "$d/undo.log"; }
edit() { sed "$1" "$2" > "$2.tmp" && /bin/mv "$2.tmp" "$2" || exit 9; }
set_all() { for i in $ids; do edit "/$i/s/$1/$2/" "$db"; done; log; }
new() { echo "{\"id\":9,\"uuid\":\"99999999-0000-4000-8000-00000000000$(wc -l < "$d/undo.log" 2>/dev/null || echo 0)\",\"description\":\"${text:-new}\",\"project\":\"$project\",\"status\":\"$1\",\"urgency\":1.5}" >> "$db"; log; }
EXTRA
case "$verb" in
export) echo '['; sed '$!s/$/,/' "$db"; echo ']';;
_columns) printf 'description\ndue\nestimate\nid\npriority\nproject\nstatus\ntags\nuuid\n';;
_get) case "$mods" in *data.location*) echo "$d";; *columns*) echo id;; *.filter*) echo '+PENDING limit:page';; *1.due.year*) echo 2030;; *1.due*) echo 2030-01-02;; *) echo;; esac;;
count) echo 2;; ids) echo '1-2 4';; uuids) echo 11111111-0000-4000-8000-000000000001;;
_unique) printf 'Home\nWork\n';;
information) printf 'Name Value\n---- -----\nID 1\n\nDate                Modification\n------------------- ------------\n2026-01-01 10:00:00 Description set.\n                    Status set.\n';;
projects) printf 'Project Tasks\n------- -----\n(none)      1\nHome        2\n  sub       1\n3 projects (4 tasks)\n';;
tags) printf 'Tag  Count\nshop     2\n\n';;
summary) printf 'Project Remaining Avg age Complete 0%%  100%%\n------- --------- ------- -------- ---------\nHome            2      1s      33%% ==\n1 project\n';;
stats) n=0; [ -f "$d/undo.log" ] && n=$(wc -l < "$d/undo.log"); b=5; [ -f "$d/synced" ] && b=0
 printf 'Category  Data\n--------- ----\nPending  1\nWaiting  0\nRecurring  0\nCompleted  1\nDeleted  0\nTotal  2\nAnnotations  0\nUnique tags  1\nProjects  1\nBlocked tasks  0\nBlocking tasks  0\nUndo transactions  %s\nSync backlog transactions  %s\nOldest task  2026-01-01\n' $n $b;;
history.*) printf 'Year Month Day Added Completed Deleted Net\n2026 December 5 3 1 0 2\n     Average 3 1 0 2\n' | if [ $verb = history.daily ]; then cat; else sed 's/ 5 / /'; fi;;
ghistory.*) printf 'Year Month  Number\n2026 May    +++X\n     June   +\n\nLegend: + Added\n';;
burndown.*) printf '  Burndown\n8 |\n  | X\n';;
timesheet) printf 'Wk  Date       Day ID       Action    Project Due Task\nW51 2026-12-25 Fri 3        Started   Work        three\n                   94ac72a0 Completed Work        old\n';;
calendar) printf '  December 2026      January 2027\n';;
calc) echo 42;;
reports) printf 'Report Description\n------ -----------\nlist   Most details\n1 report\n';;
columns) printf 'Columns Type Modifiable Supported\ndue     date Modifiable formatted*\n             julian\nid      numeric Read Only number*\n';;
_udas) echo priority;; udas) printf 'Name     Type   Label    Allowed Default Usage Count\npriority string Priority H,M,L           1\n1 UDA defined\n';;
_show) printf 'weekstart=sunday\nuda.priority.values=H,M,L\n'; cat "$TASKRC";;
_context) sed -n 's/^context\.\(.*\)\.read=.*/\1/p' "$TASKRC";;
colors) case "$mods" in *legend*) printf 'Color Definition\ncolor.due red\n';; *red*) printf '\n  \033[31mtask color red\033[0m\n';; *) printf 'Gray ramp\n';; esac;;
diagnostics) printf ' Broken ref: Scanned 2 tasks for broken references:\n             No broken references found\n';;
add) new pending;; log) new completed;; duplicate) for i in $ids; do new pending; done;;
modify) if [ "$dash" ]; then set_all '"description":"[^"]*' "\"description\":\"$text"; else set_all '"description":"' '"description":"new '; fi;;
append) set_all '\("description":"[^"]*\)' "\\1 $text";; prepend) set_all '"description":"' "\"description\":\"$text ";;
annotate) set_all '"urgency"' "\"annotations\":[{\"description\":\"$text\"}],\"urgency\"";;
denotate|start|stop) set_all '"urgency"' '"start":"x","urgency"';;
done) set_all pending completed;; delete) set_all pending deleted;;
purge) for i in $ids; do edit "/$i.*deleted/d" "$db"; done; log;;
undo) set_all; edit '$d' "$db";;
_ids) new pending;;
import) sed 's/^\[//;s/\]$//;s/}, *{/}\n{/g' ${mods} | sed 's/}$/,"status":"pending"}/' >> "$db"; echo >> "$db"; edit '/^$/d' "$db"; log;;
import-v2) new completed;;
sync) [ -d "$server" ] || [ -z "$server" ] || exit 8; : > "$d/synced";;
config) n="${mods# }"; k="${n%% *}"; v="${n#* }"; edit "/^$k=/d" "$TASKRC"; [ "$n" = "$k" ] || echo "$k=$v" >> "$TASKRC";;
context) set -- $mods; case "$1" in
 define) echo "context.$2.read=$3" >> "$TASKRC";; delete) edit "/^context.$2/d" "$TASKRC";;
 none) edit '/^context=/d' "$TASKRC";; *) edit '/^context=/d' "$TASKRC"; echo "context=$1" >> "$TASKRC";; esac;;
*) exit 7;;
esac
exit 0
`

const (
	one = `{"id":1,"uuid":"11111111-0000-4000-8000-000000000001","description":"milk","status":"pending","urgency":1}` + "\n"
	two = `{"id":2,"uuid":"22222222-0000-4000-8000-000000000002","description":"gone","status":"deleted","urgency":1}` + "\n"
)
