#!/usr/bin/env bash
set -euo pipefail
sdk=$(cd "${1:?pass the installed SDK directory}/bin" && pwd -P)
data=$(cd "$(dirname "$0")/../testdata" && pwd -P)
unset GOROOT GOFLAGS
export GOTOOLCHAIN=local GOWORK=off
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
export TMPDIR="$scratch"
cp -R "$data" "$scratch/project"
cd "$scratch/project"
"$sdk/go-original" run native/main.go > "$scratch/stock"
"$sdk/go" run native/main.go > "$scratch/gogo"
diff -u "$scratch/stock" "$scratch/gogo"
for name in receiver type; do
    status=0
    "$sdk/go" build -o "$scratch/bad" "invalid/$name.go" 2>"$scratch/$name" || status=$?
    [[ $status == 1 ]]
    grep -q "$name.go:" "$scratch/$name"
done
grep -q 'assignable slice' "$scratch/receiver"
export GOWORK="$PWD/work/go.work"
cd work/app
"$sdk/go" run -tags=integration . > "$scratch/actual"
diff -u ../expected.golden "$scratch/actual"
sed 's/"hi".upper()/"overlay".upper()/' main.go > "$scratch/edited.go"
printf '{"Replace":{"main.go":"../../../edited.go"}}\n' > "$scratch/input.json"
"$sdk/go" run -overlay="$scratch/input.json" -tags=integration . > "$scratch/merged"
grep -q '0 1 2 3 OVERLAY' "$scratch/merged"
"$sdk/go" build -tags=integration -o "$scratch/one" . &
first=$!
"$sdk/go" build -tags=integration -o "$scratch/two" . &
second=$!
wait "$first"
wait "$second"
"$sdk/go" test -tags=integration ./...
diff -r "$data" "$scratch/project"
if compgen -G "$scratch/gogo-*" >/dev/null; then
    echo "Temporary overlay leaked" >&2
    exit 1
fi
