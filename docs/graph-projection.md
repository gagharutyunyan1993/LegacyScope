# Graph Projection

The [explorer](../frontend/README.md) shows a report as a graph. This document defines how the entities and dependencies of a report become objects and connections on the screen. The code is `frontend/src/graph/projection.ts`. The third view, Impact, has [rules of its own](visual-impact-analysis.md).

A projection is a pure function of the report and the view. The view consists of the mode, the visible categories of objects and the visible types of dependencies. The report never changes, and the same input gives the same result, in the same order.

## Terms

| Term | Meaning |
|---|---|
| Dependency | An entry of `dependencies` in the report, with its identifier and evidence |
| Object | A card in the graph. It stands for one entity, and in the overview also for its parts |
| Connection | An arrow from one object to another. It contains one or more dependencies |
| Ownership | The relation between a program and its procedure, or a table and its column. **It is not a dependency** and is never counted as one |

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

1. **Objects.** All entities that the mode shows as objects and whose category is visible.
2. **Filter.** A dependency stays if its type is visible and if there are objects for its source and its target.
3. **Grouping.** Dependencies with the same two objects become one connection. It keeps the original dependencies in the order of the report.

The filter comes before the grouping. If only `UPDATES` is visible, the number on an arrow counts only updates.

### Internal dependencies and recursion

In the overview, a call of an own procedure leads from an object to itself. An arrow would look like recursion, so there is none. The inspector lists these dependencies as internal calls of the program.

Real recursion stays visible: a dependency is only internal if its target is a *part* of the object, not the object itself.

| Dependency | Overview | Detailed |
|---|---|---|
| Program calls its own procedure | Internal | Connection |
| Procedure calls itself | Internal | Connection of the procedure with itself |
| Program calls itself | Connection of the program with itself | The same |

### Ambiguous dependencies

A connection is ambiguous if at least one of its dependencies has the resolution `AMBIGUOUS`. It has a dashed line and a question mark, for example `2?`. The inspector shows the resolution of each dependency.

### Change of the mode

The filters stay as they are. A selected connection can be divided in the other mode, or become a part of a larger one. One of its dependencies decides which connection is selected then:

1. the dependency that the user chose, for example in the search, if it is visible;
2. otherwise the first visible one in the order of the report;
3. if the filters hide all of them, the chosen or the first one. The inspector then says that the graph does not show this connection.

A dependency is visible if the filters show its type and the objects at both ends in the new mode. If it is internal there, its program is selected.

| Selected in the overview | Filter | Selected in the detailed mode |
|---|---|---|
| `CREDITCHK` → `CUSTOMERS`, with `dep:4` to `dep:7` | None | `LOADLIMIT` → `CREDIT_LIMIT` (`dep:4`) |
| The same | Without `READS` | `LOADLIMIT` → `ID` (`dep:7`) |

## Control numbers

The unit tests compare these numbers with reports of the real program.

| Northstar Parts | Objects | Connections |
|---|---|---|
| Overview | 15 | 16 |
| Overview with copybooks | 17 | 25 |
| Detailed | 42 | 62 |
| Detailed with copybooks | 44 | 71 |

With copybooks, both modes contain all 78 dependencies. In the overview, 5 of them are internal.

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

ELK places the objects from left to right in layers and leads the lines around them. The labels are placed afterwards: each one gets the first free place on its line, beginning with the middle of the longest part.

The layout depends on the objects and on all their connections, but not on the filter for types of dependencies. So objects stay where they are if the user changes this filter, and also if something is selected. Another mode, other categories or another report need a new layout, and the view of an impact has its own. Objects that the user moved go back to their places then.

A graph belongs to one report and one mode. After a change of the mode, the old graph is gone at once, because the same object can stand for something else in the other mode. The inspector does not wait for the new graph. If a layout fails, the page says so and shows no graph.

After a change of the filters or of the neighborhood, the page does not have to wait. Until the new layout is ready, it shows the part of the new graph that already has a place: hidden objects and dependencies are gone at once, and new objects appear with the layout. So everything that the user can select is also in the inspector. If nothing of the new graph has a place yet, the page says that it is arranging the graph.

After every new layout, the graph fits into its area. If the selected object, or the source of the selected connection, would be outside, the graph moves to it. A request to show an object, for example from the search, waits for the current layout and is carried out once. After that, only the user moves the graph.

## Large graphs

A graph with more than 150 objects or 400 connections cannot be read. The explorer then shows the neighborhood of one object: everything within one or two steps, in both directions, up to 25 objects. The nearest objects come first, and among those the first in the order of the projection.

At the beginning, the center is the object with the most connections. An object that is chosen in the explorer or in the search becomes the new center. The first picture has a zoom of at least 50 %, so names stay readable, and **Fit** shows all of it. The page says how many objects there are, how many are hidden and how many direct neighbors were left out.

If a connection is selected and the mode changes, one of its ends becomes the center and the other one is always shown.

This limits only the picture. The search, the explorer and the inspector always use the whole report.
