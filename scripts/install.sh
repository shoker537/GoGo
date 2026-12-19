#!/usr/bin/env bash
set -euo pipefail

project=$(cd "$(dirname "$0")/.." && pwd -P)
root=
out="$HOME/.gogo/sdk"
while (($#)); do
    case "$1" in
        --goroot) root=${2:?missing SDK path} ;;
        --output) out=${2:?missing destination} ;;
        *) echo "Usage: $0 [--goroot PATH] [--output PATH]" >&2; exit 2 ;;
    esac
    shift 2
done

unset GOROOT GOOS GOARCH GOFLAGS
export GOTOOLCHAIN=local GOWORK=off
root=$(cd "${root:-$(go env GOROOT)}" && pwd -P)
go="$root/bin/go"
[[ -x "$go" && -x "$root/bin/gofmt" && -f "$root/src/runtime/runtime.go" && ! -e "$root/bin/go-original" ]] ||
    { echo "Expected an official SDK" >&2; exit 1; }
"$go" version
[[ "$("$go" env GOROOT)" == "$root" ]] || { echo "Inconsistent GOROOT" >&2; exit 1; }
mkdir -p "$(dirname "$out")"
parent=$(cd "$(dirname "$out")" && pwd -P)
out="$parent/$(basename "$out")"
[[ "$out/" != "$root/"* && ! -e "$out" && ! -L "$out" ]] ||
    { echo "Choose a new directory outside the source SDK" >&2; exit 1; }

stage=$(mktemp -d "$parent/.gogo.XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT
(cd "$project" && "$go" build -mod=readonly -o "$stage/proxy" .)
mkdir "$stage/sdk"
cp -R -P "$root/." "$stage/sdk/"
bin="$stage/sdk/bin"
[[ ! -L "$bin" && ! -L "$bin/go" ]] || { echo "Expected a self-contained SDK" >&2; exit 1; }
chmod u+w "$bin"
mv "$bin/go" "$bin/go-original"
mv "$stage/proxy" "$bin/go"
"$bin/go" version
[[ "$("$bin/go" env GOROOT)" == "$stage/sdk" ]]
result=$(cd "$project/examples/extension-methods" && "$bin/go" run .)
[[ "$result" == $'[1 2 3 4 5 6]\ngogo true\n1' ]] || { echo "Unexpected output: $result" >&2; exit 1; }
[[ ! -e "$out" && ! -L "$out" ]]
mv "$stage/sdk" "$out"
echo "Installed GoGo at $out"
