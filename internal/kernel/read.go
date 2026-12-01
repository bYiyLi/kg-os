package kernel

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/bYiyLi/kg-os/internal/lithograph"
)

const (
	defaultReadLimit = 100
	maxReadLimit     = 1000
	maxBatchRefs     = 100
	maxReadBytes     = 8 << 20
)

type readCursor struct {
	Version int    `json:"v"`
	State   string `json:"state"`
	Scope   string `json:"scope"`
	Offset  int    `json:"offset"`
}

func (service *Service) ReadOntology(ctx context.Context, request OntologyReadRequest) (OntologyReadResult, error) {
	if request.At == "" {
		return OntologyReadResult{}, publicError(CodeInvalidArgument, "at is required", nil)
	}
	if len(request.Refs) > maxBatchRefs {
		return OntologyReadResult{}, publicError(CodeInvalidArgument, "Ontology read accepts at most 100 refs", nil)
	}
	seen := map[string]struct{}{}
	parsedRefs := make([]OntologyRef, 0, len(request.Refs))
	for _, raw := range request.Refs {
		if _, exists := seen[raw]; exists {
			return OntologyReadResult{}, publicError(CodeInvalidArgument, "duplicate Ontology Ref", nil)
		}
		seen[raw] = struct{}{}
		ref, err := ParseOntologyRef(raw)
		if err != nil {
			return OntologyReadResult{}, err
		}
		parsedRefs = append(parsedRefs, ref)
	}
	limit := request.Limit
	if limit == 0 {
		limit = defaultReadLimit
	}
	if limit < 1 || limit > maxReadLimit {
		return OntologyReadResult{}, publicError(CodeInvalidArgument, "limit must be between 1 and 1000", nil)
	}
	if request.Cursor != "" {
		if len(parsedRefs) > 1 || (len(parsedRefs) == 1 && parsedRefs[0].Kind != KindDomain) {
			return OntologyReadResult{}, publicError(CodeInvalidArgument, "cursor is valid only for Overview or a single Domain", nil)
		}
	}

	snapshot, err := service.decodeSnapshot(ctx, request.At)
	if err != nil {
		return OntologyReadResult{}, err
	}
	result := OntologyReadResult{State: snapshot.State, Results: []OntologyReadItem{}}
	if len(parsedRefs) == 0 {
		item, itemErr := renderOverview(snapshot, limit, request.Cursor)
		if itemErr != nil {
			return OntologyReadResult{}, itemErr
		}
		result.Results = append(result.Results, item)
		return enforceReadBudget(result)
	}

	for _, ref := range parsedRefs {
		var item OntologyReadItem
		switch ref.Kind {
		case KindDomain:
			item, err = renderDomain(snapshot, ref, limit, request.Cursor)
		case KindNodeDefinition, KindRelationshipDefinition:
			item, err = renderDefinition(snapshot, ref)
		}
		if err != nil {
			return OntologyReadResult{}, err
		}
		result.Results = append(result.Results, item)
	}
	return enforceReadBudget(result)
}

func (service *Service) ReadObject(ctx context.Context, at, rawRef string) (ObjectBody, error) {
	bodies, _, err := service.readObjectBodies(ctx, ObjectReadRequest{At: at, Refs: []string{rawRef}})
	if err != nil {
		return ObjectBody{}, err
	}
	return bodies[0], nil
}

func (service *Service) ReadObjects(ctx context.Context, request ObjectReadRequest) (ObjectReadResult, error) {
	_, result, err := service.readObjectBodies(ctx, request)
	return result, err
}

