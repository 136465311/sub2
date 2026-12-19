//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAdminServiceImage8KCreateUpdateClear(t *testing.T) {
	ctx := context.Background()
	price := 0.81
	repo := &groupRepoStubForAdmin{}
	svc := &adminServiceImpl{groupRepo: repo}
	got, err := svc.CreateGroup(ctx, &CreateGroupInput{Name: "8K fixture", Platform: PlatformGemini, RateMultiplier: 1, ImagePrice8K: &price})
	require.NoError(t, err)
	require.Equal(t, &price, got.ImagePrice8K)
	require.Equal(t, &price, repo.created.ImagePrice8K)
	repo.getByID = &Group{ID: 1, Name: "8K fixture", Platform: PlatformGemini, Status: StatusActive, ImagePrice8K: &price}
	got, err = svc.UpdateGroup(ctx, 1, &UpdateGroupInput{})
	require.NoError(t, err)
	require.Equal(t, &price, got.ImagePrice8K, "omitted means preserve")
	free := 0.0
	got, err = svc.UpdateGroup(ctx, 1, &UpdateGroupInput{ImagePrice8K: &free})
	require.NoError(t, err)
	require.Equal(t, &free, got.ImagePrice8K, "zero is explicitly free, not unset")
	clear := -1.0
	got, err = svc.UpdateGroup(ctx, 1, &UpdateGroupInput{ImagePrice8K: &clear})
	require.NoError(t, err)
	require.Nil(t, got.ImagePrice8K, "negative clears independent price")
	require.Nil(t, repo.updated.ImagePrice8K)
}
