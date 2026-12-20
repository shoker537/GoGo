# GoGo

GoGo is an enhanced Go sdk with features that allow faster writing and making better readable code.
These features came from other languages, I believe they were supposed to be implemented in GoLang from the outset.

GoGo adds lambda expressions, single-statement `if`, arrow switches, partial returns, early error returns with `Try`
and method-call syntax for slices, strings and maps to a local Go SDK.
**It rewrites selected calls at compile time. Applications use ordinary Go files,
the original compiler and standard library, with no GoGo runtime dependency.**

**Status** — implementation and static syntax checks only. Compilation,
installation, execution, integration checks, GoLand and Delve remain unverified.

```go
numbers := []int{1, 2, 3}
numbers.add(4)
numbers.add(5, 6)
fmt.Println(numbers, " Hello ".trim().lower())
```

The generated operations are equivalent to the following Go code.

```go
numbers := []int{1, 2, 3}
numbers = append(numbers, 4)
numbers = append(numbers, 5, 6)
fmt.Println(numbers, strings.ToLower(strings.TrimSpace(" Hello ")))
```

## Install

### Build the Docker image locally

With Go 1.27.3, prepare dependencies on the host before building the image.

```sh
go mod vendor
docker build --network=none --platform linux/amd64 -t gogo:1.27.3-trixie .
```

If GHCR login succeeds but publishing an existing image returns `denied`,
open the container package's settings. Under **Manage Actions access**, grant
the repository running the workflow **Write** access, then rerun the workflow.
The workflow already requests `packages: write` for its `GITHUB_TOKEN`.

### Windows release archives

Every push to the default branch builds and publishes two Windows x64
archives. The workflow creates the release tag automatically.
The archive names include the version of the underlying Go SDK.

- `gogo-sdk-go1.27.3-windows-amd64.zip` contains the complete GoGo SDK.
- `gogo-proxy-go1.27.3-windows-amd64.zip` contains only the replacement
  `go.exe`. To install it manually, copy the matching official Go SDK,
  rename the copied `bin/go.exe` to `bin/go-original.exe`, and place the
  replacement in `bin/go.exe`.

Run the [Windows installer](scripts/install-latest.ps1) to download and install
the latest stable GitHub release. The script is also attached to each release.

```powershell
& .\scripts\install-latest.ps1
& .\scripts\install-latest.ps1 -InstallRoot 'C:\SDKs\GoGo'
```

By default, the installer uses `$HOME\.gogo\go<version>`. Releases built
against the same Go version update that directory. A different Go version
gets a separate directory. The script prints the installed path for use
as GOROOT in GoLand or for selecting the SDK's `bin` on PATH.

Use a self-contained official host SDK with Go 1.26 or later. Development used
the Go 1.27.3 Windows SDK sources and cached x/tools v0.52.0. The first build
may need module downloads. Allow space for a full SDK copy. Choose an unused
directory outside the original SDK, project and module cache.

From the project directory on macOS or Linux run

```bash
bash scripts/install.sh --goroot /usr/local/go --output "$HOME/.gogo/sdk"
export PATH="$HOME/.gogo/sdk/bin:$PATH"
```

On Windows use PowerShell

```powershell
.\scripts\install.ps1 -GoRoot (go env GOROOT) -Output "$HOME\.gogo\sdk"
$env:Path = "$HOME\.gogo\sdk\bin;$env:Path"
```

Both installers build the proxy, stage the SDK beside the destination, rename
the copied executable to go-original, then check version, GOROOT and the output
of [the example](examples/extension-methods/main.go) before publishing the copy.
They refuse to overwrite an existing destination. No administrator access is
intended. Keep the original SDK installed. To upgrade, install into a fresh path,
switch PATH and GoLand, and remove only the old GoGo copy after closing tools.
To uninstall, restore PATH and the IDE SDK selection and remove the GoGo copy.

Clear any inherited GOROOT pointing at another installation. Check
`go env GOROOT` and `go version` in a fresh terminal. From
`examples/extension-methods`, `go run .` should print

```text
[1 2 3 4 5 6]
gogo true
1
```

