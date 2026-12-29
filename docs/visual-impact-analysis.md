# Visual Impact Analysis

Impact view in the [explorer](../frontend/README.md) presents the affected entities, dependency distances and source evidence computed by the [CLI impact analysis](impact-analysis.md). It renders the supplied result locally. The implementation lives in `frontend/src/model/impact.ts` and `frontend/src/graph/impact.ts`.

## Where results come from

| Open project | Result |
|---|---|
| Report of `legacyscope impact` | The result in the report. The explorer opens it in this view |
| Report of `legacyscope analyze` | None. The explorer shows the command that calculates it |
| Demo project | A stored result for each of its 44 targets |

### Demo mode

`frontend/public/demo/northstar-impact.json` contains the results for every valid demo target. `npm run generate:demo` calls the CLI for each target and stores its `impact` field. `npm run check:reports` repeats the analysis and compares the results.

The explorer checks the referenced report, its CRC-32 checksum (over compact JSON) and impact paths. A mismatch opens the demo without impact results and displays a warning. CRC-32 helps detect accidental mismatches between files and provides no cryptographic integrity guarantee.

### Reports of users

- A report contains the result for one target. To analyze another target, run the CLI again and open the new report.
- Opened reports always use their own impact result, even when they have the same identifiers as the demo.
- The inspector offers **Analyze impact** for programs, procedures, tables, columns and copybooks, including external entities where applicable. Variables are excluded.

Generated commands support Bash and PowerShell. Quoting preserves spaces, quotes and `$` characters in arguments. Bash expands `~` at the beginning of the project directory, while project names and target identifiers treat it literally. PowerShell versions before 7.3 can corrupt arguments containing double quotes, and the explorer warns when this applies. Windows Git Bash can also convert path-like project names such as `/Northstar`. Use PowerShell for these names. Commands for `cmd.exe` are unavailable because it cannot reliably escape `%`.

Reports omit the source directory. Enter it when generating a command. The explorer keeps it in the current session without persistent storage or network requests.

## Numbers

| Number | Meaning |
|---|---|
| Affected entities | All entries of the result |
| Owner | Entries at distance 0. Shown only if there are any |
| Direct | Entries at distance 1 |
| Indirect | Entries at distance 2 or greater |
| Max depth | The largest distance |

The program that owns a target procedure has the [distance 0](impact-analysis.md). The owner count is separate from direct and indirect counts. All counts cover the full result, regardless of filters or search.

## Graph

The graph includes dependencies on the returned paths only. For `CUSTOMERS.CREDIT_LIMIT`, it includes `BOOKORDER` and omits calls to `RESERVE` and `HOLDORDER`.

- **Direction.** Arrows run from the target toward affected entities, reversing the direction used in the dependency views.
- **Shared parts.** Each dependency shared by several paths appears once.
- **Ownership** is a dotted line without an arrow. It adds zero distance and is excluded from dependency counts.
- **Objects between.** Intermediate objects that are outside the affected list, such as columns of a target table, have a dashed border and an explanation.
- **Implicit columns.** If code uses all columns of a table, the path of a column leads through the table, and the step has the mark `All columns`. This also covers columns that no source code names.
- **Ambiguous dependencies** have a dashed line in the color of warnings and a question mark. Ambiguity alone leaves completeness unchanged.

Layout chooses a top-down or left-to-right direction based on which gives larger cards for the graph. Window size does not determine the direction.

| | Color |
|---|---|
| Target | `#F85149` |
| Distance 0 | `#BC8CFF` |
| Distance 1 | `#F0883E` |
| Distance 2 | `#D29922` |
| Distance 3 | `#58A6FF` |
| Distance 4 or more | `#8B9DC3` |
| Selected path | `#E6EDF3` |

Each card includes a text label for its distance.

## Path

Select an affected entity to highlight its path and dim the other paths. The right panel lists each step from the target.

