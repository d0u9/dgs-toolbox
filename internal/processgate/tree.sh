# Paths and checksums arrive only on stdin. Never evaluate remote content.
umask 077
set -f
IFS= read -r name || exit 40
IFS= read -r marker || exit 40
IFS= read -r action || exit 40
root=$name
# Managed paths use one line each, including spaces and literal glob characters.
IFS='
'


inspect() {
    [ ! -L "$name" ] || exit 45
    state=missing
    if [ -e "$name" ]; then
        state=exists
        if [ -n "$marker" ]; then
            [ -d "$name" ] || exit 43
            [ ! -L "$name/$marker" ] || exit 45
            if [ -e "$name/$marker" ]; then
                [ -f "$name/$marker" ] || exit 43
                state=marked
            fi
        else
            [ -f "$name" ] || exit 43
        fi
    fi
}
if [ "$action" = probe ]; then
    IFS= read -r ownership || exit 40
    while IFS= read -r name; do
        prepare probe
        inspect
        printf '%s\n' "$state"
        if [ "$state" = marked ]; then cat "$name/$marker" || exit 40; fi
        printf '\000'
        if [ -n "$ownership" ]; then
            [ ! -L "$name/$ownership" ] || exit 45
            if [ -e "$name/$ownership" ]; then
                [ "$state" = marked ] && [ -f "$name/$ownership" ] || exit 43
                printf 'marked\n'
                cat "$name/$ownership" || exit 40
            else
                printf 'missing\n'
            fi
            printf '\000'
        fi
    done
    exit 0
fi
prepare "$action"
IFS= read -r token || exit 40
case "$token" in .dgs-*) ;; *) exit 40 ;; esac
case "${token#.dgs-}" in ""|*[!a-zA-Z0-9]*) exit 40 ;; esac
work=${parent%/}/$token
if [ "$action" = stage ]; then
    [ ! -L "$name" ] || exit 45
    if [ ! -e "$name" ]; then printf 'missing\n'; fi
    mkdir -m 700 "$work" || exit 40
    printf 'published\n'
    exit 0
fi
[ -d "$work" ] && [ ! -L "$work" ] || exit 45
staged=$work/new
locked=false
created=
pending=
cleanup() {
    status=$?
    trap - EXIT
    trap '' HUP INT TERM
    failed=false
    for entry in $pending; do
        if [ -f "$backup/saved/$entry" ] && [ ! -e "$new/$entry" ] && [ -e "$name/$entry" ]; then
            mv "$name/$entry" "$new/$entry" || failed=true
        fi
        if [ -e "$old/$entry" ]; then
            [ ! -e "$name/$entry" ] && mv "$old/$entry" "$name/$entry" || failed=true
        fi
    done
    for directory in $created; do
        rmdir "$directory" || failed=true
    done
    if $failed; then
        printf 'Recover from %s before removing %s\n' "$work" "$lock" >&2
        exit 47
    fi
    if $locked; then rmdir "$lock" || exit 48; fi
    rm -rf "$work" || exit 48
    exit "$status"
}
trap cleanup EXIT
trap 'exit 40' HUP INT TERM
if [ "$action" = abort ]; then
    printf 'published\n'
    exit 0
fi
[ "$action" = publish ] || exit 40
[ -d "$staged" ] && [ ! -L "$staged" ] || exit 45

