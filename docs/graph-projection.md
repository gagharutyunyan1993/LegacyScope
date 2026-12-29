# Graph Projection

The [explorer](../frontend/README.md) projects report entities and dependencies into graph nodes and connections. Overview and Detailed projections live in `frontend/src/graph/projection.ts`. See [Visual impact analysis](visual-impact-analysis.md) for the Impact view.

Projection is a pure function of the report, display mode, enabled entity categories and enabled dependency types. It preserves report data and produces a deterministic order.

## Terms

| Term | Meaning |
|---|---|
| Dependency | A report entry in `dependencies` with an identifier and source evidence |
| Object | A graph card representing an entity and, in Overview, its members |
| Connection | An arrow between objects representing one or more dependencies |
| Ownership | The relation between a program and its procedure, or a table and its column. Excluded from dependency counts |

## Modes

| | Overview | Detailed |
|---|---|---|
| Program, table | Object | Object |
| Procedure | Part of its program or copybook | Object |
| Column | Part of its table | Object |
| Copybook | Object, hidden by default | Object, hidden by default |
| External program or procedure | Object with its own mark | Object with its own mark |
| Variable | Only in the inspector | Only in the inspector |
| Ownership | Not shown | Dotted line without an arrow |

An external procedure has no owner, so it is an object in both modes. Files that are neither programs nor copybooks have no dependencies and are only listed with their [diagnostics](data-model.md#diagnostic-codes).

## Steps

1. **Objects.** Include entities visible in the mode and category filters.
2. **Filter.** Keep dependencies with an enabled type and visible source and target objects.
3. **Grouping.** Combine dependencies with identical endpoints into one connection, preserving report order.

Connection counts reflect filtering. With only `UPDATES` enabled, a label counts updates alone.

### Internal dependencies and recursion

In Overview, a call to a procedure owned by the same program is grouped within the program. Its inspector lists the dependency as an internal call.

A direct call to the program itself remains a recursive connection. A dependency is internal when its target is a member of the projected object.

| Dependency | Overview | Detailed |
|---|---|---|
| Program calls its own procedure | Internal | Connection |
| Procedure calls itself | Internal | Connection of the procedure with itself |
| Program calls itself | Connection of the program with itself | The same |

### Ambiguous dependencies

A connection containing an `AMBIGUOUS` dependency uses a dashed line and a question mark in its count label, such as `2?`. The inspector shows the resolution of each dependency.

### Change of the mode

Switching modes preserves filters. A selected connection may split or merge. The following priorities determine its selection in the new mode.

1. the dependency that the user chose, for example in the search, if it is visible;
2. otherwise the first visible one in the order of the report;
3. if the filters hide all of them, the chosen or the first one. The inspector then says that the graph does not show this connection.

A dependency is visible if the filters show its type and the objects at both ends in the new mode. If it is internal there, its program is selected.

| Selected in the overview | Filter | Selected in the detailed mode |
|---|---|---|
| `CREDITCHK` → `CUSTOMERS`, with `dep:4` to `dep:7` | None | `LOADLIMIT` → `CREDIT_LIMIT` (`dep:4`) |
| The same | Without `READS` | `LOADLIMIT` → `ID` (`dep:7`) |

## Control numbers

Unit tests verify these counts against CLI reports.

| Northstar Parts | Objects | Connections |
|---|---|---|
| Overview | 15 | 16 |
| Overview with copybooks | 17 | 25 |
| Detailed | 42 | 62 |
| Detailed with copybooks | 44 | 71 |

With copybooks enabled, both modes include all 78 dependencies. Overview presents five as internal calls.

| Reference sample, detailed with copybooks | Objects | Connections | Dependencies |
|---|---|---|---|
| `01-basic` | 1 | 0 | 0 |
| `03-program-calls` | 6 | 5 | 6 |
| `04-copybooks` | 14 | 11 | 11 |
| `05-embedded-sql` | 25 | 23 | 34 |
| `06-native-files` | 14 | 11 | 12 |
| `08-circular-dependencies` | 6 | 8 | 8 |
| `10-ambiguous-references` | 21 | 17 | 18 |
| `11-order-demo` | 7 | 6 | 6 |

## Layout

ELK lays out nodes in layers from left to right and routes connections around them. Labels use the first available position on their connection, starting at the midpoint of its longest segment.

Layout uses every connection between visible objects, regardless of the enabled dependency types. Selection and type filters preserve node positions. Changing the mode, entity categories or report triggers a new layout and resets manual positions. Impact has its own layout.

Each graph belongs to a report and mode. Switching mode immediately clears the previous graph while the inspector updates. Layout failures display an error and clear the graph.

While recalculating a filtered graph or neighborhood, the explorer renders only currently visible objects that have coordinates. Hidden objects and dependencies disappear immediately. New objects appear after layout. All selectable objects match the current inspector. If no coordinates are available, the graph shows a loading message.

After layout, the graph fits its viewport and moves to the selected node or the source of the selected connection if needed. Requests to reveal a node, including those from search, wait for the current layout and execute once. Manual panning remains until the next layout or reveal request.

## Large graphs

For graphs with more than 150 objects or 400 connections, the explorer displays a neighborhood of up to 25 objects within two steps in either direction. It prioritizes nearest objects and uses projection order to break ties.

Initially, the center is the object with the most connections. Select an entity in the explorer or search to change the center. Initial zoom is at least 50% to keep names readable. Choose **Fit** to show the entire neighborhood. The page says how many objects there are, how many are hidden and how many direct neighbors were left out.

If a connection is selected and the mode changes, one of its ends becomes the center and the other one is always shown.

Search, the entity list and the inspector continue to use the full report.
