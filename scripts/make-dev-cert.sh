#!/bin/sh
# One-time: create a self-signed code-signing identity "burrow-dev" in its own keychain.
# A stable identity keeps macOS privacy approvals (TCC, e.g. "access data from other apps")
# across rebuilds; ad-hoc signatures change with every build, so approvals never stick.
# The keychain has a fixed password the build script uses to unlock it, so codesign never
# prompts for the login password. It only holds this throwaway dev cert.
# DEV ONLY: distributed builds must be signed with a real identity (BURROW_SIGN_IDENTITY).
set -eu
# /usr/bin/openssl (LibreSSL): OpenSSL 3's default PKCS12 encryption is rejected by `security import`.
NAME=burrow-dev
KC="$HOME/Library/Keychains/burrow-dev.keychain-db"
PW=burrow-dev
if security find-certificate -c "$NAME" "$KC" >/dev/null 2>&1; then
  echo "$NAME already exists in $KC"
else
T="$(mktemp -d)"; trap 'rm -rf "$T"' EXIT
cat > "$T/cfg" <<CFG
[req]
distinguished_name=dn
x509_extensions=ext
prompt=no
[dn]
CN=$NAME
[ext]
basicConstraints=critical,CA:false
keyUsage=critical,digitalSignature
extendedKeyUsage=critical,codeSigning
CFG
/usr/bin/openssl req -x509 -newkey rsa:2048 -nodes -days 3650 -config "$T/cfg" -keyout "$T/key.pem" -out "$T/cert.pem" 2>/dev/null
/usr/bin/openssl pkcs12 -export -inkey "$T/key.pem" -in "$T/cert.pem" -name "$NAME" -out "$T/id.p12" -passout pass:burrow 2>/dev/null
[ -f "$KC" ] || security create-keychain -p "$PW" "$KC"
security set-keychain-settings "$KC"          # no auto-lock
security unlock-keychain -p "$PW" "$KC"
security import "$T/id.p12" -k "$KC" -P burrow -T /usr/bin/codesign
security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "$PW" "$KC" >/dev/null
echo "created $NAME in $KC"
fi
# codesign only finds identities in keychains on the search list: append ours, keep the rest.
eval "set -- $(security list-keychains -d user | tr '\n' ' ')"
case " $* " in *"$KC"*) ;; *) security list-keychains -d user -s "$@" "$KC" ;; esac