func (service *Service) readObjectBodies(ctx context.Context, request ObjectReadRequest) ([]ObjectBody, ObjectReadResult, error) {
	if request.At == "" {
		return nil, ObjectReadResult{}, publicError(CodeInvalidArgument, "at is required", nil)
	}
	if len(request.Refs) < 1 || len(request.Refs) > maxBatchRefs {
		return nil, ObjectReadResult{}, publicError(CodeInvalidArgument, "Object read requires 1..100 refs", nil)
	}
	parsed := make([]ObjectRef, 0, len(request.Refs))
	seen := map[string]struct{}{}
	hasOntology := false
	for _, raw := range request.Refs {
		if _, exists := seen[raw]; exists {
			return nil, ObjectReadResult{}, publicError(CodeInvalidArgument, "duplicate Object Ref", nil)
		}
		seen[raw] = struct{}{}
		ref, err := ParseObjectRef(raw)
		if err != nil {
			return nil, ObjectReadResult{}, err
		}
		if _, ok := ref.Ontology(); ok {
			hasOntology = true
		}
		parsed = append(parsed, ref)
	}

	state, err := service.database.ResolveState(ctx, request.At)
	if err != nil {
		return nil, ObjectReadResult{}, AsPublicError(err)
	}
	var ontology *snapshot
	if hasOntology {
		ontology, err = service.decodeResolvedSnapshot(ctx, state)
		if err != nil {
			return nil, ObjectReadResult{}, err
		}
	}
	knowledge, err := service.readKnowledgeObjects(ctx, state, parsed)
	if err != nil {
		return nil, ObjectReadResult{}, err
	}
	bodies := make([]ObjectBody, 0, len(parsed))
	result := ObjectReadResult{State: state, Results: make([]ObjectReadItem, 0, len(parsed))}
	totalBytes := 0
	for _, ref := range parsed {
		var value ObjectValue
		if ontologyRef, ok := ref.Ontology(); ok {
			value, err = ontology.objectValue(ontologyRef)
		} else {
			entry := knowledge[ref.String()]
			value, err = entry.Value, entry.Err
		}
		if err != nil {
			return nil, ObjectReadResult{}, err
		}
		jsonBody, renderErr := RenderObjectJSON(value)
		if renderErr != nil {
			return nil, ObjectReadResult{}, renderErr
		}
		yamlBody, renderErr := RenderObjectYAML(value)
		if renderErr != nil {
			return nil, ObjectReadResult{}, renderErr
		}
		totalBytes += len(jsonBody) + len(yamlBody)
		if totalBytes > maxReadBytes {
			return nil, ObjectReadResult{}, publicError(CodeResource, "Object read result exceeds response resource limit", nil)
		}
		bodies = append(bodies, ObjectBody{State: state, Ref: ref.String(), Kind: ref.Kind, Value: value, JSON: jsonBody, YAML: yamlBody})
		result.Results = append(result.Results, ObjectReadItem{
			Kind: ref.Kind, Ref: ref.String(), Value: append(json.RawMessage(nil), bytes.TrimSpace(jsonBody)...),
		})
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		return nil, ObjectReadResult{}, publicError(CodeInternal, "encode Object read result", err)
	}
	if len(encoded) > maxReadBytes {
		return nil, ObjectReadResult{}, publicError(CodeResource, "Object read result exceeds response resource limit", nil)
	}
	return bodies, result, nil
}

func (service *Service) ReadObjectTexts(ctx context.Context, request ObjectReadRequest) (ObjectTextReadResult, error) {
	bodies, result, err := service.readObjectBodies(ctx, request)
	if err != nil {
		return ObjectTextReadResult{}, err
	}
	text := ObjectTextReadResult{State: result.State, Results: make([]ObjectTextReadItem, 0, len(bodies))}
	for _, body := range bodies {
		text.Results = append(text.Results, ObjectTextReadItem{Kind: body.Kind, Ref: body.Ref, Body: string(body.YAML)})
	}
	return text, nil
}

func (service *Service) readKnowledgeObject(ctx context.Context, state string, ref ObjectRef) (ObjectValue, error) {
	values, err := service.readKnowledgeObjects(ctx, state, []ObjectRef{ref})
	if err != nil {
		return ObjectValue{}, err
	}
	item, ok := values[ref.String()]
	if !ok {
		return ObjectValue{}, publicError(CodeInvalidArgument, "Knowledge read requires a Knowledge Object Ref", nil)
	}
	return item.Value, item.Err
}

type knowledgeRead struct {
	Value ObjectValue
	Err   error
}

