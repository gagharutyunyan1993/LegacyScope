# Visual Impact Analysis

The third view of the [explorer](../frontend/README.md) answers two questions about a change: what can it affect, and which lines of code prove it. This document defines what the view shows. The code is `frontend/src/model/impact.ts` and `frontend/src/graph/impact.ts`.

**The explorer calculates no impact.** The [impact analysis](impact-analysis.md) of LegacyScope finds the affected entities, their distances and their paths. The explorer shows this result and nothing else, so it needs no server and no artificial intelligence, and the same report always gives the same picture.

## Where results come from

| Open project | Result |
|---|---|
| Report of `legacyscope impact` | The result in the report. The explorer opens it in this view |
| Report of `legacyscope analyze` | None. The explorer shows the command that calculates it |
| Demo project | A stored result for each of its 44 targets |

### Demo mode

`frontend/public/demo/northstar-impact.json` contains the results for all entities of the demo project that can be a target. `npm run generate:demo` creates it with the real command line, once for each target, and keeps only the part `impact` of each report. `npm run check:reports` repeats this and compares.

The file names the report that it belongs to and contains its checksum (CRC-32 of the report without spaces). The explorer refuses the results if the checksum is different or if a path contradicts the report. The demo project then still opens, without results, and the page says why. The checksum finds files that do not belong together by mistake. It is no proof that two reports are equal and no protection against an attack.

### Reports of users

- A report contains the result for one target. For another target, run the command again and open the new report.
- The results of the demo project are never used for an opened file, not even for a copy of the demo report. Equal identifiers do not mean equal code.
- **Analyze impact** in the inspector exists for programs, procedures, tables, columns and copybooks, also for external ones. Variables cannot be a target.

The command is written for Bash or PowerShell. All values are quoted, so spaces, quotes and `$` in names have no effect. In Bash, `~` at the start of the project directory is the home directory; in the name of the project and in the target it is an ordinary character. Versions of PowerShell before 7.3 damage arguments with double quotes; the page says so if this matters. There is no command for `cmd.exe`, because it has no safe way to write `%`. Git Bash on Windows changes a project name that looks like a path of Unix, for example `/Northstar`, whatever the quotes are; use PowerShell for such a name.

A report does not contain the directory of the sources, so the user enters it. The page does not store or send it.

## Numbers

| Number | Meaning |
|---|---|
| Affected entities | All entries of the result |
| Owner | Entries with the distance 0. Shown only if there are any |
| Direct | Entries with the distance 1 |
| Indirect | Entries with a larger distance |
| Max depth | The largest distance |

The program that owns a target procedure has the [distance 0](impact-analysis.md). It is neither direct nor indirect. Filters and the search never change these numbers.

## Graph

The graph contains the paths of the result and no other dependency. For `CUSTOMERS.CREDIT_LIMIT`, `BOOKORDER` is affected, but its calls of `RESERVE` and `HOLDORDER` are not part of a path and do not appear.

- **Direction.** Arrows lead from the change to what it affects. This is the opposite of the other views, where they lead from the code to what it uses.
- **Shared parts.** A dependency that several paths use is one arrow.
- **Ownership** is a dotted line without an arrow. It has no distance and is not counted as a dependency.
- **Objects between.** If a path leads through something that is not affected itself, for example a column of the target table, the object has a dashed border and says why it is there.
- **Implicit columns.** If code uses all columns of a table, the path of a column leads through the table, and the step has the mark `All columns`. This also works for columns that no code names.
- **Ambiguous dependencies** have a dashed line in the color of warnings and a question mark. They do not make a result incomplete.

The graph leads down or to the right, whatever makes its cards larger. This depends only on the graph, not on the window.

| | Color |
|---|---|
| Target | `#F85149` |
| Distance 0 | `#BC8CFF` |
| Distance 1 | `#F0883E` |
| Distance 2 | `#D29922` |
| Distance 3 | `#58A6FF` |
| Distance 4 or more | `#8B9DC3` |
| Selected path | `#E6EDF3` |

Each card also shows its distance as text, so nobody has to tell colors apart.

## Path

A click on an affected entity shows its whole path and dims everything else. The panel on the right lists the steps from the target to the entity:

