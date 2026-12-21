package conf

import (
	"slices"
	"testing"

	"github.com/d0u9/rhumb/deploy"
)

func TestBundleAssetsNamesEachReleaseOnce(t *testing.T) {
	results := []deploy.BuildResult{
		{Destination: "a", Assets: []deploy.ResolvedAsset{{GitHub: "example/rules", Tag: "v1"}}},
		{Destination: "b", Assets: []deploy.ResolvedAsset{{GitHub: "example/rules", Tag: "v1"}, {GitHub: "example/geo", Tag: "v2"}, {Name: "example.tar.gz", Source: deploy.AssetSourceLocal, Digest: "sha256:example"}}},
	}
	if got := bundleAssets(results); !slices.Equal(got, []string{"example/rules@v1", "example/geo@v2", "example.tar.gz@sha256:example"}) {
		t.Fatalf("bundleAssets = %v", got)
	}
}
