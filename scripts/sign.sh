#!/bin/sh
# signs bin/NAME with the ssh key git signs with, as game signs itself.
# a signature that is still good is kept, so nothing asks for approval twice.
set -eu
program=bin/$1
[ "$(git config gpg.format)" = ssh ] || {
	echo "sign: git is not set to sign with ssh (gpg.format)" >&2
	exit 1
}
key=$(git config --type=path user.signingkey) || {
	echo "sign: git has no user.signingkey" >&2
	exit 1
}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
case $key in
key::* | ssh-*)
	printf '%s\n' "${key#key::}" >"$work/key.pub"
	key=$work/key.pub public=$work/key.pub
	;;
*.pub) public=$key ;;
*) public=$key.pub ;;
esac
printf 'builder %s\n' "$(cut -d' ' -f1,2 "$public")" >"$work/allowed"
good() {
	ssh-keygen -Y verify -n build -f "$work/allowed" -I builder \
		-s "$1" <"$program" >/dev/null 2>&1
}
if [ -f "$program.sig" ] && good "$program.sig"; then
	echo "sign: $program has a good signature already"
	exit 0
fi
ssh-keygen -Y sign -n build -f "$key" <"$program" >"$work/sig"
good "$work/sig" || {
	echo "sign: the new signature of $program does not verify" >&2
	exit 1
}
cp "$work/sig" "$program.sig"
echo "sign: signed $program"
