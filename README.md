# gremlins `--diff` hunk-scoping bug: reproduction

Minimal reproduction for a bug in gremlins' `--diff` scoping. When a single `git diff` hunk
contains more than one run of added lines, only the first run is treated as changed. Mutants
on every later run are reported `SKIPPED`, which is also what gremlins reports for code that
was never touched.

Reproduced on gremlins v0.6.0 and on `main` at `b48a4aa`. The `internal/diff` package is
identical between those two commits.

## Setup

`calc/calc.go` holds a small `Divide` function with four mutable positions across three
lines. There are two commits:

- `53816e1` "Initial base state for gremlins diff hunk-scoping repro", used as the base ref.
- `1c90988` "Two non-contiguous edits merged into one diff hunk", which edits a comment on
  line 5 and a condition on line 11.

Five unchanged lines sit between those two edits. Git's default context is 3 lines on each
side, so the two contexts abut and git emits one hunk rather than two:

```diff
@@ -2,13 +2,13 @@ package calc

 import "fmt"

-// Divide returns a/b, or an error if b is zero
+// Divide returns a/b, or an error if b is zero.
 func Divide(a, b int) (int, error) {
 	if b == 0 {
 		return 0, fmt.Errorf("division by zero")
 	}

-	if a < 0 {
+	if a < 0 { // scratch: touch this line
 		return 0, nil
 	}
 	return a / b, nil
```

## Reproducing

`main` already has commit `1c90988` in it, so no checkout is needed after cloning:

```
gremlins unleash --timeout-coefficient 20 --diff 53816e1 .
```

`--timeout-coefficient 20` is needed on v0.6.0. Gremlins derives each mutant's test timeout
from the baseline coverage run, and the suite here is small enough that coverage finishes in
about 140ms. v0.6.0 multiplies that by the default coefficient of 5, which leaves well under
a second to build and run a test binary, so every mutant is reported `TIMED OUT` instead.
On `main` the flag makes no difference: commit `9e7bdf2` put a one-second floor under the
timeout base.

Line 11 was edited in that commit, but every mutant on it comes back `SKIPPED`:

```
     SKIPPED CONDITIONALS_NEGATION at calc/calc.go:7:7
     SKIPPED CONDITIONALS_NEGATION at calc/calc.go:11:7
     SKIPPED ARITHMETIC_BASE at calc/calc.go:14:11
     SKIPPED CONDITIONALS_BOUNDARY at calc/calc.go:11:7

Killed: 0, Lived: 0, Not covered: 0
Timed out: 0, Not viable: 0, Skipped: 4
```

## Confirming those mutants are real

Running the same commit without `--diff`:

```
gremlins unleash --timeout-coefficient 20 .
```

```
      KILLED ARITHMETIC_BASE at calc/calc.go:14:11
      KILLED CONDITIONALS_NEGATION at calc/calc.go:11:7
      KILLED CONDITIONALS_NEGATION at calc/calc.go:7:7
       LIVED CONDITIONALS_BOUNDARY at calc/calc.go:11:7

Killed: 3, Lived: 1, Not covered: 0
Timed out: 0, Not viable: 0, Skipped: 0
Test efficacy: 75.00%
Mutator coverage: 100.00%
```

Both line 11 mutants are covered and runnable, so the `SKIPPED` results above are not a
coverage gap. One of them survives (`LIVED CONDITIONALS_BOUNDARY at calc/calc.go:11:7`),
which means `--diff` hides a real weakness in the tests covering a line the commit changed.

## Root cause

`internal/diff/diff.go`, `newChanges`:

```go
for _, fragment := range file.TextFragments {
	if fragment.LinesAdded == 0 {
		continue
	}

	startLine := int(fragment.NewPosition + fragment.LeadingContext)

	changes = append(changes, Change{
		StartLine: startLine,
		EndLine:   startLine + int(fragment.LinesAdded-1),
	})
}
```

The diff parser is not the problem. Feeding this repro's diff to the same `gitdiff.Parse`
that gremlins calls reports both added lines at their correct new-file positions:

```
hunk NewPosition=2 LeadingContext=3 LinesAdded=2 LinesDeleted=2
  newline=5 [+] "// Divide returns a/b, or an error if b is zero.\n"
  newline=11 [+] "\tif a < 0 { // scratch: touch this line\n"
```

`LinesAdded` is the total number of added lines in the hunk, which is 2 here. `newChanges`
uses it as the width of a single range:

```
StartLine = NewPosition + LeadingContext = 2 + 3     = 5
EndLine   = StartLine + LinesAdded - 1   = 5 + 2 - 1 = 6
```

The hunk therefore produces one `Change{5, 6}`. Line 5 falls inside it and line 11 does not.
`Diff.IsChanged` does a range-membership check for each mutant position, returns false for
line 11, and the engine marks those mutants `Skipped`. That arithmetic only holds when a
hunk's added lines form one contiguous run starting right after the leading context.

A fix needs to walk `fragment.Lines` and emit one `Change` per contiguous run of `OpAdd`
lines, advancing the new-file line number on every line that is not a delete. For this
repro that gives `Change{5, 5}` and `Change{11, 11}`.
