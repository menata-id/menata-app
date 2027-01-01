# 007. Composable Runtime Architecture

> This document defines the architectural direction for evolving Menata Runtime from a
> View-oriented metadata runtime into a **Composable Application Runtime**.
>
> It is an architectural specification, not a rewrite plan. Existing Runtime Model concepts,
> capability registry entries, conformance discipline, Process Overlay compilation, and the
> current server-rendered implementation remain valid. New mechanisms should extend and unify them
> rather than replace them.
>
> Status: Draft v0.4 — adds **Composable Execution Planner** as a first-class execution boundary to
> make composition cost, dependency sharing, batching, and bounded physical work explicit.
> Previously v0.3 — evidence chain and terminology reconciliation (2026-09-11): §14 renamed to
> Static Component Registry with an explicit non-dynamic-dispatch statement; §40 replaced with a
> claim-by-claim citation matrix distinguishing PROVEN (implemented, conformance-cited) from
> PROPOSED (an architectural target, not yet built); a Tier-1-semantics note added below;
> cross-linked to a Tier-3 blueprint. Previously v0.2 — bounded-component rule,
> composition-cycle rejection, composition cost budget, two admission-gate questions added.
>
> > **What Tier 1 status means for this document.** Tier 1 in this repository means *normative
> > architectural direction and constraint*, not a certification that every mechanism described
> > here is built or proven — §41 (Open Research Questions) and §42 (Recommended Next Studies)
> > already concede that much of this is still a hypothesis. Every substantive claim in §40 below
> > is marked **PROVEN** (implemented here and cited to a file or a conformance test in this
> > repository), **PARTIAL**, or **PROPOSED** (an architectural target not yet built).
> >
> > **A PROPOSED row is an anti-overclaim device, not permission withheld.** It stops a reader treating
> > this document's mention of a mechanism as evidence the mechanism exists. It does not mean the
> > mechanism must wait: `docs/concepts/capability-lifecycle.md` §2's A1–A5 gate governs **new capabilities**, while
> > architecture this document has already settled is awaiting *sequencing*, not evidence. Reading
> > PROPOSED as a veto stalled three phases of work on 2026-09-30.
>
> **Where the "how" lives, in this repository.** This document answers *what the architecture must be* —
> the model, contracts, invariants and boundaries. The original cited a Tier-3
> `composable-runtime-blueprint.md` for *how the runtime gets there*; **that document is not in this
> repository**, and the role is filled here by three: `docs/concepts/capability-lifecycle.md` (admission, definition
> of done, NFR gates, extension architecture), `docs/capabilities.md` (what is built right now, with each
> Built row's proof), and `ROADMAP.md` (`## Shipped` / `## In progress` / `## Planned`).

---

# 1. Purpose

Menata Runtime already provides a metadata-driven, declarative runtime in which applications are
realized from Runtime Metadata. The Runtime Model is composable at the artifact level: Machines,
Views, Events, Constraints, Permissions, Pages, Services, APIs, Navigation, and Shared Resources
have distinct responsibilities and stable identities.

The next architectural problem is deeper composition:

```text
Data
  → Query
  → Projection
  → Context
  → Composition
  → Component / Layout / View
  → UI IR
  → Execution Planning
  → Renderer
```

The objective is to make composition a **universal runtime abstraction** across three dimensions:

1. **Data composition** — reusable semantic datasets, queries, projections, relations, measures,
   dimensions, and expressions.
2. **UI composition** — generic layouts, components, views, static content, bindings, slots, and
   nested experiences.
3. **Behavior composition** — reusable events, actions, constraints, permissions, and process
   primitives.

The runtime then compiles these declarations into efficient execution and rendering plans.

The architectural goal is:

> **High composability without sacrificing deterministic execution, security, or performance.**

---

# 2. Scope

This document governs the architecture of:

- Runtime Model evolution related to composition;
- semantic data and query abstractions;
- data projection and View Model concepts;
- generic UI composition;
- component and layout resolution;
- context and binding;
- intermediate representations (IR);
- query and render planning;
- **composable execution planning, cost governance, dependency sharing, batching, and bounded physical work**;
- caching and physical execution choices;
- renderer independence;
- capability-admission rules for new UI/data constructs.

This document does not redefine:

- Business Knowledge;
- the Menata Language as a business-language specification;
- workspace isolation and governance rules;
- existing event/constraint/permission semantics;
- deployment topology;
- the existing capability registry and conformance ratchet.

Those mechanisms remain authoritative where they already define behavior.

---

# 3. Architectural Position

Menata Runtime should evolve from:

```text
Machine
  └── View
        └── Renderer
```

toward:

```text
                         Runtime Metadata
                                │
                                ▼
                           Normalizer
                                │
             ┌──────────────────┼──────────────────┐
             ▼                  ▼                  ▼
         Domain IR           Data IR             UI IR
             │                  │                  │
      Machine / Event      Dataset / Query      Page / Layout
      Constraint           Projection           Component
      Permission           Expression           Binding
             │                  │                  │
             └──────────────────┼──────────────────┘
                                ▼
                        Execution Compiler
                                │
                ┌───────────────┴───────────────┐
                ▼                               ▼
       Composable Execution               Render Plan
            Planner                            │
                │                             ▼
        ┌───────┼────────┐                Renderer
        ▼       ▼        ▼
    shared   batched   bounded
    work      work     work
        │       │        │
        └───────┼────────┘
                ▼
        Physical Execution
                │
                ▼
             Database
```

The key architectural principle is:

> **Metadata expresses semantic intent. Runtime compilation determines physical realization.**

A declarative component must not need to know whether its data is served by a JSONB query,
an expression index, a generated column, a cache, or a materialized representation.

Likewise, a Dataset must not know whether it is rendered as a table, card, chart, API response,
CSV export, or another supported representation.

---

# 4. Design Principles

## 4.1 Composition over Specialization

A new application requirement should first be attempted as a composition of existing primitives.

A new specialized capability is justified only when composition cannot express the requirement
without introducing semantic ambiguity, unsafe behavior, excessive complexity, or unacceptable
runtime cost.

```text
Existing primitives
      ↓
Can they compose the requirement?
      │
   yes │ no
      │   │
      ▼   ▼
 compose  introduce a generic primitive
             │
             ▼
      specialized capability
      only when semantically unique
```

## 4.2 Semantic over Visual

Metadata should express semantic intent rather than implementation-level styling.

Prefer:

```text
metric
record
collection
section
stack
split
status
person
money
```

over:

```text
<div>
CSS classes
pixel offsets
framework-specific widget names
```

## 4.3 Data over View Coupling

Presentation must consume a semantic data contract rather than directly owning a private query
language whenever the data is reusable.

## 4.4 Projection over Retrieval

Components should request the smallest projection needed for rendering or execution.

The runtime should avoid loading entire records when only a small projection is required.

## 4.5 Runtime-Owned Physical Execution

Metadata defines logical intent. The runtime chooses:

- SQL strategy;
- index usage;
- cache strategy;
- materialization strategy;
- batching;
- parallelism;
- renderer implementation;
- **dependency sharing and physical operation boundaries**.

## 4.6 Determinism

Equivalent metadata must compile to semantically equivalent plans.

Plan construction must not depend on map iteration order, incidental database ordering, renderer
side effects, or non-deterministic capability discovery.

## 4.7 Stable Identity

Datasets, projections, components, layouts, bindings, and other addressable runtime artifacts
must have stable identity where they are persisted or referenced.

## 4.8 Reference over Duplication

Reusable semantic definitions should be referenced by identity instead of copied into multiple
Views or Components.

## 4.9 Security Before Optimization

Permission scoping is part of the logical data plan. It must be applied before aggregation,
projection, caching, and rendering. A cache must never widen the scope of a result.

## 4.10 Server Economy

The composable architecture must remain compatible with Menata's single-binary, modest-server,
server-rendered operating model. Flexibility must not imply an always-on client framework or a
large mandatory dependency graph.

## 4.11 Logical Composition, Physical Economy

Logical composability MUST NOT imply one physical operation per logical node.

The runtime SHOULD minimize physical work by:

- sharing compatible dependencies;
- deduplicating equivalent requests;
- batching compatible operations;
- pushing work down to the database when cheaper and safe;
- bounding concurrent work;
- reusing compiled and immutable execution plans;
- selecting asynchronous execution for work that exceeds interactive budgets.

The desired invariant is:

> **Many logical components, as few physical operations as the semantics permit.**

---

# 5. Composition Model

Composition is defined across a **tree of experience nodes plus a graph of semantic/data
references**. The distinction is intentional:

```text
Experience structure                 Semantic dependency
--------------------                 -------------------
Page                                 Component A ──→ Dataset X
  └── Layout                         Component B ──→ Dataset X
       ├── Component                 Component C ──→ Dataset Y
       └── View                      Dataset Y ──→ Relation Z
```

The UI composition tree determines ownership and rendering order. References create reusable
connections between independently-owned runtime artifacts. Cycles in the experience tree are
invalid; semantic reference cycles are valid only where the referenced capability explicitly
supports them and must not cause unbounded evaluation.

At minimum, the runtime should recognize these composition domains:

```text
Domain
 ├── Machine
 ├── Field
 ├── Event
 ├── Constraint
 └── Permission

Data
 ├── DataSource
 ├── Dataset
 ├── Relation
 ├── Dimension
 ├── Measure
 ├── Projection
 ├── Expression
 ├── Filter
 ├── Sort
 └── Query

Experience
 ├── Page
 ├── Layout
 ├── Section
 ├── Component
 ├── View
 ├── Slot
 ├── Binding
 └── Static Content

Behavior
 ├── Action
 ├── Event
 ├── Trigger
 ├── Constraint
 └── Process
```

These are logical concepts. The concrete serialization and storage representation may evolve.

---

# 6. Domain Plane

The existing Domain Plane remains the source of business capability semantics.

```text
Machine
 ├── Fields
 ├── Events
 ├── Constraints
 ├── Permissions
 └── Views
```

The composable architecture does not replace Machine. Machine remains the primary realization
unit for a business capability.

A Machine is a valid source for Data definitions, but a Data definition may intentionally expose
only a projection of that Machine.

A Machine is therefore not itself a UI data model.

---

# 7. Data Plane

The Data Plane is the architectural layer that decouples data semantics from presentation.

## 7.1 DataSource

A DataSource identifies the logical origin of data.

Initial source kinds may include:

- Machine records;
- another Dataset;
- a declared relation;
- a runtime service source where explicitly supported.

Example:

```yaml
source:
  machine: mch_purchase_request
```

## 7.2 Dataset

A Dataset is a named, reusable semantic data definition.

It describes what data is available without specifying how a particular component renders it.

Example:

```yaml
dataset:
  id: purchase_requests
  source:
    machine: mch_purchase_request

  dimensions:
    - id: status
      field: fld_status

  measures:
    - id: request_count
      aggregate: count

    - id: total_amount
      aggregate: sum
      field: fld_amount
```

A Dataset is the preferred shared data contract for reports, dashboards, tables, cards, charts,
exports, APIs, and other consumers that need the same semantic data.

### Dataset ownership and scope

Reusable Datasets must have an explicit ownership/scope model. The initial architecture recognizes
three useful scopes:

```text
Workspace Dataset
      ↓
Application Dataset
      ↓
Machine-local / View-local query
```

A reusable Dataset should be promoted to the narrowest scope that satisfies all consumers. A
View-local query does not need a persisted Dataset identity merely because it happens to contain a
query. Conversely, a Dataset that is shared across Views, APIs, reports, or applications should
have stable identity and explicit ownership.

Dataset definitions must not contain renderer-specific properties. Renderer choices belong to the
Experience Plane.

## 7.3 Dimension

A Dimension identifies a grouping, labeling, or categorical axis of a Dataset.

Examples:

- status;
- region;
- customer;
- month;
- category.

Dimensions should retain semantic identity independent of renderer.

## 7.4 Measure

A Measure is a named calculation over the Dataset.

Initial aggregate vocabulary may include:

- count;
- sum;
- avg;
- min;
- max;
- count_distinct.

Derived measures may use expressions such as ratio, difference, or percentage where the expression
engine can prove bounded and deterministic evaluation.

## 7.5 Relation

A Relation describes a reusable association between data sources.

Relations should reuse existing Machine reference semantics rather than inventing a second
relationship identity.

A relation may be compiled to a join, semi-join, lookup, or other physical strategy.

## 7.6 Projection

A Projection describes the exact semantic shape consumed by a renderer or downstream runtime
operation.

Example:

```yaml
projection:
  - id: title
    source: fld_number
    semantic_type: title

  - id: requester
    source: fld_requester
    semantic_type: person

  - id: amount
    source: fld_amount
    semantic_type: money

  - id: status
    source: fld_status
    semantic_type: status
```

Projection is not just a field selection. It establishes a stable semantic contract between Data
execution and presentation.

## 7.7 Filter

Filters select records or aggregate groups according to a bounded expression language.

Existing field/operator filter forms remain valid as syntax sugar and may compile to the common
expression representation.

## 7.8 Sort

Sort describes logical ordering. Physical execution determines whether an index, database sort,
or another strategy is used.

## 7.9 Pagination

Pagination is part of the Data Plane because it determines how much data is retrieved, not how it
is visually presented.

The runtime should preserve the current capability that prevents unbounded list retrieval.

---

# 8. Query Model

The Query Model is the executable logical representation of a data request.

A logical query should be representable as:

```go
DataQuery {
    Source
    Projection
    Filter
    GroupBy
    Measures
    Sort
    Limit
    Offset
    Parameters
}
```

This is an architectural abstraction, not a requirement that the current Go structs use this exact
shape.

## 8.1 Query Composition

A Query may be composed from reusable Dataset definitions plus local predicates, projections,
and parameters.

Example:

```text
Dataset: purchase_requests
        +
Filter: status = Submitted
        +
Projection: number, requester, amount
        +
Sort: amount desc
        ↓
Logical Query
```

## 8.2 Query Normalization

Before execution, the runtime normalizes equivalent forms into a canonical logical representation.

Normalization should:

- resolve references;
- merge compatible predicates;
- remove redundant projections;
- preserve permission predicates;
- validate data types;
- determine required fields;
- canonicalize parameter names;
- produce stable plan identity.

## 8.3 Query Pushdown

The runtime should push computation to the database when it is:

- semantically equivalent;
- supported by the target database;
- cheaper than in-process evaluation;
- safe under the permission model.

Simple filters and aggregates should normally execute in SQL rather than after full retrieval.

## 8.4 Query Cost Awareness

The planner should distinguish at least:

```text
P1 interactive read
P2 interactive write
P3 heavy read
P4 asynchronous
P5 boot/reload
```

The existing NFR performance classes remain the governing budget model.

---

# 9. Expression Layer

Expressions are a shared semantic primitive used by:

- computed values;
- constraints;
- event conditions;
- view filters;
- Dataset filters;
- conditional visibility;
- action values;
- derived measures.

A single bounded expression model should replace proliferation of independent mini-languages.

## 9.1 Expression Safety

Expressions must be:

- deterministic;
- bounded;
- side-effect free;
- incapable of I/O;
- incapable of arbitrary code execution;
- statically validated before execution.

## 9.2 Allowed Context

The initial runtime context may expose only explicitly declared values such as:

```text
record
old
current_user
today
now
parameters
```

Access outside this context must fail closed.

## 9.3 Evaluation Strategy

The same expression may be evaluated:

```text
in process
```

or pushed down:

```text
into SQL
```

when equivalence can be proven.

The expression compiler should therefore expose both a logical AST and an execution capability
assessment.

---

# 10. View Model and Binding

A component should not consume raw records by default.

Instead:

```text
Query
 ↓
Projection
 ↓
View Model
 ↓
Component
```

The View Model is the runtime materialization of the semantic projection plus contextual values
needed by a component.

Example:

```text
RecordSummary
 ├── title
 ├── subtitle
 ├── status
 ├── avatar
 ├── href
 └── actions
```

The component does not need to know whether `status` came from a field, an expression, or a
joined relation.

---

# 11. Context and Scope

Composable experiences require a formal context propagation model.

## 11.1 Context

Context is the set of values available to a node during compilation and rendering.

Initial context domains may include:

```text
page
route
parameters
current_user
workspace
record
parent_record
selection
query_result
variables
```

## 11.2 Scope

Context is resolved through lexical runtime scopes.

A conceptual scope chain is:

```text
Page Scope
   ↓
Section Scope
   ↓
Collection Scope
   ↓
Record Scope
   ↓
Field Scope
```

A child can consume parent scope values only when that binding is explicitly permitted.

## 11.3 Binding

Binding connects a component input to a context or semantic data value.

Examples:

```yaml
binding:
  value: context.record.name
```

or:

```yaml
binding:
  dataset: customer_summary
  value: measure.revenue
```

Bindings must be statically resolvable where possible.

---

# 12. Experience Plane

The Experience Plane expresses how a user experience is assembled.

## 12.1 Page

A Page is an experience root. It should not own business logic.

## 12.2 Layout

Layout is a generic spatial composition primitive.

Initial generic layouts may include:

```text
stack
row
columns
grid
split
tabs
panel
section
```

Layout should accept arbitrary compatible children.

The runtime should not require separate layout concepts such as `DashboardLayout`,
`DetailLayout`, or `FormLayout` when their behavior can be expressed through generic primitives.

## 12.3 Component

A Component is a reusable semantic presentation primitive.

Examples:

```text
RecordSummaryCard
ActivityFeed
Metric
Collection
Record
Field
ActionBar
StatusBadge
Avatar
```

Components should be named for reusable semantic or structural identity rather than one business
case.

### Component boundedness

A Component MUST expose a bounded semantic contract. It MUST NOT become "generic" merely by
accepting arbitrary properties or silently performing arbitrary data access.

A component may declare:

- inputs;
- data requirements;
- child slots;
- bindings;
- actions/events;
- accessibility semantics;
- renderer implementation.

A Component MUST NOT silently acquire additional business data that is not represented by its
contract.

Generic composition is achieved by combining bounded components, not by creating an unbounded
`GenericComponent` escape hatch.

## 12.4 View

View remains a supported abstraction but changes in architectural position.

A View should be understood as a **precomposed or domain-oriented experience/data presentation
contract**, not the only way UI is composed.

Examples:

```text
list
form
detail
calendar
board
report
```

Existing View types remain valid. New capabilities should prefer composition before introducing a
new View type.

**Normative rule:** a View MUST NOT be required as the universal composition primitive. A requirement
that can be expressed using Page, Layout, Component, Binding, Dataset, Projection, and Static Content
should not require a new ViewType solely because the current renderer dispatch is View-oriented.

## 12.5 Slot

A Slot is a named composition point into which compatible child nodes may be inserted.

Slots enable a component to expose controlled extension points without exposing its internal
implementation.

Example:

```text
RecordPage
 ├── header
 ├── summary
 ├── body
 └── actions
```

## 12.6 Static Content

Static content should be a first-class composable node when a page needs to combine explanatory
text or visual material with structured data.

Examples:

- heading;
- paragraph;
- image;
- link;
- callout;
- divider.

Static content does not imply arbitrary HTML or a code hatch.

---

# 13. Component Contract

A component should declare a contract similar to:

```text
Component
 ├── identity
 ├── inputs
 ├── data requirements
 ├── child slots
 ├── actions/events
 ├── accessibility semantics
 └── renderer implementation
```

A component must not silently execute unrelated business queries.

Its data requirements must be resolvable from declared bindings and datasets.

Component contracts should be versionable. Breaking contract changes require explicit compatibility
handling rather than silently changing the meaning of existing metadata.

---

# 14. Static Component Registry (Component Registry Seam)

> **Not a dynamic mechanism.** The Component Registry is a compile-time or statically assembled
> registry seam. It is **not** a client-side interpreter, a dynamic plugin loader, or a runtime
> extension mechanism. `prototype/objectstack/docs/composable-view-proposal-reconciliation.md` §4
> already rejected that shape structurally — a dynamic runtime dispatcher exists to let a client
> receive and safely interpret *arbitrary* metadata at runtime, the exact situation ObjectStack's
> React console is in and this server-rendered runtime is not (`app/ARCHITECTURE.md`'s client-side
> JS policy). §9.1/§10 of the same document reaffirmed that verdict twice more. What follows names
> a *single identifiable seam* for a fixed, closed set of component types — the same shape
> `docs/concepts/capability-lifecycle.md` §4 already calls a "compile-time registry seam" for field/action/view
> types — not a second, competing extension mechanism.

A static component registry is the preferred long-term dispatch seam for new generic components,
replacing accumulating business-specific `switch` statements scattered across handlers with one
identifiable resolution point.

Conceptually:

```text
component type (closed, known at compile time)
      ↓
contract / schema
      ↓
validator
      ↓
resolver
      ↓
renderer
```

The first implementation may use a statically compiled registry (a Go map or compiler-checked
switch, resolved and validated at load/compile time); dynamic plugin loading is not a requirement
and is not the target — extension still means adding Go code and recompiling, per
`docs/concepts/capability-lifecycle.md` §4, exactly as it already does for field/action/view types today.

The registry is responsible for discovering how a component type is implemented. It must not own
business authorization decisions, and it must not accept a component `type` string that wasn't
compiled into the runtime.

Existing `templ` functions may remain behind registered components during migration.

---

# 15. UI Intermediate Representation

The UI IR is the normalized internal representation of a composed experience.

Conceptually:

```go
UINode {
    Kind
    Identity
    Properties
    Bindings
    Children
    Slots
    Actions
    Conditions
}
```

The actual Go representation may differ.

UI IR represents an **experience tree**. Shared datasets, projections, actions, and other semantic
artifacts remain references and are not recursively copied into every node.

## 15.1 UI Compilation

The UI compilation pipeline should be:

```text
Runtime Metadata
      ↓
Parse
      ↓
Validate
      ↓
Resolve references
      ↓
Normalize
      ↓
Build UI IR
      ↓
Bind context
      ↓
Resolve Data requirements
      ↓
Build Render Plan
      ↓
Renderer
```

## 15.2 UI IR Responsibilities

UI IR should encode:

- composition hierarchy;
- semantic component types;
- layout relationships;
- stable identities;
- resolved bindings;
- conditional visibility;
- action references;
- data requirements.

UI IR should not embed HTML, CSS framework classes, SQL, or database-specific implementation.

## 15.3 Composition validity

The compiler MUST reject:

- cyclic experience trees;
- unresolved required child references;
- slot/type mismatches;
- bindings outside the permitted scope;
- recursion that exceeds the configured composition depth limit.

The compiler SHOULD detect duplicate or unnecessary data dependencies before render planning.

---

# 16. Data IR

Data IR is the normalized semantic representation of a data requirement.

Conceptually:

```text
Data IR
 ├── Source
 ├── Projection
 ├── Filter
 ├── Relation
 ├── GroupBy
 ├── Measure
 ├── Sort
 ├── Parameters
 └── Security Scope
```

The Query Planner consumes Data IR and produces a physical execution plan.

Data IR is logical. It MUST NOT expose database-specific storage or index choices to metadata
authors.

---

# 17. Execution Plan

The runtime should distinguish logical intent from physical execution.

```text
Data IR
   ↓
Logical Query Plan
   ↓
Cost / Capability Analysis
   ↓
Physical Query Plan
```

A physical plan may select:

```text
live SQL
indexed SQL
cached result
batched query
materialized dataset
in-process evaluation
```

The selected strategy must remain transparent to metadata authors.

Physical plans are runtime-internal artifacts. They MUST NOT become portable Runtime Metadata.

---

# 18. Composable Execution Planner

The **Composable Execution Planner (CEP)** is a first-class runtime boundary between logical
composition and physical execution. Its purpose is to ensure that increasing application
composability does not cause proportional growth in server-side work.

The planner operates on the combined semantic dependencies of the experience rather than treating
each component as an isolated request.

## 18.1 Canonical pipeline

The normative planning pipeline is:

```text
Composition Tree
      ↓
Dependency DAG
      ↓
Logical Execution Groups
      ↓
Cost / Capability Analysis
      ↓
Costed Execution Plan
      ↓
Shared / Batched / Bounded Physical Operations
      ↓
Execution
      ↓
View Models / Render Inputs
```

The execution planner therefore sits **after semantic composition is known and before physical
work begins**.

## 18.2 Composition Tree → Dependency DAG

The composition tree describes experience structure and ownership. The planner must derive a
separate dependency DAG containing data, expression, relation, security, cache, and render-input
dependencies.

Example:

```text
UI tree                         dependency DAG
-------                         -------------
Dashboard                       KPI Revenue ───────┐
 ├─ KPI Revenue                                  │
 ├─ KPI Orders   ─────────────→ Dataset Sales ───┼→ Query A
 └─ Orders Table                                 │
                                                 └→ Projection P
```

Multiple logical consumers MAY point to the same dependency node. The planner MUST use that fact to
avoid redundant physical work where semantics permit.

## 18.3 Dependency identity and equivalence

The planner SHOULD canonicalize dependencies so that equivalent requests have stable identities.
Equivalence SHOULD account for at least:

- source identity;
- security scope;
- normalized filter;
- normalized parameters;
- projection requirements;
- grouping and measures;
- sort/pagination semantics;
- interpreter/metadata version.

Equivalent or safely coalescible dependencies SHOULD be deduplicated before physical execution.

## 18.4 Shared execution

The planner SHOULD detect shared dependencies such as:

```text
Component A ─┐
Component B ─┼→ same Dataset / compatible Query
Component C ─┘
```

and prefer a shared execution result over one request per component when the resulting physical
shape remains within the projection and cardinality constraints.

## 18.5 Batching

Independent or compatible operations SHOULD be batched when batching reduces database round trips,
network overhead, or serialization work without materially worsening latency for interactive work.

Batching MUST respect security scope, transaction semantics, parameter isolation, and database
planner behavior.

## 18.6 Bounded concurrency

The planner MUST treat parallelism as a budgeted resource. It MUST NOT equate "independent" with
"unlimited goroutines or unlimited database queries".

At minimum, planning SHOULD account for:

```text
request concurrency
workspace concurrency
query concurrency
connection-pool capacity
CPU budget
memory budget
```

A plan MAY serialize, batch, or defer work when the cost model predicts that parallel execution
would exceed those budgets.

## 18.7 Costed execution plan

A Costed Execution Plan should expose runtime-estimated cost dimensions such as:

```text
estimated physical queries
estimated rows read
estimated rows returned
estimated bytes materialized
estimated DB time
estimated CPU work
estimated memory
parallelism width
cache opportunities
```

Exact units are implementation-specific. What matters is that physical execution is selected using
a bounded cost model rather than component count alone.

## 18.8 Interactive budget enforcement

The planner MUST distinguish at least the existing execution classes:

```text
P1 interactive read
P2 interactive write
P3 heavy read
P4 asynchronous
P5 boot/reload
```

When a composed operation exceeds an interactive budget, the planner SHOULD choose an explicit
fallback such as:

```text
shared execution
batching
cache
materialization
partial/lazy loading
asynchronous job
clear rejection with diagnostic
```

It MUST NOT silently execute unbounded work merely because the metadata is structurally valid.

## 18.9 Query reuse versus result reuse

The planner should distinguish:

```text
query-plan reuse
execution reuse
result-cache reuse
```

These are different optimization levels. A query may be planned once but still executed multiple
times; multiple consumers may share one execution; a result may additionally be reused from cache.

The planner SHOULD select the cheapest level that remains semantically correct.

## 18.10 Security ordering

Security filtering is part of the logical DAG and MUST precede optimization that could widen data
visibility.

```text
Component
  ↓
Declared data requirement
  ↓
Permission scope / RLS context
  ↓
Logical DAG
  ↓
Costing + optimization
  ↓
Physical execution
```

No deduplication, batch, cache, or shared execution optimization may merge work across incompatible
security scopes.

## 18.11 Failure isolation

A composed plan SHOULD preserve failure boundaries where practical. A non-critical component that
fails or times out SHOULD not necessarily consume the entire request's remaining execution budget
or invalidate unrelated successful work unless the composition contract requires atomic behavior.

## 18.12 Plan immutability and reuse

Once compiled for a particular metadata/interpreter version and stable security-independent logical
shape, plan fragments SHOULD be immutable and safely reusable across requests. Request-specific
context, parameters, and security scope remain runtime inputs.

## 18.13 Planner output is not metadata

Execution plans are physical runtime artifacts. They MUST NOT become user-authored metadata,
because doing so would couple business declarations to current storage, database, or capacity
characteristics.

---

# 19. Query and UI Plan Relationship

UI composition and query execution are different concerns but should be compiled together enough
to eliminate unnecessary work.

Example:

```text
Page
 ├── Metric revenue
 ├── Orders table
 └── Activity timeline
```

could compile to:

```text
UI IR
 ├── Metric → Dataset A
 ├── Table  → Dataset B
 └── Feed   → Dataset C
```

The **Composable Execution Planner** then derives a dependency DAG from those requirements and may
detect reusable sources, compatible filters, shared projections, or opportunities for batching.
The UI metadata remains unchanged.

---

# 20. Security Integration

Security must enter the logical data plan before physical optimization.

Conceptually:

```text
Component request
      ↓
Dataset
      ↓
Permission scope
      ↓
Logical Data Plan
      ↓
Composable Execution Planner
      ↓
Optimization
      ↓
SQL / Cache / Materialization
```

Never:

```text
query all data
      ↓
render
      ↓
trim unauthorized rows
```

Permissions remain owned by the existing authorization architecture. Data Plane composition must
consume permission decisions; it must not redefine authorization semantics.

Cached results must include security scope in their identity.

Example conceptual cache key:

```text
dataset
+ normalized filter
+ normalized parameters
+ permission scope
+ interpreter/version
```

---

# 21. Performance Architecture

Composable UI must not imply unbounded data retrieval or client-side processing.

## 21.1 Projection Pushdown

Only requested fields should be retrieved.

## 21.2 Filter Pushdown

Filters should execute in PostgreSQL whenever safe and beneficial.

## 21.3 Aggregate Pushdown

Measures should execute in SQL rather than materializing raw records whenever the aggregation is
supported.

## 21.4 Index Awareness

Metadata that declares frequently filtered, sorted, grouped, or joined fields should be available
to index management.

This aligns with the existing metadata-driven index direction.

## 21.5 Cache Awareness

Reusable Dataset results may be cached when:

- the result is expensive;
- freshness requirements permit caching;
- permission scope is part of cache identity;
- invalidation is deterministic enough.

## 21.6 Materialization

Large, expensive, stable semantic datasets may eventually use materialized representations.

Materialization is a runtime optimization, not a new semantic data model.

## 21.7 Batch and Deduplicate

The planner should recognize multiple components that request compatible datasets and avoid
redundant queries.

## 21.8 No Mandatory Browser Data Engine

Server-side data filtering, grouping, and authorization remain the default. Browser virtualization
may be added later for rendering efficiency, but it is not a substitute for server-side query
planning.

## 21.9 Composition Cost Budget

The runtime should measure or bound at least:

- composition depth;
- number of resolved nodes;
- number of distinct Dataset requests;
- number of physical queries;
- estimated render work;
- metadata/IR size;
- **estimated execution DAG width and total physical work**.

A composed experience that exceeds configured budgets should fail clearly or degrade through an
explicit runtime policy. It must not silently produce unbounded work.

---

# 22. Physical Storage Strategy

Logical metadata must remain independent from physical storage.

A logical field may be physically realized as:

```text
JSONB value
expression index
stored column
generated column
materialized aggregate
```

The runtime may evolve physical strategy as workload changes without changing business metadata.

This is the preferred path for keeping a metadata-based logical schema while achieving relational
database performance.

---

# 23. Renderer Architecture

A renderer consumes UI IR and resolved View Models rather than raw Runtime Metadata whenever
possible.

Conceptually:

```text
UI IR + View Model
        ↓
Renderer
```

Possible renderers include:

```text
HTML / Templ
REST / JSON
CSV
XLSX
future client renderer
future mobile renderer
```

The existence of multiple renderers must not duplicate the data semantics.

The current server-rendered HTML/Templ renderer remains the reference implementation.

---

# 24. View Types and the Specialization Rule

Existing View types are not deprecated.

However, new design follows this rule:

> **Do not introduce a new ViewType when the requirement can be represented by existing Data,
> Layout, Component, Binding, and Renderer primitives.**

Examples:

```text
calendar
= collection
+ date dimension
+ calendar renderer
```

```text
board
= collection
+ group dimension
+ board renderer
```

```text
card list
= collection
+ card renderer
+ projection
```

```text
dashboard
= page
+ generic layout
+ metric/chart/collection components
```

The implementation may continue exposing convenience View types for compatibility or authoring
simplicity. The runtime should progressively lower them to generic primitives where practical.

---

# 25. Convenience Abstractions

Menata should support **semantic presets**.

A preset is a higher-level declaration that compiles into generic primitives.

Examples:

```text
List View
Detail View
Dashboard View
Approval Page
```

A preset is successful when the runtime can lower it into a common substrate.

This is the same architectural pattern already proven by Process Overlay, where a higher-level
process declaration compiles into Fields, Events, Permissions, Constraints, and Actions.

---

# 26. Compilation and Lowering

Composable Runtime should use a consistent lowering model:

```text
High-level declarative metadata
           ↓
      normalize / validate
           ↓
      generic intermediate model
           ↓
         lower
           ↓
 existing runtime primitives
```

This permits convenience syntax without creating independent execution engines for every feature.

Examples:

```text
Process
  ↓
Events + Permissions + Constraints
```

```text
Dashboard
  ↓
Page + Grid + Components + Datasets
```

```text
Card List
  ↓
Collection + Card Renderer + Projection
```

The execution-specific lowering continues through the Composable Execution Planner before physical
operations are selected.

---

# 27. Capability Admission Gate

Before adding a new capability, the architecture review must ask:

1. Can an existing primitive express it?
2. Can a combination of existing primitives express it?
3. Would one new generic primitive unlock this and other cases?
4. Is the requirement semantically unique enough to justify a new capability?
5. What is the performance cost of its generic form?
6. What conformance proof will demonstrate it?
7. What existing abstraction should the new capability lower into?
8. Will the capability introduce a new business-specific UI primitive or query mini-language?
9. **How does the capability lower into the Composable Execution Planner, and what physical work can it generate?**

A capability should normally be admitted at the lowest useful abstraction level.

---

# 28. Performance Invariants

The following invariants are architectural constraints for the composable runtime:

1. **No logical-node proportionality requirement.** Adding a component MUST NOT imply a one-to-one increase in physical queries or other physical operations when dependencies are compatible and shareable.
2. **No unbounded fan-out.** A composition MUST have bounded execution width and physical work under configured budgets.
3. **No security-unsafe coalescing.** Optimization MUST NOT merge requests across incompatible security scopes.
4. **No full-record-by-default rule.** Data retrieval SHOULD be projection-driven.
5. **No planner bypass for composable data.** Composed data requirements MUST pass through the execution planning boundary before physical execution.
6. **No arbitrary client-side escape.** Server-side authorization, filtering, grouping, and cost controls remain authoritative.
7. **Deterministic planning.** Equivalent logical inputs MUST produce equivalent plan semantics, subject only to explicitly versioned physical strategy changes.
8. **Bounded interactive latency.** Plans classified as interactive MUST remain inside their configured budgets or use an explicit fallback policy.

These invariants are intended to preserve server performance as composition capability grows.

---

# 29. Compatibility and Migration

The introduction of the Composable Execution Planner does not require the immediate replacement of
existing handlers.

A migration path may be:

```text
existing View
   ↓
lower to implicit logical data requirements
   ↓
Composable Execution Planner
   ↓
existing SQL / repository functions
```

This permits performance planning to become a shared runtime concern before all metadata surfaces
become fully composable.

The planner may initially support a narrow closed set of operations and expand only when real cases
and benchmark evidence justify it.

---

# 30. Reference to the Scale Study

The planner operationalizes performance concerns already identified in
`benchmarks/004-scale-architecture-study.md`, including:

- lazy per-workspace metadata loading and cache;
- singleflight cold-load protection;
- batch loading rather than nested metadata queries;
- metadata-driven index awareness;
- per-workspace concurrency limits;
- separate analytics/report execution capacity;
- pagination and bounded result retrieval.

The Composable Execution Planner does not replace those mechanisms. It provides the common planning
boundary through which composable UI/data requirements can consume them without creating a second
performance architecture.

---

# 31. Open Research Questions

The following remain implementation/research questions rather than settled mechanisms:

- how much query coalescing is beneficial before query complexity hurts the database optimizer;
- how to estimate cost accurately for JSONB/expression-index workloads;
- when to batch versus parallelize;
- when to share a broad projection versus execute narrower projections independently;
- how to expose execution diagnostics without coupling metadata to physical plans;
- whether a persistent plan cache is beneficial beyond immutable in-process plans;
- what workload-dependent thresholds should govern interactive-to-async promotion.

These questions should be answered with representative case benchmarks rather than assumptions.

---

# 32. Recommended Next Studies

The next evidence-gathering work should include a **Composable Execution Planner benchmark** with at
least:

1. one component → one dataset;
2. ten components → ten independent datasets;
3. ten components → three shared datasets;
4. one dataset → multiple compatible projections;
5. mixed OLTP + analytics composition;
6. 100 concurrent workspaces with cold and warm metadata caches;
7. security scopes that prevent otherwise-similar requests from being coalesced.

Measure at least:

```text
p50 / p95 / p99 latency
queries / request
physical operations / request
rows scanned / request
rows returned / request
CPU / request
memory / request
DB pool utilization
cache hit ratio
planner/compile time
execution DAG width
```

A benchmark should compare a **naive component-per-query baseline** against planner-enabled
shared/batched/bounded execution. A planner optimization is only accepted when it improves or
preserves the relevant SLOs without changing semantics or security.

---

# 33. Capability Admission Gate (Performance Extension)

For any new composable capability, its admission evidence should include an answer to:

```text
What logical dependency does it add?
        ↓
What DAG nodes does it generate?
        ↓
Can those nodes be shared or batched?
        ↓
What is the worst-case physical fan-out?
        ↓
What budget controls prevent unbounded work?
        ↓
What benchmark proves the chosen strategy is acceptable?
```

A capability that is semantically valid but causes uncontrolled physical fan-out is not complete as
an architectural capability until its execution behavior is bounded.

---

# 34. Status of the Planner

The **Composable Execution Planner is PROPOSED architectural infrastructure**, not a claim that the
full planner already exists in the current implementation.

The current runtime already contains pieces of the required foundation: compiled metadata,
execution classes, query normalization concepts, pagination, cache/index direction, and scale
controls. The planner is the architectural boundary that unifies those mechanisms for composable
execution.

Its implementation must follow the repository's existing evidence and admission discipline. No new
capability is implicitly admitted merely by naming this boundary.

---

# 40. Claim Citation Matrix (PROVEN / PROPOSED)

Every substantive architectural claim this document makes, with its state **in this repository** and a
citation a reader can open. **PROVEN** means implemented here, cited to a file or a conformance test.
**PARTIAL** means part of the claim holds and the rest is named. **PROPOSED** is an architectural target
not yet built — and a PROPOSED row is *not admitted by appearing here*, nor is it forbidden by appearing
here: it is an anti-overclaim device, not permission withheld (`docs/concepts/capability-lifecycle.md` §2 draws that
line, and reading it as a veto stalled three phases of work on 2026-09-30).

**Rewritten 2026-10-02, and the rewrite was the point.** Until then this matrix described a different
repository: it was dated 2026-09-11, its evidence column cited `CAP-` rows, `CR-` gap numbers,
`composable-runtime-blueprint.md` and `internal/metadata/compile.go` — **none of which exist here** — and
it was wrong in both directions. It *over-claimed* "CEL expression evaluation — PROVEN" for a runtime
with no CEL at all, inside the document `CLAUDE.md` tells every reader to consult before any
architectural decision. It also *under-claimed*: Dataset, Relation and Projection were listed PROPOSED
and have shipped. `internal/conformance.TestClaimMatrixCitesRealArtifacts` now holds every file path and
test name below to existing, so this matrix cannot drift back into describing something else.

| Claim / mechanism | Section | Status | Evidence in this repository |
|---|---|---|---|
| Domain model (Machine, Field, Event, Constraint, Permission, Action) | §6 | **PROVEN** | **Since 2026-10-16 an edge may hold until the lines of a record add up (`balanced:`, `behavior.CheckBalance`)**; **since 2026-10-16 an edge may create a schedule of records (`generates:`, the multi-record Action the strategy review named)**; **since 2026-10-16 a date may be computed from a date and days, and an edge may write a date from the clock (`compute: add_days`, `sets:`)**; **since 2026-10-16 a record may be frozen by its parent (`frozen_when:`)**; **since 2026-10-16 a Machine may bound a total over its own records (`ensure:`, `behavior.CheckBounds`)**; **since 2026-10-16 a notification may tell a role or a Group, not only a person (`recipient_role`, `recipient_group_field`)**; **since 2026-10-16 a schedule Event may write a status Field (`set_field`, escalation, with a `guard_not_equals` guard; `internal/web.TestCaseCorpusOnlyAdvances`)**; **since 2026-10-15 a Field may be required only under a condition (`required_when:`) and a date may be derived from a status (`default_from:`)**; **since 2026-10-15 a declared Transition may name who takes it** (`roles:`, `actor_field:`; `authorization.AllowsTransition`, `behavior.MovedTransitions`, `internal/web.TestCaseCorpusOnlyAdvances`). `internal/domain`; loaded and validated by `internal/metadata`; `internal/conformance.TestAppManifestLoads`, `TestMachineFixturesPassProductionValidation` **Record access** (`access:`): who sees a record is declared and applied inside the Store's statements; uploaded files, activity and notifications are not yet covered (`data.TestRecordAccessCoversEveryRead`) |
| Metadata compiles into runtime representations at load, with no source generation | §17, §26; 001 #17 | **PROVEN** (as a general mechanism) | `metadata.Parse` → `Validate` → `Normalize` → stamping (`stampWorkflowRoles`, `ResolveNavigationHeadings`). There is no `compile.go` and no generated application code |
| DataSource, Dataset, Dimension, Measure | §7.1–§7.4 | **PROVEN** (`count`/`sum`/`count_distinct`, and `percentage` as the first derived Measure) | `domain.Dataset`/`Measure`/`KnownAggregates`, `composition.Aggregate`, `metadata.validateDataset`; declared in 18 Machine files |
| Filter, Sort, Pagination over a Dataset | §7.7–§7.9 | **PROVEN** | `select: records` with `where`/`sort`/`limit` (a `where:` takes `all:`, one `any:` OR-group and `is_empty`, K15 2026-10-10; `expression.Predicate.Any`, `data.FieldPredicate.Alternative`, `TestDeclaredPageFilesEachTaskInItsOwnBucket`); `data.ListRecordsSelect`, `composition.SelectDataset`; `limit:` required (§7.9); `conformance.TestPerViewerDatasetsScopeByIdentity` **Board-order sorting (2026-10-19):** a `sort:` key may carry `by:` beside a reference Field (`{field: fld_list, by: sort_order}`), ordering by the *related record's* column (a correlated subquery in the same Workspace; a record pointing at nothing sorts last) -- the Table lists in the board's order. |
| Relation (reusing an existing reference Field) | §7.5 | **PROVEN** | `domain.Relation`, `metadata.validateDatasetRelations`/`validateRelationTargets`, `composition.SelectRelated`, `data.ListRecordsByAny`. **A Relation may carry a `where:` over the child Machine (K15 Dashboard D3, 2026-10-11)**: `$done` and `$today` resolve, nothing else (`metadata.relationWhereIssues`, `composition.relationFilter`, `composition.TestRelationWhereCountsOnlyTheChildrenItKeeps`), and Relations over one child and `via` share one read |
| Projection as a stable semantic contract | §7.6 | **PROVEN** | `card_fields:` + `composition.ProjectCardFields`/`ProjectedByRole`; `conformance.TestRenderingUsesProjectionNotRawValues` (one file left on its ratchet) |
| Card tags (which records tag a record, and how a tag looks, declared on the Machine and the tag Machine) | §7.5, §7.6 | **PARTIAL** | `domain.CardTags`, `metadata.validateCardTags`, `composition.Loader.CardTags`, `data.Store.ListRecordsByIDs`, `rendering.tagChip`; three consumers (the board card, a record's detail page via `composition.Loader.CardTagsFor`, and every records-bound declared page via `composition.DeclaredPage`); Board Settings, the first consumer's sibling, became a declared page on 2026-10-09 and draws each Label as a `Tag` from its own Dataset |
| Parameterised Dataset (`$parameters.<name>` in a `select: records` `where:`) read per record | §7.7, §9.2 | **PARTIAL** (two consumers: per record, and a page's query string) | A page's `?status=` supplies `$parameters.status` to `ds_documents_in_status` (`composition.DeclaredPage`, `TestDeclaredPageTakesItsFilterFromTheQueryString`). Per record: `metadata/activity.yaml`'s `ds_record_activity`, `composition.Loader.RecordExtras`, `TestRecordExtrasShowsOnlyThisRecordsEventsNewestFirst`. The second consumer, a per-Application feed (`ds_activity_feed`), was removed 2026-10-05 with the Activity screen the mockup does not draw; nothing now supplies or declares `$parameters.application` |
| A record's page is designed, or declared unneeded | §10, §12.4 | **PARTIAL** | `record_of:`, `record_page: none` (`domain.Machine.NoRecordPage`), `conformance.TestEveryMachineHasADesignedRecordPageOrSaysItNeedsNone` (shrink-only); the all-Fields page is still served where one is owed |
| People of one record (a team and a manager declared on the Machine) | §20 | **PARTIAL** (one consumer) | `membership:` (`domain.MembershipRule`, `execution.FoundTeam`, the `nav_record_team` screen, `registry.RuntimeAction.Member`, `pending_invites.groups`, `domain.TeamRoot` for who may be named) |
| Completion (which status value is terminal, declared on the Machine) | §7.6 | **PARTIAL** | `domain.Completion`, `metadata.Validate`, `composition.IsComplete`, `experience.ResolveCardDate`; one consumer (the board card's date pill) — the Dashboard's own `done` literal has not migrated |
| Expression evaluation | §9 | **PARTIAL** — bounded comparisons, **not CEL** | `internal/expression`: `Comparison`, `Predicate` (`equals`/`not_equals` plus ordered `lt`/`lte`/`gt`/`gte` on number and date Fields, conjunction). **This runtime has no CEL**, and the row claiming otherwise was the over-claim this rewrite exists to correct |
| Allowed Context / Scope (`$current_user`, `$parameters`, `$today`), failing closed | §9.2 | **PROVEN** | `expression.Context`, `KnownSentinel`; an unknown `$sentinel` is a load error. `$today` takes a whole-day offset, `$today+7` / `$today-1` (`expression.TodayOffset`, 2026-10-10; K14), the only arithmetic §9 has a case for. `$week` / `$week+6` are the Monday and Sunday of the week `?week=N` selects (`expression.WeekOffset`, 2026-10-11; K15 Calendar stage 1), first read by `nav_week_tasks` **A Dataset may declare that it lists the viewer's own records (2026-10-15): `viewer_scoped: true`** is refused at load unless `where:` carries a top-level `equals $current_user` on a person Field (`metadata.viewerScopedIssues`; `conformance.TestPerViewerDatasetsScopeByIdentity` holds flag and predicate together). It states what a list shows and is **not** authorization: the Machine's own page still lists every record, and a read permission per role is unbuilt. |
| Binding (component input ← context or semantic value) | §11.3 | **PARTIAL** | **Read side built 2026-10-07, write side 2026-10-09/10 (create, update, delete, move, transition; below)**: a `page:` node's `binding: {dataset, measure, rows: dimension}` (`domain.PageBinding`) supplies a `Metric`'s label and value from one aggregate Dataset, one node per Dimension value, resolved before render by `composition.DeclaredPage` and placed by `ir.Lower`, end to end in `TestDeclaredPageRendersItsBindingAsRows` and `TestDeclaredPageQueryCostIsFlatInRecordCount`. It is a Dataset, a Measure and a mode — no expression, no path (§9.2). **Since 2026-10-08 a second mode exists**: `rows: records` on a `Collection` clones its one template child per record of a `select: records` Dataset, filling properties through `from:` out of the Machine's `card_fields` Projection roles (`composition.ProjectedByRole`), end to end in `TestDeclaredPageListsRecordsFromTheMachinesProjection` and `TestDeclaredPageQueryCostIsFlatInRecordCount`; a reference-backed role is refused at load, because it would read a whole Machine (§20). **A `$parameters.<name>` Dataset is bindable (2026-10-09)**: a page's parameters are its request's query values, named by nothing but the Dataset's own `where:`, and a request that sends none lists nothing and reads nothing (§9.2, fail closed), end to end in `TestDeclaredPageTakesItsFilterFromTheQueryString`. **A records-bound `Collection` may also carry `empty: <words>`** (2026-10-08, `TestDeclaredPageSaysItsEmptyWordsOnlyWhenTheListIsEmpty`): the words replace the list when the Dataset lists nothing, and it is a load error anywhere a binding cannot produce nothing; no truncation notice exists, because a Dataset's `limit:` is a window in one Dataset and a safety cap in another and nothing declares which. **A third read mode, `rows: total` (2026-10-10)**, binds a `Metric` to one Measure of an aggregate Dataset: one figure over the whole Dataset (a Dimension, if it has one, does not change it), its label written by the node and its tone drawn only while the figure is not zero, end to end in `TestDeclaredPageTotalsCountEachFigureFromItsMeasure` and held over the installed manifests by `TestEveryInstalledTotalNamesAMeasureItsDatasetDeclares`. A Measure's `where:` takes the same conjunction as a records Dataset, `$today` from the injected clock (§4.6) and `$done`, the value the Machine's own `completion:` names (stamped at load, refused where nothing could answer it). This is the read side of the Dashboard's four figures; the Dashboard itself became a declared page on 2026-10-11 (`nav_dashboard`). Only `Metric` and `Collection` are bindable (`domain.BindableComponents`). **The write side begins (2026-10-09, T1): `binding: {dataset, write: create}` on a `Form`** lowers to Field/Input per askable Field of the Dataset's Machine and posts to the runtime's own generic create route -- the page names no route and no Field id, and the route's permission, validation and events are the only rule (`web.TestDeclaredPageFormCreatesARecordThroughTheGenericRoute`). **Update is built (T3a, 2026-10-09)**: `binding: {write: update}` with no dataset inside a records `Collection`'s item template edits that record through the generic `PATCH` route, permission answered per record (`web.TestDeclaredPageRenameFormPatchesTheRecordItSitsBesideAndStartsAsItsName`, `metadata.TestUpdateBindingIssues`). **Delete is built (T3b, 2026-10-09)**: a `Button` with `binding: {write: delete}` (no dataset) and a written `confirm:` inside a records `Collection`'s item template lowers to a request the browser confirms and sends as `DELETE` to that record's generic route -- `action`/`method` derived and never typed, permission answered per record by `delete` Permission plus `action.CanDelete`, an append-only Machine a load error (`web.TestDeclaredPageDeleteButtonDeletesTheRecordItSitsBesideAndRefreshesThePage`, `metadata.TestDeleteBindingIssues`, `conformance.TestEveryInstalledButtonIsADeclaredRecordWrite`). `write: move` (T5, 2026-10-10: a `Button` with `direction: up|down` over a Dataset with no `where:`/`sort:`, `web.TestDeclaredPageGripReordersTheListAndRefreshesThePage`, `metadata.TestMoveBindingIssues`, `composition.recordMove`) is built; **`write: transition` (K13, 2026-10-10)**, a `Button` with `becomes: <option>|$done|$reopen` that PATCHes the Machine's status Field through the generic edit route and is drawn per record only where `behavior.CheckTransitions` accepts the move (`web.TestDeclaredPageTransitionButtonsMoveTheStatusAndAreDrawnOnlyWhereTheMoveIsAnChange`, `metadata.TestTransitionBindingIssues`, `composition.TestRecordTransitionIsPerRecordAndFollowsTheStateModel`), is built; a `person` role on a records Collection resolves to the member's display name through `composition.recordRelations` (one memoized member query, no whole-Machine read, empty for a non-member; a `container` role resolves to the related record's title by one statement by id for the listed records only; `web.TestDeclaredPageNamesThePersonARecordBelongsTo`); every other reference Field remains PROPOSED. Elsewhere a form input's `name=` is chosen by its page; `machine.templ` does it generically over `m.Fields`, and a capability's own block names the ones it owns (`signature_placement:`, `action.DeclaredFields`). **A create Form's own declarations (2026-10-18, all built):** `values:` (a Field fixed from the request), `starts:` (a Field begun from it, still a control), `fields:` (which controls it asks for, in order; a Field a transition writes is never asked), and `extract:` (filled from a document an AI reads, a person checks, one transaction on Save: `composition.ExtractProposal`, `web.saveExtracted`); a Button `write: pdf` prints the page to a PDF (`pdf.Printer`). Each is loader-validated (`metadata.writeBindingIssues`, `extractIssues`) and exercised by the production-contracts scenario. **Figures (2026-10-18):** a Workspace declares how it writes them (`number_format:`), one for everything in it; money is always written with two decimals, by the server; the only script that touches a value is the shell's money control, listed as an exception in the writing guide |
| Static Component Registry as a non-dynamic dispatch seam | §14 | **PARTIAL** | **Built for Components, Services and workflow engines**: `registry.Components` (fifteen §13 contracts, bound to their renderers by `conformance.TestComponentRegistryAndRenderersAgree`, and to UI IR's accepted node types by `TestEveryAcceptedNodeTypeHasAWalkerArm` — written after a valid tree containing `row`, `grid`, `split` or `Avatar` rendered nothing for a day, silently). Also: `internal/registry.Services`/`KnownWorkflowEngines`, bound to their executors by `conformance.TestServiceRegistryAndExecutorsAgree`, with `TestRegistryDependsOnDomainOnly` holding the import constraint that decided the shape. Field, Action and View types remain closed sets plus plane-local switches, which §14 permits ("a Go map **or compiler-checked switch**") |
| View / page composition | §10, §12.4 | **PARTIAL** | `domain.KnownViewKinds` (`table`/`board`/`cards`/`stepper`) and `views:` per Machine. **But §12.4's normative rule is not yet met**: in the library templates, 6 of 13 Application navigation items declare a `page:` (four in Project Management, two in Document Approval; 2026-10-15), and `conformance.bespokeScreens` still holds 34 hand-written `…Page(` functions, so most Workspace and approval screens are still written in Go. **mockup PM01/PM05/PM08 alignment (2026-10-19):** the Task Machine's Board, Table and Calendar are one view group sharing a declared header, a view switch and a project scope; a calendar is `group: date` over `$week`/`$month` windows with `fill: weeks` and `moves: true`; a record template may carry a Toggle, a tone-inked paragraph, an Avatar and Tags; a Popover trigger may be `pill`. **mockup PM06 (2026-10-27):** a Popover trigger may be `link`, and an ordered, divided Collection may declare `reorder: true` (drag a row by its grip; the record's generic move route takes `?to=`). |
| Layout vocabulary (`stack`, `row`, `columns`, `grid`, …) | §12.2 | **PARTIAL** | **Seven of eight built with their callers** (2026-10-02/03): `domain.LayoutKind` declares `stack`, `panel`, `grid`, `split`, `row`, `columns`, `section`, each drawn by `internal/rendering/layout.templ` and held at both ends by `conformance.TestLayoutVocabularyIsRenderedAndUsed`. 45 hand-written sites migrated. Only `tabs` remains, and **it genuinely has no case** — a claim corrected on 2026-10-03 after I asserted the opposite without measuring. The Approval Inbox's "three tabs" are three *declared navigation items* (`nav_approval_inbox`, `nav_my_documents`, `nav_assigned_to_me`) rendered by the app menu from metadata; no `.templ` draws a tab bar (no `role="tablist"`, no `aria-selected`). That is 006's Navigation, already metadata-driven, not a Layout. `section` shipped with 17 of its 34 sites and an eight-case floor. Still PARTIAL and not PROVEN for the reason that matters: **no metadata file declares a layout**, so this is Go vocabulary, and `conformance.TestHandWrittenLayoutSitesOnlyShrink` carries the 35 sites left |
| Theme as declared tokens | 006 "Theme" | **PARTIAL** | **All nine token categories are declarable** (2026-10-04/05): `domain.Theme` maps `RadiusRole` to `RadiusStep`, declared as `theme:` in a Workspace manifest, validated by `metadata.resolveTheme` and read by `rendering.radiusClass`. Verified live — a declared `surface: full` changes `sectionLayout`'s radius with no recompile. PARTIAL because the measured surface is **2,507 usages over 104 values in nine categories** and these are nine of them (radius, weight, text size, gap, border colour, semantic tone -- declared as `theme.tone`, a tone mapped to a palette -- and text colour, declared as `theme.ink`, one of four roles mapped to a shade; and background colour, declared as `theme.background`, one of three surface roles mapped to a shade; and padding, declared as `theme.padding`, one of six roles mapped to an amount on a per-axis ladder -- all verified live); because 006's icons and branding are untouched; and because a Theme reaches only what a primitive draws: padding is declarable for `panelLayout`, `sectionLayout` and `statusBadge`, while ~400 hand-written padding sites (shadow is deliberately not a category) do not follow it, which is the dominant reason 11 layout sites stay hand-written. Since 2026-10-12 (DS-D15 stage 2) a colour role is a CSS custom property, and `theme.ink` and `theme.background` take a colour value; every ink role is checked for contrast at load once a Theme moves ink or background (`metadata.inkContrastIssues`); the other colour categories still choose a shade. |
| Printed document / paper layer (`layout: sheet`) | §12.2, §12.4 | **PARTIAL** | **Built 2026-11-12 (a contract's Time Card, mockup K01h).** The eighth Layout primitive beyond §12.2's list that a real screen forced: a white A4 sheet in fixed black ink and a form's small type (the DK9 paper layer, now a whole page), holding the ordinary vocabulary dressed as a form (ruled tables with a dark header, small bold labels, a panel's `frame:` `box`/`well`/`plate`). It takes no property; `write: pdf` prints it. A PROPOSED row is not admitted by appearing here, and this one is built: the gaps are a Table column's own width, a money column without its currency symbol, and an image node for the KTP/NPWP copies (slices 2-4 of the Time Card plan). |
| Component boundedness, Slot, Static Content as nodes | §12.3, §12.5, §12.6 | **PARTIAL** | **Boundedness, Static Content and Slot all built.** `registry.Components` holds §13 contracts (`StatusBadge`, `Avatar`, `Metric`, `Collection`, `Field`, `Button`, `Tag`, `Form`, `FormInput`, `Progress`, `Callout`, `EmptyState`, `Disclosure`, `SegmentedControl`, `Popover`, `Table`, `NavList`, `SearchBox`, `Diff`, and since 2026-10-17 `FilterChips`, `FilterSelect` and `ActionBar`, and since 2026-10-19 `Toggle` (a record's completion circle, replacing the checklist's and the board card's hand-written ones; `Avatar` is `stable` with it), and since 2026-10-22 a row's `tracks:` and `mark: chevron` and a link's `variant: row` (a list whose rows share columns and open as a whole), a Collection's `inline: true` with a link's `variant: chip` (a run of suggestions in a filter chip's own pill) a link's `icon:` before its words and the `divider` static node (a rule with no text, the menus' separators drawn through the same classes), and `IconTile` (an Application's face: an icon of the closed set on its declared tint, replacing three hand-written tiles; Workspace Home's list is its first installed use) while a Table column's `cell:` is any record template and `person:initials` a derived role --  a list's counted filters and a page's primary actions, first used by Example Studio's contract list; a Table column may name a Field, `where:` takes `contains` and `optional: true`, and a navigation item `in_menu: false` and, since 2026-12-09, `width: full` (the screen and the top bar drawn the whole width of the window; the builder's screen first); a Table's children are its row actions, and a Machine declares what may change and be deleted -- `set_once`, `locked_when`, `on_parent_delete: restrict`, `deletable_unless`, and since 2026-10-28 which roles may change a Field, `editable_by`; and a navigation item may be one record's page, `record_of:`, with `Stepper`, edge Buttons and Forms, `pass:`, `values:` and `then: record`; `compute:` is one closed expression with `parent:` and aggregates over children kept in the child's write transaction; a Table reads a Dimension's rows, totals, fractions and a Relation's first record, money carries its currency, and FilterChips count named views; a Field may be inherited from the record a relation points at, so a list filters by its parent's values; a text Field may be numbered by the runtime, CTR/C/026) declaring inputs, data requirements, slots, actions and accessibility, with `conformance.TestRegisteredComponentsStayBounded` enforcing §12.3's own sentence against the renderer's *signature* — which deleted `slaBadgePill`, a badge that took `any`, parsed a date and called `time.Now()`. Ten §12.6 nodes exist (heading, eyebrow and paragraph follow the Theme since 2026-10-06) (`eyebrow`, `heading`, `paragraph`, `link`, `message`, `note`, `subheading`, `overline`, `panel-heading`, `caption`) via `domain.StaticKind`; `message`, `note`, `subheading`, `panel-heading` and `caption` follow the body, meta, subheading, body and caption text roles, so a Workspace theme moves them. **Slot shipped with `Collection` on 2026-10-03** and has a second consumer the same day in `Field`, whose `control` slot is why it takes two inputs where the renderer it replaced took six. `Collection` was its first and the first contract here with a non-empty `Slots` (`item`): items arrive already composed, one `templ.Component` each, so one list serves the 21 different row shapes the written use cases need without the Component knowing any of them. §15.3's slot/type-mismatch rejection is now checked against a declared slot list rather than against "a leaf was given a subtree" | **Calendar windows (2026-10-19):** `$month`/`$month_end`, `?range=`, a grouped list's `fill: weeks` and `moves: true` (007 §12.3 `actions` still carries a click only; the gesture is a named script exception). **Machine `plural:` (2026-10-19)**, the word a board says of several of a Machine's records, declared and never derived from its name. **Board columns (2026-10-19):** a board View may declare `column_actions` and `add_column`, and `Popover` gained a `quiet` trigger (a three-dot mark), so a column's menu is the Component rather than a hand-written box. **Compact card, no-wrap row, plain link (2026-10-20):** a `layout: panel` takes `density: compact` (the small card the board's own card also draws), a `layout: row` takes `wrap: nowrap`, and a `static: link` may be `variant: plain` (strong ink). **View groups (2026-10-19):** screens that arrange one Machine's records share a declared header (`view_groups:`), the first thing 007 §12.4's "a View is not the universal composition primitive" asked for beyond one screen's own Go: the Board, the Table and the Calendar are separate screens joined by a declaration, not three Views of one page. **Companion Applications (2026-10-26):** an Application whose Machines relate to another's declares `companion_of:`; the library offers the pair as one entry and an install puts both into the Workspace as two Applications. **List layout (2026-10-28, Fase 9):** a Table takes `density:`, `group_by:` and `row_tone:`. **Show when (2026-10-28, Fase 8d):** a Field takes `show_when: {field, equals}`, asked only while another status Field holds the value. **Counting badge (2026-10-28, Fase 8c):** a navigation item's `badge:` may name a Dataset, counted for the viewer. **Visible to (2026-10-28, Fase 8b):** a navigation item takes `visible_to: [role]`, read by the menu and by the route gate alike. **Nested menu (2026-10-28, Fase 8a):** a navigation item takes `parent:` (one level), drawn in its parent's own list and not among the tabs. **Tree and Selection (2026-10-27, Apps Builder Fase 3a):** `Tree` is a records-bound Component with an `item` slot whose rows sit under the folders their `title` names, a folder folding on its own and the row the request selected (`query:` names the parameter, the record's id is its value) marked; lowering produces the outline, a page writes none, and `title:leaf` is the derived role a row reads for its last segment. The Workspace files screen is its first reader (it listed files flat); the Application Builder's tree is the next; since 2026-12-10 a row that holds the card roles `move` and `onto` can be dragged and dropped on (the builder's menu arrangement, one named script). **Frame and builder mode (2026-10-27, Fase 3c):** `Frame` draws another page of this host; the page inside it, requested with `?builder=1` by an admin, names each part that is one piece of the Application's metadata (`data-node-path`, "<Application id>/<metadata path>", the id the builder's tree gives it), so the preview is the runtime's own page and not a second drawing (the plan's A4). Since 2026-10-28: a rule (`events:`) takes `enabled: false` and every run is remembered (`event_runs`: ran, quiet or failed); a Table takes `density`, `group_by` and `row_tone`; a Field takes `show_when`; a navigation item takes `visible_to`, `parent` and a Dataset `badge`; the Application Builder (`/builder/{app}`) edits all of these through staged operations.
| Inference is inspectable | 001 #6; 005 Phase 4 | **PROVEN** | `domain.Resolution`, `action.ExplainCast`, `metadata.Explain`/`ExplainNavigation`, rendered at `/inference`; `conformance.TestInstalledCastsExplainWithoutDefects`, `TestInstalledNavigationExplainsItsHeadings` |
| A workflow engine acts on whichever Machines an Application casts, under any names | §12.1 | **PROVEN** | `workflow:` → `registry.KnownWorkflowEngines`; `conformance.TestWorkflowEngineEngagesUnderAnyApplicationAndMachineNames`, `TestUnboundMachinesAreNotTheEngines` |
| An Application can be switched off in one Workspace without losing its data | 001 #3 | **PROVEN** | **2a-1 built 2026-10-27**: `inactive: true` in its file (`domain.Application.Inactive`); `web.currentApplication` answers 404 for every route it owns and `openableApplications` hides it; `web.TestInactiveApplicationIsGoneFromEveryRouteAndTheMenuButItsDataStays`. **2a-2 built 2026-10-27**: the runtime actions `deactivate_application` / `reactivate_application` write and remove the key (`installer.SetApplicationInactive`, `web.TestApplicationSwitchActions`). **2a-3 built 2026-10-27**: the Applications section of Workspace settings (`workspace_applications` source) offers the switch per row. Not yet done: the same switch from an Application's own builder shell (Fase 3) and the undo window of Fase 2c. |
| A page can tell an empty Workspace from one with Applications | 007 §12.4, 001 #3 | **PROVEN** | `when: {workspace: applications, ...}` (`domain.PageCondition.Workspace`, `ir.workspaceHolds`): Workspace Home draws N03's welcome while the Workspace holds no Application that is on, from `nav_home.yaml` and no Go; `ir.TestLowerWorkspaceConditionShowsANodeOnlyWhileTheWorkspaceHoldsOrLacksApplications`, `web.TestHomeOfAWorkspaceWithNoApplicationWelcomesAnAdminAndExplainsToAMember` |
| Security ordering: scope established before retrieval, never trim-at-render | §20 | **PARTIAL** | `data.WorkspaceScope` in every statement, `authorization.AllowsAction` over already-fetched records, `conformance.TestGetRoutesDoNotWrite`, `web.TestPostRoutesRefuseUnauthenticatedAndUnCSRFed`. The planner-level half (security-aware dependency identity, §18.10) does not exist because the planner does not |
| UI Intermediate Representation | §15 | **PARTIAL** | **Built 2026-10-03**: `ir.UINode` plus `ir.Validate` implementing all five of §15.3's mandatory rejections (`ir.TestValidateRejectsAllFiveMandatoryFaults`), walked by `rendering.uiNode`, with two consumers — `headerTree` (the block eight screens share) and `summaryTileTree` (a `grid` node holding one `Metric` per item, four screens, byte-identical across all twelve; deleted 2026-10-11 with its last bespoke caller, the Dashboard). **And since 2026-10-07 a metadata file does produce a tree**: a navigation item's `page:` block (`domain.PageNode`, validated at load by `ir.Lower` + `ir.Validate`, lowered per request by `composition.DeclaredPage`, rendered by one generic handler at `/pages/{navID}` through `rendering.DeclaredScreen`) is §15.1's `Build UI IR` stage reached from YAML. PARTIAL still: `Slots` and `Actions` are deliberately absent until each has a consumer, `Conditions` exist as one record-scoped form only (K11, 2026-10-10: a node's `when: {role, is|is_not}` inside a records Collection's item template, `web.TestDeclaredPageTransitionButtonsMoveTheStatusAndAreDrawnOnlyWhereTheMoveIsAnChange`; no `and`/`or`, no viewer or Application scope), `Bindings` is the read side only, and **no existing screen has been migrated** — the two consumers are new screens (`nav_documents_by_status` in the first-workspace and second-workspace copies of Document Approval), which is a proof that the primitive works, not a claim that any bespoke screen became declarative. **Since 2026-10-08 a page can also carry any of nine Static text roles** (`TestValidateAcceptsEveryStaticKindWithItsText`): the validator and renderer already knew all ten kinds, and only `ir`'s per-type property list (a second list) was missing seven, so a drawn kind was unreachable from YAML. **And a tenth, `link`, from the same day (Tahap 2a)**: it takes `to: <navigation item id>`, and `ir.Lower` resolves the route and default text from the Application's own `navigation:` through an injected `ir.RouteResolver` (`web.TestDeclaredPageLinkComesFromNavigationNotFromTheYAML`, `conformance.TestEveryInstalledLinkNamesItsDestinationOnce`) -- a destination is never a typed route. **A link to a record is built (Tahap 2b, 2026-10-08)**: `from: {href: record}`, the reserved word `domain.PageRecordRole` filled by `composition.RecordRoute` (`web.TestDeclaredPageRecordLinkOpensTheRecordsOwnFullPage`); it is valid only as a link's `href`, so a Projection role can never become an address. **A link to a Machine's list page is built (Tahap 3c-1, 2026-10-08)**: `list_of: <dataset id>` with written `text:`, resolved by `ir.Resolver.Source` into `domain.MachineListRoute` (`web.TestDeclaredPageListOfLinkOpensTheMachinesOwnListPage`). **A record's label and colour bind to the registered `Tag` (Tahap 3c-2, 2026-10-08)**: `from: {label: title, color: color}` inside a records template (`web.TestDeclaredPageDrawsEachLabelAsATagInItsOwnColour`), the load-time placeholder record carrying a palette entry for the `color` role and "x" for the rest, so wiring a title into a colour is a load error. A Collection takes `ordered: true` (3c-3, 2026-10-09): an `<ol>` whose position numbers the renderer counts (`web.TestDeclaredPageNumbersTheBoardListsInColumnOrder`), `true`/`false` only, so a typo is refused at load. **A static node can say how many children a Relation found (3c-4, 2026-10-09)**: `count: {of, one, other}` inside a records template, the number taken from the bound Dataset's declared §7.5 Relation (`web.TestDeclaredPageSaysHowManyCardsCarryEachLabel`), the author writing the words and never the figure, and an `of:` the Dataset does not declare refused at load. **A node can be drawn once per tag of a record (K15, 2026-10-10)**: `each: tags` inside a records template, reading the tag's `title` and `color` roles from the Machine's `card_tags:` (`ir.TestLowerEachDrawsTheNodeOncePerTagOfEachRecord`, `web.TestDeclaredPageDrawsEachTasksOwnTagsInItsRow`), a repetition over a list a record owns that is closed to that one list. **A Collection can say its list was cut, when the author claims it is complete (3c-5, 2026-10-09)**: `complete: true` on a records Collection is consumed by `ir.Lower`, which puts the runtime-only `truncated: "<limit>"` on the lowered tree only when the claim holds and `Selection.Truncated` is true (`TestLowerCompleteNamesTheBoundOnlyWhenItBit`), the registered validator refusing a `truncated` that is not a positive whole number (`TestCollectionTruncatedIsAPositiveWholeNumber`). The runtime still does not know whether a `limit:` is a cap or a window -- no Dataset declares it -- so the claim is the page's and `TestNoPageClaimsCompletenessOverAWindow` refuses it over a Dataset named a window. **A Collection can draw its items as one divided surface (2026-10-09)**: `divided: true` is a presentation choice of the Collection, read from the registered contract (`divided`, kind `bool`) and drawn by `rendering.collection` with `surfaceClasses` and the divider border role, so the page names neither a class nor a colour (`registry.TestCollectionDividedIsABooleanNotAFreeString`; the three Board Settings pages). **A Collection can be a titled section hidden when it lists nothing (K15, 2026-10-10)**: `hide_empty` is consumed by `ir.Lower` and never reaches the lowered node, while `heading`/`hint` pass through to the renderer, and a layout's `empty:` words stand in only when every child was left out (`web.TestDeclaredPageHidesAnEmptyBucketAndCountsTheOthers`, `registry.TestCollectionHintQualifiesAHeading`) -- a second form of §15.2's Conditions beyond `when:`, still record-count-scoped and not a viewer or Application scope. **This row said the blocker was Layout → Component → Page/Slot, and it was wrong about Page/Slot**: the tree became expressible as soon as Layout and Component were named values. `internal/ir/doc.go` records the retraction **Grouped records (2026-10-11, K15 Calendar stage 2)**: a records binding's `group: date` is §24's "calendar = collection + date dimension" -- `ir.lowerGrouped` expands one bound Collection into a section per day of the Dataset's own window (`composition.dateBuckets`), first read by `nav_calendar`, which replaced the bespoke Calendar on 2026-10-11 (stage 5; `GET /calendar` and `CalendarPage` are gone); today's highlight is built (`ir.SectionCurrentProp`); week links are built (stage 4: a link's `step: {parameter: week, by: N}`, a static node's `window: <dataset>`, and `when: {parameter: week, ...}`, the first request-scoped condition of §15.2 -- `ir.parameterHolds`, `composition.weekStep`). |
| Data IR | §16 | **PROPOSED** | Its consumer is the Query Planner, which §34 marks PROPOSED and unadmitted — building the input to an unadmitted stage is building ahead of §2's discipline |
| Execution Plan as a runtime-internal artifact | §17 | **PROPOSED** | Physical strategy today is `internal/data`'s statements directly; nothing produces a plan object. 001 #17 and §18.13 govern it if built: a plan may never become authored metadata |
| Composable Execution Planner (dependency DAG, coalescing, batching, bounded concurrency, cost-based selection) | §18, §34 | **PROPOSED** | `internal/planner` is a declared, empty seam. What exists of the foundation: `composition.Loader`'s per-request memo (`reads`/`served`), per-route query budgets, and `select: records`' bounds — a memo is not a DAG; it cannot see two screens asking for the same thing, order work, or batch |
| CEP → Query Planner boundary | §19 | **PROPOSED** | Documented, no code to enforce it |
| Dependency graph / DAG over a composed experience | 005 Phase 6, §33 | **PROPOSED** | Requires an experience tree to walk; see UI IR above |
| Renderer-neutral View Model / Render Input | §23 | **PARTIAL** | Eight resolved View Models in `internal/composition`, and `TestRenderingUsesProjectionNotRawValues` is down to one grandfathered file — so the View-Model half §23 asks for largely holds. One render target (HTML/templ); the JSON API, email and PDF outputs render records, a sentence and a file, not a second rendering of one experience |
| Physical storage independence (JSONB today, columns/indexes later) | §22 | **PARTIAL** | Logical metadata never names a physical strategy, and `records.data` JSONB is the only realization. No expression index, generated column or materialized aggregate exists; an earlier measurement refused new indexes on measurement, conditionally |
| Convenience abstractions lowering into primitives (presets) | §25, §26 | **PROPOSED** | No preset lowers into anything, because the Experience Plane has no substrate to lower into. The pattern itself is proven elsewhere (Process Overlay, upstream) |
| Composability benchmark harness | §32 | **PROPOSED** | **This repository has no benchmark suite** — which is also why `docs/concepts/capability-lifecycle.md` §2's A1 remaps its second evidence source to a case, an audit, or a measured count |

**How to keep this row set honest.** A status may only move toward PROVEN on evidence that cites a file
or a test here; moving one the other way is a retraction and should say so in place, the way the CEL and
UI IR rows now do. `TestClaimMatrixCitesRealArtifacts` checks that every backticked path and every
`Test…` name in this table exists — it cannot check that a status is *true*, which is a judgement, so a
green gate means the citations resolve and never that the claims are right.