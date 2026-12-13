package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSubServiceRegistryIsValid(t *testing.T) {
	t.Parallel()

	definitions := SubServiceRegistry()
	require.NotEmpty(t, definitions)

	seen := make(map[string]struct{}, len(definitions))
	for _, definition := range definitions {
		require.NotEmpty(t, definition.ID)
		require.NotEmpty(t, definition.DisplayName)
		switch definition.Type {
		case SubServiceTypeKey:
			require.NotEmpty(t, definition.KeyName)
		case SubServiceTypeActivity:
			require.Empty(t, definition.KeyName)
		case SubServiceTypePool:
			require.NotEmpty(t, definition.KeyName)
		default:
			t.Fatalf("unknown sub service type: %s", definition.Type)
		}
		_, duplicated := seen[definition.ID]
		require.False(t, duplicated, "duplicated sub service id: %s", definition.ID)
		seen[definition.ID] = struct{}{}
	}

	_, ok := findSubServiceDefinition("photnt")
	require.True(t, ok)

	_, ok = findSubServiceDefinition(" PHOTNT ")
	require.True(t, ok, "id lookup should be case-insensitive")

	_, ok = findSubServiceDefinition("unknown")
	require.False(t, ok)
}

func TestParseSubServiceConfigs(t *testing.T) {
	t.Parallel()

	empty, err := parseSubServiceConfigs("")
	require.NoError(t, err)
	require.Empty(t, empty)

	empty, err = parseSubServiceConfigs("[]")
	require.NoError(t, err)
	require.Empty(t, empty)

	configs, err := parseSubServiceConfigs(`[
		{"id":"photnt","group_id":3,"enabled":true},
		{"id":" Other "}
	]`)
	require.NoError(t, err)
	require.Len(t, configs, 2)
	cfg, ok := configs["photnt"]
	require.True(t, ok)
	require.NotNil(t, cfg.GroupID)
	require.Equal(t, int64(3), *cfg.GroupID)
	require.NotNil(t, cfg.Enabled)
	require.True(t, *cfg.Enabled)

	_, ok = configs["other"]
	require.True(t, ok, "ids should be trimmed and lowercased")

	_, err = parseSubServiceConfigs("{not-json}")
	require.Error(t, err)
}