## Conditional expressions

```go
var booleanResult = number==1 ? true : false
function.Run(number==1 ? true : false)
label := number == 1 ? "one" : "many"

var nullable *string
nonnullfunc.Run(nullable ?: "fallback-value")
```

Use `==` for equality and `=` for assignment, as in Go. Both branches must
produce single values with a common type. Only the chosen branch runs.

For `p ?: fallback`, GoGo evaluates the pointer once and returns `*p`
when it is non-nil. The fallback runs only for nil. A pointer to an empty
string, zero or false preserves that value. The fallback must be assignable
to the pointed-to type.

Use these expressions in initializers, call arguments and returns.
Parenthesize a conditional before using its result as a receiver. GoGo
uses typed function literals for lazy evaluation, so these expressions
are unsuitable for constant declarations. Keep direct calls to `recover()`
in the surrounding deferred function. Use explicit conversions when a
common result type cannot be inferred. Standard Go formatters cannot
parse either operator.

## Single-statement if

With a parenthesized condition, the body can be one statement starting
on the same line as the closing parenthesis.

```go
if (true) action.Run()
if (ready && allowed(user)) items.add(user)
if (failed) return err
```

The first line is equivalent to the following Go code.

```go
if (true) {
    action.Run()
}
```

GoGo inserts braces in the overlay without adding lines. The body ends at
the first top-level Go statement boundary. A trailing comment or a second
statement after a semicolon stays outside the body. Calls can span lines.
Use braces for nested control flow, multiple statements, or a body starting
with an operator or parenthesis. An `else` can introduce a standard block
or another `if`. Stock Go formatters cannot parse this shorthand.

## Lambda expressions

Pass an expression directly to a function or method expecting a callback.
For example, if `numbers.Run` accepts `func(int) bool`, these calls are equivalent.

```go
numbers.Run(n -> n > 10)
numbers.Run(func(n int) bool { return n > 10 })
```

Use `() -> work()` for zero parameters and `(a, b) -> a < b` for two.
GoGo takes parameter and result types from the callback signature. For a
callback without results, the expression becomes a statement. For generic
calls, supply explicit type arguments if Go cannot infer them from the
receiver and other arguments. Types in the signature must be visible here.

## Arrow switches

Use either `switch number {` or `switch(number) {`. The braces delimit the
switch. An arrow introduces a statement or block. Use `{}` for an empty action.

```go
switch(number) {
case 123 -> action.Run()
case 456, 789 -> {
    log.Println(number)
    action.Retry()
}
default -> {}
}
```

GoGo translates each arrow into the ordinary case separator. Go's rules
for evaluation order, matching, scope and explicit fallthrough still apply.
Standard colon cases can coexist with arrow cases. Condition switches
work too, including partial returns in their bodies.

```go
func classify(number int) (string, error) {
    switch {
    case number < 0 -> return "negative"
    case number == 0 -> return "zero"
    default -> return "positive"
    }
}
```

Stock Go parsers, `gofmt` and `go fmt` cannot parse arrow cases directly.
Use ordinary colons in files that must work with those tools. GoGo changes
only the temporary overlay and keeps arrow positions aligned with the source.

## Handling a value and an error

Each helper evaluates a call returning `(T, error)` once and returns a single
`T`. A successful zero value is preserved. The result type must be visible
at the call site. Existing Go declarations with these names take priority.

```go
port := Must(strconv.Atoi("8080"))
port = OrElse(strconv.Atoi(input), 8080)
port = OrElseGet(strconv.Atoi(input), defaultPort)
port = OrElseGet(strconv.Atoi(input), () -> 8080)
```

- `Must(call)` panics with the original error on failure.
- `OrElse(call, value)` evaluates the fallback value after the call, even on success.
- `OrElseGet(call, supplier)` evaluates and invokes the `func() T` supplier only on failure.

## Propagating errors with Try

```go
func readConfig() ([]byte, error) {
    data := Try(os.ReadFile("config.json"))
    return data
}
```