// Each chunk uses an element identity seek and retains errors by requested Ref.
// Diff may ignore absent/internal objects; Object reads fail the whole batch.
func (service *Service) readKnowledgeObjects(ctx context.Context, state string, refs []ObjectRef) (map[string]knowledgeRead, error) {
	values := make(map[string]knowledgeRead, len(refs))
	for _, kind := range []ObjectKind{KindKnowledgeNode, KindKnowledgeRelationship} {
		ids := make([]string, 0, len(refs))
		for _, ref := range refs {
			if ref.Kind == kind {
				ids = append(ids, ref.String())
				values[ref.String()] = knowledgeRead{Err: objectRefNotFound(ref)}
			}
		}
		for start := 0; start < len(ids); start += maxBatchRefs {
			end := min(start+maxBatchRefs, len(ids))
			cypher, params := knowledgeBatchQuery(kind, ids[start:end])
			query, err := service.database.Query(ctx, lithograph.QueryRequest{At: state, Cypher: cypher, Params: params})
			if err != nil {
				return nil, AsPublicError(err)
			}
			rows, err := rowsByName(query.Result)
			if err != nil {
				return nil, err
			}
			if len(rows) != 1 {
				return nil, publicError(CodeConsistency, "Knowledge batch did not return exactly one identity row", nil)
			}
			for i, id := range ids[start:end] {
				ref, _ := ParseObjectRef(id)
				suffix := strconv.Itoa(i)
				row := map[string]json.RawMessage{"n": rows[0]["n"+suffix]}
				if kind == KindKnowledgeRelationship {
					row = map[string]json.RawMessage{"r": rows[0]["r"+suffix], "a": rows[0]["a"+suffix], "b": rows[0]["b"+suffix]}
				}
				object := row["n"]
				if kind == KindKnowledgeRelationship {
					object = row["r"]
				}
				if bytes.Equal(object, []byte("null")) {
					continue
				}
				value, decodeErr := decodeKnowledgeObjectRow(ref, row)
				values[id] = knowledgeRead{Value: value, Err: decodeErr}
			}
		}
	}
	return values, nil
}

// Independent OPTIONAL MATCH steps retain identity seeks for each parameter.
// Missing identities are null columns, so one absent object cannot hide others.
func knowledgeBatchQuery(kind ObjectKind, ids []string) (string, map[string]any) {
	matches := make([]string, len(ids))
	columns := make([]string, 0, len(ids)*3)
	params := make(map[string]any, len(ids))
	for i, id := range ids {
		suffix := strconv.Itoa(i)
		key := "ref" + suffix
		params[key] = id
		node := "n" + suffix
		matches[i] = "OPTIONAL MATCH (" + node + ") WHERE elementId(" + node + ") = $" + key
		if kind == KindKnowledgeRelationship {
			start, edge, end := "a"+suffix, "r"+suffix, "b"+suffix
			matches[i] = "OPTIONAL MATCH (" + start + ")-[" + edge + "]->(" + end + ") WHERE elementId(" + edge + ") = $" + key
			columns = append(columns, start, edge, end)
		} else {
			columns = append(columns, node)
		}
	}
	return strings.Join(matches, " ") + " RETURN " + strings.Join(columns, ", "), params
}

func decodeKnowledgeObjectRow(ref ObjectRef, row map[string]json.RawMessage) (ObjectValue, error) {
	switch ref.Kind {
	case KindKnowledgeNode:
		var node taggedNode
		if err := json.Unmarshal(row["n"], &node); err != nil {
			return ObjectValue{}, publicError(CodeInternal, "decode Knowledge Node", err)
		}
		if node.ElementID != ref.String() {
			return ObjectValue{}, publicError(CodeConsistency, "Knowledge Node identity does not match requested Ref", nil)
		}
		if hasLabel(node.Labels, internalLabel) {
			return ObjectValue{}, &PublicError{
				Code: CodeConsistency, Message: "internal KG OS Node is not a public Knowledge Object",
				Details: map[string]any{"ref": ref.String()}, Cause: errInternalKnowledgeObject,
			}
		}
		value := ObjectValue{Kind: KindKnowledgeNode, KnowledgeNode: &KnowledgeNode{
			Labels: append([]string(nil), node.Labels...), Properties: cloneRawProperties(node.Properties),
		}}
		if err := normalizeObject(value); err != nil {
			return ObjectValue{}, err
		}
		return value, nil

	case KindKnowledgeRelationship:
		var relationship taggedRelationship
		var start taggedNode
		var end taggedNode
		if err := json.Unmarshal(row["r"], &relationship); err != nil {
			return ObjectValue{}, publicError(CodeInternal, "decode Knowledge Relationship", err)
		}
		if err := json.Unmarshal(row["a"], &start); err != nil {
			return ObjectValue{}, publicError(CodeInternal, "decode Knowledge Relationship start", err)
		}
		if err := json.Unmarshal(row["b"], &end); err != nil {
			return ObjectValue{}, publicError(CodeInternal, "decode Knowledge Relationship end", err)
		}
		if relationship.ElementID != ref.String() {
			return ObjectValue{}, publicError(CodeConsistency, "Knowledge Relationship identity does not match requested Ref", nil)
		}
		if hasLabel(start.Labels, internalLabel) || hasLabel(end.Labels, internalLabel) {
			return ObjectValue{}, &PublicError{
				Code: CodeConsistency, Message: "internal KG OS Relationship is not a public Knowledge Object",
				Details: map[string]any{"ref": ref.String()}, Cause: errInternalKnowledgeObject,
			}
		}
		value := ObjectValue{Kind: KindKnowledgeRelationship, KnowledgeRelationship: &KnowledgeRelationship{
			Type: relationship.Type, Start: relationship.Start, End: relationship.End,
			Properties: cloneRawProperties(relationship.Properties),
		}}
		if err := normalizeObject(value); err != nil {
			return ObjectValue{}, err
		}
		return value, nil
	default:
		return ObjectValue{}, publicError(CodeInvalidArgument, "Knowledge read requires a Knowledge Object Ref", nil)
	}
}

