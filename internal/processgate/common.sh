# A probe never creates a directory.
prepare() {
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
        [ "$1" != probe ] || return 0
        mkdir -m 700 "$dir" || exit 40
    fi
done

}

checksum() {
if command -v sha256sum >/dev/null 2>&1; then
    sum=$(sha256sum < "$1") || exit 42
elif command -v shasum >/dev/null 2>&1; then
    sum=$(shasum -a 256 < "$1") || exit 42
elif command -v sha256 >/dev/null 2>&1; then
    sum=$(sha256 -q < "$1") || exit 42
else
    exit 42
fi
sum=${sum%% *}
}

check_target() {
    [ ! -L "$name" ] || exit 45
    if [ -e "$name" ]; then
        [ -f "$name" ] || exit 43
        [ "$force" = true ] || exit 41
    fi
}

check_mode() {
    actual=$(stat -c %a "$1" 2>/dev/null || stat -f %Lp "$1") || exit 40
    [ "$((0$actual))" -eq "$(($2))" ] || exit 40
}

publish_file() {
    check_target
    if [ "$force" = true ]; then
        mv -f "$tmp" "$name" || exit 40
    else
        ln "$tmp" "$name" || exit 41
        rm -f "$tmp" || exit 44
    fi
}
