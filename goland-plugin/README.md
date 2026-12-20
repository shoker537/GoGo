# GoGo Language Support for GoLand

This optional plugin adds editor support to the [GoGo SDK](../README.md).
The SDK still handles compilation. The plugin reads GoLand's Go PSI and type
information in memory and never runs the transpiler or writes overlays.

## Package and install

Use GoLand 2026.3 (build 263.7307 or later on the 263 branch), JDK 25 and
Gradle 9.8.x. Point `GOLAND_HOME` at the IDE installation containing
`product-info.json` and `plugins/go-plugin`. The build also accepts the
Gradle property `goLandHome`. The default path is the local installation
verified to contain build GO-263.7307.354, despite its older folder name.

Run from this directory when builds are enabled.

```powershell
$env:GOLAND_HOME = 'C:\Program Files\JetBrains\GoLand 2025.3'
.\gradlew.bat buildPlugin
```

Alternatively, open this folder as a Gradle project and run `buildPlugin`
from the IDE's Gradle tool window. The distribution ZIP goes in
`build/distributions`. Version 0.1.12 adds completion for `Must`, `OrElse`,
`OrElseGet` and the slice methods `first`, `last`, `skip`, `reversed` and `shuffled`.

String methods such as `replace` return a new string. Assign it back to
the slice if you want to keep the changes.

```go
lines := text.split("\n")
for i, line := range lines {
    lines[i] = line.replace("**", "").replace("`", "")
}
```
Callback type inference runs in the SDK.

1. Open Settings → Plugins → gear menu → Install Plugin from Disk.
2. Select the ZIP without extracting it. Restart if prompted.
3. In Settings → Go → GOROOT, choose the GoGo SDK copy. Allow indexing to finish.

The plugin recognizes `bin/go-original` or `bin/go-original.exe` under the
module SDK. If GoLand cannot see the SDK files, create an empty
`.gogo-ide` file next to the consuming module's `go.mod` to opt in. This
marker only enables editor features. Continue using the GoGo SDK to run code.
Support is limited to project content, excludes generated files, and pauses
during indexing.

## Editor behavior

- The plugin highlights `condition ? yes : no` and `pointer ?: fallback`.
  It validates the expression boundaries using a syntax-only copy. GoLand's
  type engine can still report diagnostics or miss completion on these values.

- Use basic completion after a dot. The plugin offers the applicable slice,
  map or string methods with parameters and result types. Selecting one
  inserts parentheses. The GoGo label distinguishes the additional options.
  The signatures use E for a slice element, K and V for map keys and values, and S and M
  for the original slice and map types.
- GoLand's normal Go color scheme controls method calls, built-in calls
  and keywords. Hover a GoGo call for its standard Go target. Hover a
  partial return for the number of zero values GoGo supplies.
- `Try` completion is available inside functions ending in an error result.
  The plugin checks the input call, destination count and enclosing signature.
  Existing resolved Go functions and methods take precedence.
- The diagnostic filter targets unresolved GoGo call names and missing
  trailing return values. Native diagnostics for unknown selectors, excess
  results and other errors remain active.
- Single-statement `if` uses the Go keyword color and arrow switches use
  the Go operator color. The plugin checks a temporary copy with inserted
  braces and ordinary case separators before filtering parser errors in
  affected statements. When GoLand reads the condition as an initializer
  and the action as a boolean expression, the plugin also filters the
  corresponding inspection messages at the condition, separator and outer
  call. If the copy has syntax errors, native diagnostics stay
  visible. GoLand's underlying parser and formatter still see the original
  text, so completion and formatting inside these statements can be limited.

## Manual verification

Open [the example module](../examples/extension-methods) with the GoGo SDK.
Check these cases after the IDE finishes indexing.

| Edit | Expected behavior |
|---|---|
| Type `numbers.` in main | Slice operations including add and insert, with no string methods |
| Declare `var arr = make([]string, 0)` and call `arr.add("123")` twice on separate lines | Neither call is flagged as an invalid statement |
| Use `arr.insert(0, "x")` and `arr.delete(0, 1)` as separate statements | Both calls are accepted |
| Type `counts.` | Map len, clone, clear, delete, containsKey, put and remove |
| Type `" Go ".trim().` | String suggestions including lower |
| Type `"a,b".split(",").` | Slice operations, excluding write-back on a temporary |
| In readConfig, type `data.` after the Try assignment | Byte slice suggestions |
| Hover `return data` | One omitted result, no missing-result error |
| Enter `switch(n) { case 123 -> {} }` with an integer n | Highlighted arrow and no case separator error |
| Enter `if (true) numbers.add(7)` | Highlighted keyword and no missing-brace error |
| Enter `if (true) println("123456789")` | No unused condition, missing semicolon, void call, non-boolean action or redundant parentheses diagnostic |
| Enter `if (true) println(unknownName)` | The unresolved argument remains visible |
| Rename `trim` to `trimm` | Native unresolved-reference diagnostic |
| Use `numbers.add(1)` as a value | GoGo statement-context diagnostic |
| Use an ordinary SDK in another module without the marker | No GoGo suggestions or filtering |

## Status and boundaries

The Java sources have undergone static parsing and symbol analysis against
the installed SDK. Packaging, loading, completion and highlighting have not
been verified in a running IDE. Go plugin implementation APIs and diagnostics
can change across releases. The build compatibility range is intentionally
limited to 263.

Type recovery covers direct extension chains and common variable initializers.
GoLand's native type engine does not learn synthetic declarations. Complex
generic constraints, cross-file inference, other inspections, navigation,
refactoring and import optimization may differ from the GoGo transpiler.
Argument types and final assignability remain compiler checks.

Keep [Extension.java](src/main/java/dev/gogo/ide/Extension.java) synchronized
with [the Go registry](../extensions/registry.go) when adding methods. Update
the return-family inference for new chainable results.
