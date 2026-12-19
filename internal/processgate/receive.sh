# Executed by /bin/sh under the SSH login account.
umask 077
set -f
IFS= read -r name || exit 40
IFS= read -r mode || exit 40
IFS= read -r force || exit 40
IFS= read -r digest || exit 40
prepare write
check_target
tmp=$(mktemp "${parent%/}/.dgs-XXXXXXXXXX") || exit 40
trap 'rm -f "$tmp"' EXIT
trap 'exit 40' HUP INT TERM
cat > "$tmp" || exit 40
checksum "$tmp"
[ "$sum" = "$digest" ] || exit 42
chmod "$mode" "$tmp" || exit 40
check_mode "$tmp" "$mode"
publish_file
trap - EXIT HUP INT TERM
printf 'published\n'