GoGo evaluates the inner call once. On failure it returns the unchanged
error and zero values for all preceding results of the nearest function
or closure. For this example the failure path is `return nil, err`.
On success, the partial return expands to `return data, nil`.
Generated names avoid collisions with existing variables.

Both the call and the enclosing function must return the built-in `error`
type or an alias as their last result. Supported forms include
`a, b := Try(fetchPair())`, `data = Try(load())` and, for calls returning
only an error, `Try(file.Close())`. Existing variables are updated only
after success. Use identifiers as destinations and put the call in its
own statement. Nested expressions, control-flow headers, defer and go
statements are unsupported. A declared function or variable named `Try`
takes precedence. No helper package is required.

## Partial returns

Supply the leading results in declaration order. GoGo fills each omitted
trailing result with its Go zero value, even in functions without `Try`.

```go
func find() (string, bool, error) {
    return "hello" // equivalent to return "hello", false, nil
}

func defaults[T any]() (T, int, error) {
    return // the zero value of T, 0, nil
}
```

Structs and arrays receive their zero-initialized values. Pointers, slices,
maps, channels, functions and interfaces receive nil. A bare return in a
function with named results keeps Go's usual behavior and returns their
current values. An explicit partial return zeroes the omitted positions
even when those results are named.

A single call can supply multiple leading results. GoGo evaluates it once
and leaves it unchanged if it already supplies all results. Methods and
closures use their own result lists. Extra results and incompatible types
remain Go errors. If a local name hides a type needed to declare a zero
value, rename it or provide the result explicitly.

## Slice pipelines

```go
result := numbers.
    filter(n -> n > 10).
    mapTo(n -> n * 2).
    toSlice()

sum := numbers.reduce(0, (total, n) -> total + n)
first, ok := numbers.filter(n -> n > 10).findFirst()
byParity := numbers.groupBy(n -> n % 2)
page := numbers.skip(3).limit(3)
tail, found := numbers.last()
sample := numbers.shuffled().limit(3)
labels := numbers.mapTo(func(n int) string { return strconv.Itoa(n) })
```

Ordinary Go functions and expression lambdas both work. For a lambda in
`mapTo` or `groupBy`, the body must have a result type Go can infer on its
own. Use an explicit function signature for bodies that need GoGo rewrites
before their result type is known.

| Operation | Behavior |
| --- | --- |
| `filter(predicate)` | Keep matching elements in order. |
| `mapTo(mapper)` | Transform each element, possibly changing its type. |
| `distinct()` | Keep the first occurrence of each comparable value using Go map equality. |
| `limit(n)` | Keep at most n elements at this stage. Nonpositive limits yield none. |
| `skip(n)` | Drop the first n elements at this stage. Nonpositive counts drop none. |
| `reversed()` | Reverse a shallow copy, preserving the original slice. |
| `shuffled()` | Shuffle a shallow copy with `math/rand/v2.Shuffle`. |
| `sorted()` | Sort a copy of ordered elements in ascending order. |
| `toSlice()` | Collect into a new slice, including a non-nil empty slice for no matches. |
| `reduce(initial, combine)` | Fold from left to right with `combine(accumulator, element)`. Empty input returns the initial value. |
| `anyMatch(predicate)` | Stop at the first match. False on empty input. |
| `allMatch(predicate)` | Stop at the first failure. True on empty input. |
| `first()`, `findFirst()` | Return the first element and true, or the element type's zero value and false. |
| `last()` | Return the last element and true, or the element type's zero value and false. |
| `groupBy(key)` | Return a map from comparable keys to slices in encounter order. |

[stream.go](stream.go) combines consecutive filter, projection, distinct, skip and
limit operations with their consumer in one loop. Ending a chain without
an explicit consumer collects a slice. Sorting materializes the slice before
later operations. Callbacks run per element in pipeline order. The receiver
and callback expressions are evaluated once. Copies are shallow.

## Method reference

The receiver becomes the first argument of the target function.

