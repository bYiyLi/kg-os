package mcpserver

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/bYiyLi/kg-os/internal/kernel"
)

type PreviewInput struct {
	Offset       int    `json:"offset,omitempty" jsonschema:"Zero-based line offset in the complete Markdown view; default 0."`
	Limit        *int   `json:"limit,omitempty" jsonschema:"Lines to return, 100 through 500; default 300. This limits the returned window, not the full view generation."`
	ViewRevision string `json:"viewRevision,omitempty" jsonschema:"Revision from a previous preview call to read the same frozen view; when omitted, the latest Branch Head set is resolved and an identical cached view is reused."`
}
type PreviewOutput struct {
	TotalLines   int    `json:"totalLines" jsonschema:"Total lines in the complete frozen view."`
	Offset       int    `json:"offset"`
	LineCount    int    `json:"lineCount" jsonschema:"Actual lines returned; use offset plus lineCount for continuation."`
	ViewRevision string `json:"viewRevision" jsonschema:"Opaque frozen view identifier, not a Commit or Branch reference."`
	Preview      string `json:"preview"`
}
type previewCacheEntry struct {
	lines       []string
	expires     time.Time
	principal   string
	fingerprint string
}
type previewCacheKey struct {
	principal   string
	fingerprint string
}
type previewCacheBuild struct {
	done     chan struct{}
	revision string
	entry    previewCacheEntry
	err      error
}
type previewCache struct {
	mu            sync.Mutex
	entries       map[string]previewCacheEntry
	byFingerprint map[previewCacheKey]string
	builds        map[previewCacheKey]*previewCacheBuild
	order         []string
}

func (c *previewCache) initialize() {
	if c.entries == nil {
		c.entries = make(map[string]previewCacheEntry)
	}
	if c.byFingerprint == nil {
		c.byFingerprint = make(map[previewCacheKey]string)
	}
	if c.builds == nil {
		c.builds = make(map[previewCacheKey]*previewCacheBuild)
	}
}

func (c *previewCache) remove(id string) {
	entry, ok := c.entries[id]
	if !ok {
		return
	}
	delete(c.entries, id)
	if entry.fingerprint != "" {
		key := previewCacheKey{principal: entry.principal, fingerprint: entry.fingerprint}
		if c.byFingerprint[key] == id {
			delete(c.byFingerprint, key)
		}
	}
}

func (c *previewCache) prune(now time.Time) {
	c.initialize()
	active := c.order[:0]
	for _, id := range c.order {
		entry, ok := c.entries[id]
		if !ok {
			continue
		}
		if !entry.expires.After(now) {
			c.remove(id)
			continue
		}
		active = append(active, id)
	}
	c.order = active
}

func (c *previewCache) getRevision(revision, principal string) (previewCacheEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.initialize()
	c.prune(time.Now())
	entry, ok := c.entries[revision]
	if !ok || entry.principal != principal {
		return previewCacheEntry{}, false
	}
	return entry, true
}

// getOrBuild reuses a complete view for the same principal and immutable Branch
// Head set. Concurrent cold requests for the same identity share one build.
func (c *previewCache) getOrBuild(ctx context.Context, key previewCacheKey, maxEntries int, ttl time.Duration, build func() ([]string, error)) (string, previewCacheEntry, error) {
	if err := ctx.Err(); err != nil {
		return "", previewCacheEntry{}, err
	}
	c.mu.Lock()
	c.initialize()
	c.prune(time.Now())
	if revision, ok := c.byFingerprint[key]; ok {
		if entry, exists := c.entries[revision]; exists && entry.expires.After(time.Now()) && entry.principal == key.principal {
			c.mu.Unlock()
			return revision, entry, nil
		}
		delete(c.byFingerprint, key)
	}
	if pending, ok := c.builds[key]; ok {
		done := pending.done
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return "", previewCacheEntry{}, ctx.Err()
		case <-done:
			if err := ctx.Err(); err != nil {
				return "", previewCacheEntry{}, err
			}
			return pending.revision, pending.entry, pending.err
		}
	}
	pending := &previewCacheBuild{done: make(chan struct{})}
	c.builds[key] = pending
	c.mu.Unlock()

	// Always release waiters if a build panics. Let the original panic
	// propagate to the caller's request recovery boundary.
	defer func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.builds[key] == pending {
			pending.err = fmt.Errorf("INTERNAL_ERROR: Preview build interrupted")
			delete(c.builds, key)
			close(pending.done)
		}
	}()
	lines, err := build()
	if err == nil {
		err = ctx.Err()
	}
	revision := ""
	entry := previewCacheEntry{}
	if err == nil {
		revision, err = newPreviewRevision()
	}
	if err == nil {
		entry = previewCacheEntry{
			lines: lines, expires: time.Now().Add(ttl),
			principal: key.principal, fingerprint: key.fingerprint,
		}
	}

	c.mu.Lock()
	if err == nil {
		c.prune(time.Now())
		for len(c.entries) >= maxEntries && len(c.order) > 0 {
			oldest := c.order[0]
			c.order = c.order[1:]
			c.remove(oldest)
		}
		c.entries[revision] = entry
		c.byFingerprint[key] = revision
		c.order = append(c.order, revision)
		pending.revision = revision
		pending.entry = entry
	}
	pending.err = err
	delete(c.builds, key)
	close(pending.done)
	c.mu.Unlock()
	return revision, entry, err
}

