package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizeClientListSortBy(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "displayName", NormalizeClientListSortBy("displayName"))
	assert.Equal(t, "display_name", NormalizeClientListSortBy("display_name"))
	assert.Empty(t, NormalizeClientListSortBy("id"))
	assert.Empty(t, NormalizeClientListSortBy("DROP TABLE"))
}

func TestNormalizeClientListSortDir(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "asc", NormalizeClientListSortDir(""))
	assert.Equal(t, "asc", NormalizeClientListSortDir("ASC"))
	assert.Equal(t, "desc", NormalizeClientListSortDir("desc"))
	assert.Equal(t, "desc", NormalizeClientListSortDir("DESC"))
	assert.Equal(t, "asc", NormalizeClientListSortDir("invalid"))
}
