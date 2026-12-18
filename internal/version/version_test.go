package version

import (
	"runtime/debug"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestString(t *testing.T) {
	originalVersion, originalReadBuildInfo := Version, readBuildInfo
	t.Cleanup(func() {
		Version = originalVersion
		readBuildInfo = originalReadBuildInfo
	})

	t.Run("should prefer the linker override over the module version", func(t *testing.T) {
		// Arrange
		Version = "v0.4.0"
		readBuildInfo = func() (*debug.BuildInfo, bool) {
			return &debug.BuildInfo{Main: debug.Module{Version: "v0.3.0"}}, true
		}

		// Act
		got := String()

		// Assert
		assert.Equal(t, "v0.4.0", got)
	})

	t.Run("should return the tagged module version without a linker override", func(t *testing.T) {
		// Arrange
		Version = "dev"
		readBuildInfo = func() (*debug.BuildInfo, bool) {
			return &debug.BuildInfo{Main: debug.Module{Version: "v0.3.0"}}, true
		}

		// Act
		got := String()

		// Assert
		assert.Equal(t, "v0.3.0", got)
	})

	t.Run("should return dev for an untagged build without a linker override", func(t *testing.T) {
		// Arrange
		Version = "dev"
		readBuildInfo = func() (*debug.BuildInfo, bool) {
			return &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, true
		}

		// Act
		got := String()

		// Assert
		assert.Equal(t, "dev", got)
	})
}