func previewString(v *string) string {
	if v == nil {
		return "—"
	}
	return *v
}
func summaryFromMessage(message *string) string {
	if message == nil {
		return "无规范简介"
	}
	lines := strings.Split(strings.ReplaceAll(*message, "\r\n", "\n"), "\n")
	begin := -1
	for idx, line := range lines {
		if line == "## 简介" && begin == -1 {
			begin = idx
		}
		if line == "## 改动" && begin >= 0 {
			for _, candidate := range lines[begin+1 : idx] {
				if strings.TrimSpace(candidate) != "" {
					return candidate
				}
			}
			break
		}
	}
	return "无规范简介"
}

type previewDefinition struct {
	summary     kernel.Summary
	body        string
	sourceBytes int
}
type previewDomain struct {
	summary     kernel.Summary
	members     []kernel.Summary
	body        string
	sourceBytes int
}
type branchSnapshot struct {
	name, head  string
	commit      kernel.EvolutionGetResult
	domains     []previewDomain
	definitions []previewDefinition
}
type previewHeadSet struct {
	defaultBranch string
	branches      []kernel.EvolutionRefItem
	fingerprint   string
}
type previewBuilder struct {
	kernel         *kernel.Service
	maxItems       int
	remainingBytes *int
}

func renderPreviewObject(value kernel.ObjectValue, usedBytes, sourceBudget int) (string, int, error) {
	jsonBody, err := kernel.RenderObjectJSON(value)
	if err != nil {
		return "", 0, err
	}
	if usedBytes > sourceBudget || len(jsonBody) > sourceBudget-usedBytes {
		return "", 0, fmt.Errorf("RESOURCE_ERROR: Preview source exceeds document budget")
	}
	yamlBody, err := kernel.RenderObjectYAML(value)
	if err != nil {
		return "", 0, err
	}
	if len(yamlBody) > sourceBudget-usedBytes-len(jsonBody) {
		return "", 0, fmt.Errorf("RESOURCE_ERROR: Preview source exceeds document budget")
	}
	return string(yamlBody), len(yamlBody) + len(jsonBody), nil
}

