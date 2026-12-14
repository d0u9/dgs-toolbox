# Executed by /bin/sh under the SSH login account.
umask 077
set -f
IFS= read -r name || exit 40
IFS= read -r mode || exit 40
IFS= read -r force || exit 40
IFS= read -r digest || exit 40
case "$name" in
    "~/"*) cd "$HOME" || exit 40; name=./${name#??} ;;
    /*) ;;
    *) name=./$name ;;
esac

# Check each existing component before creating the next one.
parent=${name%/*}
[ -n "$parent" ] || parent=/
rest=$parent
dir=.
case "$rest" in /*) dir=/; rest=${rest#/} ;; esac
while [ -n "$rest" ]; do
    part=${rest%%/*}
    case "$rest" in */*) rest=${rest#*/} ;; *) rest= ;; esac
    [ "$part" != . ] || continue
    dir=${dir%/}/$part
    [ ! -L "$dir" ] || exit 45
    if [ ! -d "$dir" ]; then
        mkdir -m 700 "$dir" || exit 40
    fi
done

check_target() {
    [ ! -L "$name" ] || exit 45
    if [ -e "$name" ]; then
        [ -f "$name" ] || exit 43
        [ "$force" = true ] || exit 41
    fi
}
check_target
tmp=$(mktemp "${parent%/}/.dgs-XXXXXXXXXX") || exit 40
trap 'rm -f "$tmp"' EXIT
trap 'exit 40' HUP INT TERM
cat > "$tmp" || exit 40
if command -v sha256sum >/dev/null 2>&1; then
    sum=$(sha256sum < "$tmp") || exit 42
elif command -v shasum >/dev/null 2>&1; then
    sum=$(shasum -a 256 < "$tmp") || exit 42
elif command -v sha256 >/dev/null 2>&1; then
    sum=$(sha256 -q < "$tmp") || exit 42
else
    exit 42
fi
[ "${sum%% *}" = "$digest" ] || exit 42
chmod "$mode" "$tmp" || exit 40
actual=$(stat -c %a "$tmp" 2>/dev/null || stat -f %Lp "$tmp") || exit 40
[ "$((0$actual))" -eq "$((mode))" ] || exit 40
check_target
if [ "$force" = true ]; then
    mv -f "$tmp" "$name" || exit 40
else
    ln "$tmp" "$name" || exit 41
    rm -f "$tmp" || exit 44
fi
trap - EXIT HUP INT TERM
printf 'published\n'
