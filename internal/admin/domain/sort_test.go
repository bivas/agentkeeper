package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseClientSortBy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		raw    string
		want   ClientSortBy
		wantOK bool
	}{
		{"", ClientSortByCreatedAt, false},
		{"created_at", ClientSortByCreatedAt, true},
		{"createdAt", ClientSortByCreatedAt, true},
		{"display_name", ClientSortByDisplayName, true},
		{"displayName", ClientSortByDisplayName, true},
		{"status", ClientSortByStatus, true},
		{"updated_at", ClientSortByUpdatedAt, true},
		{"updatedAt", ClientSortByUpdatedAt, true},
		{"DROP TABLE", "", false},
		{"id", "", false},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.raw, func(t *testing.T) {
			t.Parallel()
			got, ok := ParseClientSortBy(tc.raw)
			assert.Equal(t, tc.wantOK, ok)
			if tc.wantOK {
				assert.Equal(t, tc.want, got)
			}
		})
	}
}

func TestParseClientSortDir(t *testing.T) {
	t.Parallel()

	assert.Equal(t, ClientSortDirAsc, ParseClientSortDir(""))
	assert.Equal(t, ClientSortDirAsc, ParseClientSortDir("asc"))
	assert.Equal(t, ClientSortDirDesc, ParseClientSortDir("desc"))
	assert.Equal(t, ClientSortDirAsc, ParseClientSortDir("invalid"))
}

func TestListClientsQuery_UsesCustomClientSort(t *testing.T) {
	t.Parallel()

	assert.False(t, (ListClientsQuery{}).UsesCustomClientSort())
	assert.False(t, (ListClientsQuery{SortBy: "created_at", SortDir: "asc"}).UsesCustomClientSort())
	assert.True(t, (ListClientsQuery{SortBy: "display_name"}).UsesCustomClientSort())
	assert.True(t, (ListClientsQuery{SortBy: "created_at", SortDir: "desc"}).UsesCustomClientSort())
	assert.False(t, (ListClientsQuery{SortBy: "not-a-column", SortDir: "desc"}).UsesCustomClientSort())
}

func TestClientSortSQLColumn_RejectsUnknown(t *testing.T) {
	t.Parallel()

	_, ok := ClientSortSQLColumn(ClientSortBy("evil"))
	assert.False(t, ok)
}
