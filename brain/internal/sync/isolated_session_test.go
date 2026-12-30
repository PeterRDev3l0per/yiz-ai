package sync

import (
	"testing"
)

func TestCloudImportRejectsInvalidIsolatedDirectoryAtomically(t *testing.T) {
	for _, directory := range []string{`null`, `123`} {
		dst := newTestStore(t)
		if err := dst.EnrollProject("target"); err != nil {
			t.Fatal(err)
		}
		transport := newFakeCloudTransport()
		const id = "invalid-isolated-chunk"
		transport.manifest = &Manifest{Version: ownershipModeManifestVersion, Chunks: []ChunkEntry{{ID: id, CreatedAt: "2026-01-01T00:00:00Z"}}}
		transport.chunks[id] = []byte(`{"sessions":[{"id":"runtime@target","project":"target","ownership_mode":"project_owned","directory":` + directory + `}]}`)
		if _, err := NewWithTransport(dst, transport).Import(); err == nil {
			t.Fatalf("invalid directory %s accepted", directory)
		}
		if _, err := dst.GetSession("runtime@target"); err == nil {
			t.Fatal("invalid session persisted")
		}
		synced, err := dst.GetSyncedChunksForTarget("cloud:target")
		if err != nil || synced[id] {
			t.Fatalf("invalid chunk recorded: %v, %v", synced, err)
		}
	}
}