func objectRefNotFound(ref ObjectRef) error {
	return errorWithDetails(CodeObjectNotFound, "Object was not found", map[string]any{"ref": ref.String()})
}

func cloneRawProperties(input map[string]json.RawMessage) map[string]json.RawMessage {
	output := make(map[string]json.RawMessage, len(input))
	for key, value := range input {
		output[key] = append(json.RawMessage(nil), value...)
	}
	return output
}

func (snapshot *snapshot) objectValue(ref OntologyRef) (ObjectValue, error) {
	switch ref.Kind {
	case KindDomain:
		record := snapshot.Domains[ref.Name]
		if record == nil {
			return ObjectValue{}, objectNotFound(ref)
		}
		value := cloneDomain(record.Value)
		return ObjectValue{Kind: KindDomain, Domain: &value}, nil
	case KindNodeDefinition, KindRelationshipDefinition:
		record := snapshot.Definitions[ref]
		if record == nil {
			return ObjectValue{}, objectNotFound(ref)
		}
		value := cloneDefinition(record.Value)
		return ObjectValue{Kind: ref.Kind, Definition: &value}, nil
	default:
		return ObjectValue{}, publicError(CodeInvalidArgument, "unsupported Ontology object kind", nil)
	}
}

func objectNotFound(ref OntologyRef) error {
	return errorWithDetails(CodeObjectNotFound, "Ontology object was not found", map[string]any{"ref": ref.String()})
}

func renderOverview(snapshot *snapshot, limit int, cursor string) (OntologyReadItem, error) {
	classified := map[OntologyRef]bool{}
	for _, domain := range snapshot.Domains {
		for _, raw := range domain.Value.Includes {
			ref, err := ParseOntologyRef(raw)
			if err == nil && ref.Kind != KindDomain {
				classified[ref] = true
			}
		}
	}
	items := make([]Summary, 0, len(snapshot.Domains)+len(snapshot.Definitions))
	for _, domain := range snapshot.Domains {
		items = append(items, domainSummary(domain.Value))
	}
	for ref, definition := range snapshot.Definitions {
		if !classified[ref] {
			items = append(items, definitionSummary(definition.Value))
		}
	}
	sortSummaries(items)
	page, next, err := paginateSummaries(snapshot.State, "overview", items, limit, cursor)
	if err != nil {
		return OntologyReadItem{}, err
	}
	item := OntologyReadItem{
		Kind:   "overview",
		Items:  page,
		Total:  len(items),
		Cursor: next,
	}
	item.Markdown = overviewMarkdown(snapshot.State, item)
	return item, nil
}

