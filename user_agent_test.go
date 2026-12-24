package dotenv

import (
	"runtime/debug"
	"testing"
)

func TestUserAgentCarriesTheModuleVersion(t *testing.T) {
	info := &debug.BuildInfo{Deps: []*debug.Module{{Path: modulePath, Version: "v1.5.2"}}}

	if got := userAgentFor(info); got != "dotenv-go-sdk/1.5.2" {
		t.Fatalf("user agent = %q", got)
	}
}

func TestUserAgentWithoutAVersionSaysDev(t *testing.T) {
	const want = "dotenv-go-sdk/dev"
	info := &debug.BuildInfo{Main: debug.Module{Path: modulePath, Version: "(devel)"}}

	if got := userAgentFor(info); got != want {
		t.Fatalf("user agent = %q", got)
	}
	if got := userAgentFor(nil); got != want {
		t.Fatalf("user agent without build info = %q", got)
	}
}
