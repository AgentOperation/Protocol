package check

import "sort"

// Entity is one node of the replayed graph.
type Entity struct {
	ID     string
	Type   string
	Fields map[string]any
	State  string
}

// Edge is one relation instance, source -> target under a relation name.
type Edge struct {
	Source   string
	Relation string
	Target   string
}

type readKey struct{ actor, ctx, entity string }

// Model is the checker's own view of the governed graph: schemas, entities,
// relations, capabilities per actor and reads per (actor, ctx).
type Model struct {
	schemas  map[string]*SchemaRecord
	entities map[string]*Entity
	edges    map[Edge]bool
	caps     map[string]map[string]bool
	reads    map[readKey]bool
}

// NewModel returns an empty model.
func NewModel() *Model {
	return &Model{
		schemas:  map[string]*SchemaRecord{},
		entities: map[string]*Entity{},
		edges:    map[Edge]bool{},
		caps:     map[string]map[string]bool{},
		reads:    map[readKey]bool{},
	}
}

// DeclareSchema registers or replaces the schema of an entity type.
func (m *Model) DeclareSchema(s *SchemaRecord) { m.schemas[s.EntityType] = s }

// Schema returns the schema of a type, or nil when undeclared.
func (m *Model) Schema(entityType string) *SchemaRecord { return m.schemas[entityType] }

// Grant adds capabilities to an actor.
func (m *Model) Grant(actor string, caps []string) {
	set := m.caps[actor]
	if set == nil {
		set = map[string]bool{}
		m.caps[actor] = set
	}
	for _, c := range caps {
		set[c] = true
	}
}

// Revoke removes capabilities from an actor.
func (m *Model) Revoke(actor string, caps []string) {
	for _, c := range caps {
		delete(m.caps[actor], c)
	}
}

// HasCap reports whether the actor currently holds a capability.
func (m *Model) HasCap(actor, cap string) bool { return m.caps[actor][cap] }

// Caps lists the actor's current capabilities, sorted.
func (m *Model) Caps(actor string) []string {
	out := make([]string, 0, len(m.caps[actor]))
	for c := range m.caps[actor] {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// MarkRead records an accepted read for Law 1.
func (m *Model) MarkRead(actor, ctx, entity string) { m.reads[readKey{actor, ctx, entity}] = true }

// HasRead reports whether the actor read the entity in that ctx.
func (m *Model) HasRead(actor, ctx, entity string) bool {
	return m.reads[readKey{actor, ctx, entity}]
}

// Entity returns the entity or nil.
func (m *Model) Entity(id string) *Entity { return m.entities[id] }

// Create adds an entity. The state is attrs.state when given, else the
// lifecycle initial state, else empty.
func (m *Model) Create(id string, attrs map[string]any) *Entity {
	typ, _ := EntityType(id)
	e := &Entity{ID: id, Type: typ, Fields: map[string]any{}}
	for k, v := range attrs {
		if k == "state" {
			if s, ok := v.(string); ok {
				e.State = s
			}
			continue
		}
		if v != nil {
			e.Fields[k] = v
		}
	}
	if e.State == "" {
		if s := m.schemas[typ]; s != nil && s.Lifecycle != nil {
			e.State = s.Lifecycle.Initial
		}
	}
	m.entities[id] = e
	return e
}

// Update sets fields; a nil value clears the field.
func (m *Model) Update(id string, changes map[string]any) {
	e := m.entities[id]
	if e == nil {
		return
	}
	for k, v := range changes {
		if v == nil {
			delete(e.Fields, k)
		} else {
			e.Fields[k] = v
		}
	}
}

// SetState moves an entity to a lifecycle state.
func (m *Model) SetState(id, state string) {
	if e := m.entities[id]; e != nil {
		e.State = state
	}
}

// Relate adds an edge. Edges are a set: relating twice is a no-op.
func (m *Model) Relate(source, relation, target string) {
	m.edges[Edge{source, relation, target}] = true
}

// Unrelate removes an edge if present.
func (m *Model) Unrelate(source, relation, target string) {
	delete(m.edges, Edge{source, relation, target})
}

// HasEdge reports whether the edge exists.
func (m *Model) HasEdge(source, relation, target string) bool {
	return m.edges[Edge{source, relation, target}]
}

// Edges lists the edges touching an entity, sorted for stable output.
func (m *Model) Edges(id string) []Edge {
	var out []Edge
	for e := range m.edges {
		if e.Source == id || e.Target == id {
			out = append(out, e)
		}
	}
	sortEdges(out)
	return out
}

func sortEdges(es []Edge) {
	sort.Slice(es, func(i, j int) bool {
		a, b := es[i], es[j]
		if a.Source != b.Source {
			return a.Source < b.Source
		}
		if a.Relation != b.Relation {
			return a.Relation < b.Relation
		}
		return a.Target < b.Target
	})
}

// relationDef resolves an edge's declaration from its source's type.
func (m *Model) relationDef(edge Edge) *RelationDef {
	typ, _ := EntityType(edge.Source)
	s := m.schemas[typ]
	if s == nil {
		return nil
	}
	def, ok := s.Relations[edge.Relation]
	if !ok {
		return nil
	}
	return &def
}

// RestrictingEdges returns the edges that forbid deleting the entity:
// any edge to or from it whose relation is declared on_delete: restrict.
func (m *Model) RestrictingEdges(id string) []Edge {
	var out []Edge
	for _, e := range m.Edges(id) {
		if def := m.relationDef(e); def != nil && def.OnDelete == OnDeleteRestrict {
			out = append(out, e)
		}
	}
	return out
}

// WouldCycle reports whether adding source -> target under the relation
// closes a cycle over edges of that relation name.
func (m *Model) WouldCycle(source, relation, target string) bool {
	if source == target {
		return true
	}
	seen := map[string]bool{}
	stack := []string{target}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if cur == source {
			return true
		}
		if seen[cur] {
			continue
		}
		seen[cur] = true
		for e := range m.edges {
			if e.Source == cur && e.Relation == relation {
				stack = append(stack, e.Target)
			}
		}
	}
	return false
}

// Delete removes an entity, detaches every edge touching it and deletes
// the targets of its on_delete: cascade relations recursively. It returns
// every deleted id, the requested one first.
func (m *Model) Delete(id string) []string {
	var deleted []string
	var rec func(string)
	rec = func(id string) {
		e := m.entities[id]
		if e == nil {
			return
		}
		delete(m.entities, id)
		deleted = append(deleted, id)
		var cascade []string
		for _, edge := range m.Edges(id) {
			if edge.Source == id {
				if def := m.relationDef(edge); def != nil && def.OnDelete == OnDeleteCascade {
					cascade = append(cascade, edge.Target)
				}
			}
			delete(m.edges, edge)
		}
		for _, t := range cascade {
			rec(t)
		}
	}
	rec(id)
	return deleted
}

// Apply mirrors an accepted mutation into the model, whatever the laws say:
// the model tracks the system's actual state.
func (m *Model) Apply(a *Action) {
	switch a.Op {
	case OpRead:
		m.MarkRead(a.Actor, a.Ctx, a.Entity)
	case OpCreate:
		m.Create(a.Entity, a.Attrs)
	case OpUpdate:
		m.Update(a.Entity, a.Changes)
	case OpDelete:
		m.Delete(a.Entity)
	case OpRelate:
		m.Relate(a.Entity, a.Relation, a.Target)
	case OpUnrelate:
		m.Unrelate(a.Entity, a.Relation, a.Target)
	case OpTransition:
		m.SetState(a.Entity, a.To)
	}
}