func renderDomain(snapshot *snapshot, ref OntologyRef, limit int, cursor string) (OntologyReadItem, error) {
	record := snapshot.Domains[ref.Name]
	if record == nil {
		return OntologyReadItem{}, objectNotFound(ref)
	}
	items := make([]Summary, 0, len(record.Value.Includes))
	for _, raw := range record.Value.Includes {
		memberRef, err := ParseOntologyRef(raw)
		if err != nil {
			return OntologyReadItem{}, consistencyWrap("Domain contains an invalid member Ref", err)
		}
		summary, err := snapshot.summary(memberRef)
		if err != nil {
			return OntologyReadItem{}, consistencyWrap("Domain contains a missing member", err)
		}
		items = append(items, summary)
	}
	sortSummaries(items)
	page, next, err := paginateSummaries(snapshot.State, ref.String(), items, limit, cursor)
	if err != nil {
		return OntologyReadItem{}, err
	}
	item := OntologyReadItem{
		Ref:         ref.String(),
		Kind:        "domain",
		Title:       record.Value.Title,
		Description: record.Value.Description,
		Items:       page,
		Total:       len(items),
		Cursor:      next,
	}
	item.Markdown = domainMarkdown(snapshot.State, record.Value, item)
	return item, nil
}

func renderDefinition(snapshot *snapshot, ref OntologyRef) (OntologyReadItem, error) {
	record := snapshot.Definitions[ref]
	if record == nil {
		return OntologyReadItem{}, objectNotFound(ref)
	}
	item := OntologyReadItem{
		Ref:         ref.String(),
		Kind:        string(ref.Kind),
		Title:       record.Value.Title,
		Description: record.Value.Description,
		Items:       []Summary{},
		Total:       0,
	}
	item.Markdown = definitionMarkdown(snapshot.State, record.Value)
	return item, nil
}

func (snapshot *snapshot) summary(ref OntologyRef) (Summary, error) {
	switch ref.Kind {
	case KindDomain:
		domain := snapshot.Domains[ref.Name]
		if domain == nil {
			return Summary{}, objectNotFound(ref)
		}
		return domainSummary(domain.Value), nil
	case KindNodeDefinition, KindRelationshipDefinition:
		definition := snapshot.Definitions[ref]
		if definition == nil {
			return Summary{}, objectNotFound(ref)
		}
		return definitionSummary(definition.Value), nil
	default:
		return Summary{}, publicError(CodeInvalidArgument, "invalid Ontology Ref kind", nil)
	}
}

func domainSummary(domain Domain) Summary {
	return Summary{
		Kind:        KindDomain,
		Ref:         OntologyRef{Kind: KindDomain, Name: domain.Name}.String(),
		Name:        domain.Name,
		Title:       domain.Title,
		Description: domain.Description,
	}
}

func definitionSummary(definition Definition) Summary {
	return Summary{
		Kind:        definition.Kind,
		Ref:         OntologyRef{Kind: definition.Kind, Name: definition.Name}.String(),
		Name:        definition.Name,
		Title:       definition.Title,
		Description: definition.Description,
		From:        definition.From,
		To:          definition.To,
	}
}

func sortSummaries(items []Summary) {
	sort.Slice(items, func(i, j int) bool {
		left := string(items[i].Kind) + "\x00" + items[i].Ref
		right := string(items[j].Kind) + "\x00" + items[j].Ref
		return left < right
	})
}

func paginateSummaries(state, scope string, items []Summary, limit int, rawCursor string) ([]Summary, string, error) {
	offset := 0
	if rawCursor != "" {
		cursor, err := decodeReadCursor(rawCursor)
		if err != nil {
			return nil, "", err
		}
		if cursor.State != state || cursor.Scope != scope || cursor.Offset < 0 || cursor.Offset > len(items) {
			return nil, "", publicError(CodeInvalidArgument, "cursor does not match the resolved State and scope", nil)
		}
		offset = cursor.Offset
	}
	end := offset + limit
	if end > len(items) {
		end = len(items)
	}
	page := append([]Summary{}, items[offset:end]...)
	if end == len(items) {
		return page, "", nil
	}
	next, err := encodeReadCursor(readCursor{Version: 1, State: state, Scope: scope, Offset: end})
	return page, next, err
}

func encodeReadCursor(cursor readCursor) (string, error) {
	body, err := json.Marshal(cursor)
	if err != nil {
		return "", publicError(CodeInternal, "encode Ontology cursor", err)
	}
	return base64.RawURLEncoding.EncodeToString(body), nil
}

