package mcpserver

import (
	"strings"
	"testing"

	"github.com/bYiyLi/kg-os/internal/kernel"
)

func previewTestString(s string) *string { return &s }

func TestPreviewSummaryAndNavigationSafety(t *testing.T) {
	samples := []struct {
		value *string
		want  string
	}{
		{nil, "无规范简介"},
		{previewTestString("Historical message"), "无规范简介"},
		{previewTestString("## 改动\n- first\n## 简介\nlate"), "无规范简介"},
		{previewTestString("## 简介\n\nFull model\n## 改动\n- updated"), "Full model"},
		{previewTestString("## 简介\r\n\r\nReal-world model\r\n## 改动\r\n- updated"), "Real-world model"},
		{previewTestString("## 简介\n\n## 改动"), "无规范简介"},
		{previewTestString("## 简介\nfirst\nsecond\n## 改动\n- updated"), "first"},
	}
	for i, entry := range samples {
		if got := summaryFromMessage(entry.value); got != entry.want {
			t.Errorf("%d: %q != %q", i, got, entry.want)
		}
	}
	for _, unsafe := range []string{"<h1>untrusted</h1>", "pipe|cell", "inject\n## false heading",
		"a\\b", "*bullet*", "& ampersand", "[link](evil)"} {
		escaped := navigation(unsafe)
		if strings.Contains(escaped, "<h1>") || strings.Contains(escaped, "\n") || strings.Contains(escaped, "|") {
			t.Errorf("unsafe rendered navigation: %q", escaped)
		}
	}
	tick := string(rune(96))
	var fenced []string
	appendFence(&fenced, tick+tick+tick+"\nData\n"+strings.Repeat(tick, 5), "markdown")
	if fenced[0] != strings.Repeat(tick, 6)+"markdown" || fenced[len(fenced)-1] != strings.Repeat(tick, 6) {
		t.Fatalf("fenced Markdown injection: %#v", fenced)
	}
}

func TestPreviewDefinitionGraphUsesValidatedSnapshotSummaryEndpoints(t *testing.T) {
	from, to := "node:Person", "node:Company"
	nodeA := previewDefinition{summary: kernel.Summary{Kind: kernel.KindNodeDefinition, Ref: from, Name: "Person"}}
	nodeB := previewDefinition{summary: kernel.Summary{Kind: kernel.KindNodeDefinition, Ref: to, Name: "Company"}}
	edge := previewDefinition{summary: kernel.Summary{
		Kind: kernel.KindRelationshipDefinition, Ref: "relationship:WORKS_AT", Name: "WORKS_AT",
		From: &from, To: &to,
	}}
	graph, err := definitionGraph([]previewDefinition{nodeA, nodeB, edge})
	if err != nil || !strings.Contains(graph, "d0 -->|") || !strings.Contains(graph, "| d1") {
		t.Fatalf("endpoint type edge missing: %s %v", graph, err)
	}
	edge.summary.From, edge.summary.To = nil, nil
	graph, err = definitionGraph([]previewDefinition{nodeA, nodeB, edge})
	if err != nil || !strings.Contains(graph, "端点无类型约束") {
		t.Fatalf("unconstrained relation falsely typed: %s %v", graph, err)
	}
	missing := "node:Ghost"
	edge.summary.From, edge.summary.To = &missing, &to
	graph, err = definitionGraph([]previewDefinition{nodeA, nodeB, edge})
	if err != nil || strings.Contains(graph, " -->|") || !strings.Contains(graph, "端点无类型约束") {
		t.Fatalf("missing endpoint produced a phantom edge: %s %v", graph, err)
	}
}