func (b previewBuilder) snapshot(ctx context.Context, head string) (branchSnapshot, error) {
	if !strings.HasPrefix(head, "commit/") {
		return branchSnapshot{}, fmt.Errorf("RESOURCE_ERROR: Branch Head is not pinned")
	}
	view, err := b.kernel.ReadOntologySnapshotView(ctx, head)
	if err != nil {
		return branchSnapshot{}, err
	}
	if view.State != head || view.Commit.State != head || view.Commit.Consistency.Status != "valid" {
		return branchSnapshot{}, fmt.Errorf("RESOURCE_ERROR: pinned Ontology Snapshot changed or is inconsistent")
	}
	if len(view.Domains)+len(view.Definitions) > b.maxItems {
		return branchSnapshot{}, fmt.Errorf("RESOURCE_ERROR: Ontology exceeds view budget")
	}
	snapshot := branchSnapshot{head: head, commit: view.Commit}
	sourceBudget := maxMarkdownBytes
	if b.remainingBytes != nil && *b.remainingBytes < sourceBudget {
		sourceBudget = *b.remainingBytes
	}
	sourceBytes := 0
	for _, item := range view.Domains {
		if err := ctx.Err(); err != nil {
			return branchSnapshot{}, err
		}
		if item.Summary.Kind != kernel.KindDomain || item.Value.Kind != kernel.KindDomain || item.Value.Domain == nil {
			return branchSnapshot{}, fmt.Errorf("RESOURCE_ERROR: invalid Domain Snapshot projection")
		}
		body, itemBytes, renderErr := renderPreviewObject(item.Value, sourceBytes, sourceBudget)
		if renderErr != nil {
			return branchSnapshot{}, renderErr
		}
		sourceBytes += itemBytes
		snapshot.domains = append(snapshot.domains, previewDomain{
			summary: item.Summary, members: append([]kernel.Summary(nil), item.Members...),
			body: body, sourceBytes: itemBytes,
		})
	}
	for _, item := range view.Definitions {
		if err := ctx.Err(); err != nil {
			return branchSnapshot{}, err
		}
		if (item.Summary.Kind != kernel.KindNodeDefinition && item.Summary.Kind != kernel.KindRelationshipDefinition) || item.Value.Kind != item.Summary.Kind || item.Value.Definition == nil {
			return branchSnapshot{}, fmt.Errorf("RESOURCE_ERROR: invalid Definition Snapshot projection")
		}
		body, itemBytes, renderErr := renderPreviewObject(item.Value, sourceBytes, sourceBudget)
		if renderErr != nil {
			return branchSnapshot{}, renderErr
		}
		sourceBytes += itemBytes
		snapshot.definitions = append(snapshot.definitions, previewDefinition{
			summary: item.Summary, body: body, sourceBytes: itemBytes,
		})
	}
	return snapshot, nil
}
func (b previewBuilder) consumeSourceBudget(snapshot branchSnapshot) error {
	if b.remainingBytes == nil {
		return nil
	}
	for _, item := range snapshot.domains {
		if item.sourceBytes > *b.remainingBytes {
			return fmt.Errorf("RESOURCE_ERROR: Preview source exceeds document budget")
		}
		*b.remainingBytes -= item.sourceBytes
	}
	for _, item := range snapshot.definitions {
		if item.sourceBytes > *b.remainingBytes {
			return fmt.Errorf("RESOURCE_ERROR: Preview source exceeds document budget")
		}
		*b.remainingBytes -= item.sourceBytes
	}
	return nil
}

func buildBranchSnapshots(branches []kernel.EvolutionRefItem, load func(string) (branchSnapshot, error), consume func(branchSnapshot) error) ([]branchSnapshot, error) {
	byState := make(map[string]branchSnapshot, len(branches))
	seenNames := make(map[string]struct{}, len(branches))
	snapshots := make([]branchSnapshot, 0, len(branches))
	for _, branch := range branches {
		if branch.Name == "" || !strings.HasPrefix(branch.State, "commit/") {
			return nil, fmt.Errorf("RESOURCE_ERROR: invalid Branch identity or unpinned Head")
		}
		if _, exists := seenNames[branch.Name]; exists {
			return nil, fmt.Errorf("RESOURCE_ERROR: duplicate Branch name")
		}
		seenNames[branch.Name] = struct{}{}
		snapshot, exists := byState[branch.State]
		if !exists {
			loaded, err := load(branch.State)
			if err != nil {
				return nil, err
			}
			if loaded.head != branch.State {
				return nil, fmt.Errorf("RESOURCE_ERROR: Snapshot State does not match Branch Head")
			}
			snapshot = loaded
			byState[branch.State] = loaded
		}
		if consume != nil {
			if err := consume(snapshot); err != nil {
				return nil, err
			}
		}
		snapshot.name = branch.Name
		snapshots = append(snapshots, snapshot)
	}
	return snapshots, nil
}

type previewBranchIdentity struct {
	Name  string
	State string
}

type previewFingerprintPayload struct {
	Version       int
	DefaultBranch string
	Branches      []previewBranchIdentity
}

