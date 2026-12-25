package status_page_test

import (
	"context"
	"testing"

	"peekaping/internal/modules/status_page"
	"peekaping/internal/modules/workspace"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func sectionNames(sections []*status_page.Section) []string {
	names := []string{}
	for _, s := range sections {
		names = append(names, s.Name)
	}
	return names
}

// PP-40: a page's sections are replaced together, and listed in the order they were given
func TestStatusPageSQLRepository_Sections(t *testing.T) {
	onEachDatabase(t, func(t *testing.T, repo status_page.Repository, workspaceID, _ workspace.ID) {
		ctx := context.Background()
		page, err := repo.Create(ctx, workspaceID, basePage())
		require.NoError(t, err)
		other := basePage()
		other.Slug = "other"
		other, err = repo.Create(ctx, workspaceID, other)
		require.NoError(t, err)

		made, err := repo.ReplaceSections(ctx, page.ID, []string{"Web", "Data", "Web"})
		require.NoError(t, err)
		assert.Equal(t, []string{"Web", "Data", "Web"}, sectionNames(made))
		for _, s := range made {
			_, err := uuid.Parse(s.ID)
			assert.NoError(t, err)
		}
		_, err = repo.ReplaceSections(ctx, other.ID, []string{"Theirs"})
		require.NoError(t, err)

		found, err := repo.FindSections(ctx, page.ID)
		require.NoError(t, err)
		assert.Equal(t, made, found)

		made, err = repo.ReplaceSections(ctx, page.ID, []string{"Second"})
		require.NoError(t, err)
		found, err = repo.FindSections(ctx, page.ID)
		require.NoError(t, err)
		assert.Equal(t, made, found, "the old ones are gone")

		made, err = repo.ReplaceSections(ctx, page.ID, nil)
		require.NoError(t, err)
		assert.Empty(t, made)
		found, err = repo.FindSections(ctx, page.ID)
		require.NoError(t, err)
		assert.Empty(t, found)

		found, err = repo.FindSections(ctx, other.ID)
		require.NoError(t, err)
		assert.Equal(t, []string{"Theirs"}, sectionNames(found), "another page's sections stay")
	})
}