| Step | Explanation | Evidence |
|---|---|---|
| 1 | LOADLIMIT reads CUSTOMERS.CREDIT_LIMIT | `CREDITCHK.sqlrpgle:45–49` |
| – | CREDITCHK owns LOADLIMIT | Ownership |
| 2 | BOOKORDER calls CREDITCHK | `BOOKORDER.sqlrpgle:57` |
| 3 | EDI850 calls BOOKORDER | `EDI850.sqlrpgle:51–52` |
| 4 | EDIIMPORT calls EDI850 | `EDIIMPORT.rpgle:17` |

The sentences are made from the type of each dependency. A click on a step marks its connection in the graph, and a click on a connection marks its step.

### Selection and kind of paths

**Selected path** needs an affected entity, because only an affected entity has a path in the result.

| Action | Selection | Paths |
|---|---|---|
| Select an affected entity | The entity | As before |
| Select an object between | The object, with the reason why it is there | All paths |
| Select the target, or clear the selection | None | All paths |
| Select a step | The entity stays | As before. If the path is too long for the graph, the part with this step appears |
| Hide distances | An affected entity stays. An object between stays as long as a visible path leads through it | As before for an affected entity, otherwise all paths |
| Change the target | Stays only if the new target affects the entity as well | As before if the selection stays, otherwise all paths |

There can be other paths to the same entity. The analysis reports [one shortest path](impact-analysis.md), so no affected entity is missing for this reason, but the graph does not show every way that a change can take.

## Change of the target

The numbers, the list and the path belong to the new target at once. The graph needs a moment for its layout. Until then, the old graph is gone, so nobody can select an object that has nothing to do with the new target. If the layout fails, the page says so and shows no graph. The list and the evidence still work.

## List and filters

The list on the left groups the affected entities by distance. The search finds names and identifiers, and `Enter` selects the first result. **Selected path** reduces the graph to one path.

The buttons `D0` to `D4` hide distances. If the path of a visible entity needs a hidden one, it stays in the graph with a dashed border and the text "Hidden, but on the path".

The filters, the selection and the target stay if the user switches to another view and comes back. The other views keep their own state in the same way.

## Incomplete and empty results

A result is incomplete if a diagnostic of the project can hide dependencies. The page then says so above the graph and leads to exactly these diagnostics.

An empty result says that no dependencies were found. It never says that a change is safe. If the result is also incomplete, the page adds that affected entities may be missing.

## Large results

If the paths need more than 150 objects, the graph shows at most 25: the path of the selected entity, and then the nearest entities whose complete path still fits. A path with more than 24 steps is shown in parts, and the selected step decides which part. The end of the selected step is always in sight after the layout, and if the user selects several steps quickly, the last one counts. A message says how much is missing. The limits are those of the [other views](graph-projection.md#large-graphs).

This limits only the picture. The list, the numbers and the steps of a path contain the whole result.

A selected entity is in the graph when it is selected. The only exception is a path that is shown in parts: if a step at its beginning is selected, the graph shows the part with this step, and the entity at the end of the path is not in it. The entity stays selected, and its last step leads back to it.

## Control numbers

The number of steps counts the dependencies of all paths. The tests compare these numbers with results of the real program.

| Target in Northstar Parts | Affected | Max depth | Steps | Different dependencies |
|---|---|---|---|---|
| `column:CUSTOMERS.CREDIT_LIMIT` | 9 | 4 | 20 | 8 |
| `column:CUSTOMERS.CURRENT_BALANCE` | 9 | 4 | 20 | 8 |
| `program:CREDITCHK` | 6 | 3 | 11 | 6 |
| `procedure:CREDITCHK.LOADLIMIT` | 7 | 3 | 11 | 6 |
| `column:STOCK.AVAILABLE` | 5 | 4 | 13 | 5 |
| `file:credit.rpgleinc` | 6 | 3 | 11 | 6 |
| `program:EDIIMPORT` | 0 | 0 | 0 | 0 |

All 44 results together have 195 affected entities and 367 steps. All of them are complete and 4 are empty. The first one in the table has 10 objects, 8 arrows and 1 ownership.

`tests/e2e/impactReports.spec.ts` selects every affected entity of these 44 results and of the 127 results of the [reference samples](../samples/rpgle/README.md) in the browser, and compares the numbers, the paths, the places and the completeness with the output of the command line.