func previewHeadFingerprint(defaultBranch string, branches []kernel.EvolutionRefItem) (string, error) {
	ordered := make([]previewBranchIdentity, len(branches))
	for i, branch := range branches {
		ordered[i] = previewBranchIdentity{Name: branch.Name, State: branch.State}
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Name < ordered[j].Name })
	payload, err := json.Marshal(previewFingerprintPayload{Version: 1, DefaultBranch: defaultBranch, Branches: ordered})
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:]), nil
}

func readPreviewHeads(ctx context.Context, k *kernel.Service) (previewHeadSet, error) {
	overview, err := k.EvolutionOverview(ctx)
	if err != nil {
		return previewHeadSet{}, err
	}
	defaultBranch := strings.TrimPrefix(overview.DefaultBranch, "branch/")
	if defaultBranch == "" {
		return previewHeadSet{}, fmt.Errorf("RESOURCE_ERROR: default Branch is missing")
	}
	refs, err := k.EvolutionBranchList(ctx)
	if err != nil {
		return previewHeadSet{}, err
	}
	branches := append([]kernel.EvolutionRefItem(nil), refs.Items...)
	sort.Slice(branches, func(i, j int) bool { return branches[i].Name < branches[j].Name })
	seen := make(map[string]struct{}, len(branches))
	defaultFound := false
	for _, branch := range branches {
		if branch.Name == "" || !strings.HasPrefix(branch.State, "commit/") {
			return previewHeadSet{}, fmt.Errorf("RESOURCE_ERROR: invalid Branch identity or unpinned Head")
		}
		if _, exists := seen[branch.Name]; exists {
			return previewHeadSet{}, fmt.Errorf("RESOURCE_ERROR: duplicate Branch name")
		}
		seen[branch.Name] = struct{}{}
		if branch.Name == defaultBranch {
			defaultFound = true
		}
	}
	if !defaultFound {
		return previewHeadSet{}, fmt.Errorf("RESOURCE_ERROR: default Branch is not present in Branch list")
	}
	fingerprint, err := previewHeadFingerprint(defaultBranch, branches)
	if err != nil {
		return previewHeadSet{}, err
	}
	return previewHeadSet{defaultBranch: defaultBranch, branches: branches, fingerprint: fingerprint}, nil
}

func newPreviewRevision() (string, error) {
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(token[:]), nil
}

func definitionGraph(definitions []previewDefinition) (string, error) {
	lines := []string{"flowchart LR"}
	ids := make(map[string]string, len(definitions))
	for idx, definition := range definitions {
		id := fmt.Sprintf("d%d", idx)
		ids[definition.summary.Ref] = id
		lines = append(lines, fmt.Sprintf("  %s[\"%s\"]", id, mermaidLabel(definition.summary.Ref)))
	}
	for _, definition := range definitions {
		if definition.summary.Kind != kernel.KindRelationshipDefinition {
			continue
		}
		fromRef, toRef := "", ""
		if definition.summary.From != nil {
			fromRef = *definition.summary.From
		}
		if definition.summary.To != nil {
			toRef = *definition.summary.To
		}
		from, hasFrom := ids[fromRef]
		to, hasTo := ids[toRef]
		if hasFrom && hasTo {
			lines = append(lines, fmt.Sprintf("  %s -->|\"%s\"| %s", from, mermaidLabel(definition.summary.Ref), to))
		} else {
			lines = append(lines, fmt.Sprintf("  %s[\"%s\"]", ids[definition.summary.Ref], mermaidLabel(definition.summary.Ref+"（端点无类型约束或未在模型中）")))
		}
	}
	return strings.Join(lines, "\n"), nil
}