| Receiver | Methods | Targets in the same order |
|---|---|---|
| Slice | add(values...), delete(start, end), insert(index, values...) | append, slices.Delete, slices.Insert with write-back |
| Slice | remove(value) | slices.Index followed by slices.Delete on the first match |
| Slice | len(), cap(), clear() | len, cap, clear |
| Slice or string | isEmpty() | len(receiver) == 0 |
| Slice | clone(), contains(value), index(value) | slices.Clone, slices.Contains, slices.Index |
| Slice | sort(), reverse() | slices.Sort, slices.Reverse |
| String | len(), trim(), lower(), upper() | len, strings.TrimSpace, strings.ToLower, strings.ToUpper |
| String | isBlank(), equalsIgnoreCase(other), toInt() | strings.TrimSpace(s) == "", strings.EqualFold, strconv.Atoi |
| Number | toString() | fmt.Sprint |
| String | contains(s), hasPrefix(s), hasSuffix(s) | strings.Contains, strings.HasPrefix, strings.HasSuffix |
| String | split(sep), replace(old, new), repeat(count), index(s) | strings.Split, strings.ReplaceAll, strings.Repeat, strings.Index |
| Map | len(), delete(key), clear(), clone() | len, delete, clear, maps.Clone |
| Map | containsKey(key), put(key, value), remove(key) | comma-ok lookup, indexed assignment, delete |

`isBlank()` accepts empty strings and Unicode whitespace. `toInt()` returns
`(int, error)` and does not trim the string automatically. Use
`n := Try(s.trim().toInt())` in a function returning an error, or
`n, err := s.toInt()` to handle the error locally. Parenthesize integer
literals before a selector, as in `(42).toString()`.

```go
counts := make(map[string]int)
counts.put("new", 0)
present := counts.containsKey("new") // true even though the value is zero
counts.remove("new")
```

`put` is a standalone assignment and follows Go's rules for nil maps.
`containsKey` returns a boolean using a comma-ok lookup in an immediately
invoked function. Evaluate any direct `recover()` call separately first
so it stays in the deferred function.

String lengths and indices count bytes. Named string receivers convert to
string when required. Arguments still obey the standard function signatures.
Slice clear zeroes elements and preserves length. Clones are shallow. Sort
requires ordered elements and slice membership and index require comparable
elements. The consuming module must support the builtins it uses, including
Go 1.21 for clear.

`remove(value)` requires comparable elements and removes only the first
match, preserving the order of the remaining elements. It returns no value.
A missing value leaves the slice unchanged, including a nil slice.

```go
items := []string{"a", "b", "a"}
items.remove("a") // ["b", "a"]
items.remove("x") // unchanged
```

Use write-back methods in standalone statements on assignable receivers.
Slice expansion works with `xs.add(ys...)`. For `rows[next()].add(v)`
GoGo captures the destination by address before evaluating arguments. Map
elements use separate map and key temporaries where needed. Move complex
updates out of control-flow headers. Returning, chaining, deferring or
launching a write-back call with go is unsupported.

## How it works

1. [main.go](main.go) and [proxy.go](proxy.go) locate the sibling executable,
   separate program arguments from build options and use the original SDK for
   discovery. A child-only marker prevents go/packages from calling the
   transpiler recursively. The final process inherits the original environment,
   working directory and standard streams.
2. [discovery.go](discovery.go) asks go/packages for selected files.
   [if.go](if.go) inserts braces around single statements before
   [switch.go](switch.go) uses Go's scanner to normalize arrow cases and
   verifies each replacement against the parsed switch clauses. Files
   requiring only this step can skip the full type analysis.
3. [transpile.go](transpile.go) consults go/types, preserving resolved selectors,
   including native pointer methods and callable fields. It rewrites disjoint
   innermost calls and partial returns, then reloads the package graph until no further edits apply.
   This recovers types through chaining and inferred variables. Unresolved
   receivers are left to Go. The compiler checks generated argument types and
   generic constraints during compilation. Ordinary go list does not guarantee
   compiler-level validation.
4. [overlay.go](overlay.go) merges file replacements and writes changed files
   under a unique temporary directory. The final command receives a JSON
   overlay. Cleanup runs on normal return and handled cancellation. A hard
   kill can leave temporary directories. Source files are never rewritten by
   the transpiler. Go commands retain their usual effects on module files,
   caches, formatting and output artifacts.