publish_one_file() {
    IFS= read -r mode || exit 40
    IFS= read -r digest || exit 40
    tmp=$new
    if [ -z "$relative" ]; then tmp=$staged/${name##*/}; fi
    [ -f "$tmp" ] && [ ! -L "$tmp" ] || exit 43
    checksum "$tmp"
    [ "$sum" = "$digest" ] || exit 42
    check_mode "$tmp" "$mode"
    publish_file
}

# The name is already validated by the sender. Never walk a live symlink.
entry_parents() {
    base=$name
    remaining=$entry
    while [ "${remaining#*/}" != "$remaining" ]; do
        base=$base/${remaining%%/*}
        remaining=${remaining#*/}
        [ ! -L "$base" ] || exit 45
        if [ ! -e "$base" ]; then
            [ -e "$new/$entry" ] || return 0
            mkdir -m 700 "$base" || exit 40
            created="$base
$created"
        fi
        [ -d "$base" ] || exit 43
    done
}

check_ownership() {
    [ -n "$ownership" ] || return 0
    [ ! -L "$name/$ownership" ] || exit 45
    if [ -e "$name/$ownership" ]; then
        [ -f "$name/$ownership" ] || exit 43
        cp "$name/$ownership" "$backup/list" || exit 40
        checksum "$backup/list"
        [ "$sum" = "$previous" ] || exit 46
    else
        [ "$previous" = missing ] || exit 46
    fi
}

publish_one_tree() {
[ -d "$new" ] && [ ! -L "$new" ] || exit 45
backup=$work/backup-$index
old=$backup/old
lock=$name.dgs-lock
IFS= read -r expected || exit 40
IFS= read -r ownership || exit 40
IFS= read -r previous || exit 40
managed=
while :; do
    IFS= read -r entry || exit 40
    [ -n "$entry" ] || break
    managed="$managed
$entry"
done
while :; do
    IFS= read -r digest || exit 42
    [ "$digest" != end ] || break
    IFS= read -r mode || exit 42
    IFS= read -r item || exit 42
    file=$new/$item
    [ ! -L "$file" ] || exit 45
    if [ "$digest" = dir ]; then
        [ -d "$file" ] || exit 43
    else
        [ -f "$file" ] || exit 43
        checksum "$file"
        [ "$sum" = "$digest" ] || exit 42
    fi
    check_mode "$file" "$mode"
done
mkdir "$backup" "$old" "$backup/saved" || exit 40
mkdir "$lock" || exit 46
locked=true
inspect
if [ "$state" = marked ]; then
    checksum "$name/$marker"
    state=$sum
fi
[ "$state" = "$expected" ] || exit 46
check_ownership
if [ "$state" = missing ]; then
    mv "$new" "$name" || exit 40
else
    # Only replace owned entries. Keep everything else in place.
    for entry in $managed; do
        # Without an identity, nothing here was published by this tool.
        if [ "$state" = exists ] && [ -e "$name/$entry" ]; then exit 41; fi
        entry_parents
        [ ! -L "$name/$entry" ] || exit 45
        if [ -n "$ownership" ] && [ -e "$name/$entry" ]; then
            [ -f "$name/$entry" ] || exit 43
            if [ "$entry" != "$marker" ] && [ "$entry" != "$ownership" ]; then
                [ -f "$backup/list" ] && grep -Fqx -e "$entry" "$backup/list" || exit 41
            fi
        fi
        case "$entry" in
            */*) mkdir -p "$old/${entry%/*}" "$backup/saved/${entry%/*}" || exit 40 ;;
        esac
        pending="$entry
$pending"
        if [ -e "$name/$entry" ]; then
            mv "$name/$entry" "$old/$entry" || exit 40
        fi
        : > "$backup/saved/$entry" || exit 40
        if [ -e "$new/$entry" ]; then
            mv "$new/$entry" "$name/$entry" || exit 40
        fi
    done
    pending=
    created=
fi
rmdir "$lock" || exit 48
locked=false
}

if [ -z "$marker" ]; then IFS= read -r force || exit 40; fi
index=0
while :; do
    IFS= read -r record || exit 40
    [ "$record" != done ] || break
    [ "$record" = entry ] || exit 40
    IFS= read -r relative || exit 40
    name=$root
    new=$staged
    if [ -n "$relative" ]; then
        name=$root/$relative
        new=$staged/$relative
    fi
    prepare publish
    index=$((index+1))
    if [ -z "$marker" ]; then publish_one_file; else publish_one_tree; fi
done
printf 'published\n'