func decodeReadCursor(raw string) (readCursor, error) {
	body, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return readCursor{}, publicError(CodeInvalidArgument, "invalid Ontology cursor", err)
	}
	var cursor readCursor
	decoder := json.NewDecoder(strings.NewReader(string(body)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cursor); err != nil || cursor.Version != 1 {
		return readCursor{}, publicError(CodeInvalidArgument, "invalid Ontology cursor", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return readCursor{}, publicError(CodeInvalidArgument, "invalid Ontology cursor", err)
	}
	return cursor, nil
}

func enforceReadBudget(result OntologyReadResult) (OntologyReadResult, error) {
	body, err := json.Marshal(result)
	if err != nil {
		return OntologyReadResult{}, publicError(CodeInternal, "encode Ontology read result", err)
	}
	if len(body) > maxReadBytes {
		return OntologyReadResult{}, publicError(CodeResource, "Ontology read result exceeds response resource limit", nil)
	}
	return result, nil
}

func overviewMarkdown(state string, item OntologyReadItem) string {
	var builder strings.Builder
	writeMarkdownHeader(&builder, state, "overview", "", item.Total, item.Cursor)
	builder.WriteString("# Ontology\n\n")
	if len(item.Items) == 0 {
		builder.WriteString("当前 State 没有调用方 Ontology 定义。\n")
		return builder.String()
	}
	for _, summary := range item.Items {
		writeSummaryMarkdown(&builder, summary)
	}
	return builder.String()
}

func domainMarkdown(state string, domain Domain, item OntologyReadItem) string {
	var builder strings.Builder
	writeMarkdownHeader(&builder, state, "domain", item.Ref, item.Total, item.Cursor)
	builder.WriteString("# ")
	builder.WriteString(domain.Name)
	if domain.Title != nil {
		builder.WriteString(" · ")
		builder.WriteString(*domain.Title)
	}
	builder.WriteString("\n\n")
	builder.WriteString(descriptionOrMissing(domain.Description))
	builder.WriteString("\n\n")
	for _, summary := range item.Items {
		writeSummaryMarkdown(&builder, summary)
	}
	return builder.String()
}

func definitionMarkdown(state string, definition Definition) string {
	ref := OntologyRef{Kind: definition.Kind, Name: definition.Name}.String()
	var builder strings.Builder
	writeMarkdownHeader(&builder, state, string(definition.Kind), ref, 0, "")
	builder.WriteString("# ")
	builder.WriteString(definition.Name)
	if definition.Title != nil {
		builder.WriteString(" · ")
		builder.WriteString(*definition.Title)
	}
	builder.WriteString("\n\n")
	builder.WriteString(descriptionOrMissing(definition.Description))
	builder.WriteString("\n\n")
	if definition.Kind == KindNodeDefinition {
		builder.WriteString("- Ref: `")
		builder.WriteString(ref)
		builder.WriteString("`\n")
		if len(definition.Labels) != 0 {
			builder.WriteString("- Additional labels: ")
			builder.WriteString(strings.Join(definition.Labels, ", "))
			builder.WriteByte('\n')
		}
	} else {
		builder.WriteString("- Ref: `")
		builder.WriteString(ref)
		builder.WriteString("`\n- Endpoints: ")
		builder.WriteString(endpointText(definition.From))
		builder.WriteString(" → ")
		builder.WriteString(endpointText(definition.To))
		builder.WriteByte('\n')
	}
	builder.WriteString("\n## Properties\n\n")
	for _, property := range definition.Properties {
		builder.WriteString("- `")
		builder.WriteString(property.Name)
		builder.WriteString("` — ")
		builder.WriteString(property.Type)
		if property.Required {
			builder.WriteString("; required")
		}
		if property.Unique {
			builder.WriteString("; unique")
		}
		builder.WriteString(" — ")
		builder.WriteString(descriptionOrMissing(property.Description))
		builder.WriteByte('\n')
		for _, index := range property.Indexes {
			builder.WriteString("  - index `")
			builder.WriteString(index.Name)
			builder.WriteString("` (")
			builder.WriteString(index.Type)
			builder.WriteString(")\n")
		}
	}
	if len(definition.Constraints) != 0 {
		builder.WriteString("\n## Constraints\n\n")
		for _, constraint := range definition.Constraints {
			builder.WriteString("- ")
			if constraint.Name != "" {
				builder.WriteString("`")
				builder.WriteString(constraint.Name)
				builder.WriteString("` ")
			}
			builder.WriteString(constraint.Type)
			if len(constraint.Properties) != 0 {
				builder.WriteString(" [")
				builder.WriteString(strings.Join(constraint.Properties, ", "))
				builder.WriteString("]")
			}
			builder.WriteByte('\n')
		}
	}
	if len(definition.Indexes) != 0 {
		builder.WriteString("\n## Indexes\n\n")
		for _, index := range definition.Indexes {
			builder.WriteString("- `")
			builder.WriteString(index.Name)
			builder.WriteString("` (")
			builder.WriteString(index.Type)
			builder.WriteString(")")
			if len(index.Targets) != 0 {
				builder.WriteString(" targets=")
				builder.WriteString(strings.Join(index.Targets, ","))
			}
			if len(index.Properties) != 0 {
				builder.WriteString(" properties=")
				builder.WriteString(strings.Join(index.Properties, ","))
			}
			builder.WriteByte('\n')
		}
	}
	return builder.String()
}

func writeMarkdownHeader(builder *strings.Builder, state, kind, ref string, total int, cursor string) {
	builder.WriteString("---\nstate: ")
	builder.WriteString(strconv.Quote(state))
	builder.WriteString("\nkind: ")
	builder.WriteString(strconv.Quote(kind))
	if ref == "" {
		builder.WriteString("\nref: null")
	} else {
		builder.WriteString("\nref: ")
		builder.WriteString(strconv.Quote(ref))
	}
	builder.WriteString("\ntotal: ")
	builder.WriteString(strconv.Itoa(total))
	if cursor == "" {
		builder.WriteString("\ncursor: null")
	} else {
		builder.WriteString("\ncursor: ")
		builder.WriteString(strconv.Quote(cursor))
	}
	builder.WriteString("\n---\n")
}

func writeSummaryMarkdown(builder *strings.Builder, summary Summary) {
	builder.WriteString("- **")
	builder.WriteString(summary.Name)
	if summary.Title != nil {
		builder.WriteString("（")
		builder.WriteString(*summary.Title)
		builder.WriteString("）")
	}
	builder.WriteString("**")
	if summary.Kind == KindRelationshipDefinition {
		builder.WriteString(" — ")
		builder.WriteString(endpointText(summary.From))
		builder.WriteString(" → ")
		builder.WriteString(endpointText(summary.To))
	}
	builder.WriteString(" — ")
	builder.WriteString(descriptionOrMissing(summary.Description))
	builder.WriteString(" `")
	builder.WriteString(summary.Ref)
	builder.WriteString("`\n")
}

func descriptionOrMissing(description *string) string {
	if description == nil {
		return "未提供说明"
	}
	return *description
}

func endpointText(endpoint *string) string {
	if endpoint == nil {
		return "any"
	}
	return *endpoint
}

func cloneDomain(value Domain) Domain {
	copyValue := value
	copyValue.Includes = append([]string(nil), value.Includes...)
	return copyValue
}

func cloneDefinition(value Definition) Definition {
	raw, err := json.Marshal(value)
	if err != nil {
		return value
	}
	var copyValue Definition
	if err := json.Unmarshal(raw, &copyValue); err != nil {
		return value
	}
	copyValue.Kind = value.Kind
	for i := range value.Properties {
		for j := range value.Properties[i].Indexes {
			if i < len(copyValue.Properties) && j < len(copyValue.Properties[i].Indexes) {
				copyValue.Properties[i].Indexes[j].hiddenOptions =
					cloneAnyMap(value.Properties[i].Indexes[j].hiddenOptions)
			}
		}
	}
	for i := range value.Indexes {
		if i < len(copyValue.Indexes) {
			copyValue.Indexes[i].hiddenOptions = cloneAnyMap(value.Indexes[i].hiddenOptions)
		}
	}
	return copyValue
}

func validateResolvedState(value string) error {
	if !strings.HasPrefix(value, "commit/") || len(value) != len("commit/")+64 {
		return publicError(CodeInvalidArgument, "resolved State must be commit/<64-hex>", nil)
	}
	for _, r := range strings.TrimPrefix(value, "commit/") {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return publicError(CodeInvalidArgument, "resolved State must be canonical lowercase commit/<64-hex>", nil)
		}
	}
	return nil
}

func validateBranchName(branch string) error {
	if strings.TrimSpace(branch) == "" {
		return publicError(CodeInvalidArgument, "branch is required", nil)
	}
	if strings.ContainsRune(branch, 0) {
		return publicError(CodeInvalidArgument, "branch contains NUL", nil)
	}
	return nil
}