The proxy analyzes local build, run, test, install, vet and package list
commands. It forwards other commands including mod, get, fmt, env, version,
clean, module listing, dry runs and version-qualified remote commands.
Build tags, common build flags, GOFLAGS and workspace selection participate
in discovery. Automatic toolchain selection remains enabled in the original
command during discovery and execution. The proxy rejects a selected language
version newer than its own parser for analyzed commands. Install with a
matching SDK or set GOTOOLCHAIN=local if the module allows it.
Version-qualified remote installs and runs do not support extensions.

## GoLand editor support

The optional [GoLand plugin](goland-plugin/README.md) provides receiver-aware
completion and highlighting for extension methods, `Try` and partial returns,
plus highlighting for conditional expressions, single-statement `if` and arrow switches.
Its source targets GoLand 2026.3. See the plugin README for packaging,
activation and editor checks. The SDK handles compilation independently.

### GoLand manual verification

1. Open Settings → Go → GOROOT, add a local SDK and select the copied SDK root.
   Confirm that the IDE recognizes the version, standard library and module.
2. Open the example module and use a standard Go Build configuration with
   package scope. Check Run and Build, then compare output with the terminal.
3. Try a standard Go Test configuration in a consuming module, including a
   test file that uses extensions. Check build tags and workspace imports.
4. Debug with a compatible Delve version. Check breakpoints before, on and
   after a rewritten call, stepping and variable inspection.
5. Check the integrated terminal's PATH separately from the IDE SDK setting.

Without the plugin, GoLand may mark calls unresolved and omit extension
methods from completion. Run, Build, Test and Debug support
remain experimental until this checklist is verified.

## Limits and troubleshooting

- An unresolved call can indicate a missing import, an unsupported receiver,
  a build constraint or the wrong SDK. Check `go env GOROOT GOWORK GOFLAGS`.
  Generated files, SDK sources and dependency modules outside the main
  workspace are excluded. Put extensions in ordinary Go files outside cgo
  translation units. Pure Go files in mixed packages can still be selected.
- Use direct selector calls. Method values, parenthesized method expressions
  and arbitrary user extensions are outside scope. Generic constraints must
  identify a single supported receiver family. Rename shadowed builtins
  mentioned by diagnostics. Imports use visible aliases or fresh identifiers.
- Source edits preserve physical line counts in typical calls and keep build
  constraints. Columns, comments within replaced selectors, and debugger
  positions can differ. Extra //line directives would affect downstream
  diagnostics and have been avoided.
- Overlays affect compilation. A running program or test reading source from
  disk sees original files. The Go tool forbids replacements in GOMODCACHE.
  External cgo includes have directory restrictions. Non-Go overlay deletions
  are unsupported. Deleted Go files use an unsatisfiable build constraint
  during discovery. Avoid explicitly naming deleted files.
- Repeated full type analysis can consume substantial memory and time on
  large graphs or deep chains. Unusual tool flags, custom test binary flags,
  cgo, coverage, cross-compilation, toolchain switching and OS-specific signal
  handling need compatibility verification. Use bin/go-original for direct
  SDK diagnostics on ordinary Go code.

## Development and verification

Build the proxy from this directory with `go build -mod=readonly -o gogo .`.
Use the installers for a runnable SDK layout. To extend an existing family,
edit [extensions/registry.go](extensions/registry.go) with the standard target,
argument range and result behavior. Use -1 for a variadic upper bound.
The target signature supplies the type constraints and return types. Add a
representative call and expected output to the integration fixtures.

Static checks include `gofmt -l .` and shell syntax parsing. The optional
`bash tests/integration/check.sh "$HOME/.gogo/sdk"` harness is for a future
execution-enabled environment. It uses a temporary copy of the fixtures to
compare ordinary Go output, check invalid diagnostics, exercise a tagged
workspace and existing overlay, compare golden output, run concurrent builds
and check source preservation and cleanup. It has not been run. No unit tests
were created. Further verification should cover real test binaries, cancellation,
Windows installation, automatic switching and IDE debugging.
