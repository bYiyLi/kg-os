//go:build lithograph_smoke

package kernel_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/bYiyLi/kg-os/internal/kernel"
)

func TestKnowledgeOnlyPatchKeepsSchemaConstraintsAndNoOp(t *testing.T) {
	root := t.TempDir()
	writeKernelIntegrationConfig(t, root)
	ctx := context.Background()
	runtime, err := openKernelIntegrationRuntime(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	state, err := runtime.Database.ResolveState(ctx, "branch/main")
	if err != nil {
		t.Fatal(err)
	}
	model, err := runtime.Kernel.PatchObjects(ctx, kernel.PatchRequest{
		BaseState: state, Branch: "main",
		Patch: addObjectPatch(t, "new:node-definition:Account", kernel.ObjectValue{
			Kind: kernel.KindNodeDefinition,
			Definition: &kernel.Definition{
				Kind: kernel.KindNodeDefinition, Name: "Account",
				Properties:  []kernel.Property{{Name: "key", Type: "STRING", Required: true, Unique: true}},
				Constraints: []kernel.Constraint{},
			},
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	created, err := runtime.Kernel.PatchObjects(ctx, kernel.PatchRequest{
		BaseState: model.State, Branch: "main",
		Patch: addRawObjectPatch("new:knowledge-node:valid", "labels: [\"Account\"]\nproperties:\n  \"key\": \"existing\"\n"),
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, properties := range map[string]string{
		"required": "properties: {}\n",
		"unique":   "properties:\n  \"key\": \"existing\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := runtime.Kernel.PatchObjects(ctx, kernel.PatchRequest{
				BaseState: created.State, Branch: "main",
				Patch: addRawObjectPatch("new:knowledge-node:rejected", "labels: [\"Account\"]\n"+properties),
			})
			if err == nil {
				t.Fatal("Knowledge-only Patch bypassed an existing Schema constraint")
			}
			assertMainState(t, runtime, created.State)
		})
	}
	body, err := runtime.Kernel.ReadObject(ctx, created.State, created.Created[0].Ref)
	if err != nil {
		t.Fatal(err)
	}
	unchanged, err := runtime.Kernel.PatchObjects(ctx, kernel.PatchRequest{
		BaseState: created.State, Branch: "main",
		Patch: replaceObjectPatch(body.Ref, string(body.YAML), string(body.YAML)),
	})
	if err != nil || unchanged.State != created.State {
		t.Fatalf("Knowledge no-op changed State: %#v, %v", unchanged, err)
	}
}

// Measures the complete normal Patch entry, including immutable base validation.
// The fixture is excluded from timing, and each iteration updates one object.
func BenchmarkKnowledgePatchByOntologySize(b *testing.B) {
	for _, count := range []int{50, 100} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			root := b.TempDir()
			writeKernelIntegrationConfig(b, root)
			ctx := context.Background()
			runtime, err := openKernelIntegrationRuntime(ctx, root)
			if err != nil {
				b.Fatal(err)
			}
			b.Cleanup(func() { _ = runtime.Close() })
			state, err := runtime.Database.ResolveState(ctx, "branch/main")
			if err != nil {
				b.Fatal(err)
			}
			var patch strings.Builder
			for number := 0; number < count; number++ {
				name := fmt.Sprintf("Bench%04d", number)
				var body strings.Builder
				fmt.Fprintf(&body, "name: %q\nproperties:\n", name)
				for property := 0; property < 9; property++ {
					fmt.Fprintf(&body, "  - name: %q\n    type: \"STRING\"\n", fmt.Sprintf("p%d", property))
				}
				body.WriteString("constraints: []\n")
				patch.WriteString(addRawObjectPatch("new:node-definition:"+name, body.String()))
			}
			result, err := runtime.Kernel.PatchObjects(ctx, kernel.PatchRequest{
				BaseState: state, Branch: "main", Patch: patch.String(),
			})
			if err != nil {
				b.Fatal(err)
			}
			state = result.State
			created, err := runtime.Kernel.PatchObjects(ctx, kernel.PatchRequest{
				BaseState: state, Branch: "main",
				Patch: addRawObjectPatch("new:knowledge-node:subject", "labels: [\"Bench0000\"]\nproperties:\n  \"p0\": \"left\"\n"),
			})
			if err != nil {
				b.Fatal(err)
			}
			state = created.State
			body, err := runtime.Kernel.ReadObject(ctx, state, created.Created[0].Ref)
			if err != nil {
				b.Fatal(err)
			}
			left := string(body.YAML)
			right := strings.Replace(left, "\"left\"", "\"right\"", 1)
			patches := []string{replaceObjectPatch(body.Ref, left, right), replaceObjectPatch(body.Ref, right, left)}
			b.ReportAllocs()
			b.ResetTimer()
			for iteration := 0; iteration < b.N; iteration++ {
				result, err := runtime.Kernel.PatchObjects(ctx, kernel.PatchRequest{
					BaseState: state, Branch: "main", Patch: patches[iteration%2],
				})
				if err != nil {
					b.Fatal(err)
				}
				state = result.State
			}
		})
	}
}