func renderBranch(d *viewDoc, snapshot branchSnapshot, id int) error {
	if err := d.begin(id); err != nil {
		return err
	}
	parents := make([]string, len(snapshot.commit.Parents))
	for i, p := range snapshot.commit.Parents {
		parents[i] = navigation(p)
	}
	parentText := strings.Join(parents, ", ")
	if parentText == "" {
		parentText = "—"
	}
	d.lines = append(d.lines, fmt.Sprintf("## %s", navigation(snapshot.name)), "",
		fmt.Sprintf("**Ref:** %s", navigation("branch/"+snapshot.name)),
		fmt.Sprintf("**State:** %s", navigation(snapshot.head)),
		"", "### Head Commit", "", "| Field | Value |", "| --- | --- |",
		fmt.Sprintf("| Author | %s |", navigation(previewString(snapshot.commit.Author))),
		"| Message | 见下文原文代码块 |",
		fmt.Sprintf("| Committed At | %d（UTC Unix microseconds） |", snapshot.commit.CommittedAt),
		fmt.Sprintf("| Parents | %s |", parentText),
		"", "### Commit Message", "")
	commitMessage(&d.lines, snapshot.commit.Message)
	d.lines = append(d.lines, "", "### Ontology", "", "#### 目录", "")
	graphID, domainID, indexID, detailsID := d.reserve(), d.reserve(), d.reserve(), d.reserve()
	d.lines = append(d.lines, "| Section | Offset | Lines |", "| --- | ---: | ---: |")
	d.addIndexLine(func() string {
		return fmt.Sprintf("| 模型关系图 | %s | %s |", d.offset(graphID), d.length(graphID))
	})
	d.addIndexLine(func() string {
		return fmt.Sprintf("| Domain 组织 | %s | %s |", d.offset(domainID), d.length(domainID))
	})
	d.addIndexLine(func() string {
		return fmt.Sprintf("| Definition 索引 | %s | %s |", d.offset(indexID), d.length(indexID))
	})
	d.addIndexLine(func() string {
		return fmt.Sprintf("| Definition 详情 | %s | %s |", d.offset(detailsID), d.length(detailsID))
	})
	d.lines = append(d.lines, "")

	if err := d.begin(graphID); err != nil {
		return err
	}
	d.lines = append(d.lines, "#### 模型关系图", "")
	graph, err := definitionGraph(snapshot.definitions)
	if err != nil {
		return err
	}
	appendFence(&d.lines, graph, "mermaid")
	d.lines = append(d.lines, "")
	if err := d.end(graphID); err != nil {
		return err
	}

	if err := d.begin(domainID); err != nil {
		return err
	}
	d.lines = append(d.lines, "#### Domain 组织", "", "| Domain Ref | Title | Description |", "| --- | --- | --- |")
	for _, domain := range snapshot.domains {
		d.lines = append(d.lines, fmt.Sprintf("| %s | %s | %s |", navigation(domain.summary.Ref), navigation(previewString(domain.summary.Title)), navigation(previewString(domain.summary.Description))))
	}
	d.lines = append(d.lines, "", "| Domain Ref | Member Ref |", "| --- | --- |")
	for _, domain := range snapshot.domains {
		for _, member := range domain.members {
			d.lines = append(d.lines, fmt.Sprintf("| %s | %s |", navigation(domain.summary.Ref), navigation(member.Ref)))
		}
	}
	d.lines = append(d.lines, "")
	for _, domain := range snapshot.domains {
		d.lines = append(d.lines, fmt.Sprintf("##### %s", navigation(domain.summary.Ref)), "")
		appendFence(&d.lines, domain.body, "yaml")
		d.lines = append(d.lines, "")
	}
	if err := d.end(domainID); err != nil {
		return err
	}

	definitionIDs := make([]int, len(snapshot.definitions))
	for i := range definitionIDs {
		definitionIDs[i] = d.reserve()
	}
	if err := d.begin(indexID); err != nil {
		return err
	}
	d.lines = append(d.lines, "#### Definition 索引", "", "| Ref | Title | Description | Offset | Lines |", "| --- | --- | --- | ---: | ---: |")
	for idx, definition := range snapshot.definitions {
		d.addIndexLine(func() string {
			return fmt.Sprintf("| %s | %s | %s | %s | %s |",
				navigation(definition.summary.Ref),
				navigation(previewString(definition.summary.Title)),
				navigation(previewString(definition.summary.Description)),
				d.offset(definitionIDs[idx]), d.length(definitionIDs[idx]))
		})
	}
	d.lines = append(d.lines, "")
	if err := d.end(indexID); err != nil {
		return err
	}
	if err := d.begin(detailsID); err != nil {
		return err
	}
	d.lines = append(d.lines, "#### Definition 详情", "")
	for index, definition := range snapshot.definitions {
		if err := d.begin(definitionIDs[index]); err != nil {
			return err
		}
		d.lines = append(d.lines, fmt.Sprintf("##### %s", navigation(definition.summary.Ref)), "")
		appendFence(&d.lines, definition.body, "yaml")
		d.lines = append(d.lines, "")
		if err := d.end(definitionIDs[index]); err != nil {
			return err
		}
	}
	if err := d.end(detailsID); err != nil {
		return err
	}
	return d.end(id)
}

