package kernel

import (
	"context"
	"encoding/json"
	"sort"
	"strings"

	"github.com/bYiyLi/kg-os/internal/observability"
)

// OntologySnapshotView is an internal, fully decoded read projection for
// consumers that need the complete Ontology at one immutable Commit.
type OntologySnapshotView struct {
	State       string
	Commit      EvolutionGetResult
	Domains     []OntologySnapshotObject
	Definitions []OntologySnapshotObject
}

// OntologySnapshotObject contains a detached canonical Object Value and its
// in-memory Domain membership. It never exposes the mutable decoder snapshot.
type OntologySnapshotObject struct {
	Summary Summary
	Value   ObjectValue
	Members []Summary
}

// ReadOntologySnapshotView reads one immutable Commit, obtains its metadata,
// and decodes the complete Ontology exactly once. The decoder performs the
// same Graph Type, Binding, Constraint, Index and consistency checks as the
// regular Ontology/Object read paths.
func (service *Service) ReadOntologySnapshotView(ctx context.Context, at string) (result OntologySnapshotView, loggedErr error) {
	ctx, span := observability.StartOperation(ctx, "kernel.ontology.snapshot_view")
	defer func() {
		if loggedErr != nil {
			observability.SpanOutcome(span, "failed")
		} else {
			observability.SpanOutcome(span, "succeeded")
		}
		span.End()
	}()

	if !strings.HasPrefix(at, "commit/") {
		return OntologySnapshotView{}, publicError(CodeInvalidArgument, "Ontology Snapshot View requires an immutable Commit", nil)
	}
	if err := validateStateRef(at); err != nil {
		return OntologySnapshotView{}, err
	}

	if err := ctx.Err(); err != nil {
		return OntologySnapshotView{}, err
	}
	commit, err := service.database.GetCommit(ctx, at)
	if err != nil {
		return OntologySnapshotView{}, AsPublicError(err)
	}
	if err := ctx.Err(); err != nil {
		return OntologySnapshotView{}, err
	}
	if commit.Commit != at {
		return OntologySnapshotView{}, publicError(CodeConsistency, "Commit metadata does not match pinned State", nil)
	}

	decoded, err := service.decodeResolvedSnapshot(ctx, at)
	if err != nil {
		return OntologySnapshotView{}, err
	}
	if err := ctx.Err(); err != nil {
		return OntologySnapshotView{}, err
	}
	if decoded.State != at {
		return OntologySnapshotView{}, publicError(CodeConsistency, "Ontology Snapshot does not match pinned State", nil)
	}

	result = OntologySnapshotView{
		State: at,
		Commit: EvolutionGetResult{
			State: at, Parents: append([]string(nil), commit.Parents...),
			Author: commit.Author, Message: commit.Message, CommittedAt: commit.CommittedAt,
			Consistency: ConsistencyStatus{Status: "valid", Issues: []ConsistencyIssue{}},
			HasData:     commit.HasData,
		},
		Domains:     make([]OntologySnapshotObject, 0, len(decoded.Domains)),
		Definitions: make([]OntologySnapshotObject, 0, len(decoded.Definitions)),
	}
	if commit.HasData {
		result.Commit.Data = append(json.RawMessage(nil), commit.Data...)
	} else {
		result.Commit.Data = json.RawMessage("null")
	}

	domainNames := make([]string, 0, len(decoded.Domains))
	for name := range decoded.Domains {
		domainNames = append(domainNames, name)
	}
	sort.Slice(domainNames, func(i, j int) bool {
		return (OntologyRef{Kind: KindDomain, Name: domainNames[i]}).String() <
			(OntologyRef{Kind: KindDomain, Name: domainNames[j]}).String()
	})
	for _, name := range domainNames {
		if err := ctx.Err(); err != nil {
			return OntologySnapshotView{}, err
		}
		ref := OntologyRef{Kind: KindDomain, Name: name}
		record := decoded.Domains[name]
		value, valueErr := decoded.objectValue(ref)
		if valueErr != nil {
			return OntologySnapshotView{}, consistencyWrap("Domain Snapshot projection failed", valueErr)
		}
		summary, summaryErr := decoded.summary(ref)
		if summaryErr != nil {
			return OntologySnapshotView{}, consistencyWrap("Domain Snapshot summary failed", summaryErr)
		}
		members := make([]Summary, 0, len(record.Value.Includes))
		for _, raw := range record.Value.Includes {
			if err := ctx.Err(); err != nil {
				return OntologySnapshotView{}, err
			}
			memberRef, parseErr := ParseOntologyRef(raw)
			if parseErr != nil {
				return OntologySnapshotView{}, consistencyWrap("Domain contains an invalid member Ref", parseErr)
			}
			member, memberErr := decoded.summary(memberRef)
			if memberErr != nil {
				return OntologySnapshotView{}, consistencyWrap("Domain contains a missing member", memberErr)
			}
			members = append(members, member)
		}
		sortSummaries(members)
		result.Domains = append(result.Domains, OntologySnapshotObject{
			Summary: summary, Value: value, Members: members,
		})
	}

	definitionRefs := make([]OntologyRef, 0, len(decoded.Definitions))
	for ref := range decoded.Definitions {
		definitionRefs = append(definitionRefs, ref)
	}
	sort.Slice(definitionRefs, func(i, j int) bool {
		return definitionRefs[i].String() < definitionRefs[j].String()
	})
	for _, ref := range definitionRefs {
		if err := ctx.Err(); err != nil {
			return OntologySnapshotView{}, err
		}
		value, valueErr := decoded.objectValue(ref)
		if valueErr != nil {
			return OntologySnapshotView{}, consistencyWrap("Definition Snapshot projection failed", valueErr)
		}
		summary, summaryErr := decoded.summary(ref)
		if summaryErr != nil {
			return OntologySnapshotView{}, consistencyWrap("Definition Snapshot summary failed", summaryErr)
		}
		result.Definitions = append(result.Definitions, OntologySnapshotObject{
			Summary: summary, Value: value,
		})
	}
	return result, nil
}