| Step | Explanation | Evidence |
|---|---|---|
| 1 | LOADLIMIT reads CUSTOMERS.CREDIT_LIMIT | `CREDITCHK.sqlrpgle:45–49` |
| – | CREDITCHK owns LOADLIMIT | Ownership |
| 2 | BOOKORDER calls CREDITCHK | `BOOKORDER.sqlrpgle:57` |
| 3 | EDI850 calls BOOKORDER | `EDI850.sqlrpgle:51–52` |
| 4 | EDIIMPORT calls EDI850 | `EDIIMPORT.rpgle:17` |

Step descriptions derive from dependency types. Selecting a step highlights its graph connection, and selecting a connection highlights its step.

### Selection and kind of paths

**Selected path** is available only for affected entities.

| Action | Selection | Paths |
|---|---|---|
| Select an affected entity | The entity | As before |
| Select an object between | The object, with the reason why it is there | All paths |
| Select the target, or clear the selection | None | All paths |
| Select a step | The entity stays | As before. If the path is too long for the graph, the part with this step appears |
| Hide distances | An affected entity stays. An object between stays as long as a visible path leads through it | As before for an affected entity, otherwise all paths |
| Change the target | Stays only if the new target affects the entity as well | As before if the selection stays, otherwise all paths |

The analysis reports [one shortest path](impact-analysis.md) per affected entity. Alternative paths are outside the visualization.

## Change of the target

Changing the target immediately updates counters, the entity list and paths, and clears the previous graph while arranging the new one. Layout errors appear in the graph area. The list and path evidence remain available.

## List and filters

The list on the left groups the affected entities by distance. The search finds names and identifiers, and `Enter` selects the first result. **Selected path** reduces the graph to one path.

The `D0` to `D4` buttons filter entities by distance. A filtered entity required by a visible path remains in the graph with a dashed border and the label "Hidden, but on the path".

Each view preserves its own filters and selection when the user switches away. Impact also preserves its target.

## Incomplete and empty results

A diagnostic that could hide dependencies makes the result incomplete. The warning above the graph links to these diagnostics.

An empty result states that no dependencies were found in the analyzed sources. When incomplete, it also warns that affected entities may be missing.

## Large results

For paths requiring more than 150 objects, the explorer shows up to 25, prioritizing the selected path and then the nearest entities whose complete paths fit. A path longer than 24 steps is shown in segments. Select a step to reveal its segment and keep its endpoint in the viewport after layout. When several steps are selected in quick succession, the latest selection takes precedence. The graph reports how many objects are hidden. See [Graph projection](graph-projection.md#large-graphs).

The list, counters and evidence cover the full result. For a segmented path, selecting an early step can hide the affected entity at its end. That entity remains selected. Select its final step to return to it.

## Control numbers

Step counts include dependencies across all paths. Tests verify these counts against CLI reports.

| Target in Northstar Parts | Affected | Max depth | Steps | Different dependencies |
|---|---|---|---|---|
| `column:CUSTOMERS.CREDIT_LIMIT` | 9 | 4 | 20 | 8 |
| `column:CUSTOMERS.CURRENT_BALANCE` | 9 | 4 | 20 | 8 |
| `program:CREDITCHK` | 6 | 3 | 11 | 6 |
| `procedure:CREDITCHK.LOADLIMIT` | 7 | 3 | 11 | 6 |
| `column:STOCK.AVAILABLE` | 5 | 4 | 13 | 5 |
| `file:credit.rpgleinc` | 6 | 3 | 11 | 6 |
| `program:EDIIMPORT` | 0 | 0 | 0 | 0 |

The 44 results contain 195 affected entities and 367 dependency steps in total. All are complete and four are empty. The first result contains 10 objects, 8 arrows and one ownership link.

`tests/e2e/impactReports.spec.ts` selects every affected entity of these 44 results and of the 127 results of the [reference samples](../samples/rpgle/README.md) in the browser and compares counts, paths, source locations and completeness with CLI output.