func renderPreview(ctx context.Context, k *kernel.Service, maxItems int, heads previewHeadSet) ([]string, error) {
	remaining := maxMarkdownBytes
	b := previewBuilder{kernel: k, maxItems: maxItems, remainingBytes: &remaining}
	snapshots, err := buildBranchSnapshots(heads.branches, func(state string) (branchSnapshot, error) {
		return b.snapshot(ctx, state)
	}, b.consumeSourceBudget)
	if err != nil {
		return nil, err
	}
	d := newViewDoc()
	ids := make([]int, len(snapshots))
	for i := range ids {
		ids[i] = d.reserve()
	}
	defaultBranch := heads.defaultBranch
	if !strings.HasPrefix(defaultBranch, "branch/") {
		defaultBranch = "branch/" + defaultBranch
	}
	d.lines = append(d.lines, "# 分支", "", fmt.Sprintf("**Default:** %s", navigation(defaultBranch)), "",
		"| Branch | Head Commit | 当前简介（首行） | Offset | Lines |",
		"| --- | --- | --- | ---: | ---: |")
	for idx, snapshot := range snapshots {
		d.addIndexLine(func() string {
			return fmt.Sprintf("| %s | %s | %s | %s | %s |", navigation(snapshot.name), navigation(snapshot.head),
				navigation(summaryFromMessage(snapshot.commit.Message)), d.offset(ids[idx]), d.length(ids[idx]))
		})
	}
	d.lines = append(d.lines, "", "---", "")
	for idx, snapshot := range snapshots {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := renderBranch(d, snapshot, ids[idx]); err != nil {
			return nil, err
		}
	}
	return d.finish()
}

func (s *Server) preview(ctx context.Context, principal string, input PreviewInput) (PreviewOutput, error) {
	limit := 300
	if input.Limit != nil {
		limit = *input.Limit
	}
	if limit < 100 || limit > 500 || input.Offset < 0 {
		return PreviewOutput{}, fmt.Errorf("INVALID_ARGUMENT: Invalid preview line window")
	}
	var revision string
	var entry previewCacheEntry
	if input.ViewRevision != "" {
		var exists bool
		entry, exists = s.previewCache.getRevision(input.ViewRevision, principal)
		if !exists {
			return PreviewOutput{}, fmt.Errorf("VIEW_EXPIRED: Preview revision is expired or unavailable")
		}
		revision = input.ViewRevision
	} else {
		heads, err := readPreviewHeads(ctx, s.kernel)
		if err != nil {
			return PreviewOutput{}, err
		}
		key := previewCacheKey{principal: principal, fingerprint: heads.fingerprint}
		revision, entry, err = s.previewCache.getOrBuild(ctx, key, s.previewCacheEntries, s.previewCacheTTL, func() ([]string, error) {
			return renderPreview(ctx, s.kernel, s.previewMaxItems, heads)
		})
		if err != nil {
			return PreviewOutput{}, err
		}
	}
	if err := ctx.Err(); err != nil {
		return PreviewOutput{}, err
	}
	if input.Offset > len(entry.lines) {
		return PreviewOutput{}, fmt.Errorf("INVALID_ARGUMENT: offset exceeds totalLines")
	}
	end := min(input.Offset+limit, len(entry.lines))
	page := entry.lines[input.Offset:end]
	text := ""
	if len(page) > 0 {
		text = strings.Join(page, "\n") + "\n"
	}
	return PreviewOutput{TotalLines: len(entry.lines), Offset: input.Offset, LineCount: len(page), ViewRevision: revision, Preview: text}, nil
}
